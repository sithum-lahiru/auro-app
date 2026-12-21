//go:build acceptance

package resolvedmodel

import (
	"context"
	"fmt"
	"maps"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/mem"
	"google.golang.org/protobuf/encoding/protowire"
)

// OpenTelemetry's logs export, as its wire format. The tests build and read the
// messages with protowire, field number by field number, from
// opentelemetry/proto/collector/logs/v1/logs_service.proto and the files it
// imports, so they use none of the change's generated code (main_test.go).

// exportMethod is LogsService's one RPC.
const exportMethod = "/opentelemetry.proto.collector.logs.v1.LogsService/Export"

// The attribute names the gateway's report carries (design.md, "The Authorizer's
// service").
const (
	attrDecisionID     = "auro.decision_id"
	attrRequestedModel = "auro.requested_model"
	attrResolvedModel  = "auro.resolved_model"
)

// Field numbers.
const (
	fieldRequestResourceLogs = 1 // ExportLogsServiceRequest.resource_logs
	fieldResourceScopeLogs   = 2 // ResourceLogs.scope_logs
	fieldScopeLogRecords     = 2 // ScopeLogs.log_records
	fieldRecordAttributes    = 6 // LogRecord.attributes
	fieldRecordObservedTime  = 11
	fieldKeyValueKey         = 1 // KeyValue.key
	fieldKeyValueValue       = 2 // KeyValue.value
	fieldAnyValueString      = 1 // AnyValue.string_value
	fieldResponsePartial     = 1 // ExportLogsServiceResponse.partial_success
	fieldPartialRejected     = 1 // ExportLogsPartialSuccess.rejected_log_records
	fieldPartialMessage      = 2 // ExportLogsPartialSuccess.error_message
)

// rawCodec passes messages through as the bytes the tests built or received. It's
// named proto, so the content type is application/grpc+proto and a server that
// speaks protobuf decodes what it sends.
type rawCodec struct{}

func (rawCodec) Marshal(v any) (mem.BufferSlice, error) {
	b, ok := v.(*[]byte)
	if !ok {
		return nil, fmt.Errorf("rawCodec marshals *[]byte, not %T", v)
	}
	return mem.BufferSlice{mem.SliceBuffer(*b)}, nil
}

func (rawCodec) Unmarshal(data mem.BufferSlice, v any) error {
	b, ok := v.(*[]byte)
	if !ok {
		return fmt.Errorf("rawCodec unmarshals into *[]byte, not %T", v)
	}
	*b = data.Materialize()
	return nil
}

func (rawCodec) Name() string { return "proto" }

// Building a request.

// record is one LogRecord's string attributes. A name that's absent isn't sent.
type record map[string]string

// exportRequest is an ExportLogsServiceRequest holding records, all in one
// ResourceLogs and one ScopeLogs, each with an observed time and its attributes, as
// agentgateway sends them.
func exportRequest(records ...record) []byte {
	var scope []byte
	for _, r := range records {
		var lr []byte
		lr = protowire.AppendTag(lr, fieldRecordObservedTime, protowire.Fixed64Type)
		lr = protowire.AppendFixed64(lr, uint64(time.Now().UnixNano()))
		for _, name := range slices.Sorted(maps.Keys(r)) {
			lr = protowire.AppendTag(lr, fieldRecordAttributes, protowire.BytesType)
			lr = protowire.AppendBytes(lr, keyValue(name, r[name]))
		}
		scope = protowire.AppendTag(scope, fieldScopeLogRecords, protowire.BytesType)
		scope = protowire.AppendBytes(scope, lr)
	}
	var resource []byte
	resource = protowire.AppendTag(resource, fieldResourceScopeLogs, protowire.BytesType)
	resource = protowire.AppendBytes(resource, scope)
	var req []byte
	req = protowire.AppendTag(req, fieldRequestResourceLogs, protowire.BytesType)
	req = protowire.AppendBytes(req, resource)
	return req
}

func keyValue(key, value string) []byte {
	var anyValue []byte
	anyValue = protowire.AppendTag(anyValue, fieldAnyValueString, protowire.BytesType)
	anyValue = protowire.AppendString(anyValue, value)
	var kv []byte
	kv = protowire.AppendTag(kv, fieldKeyValueKey, protowire.BytesType)
	kv = protowire.AppendString(kv, key)
	kv = protowire.AppendTag(kv, fieldKeyValueValue, protowire.BytesType)
	kv = protowire.AppendBytes(kv, anyValue)
	return kv
}

// Reading messages.

// wireField is one field of a message: its number, and its bytes when it's
// length-delimited or its value when it's a varint.
type wireField struct {
	num   protowire.Number
	bytes []byte
	value uint64
}

// fields splits a message into its fields, in order.
func fields(b []byte) ([]wireField, error) {
	var out []wireField
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		b = b[n:]
		f := wireField{num: num}
		switch typ {
		case protowire.BytesType:
			v, m := protowire.ConsumeBytes(b)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			f.bytes, n = v, m
		case protowire.VarintType:
			v, m := protowire.ConsumeVarint(b)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			f.value, n = v, m
		default:
			n = protowire.ConsumeFieldValue(num, typ, b)
			if n < 0 {
				return nil, protowire.ParseError(n)
			}
		}
		out = append(out, f)
		b = b[n:]
	}
	return out, nil
}

// submessages are the length-delimited fields of b numbered num.
func submessages(b []byte, num protowire.Number) ([][]byte, error) {
	fs, err := fields(b)
	if err != nil {
		return nil, err
	}
	var out [][]byte
	for _, f := range fs {
		if f.num == num && f.bytes != nil {
			out = append(out, f.bytes)
		}
	}
	return out, nil
}

// exportRecords are an ExportLogsServiceRequest's log records, each as its string
// attributes.
func exportRecords(req []byte) ([]record, error) {
	var out []record
	resources, err := submessages(req, fieldRequestResourceLogs)
	if err != nil {
		return nil, err
	}
	for _, resource := range resources {
		scopes, err := submessages(resource, fieldResourceScopeLogs)
		if err != nil {
			return nil, err
		}
		for _, scope := range scopes {
			records, err := submessages(scope, fieldScopeLogRecords)
			if err != nil {
				return nil, err
			}
			for _, lr := range records {
				attrs, err := submessages(lr, fieldRecordAttributes)
				if err != nil {
					return nil, err
				}
				r := record{}
				for _, kv := range attrs {
					kf, err := fields(kv)
					if err != nil {
						return nil, err
					}
					var key, value string
					for _, f := range kf {
						switch f.num {
						case fieldKeyValueKey:
							key = string(f.bytes)
						case fieldKeyValueValue:
							vf, err := fields(f.bytes)
							if err != nil {
								return nil, err
							}
							for _, v := range vf {
								if v.num == fieldAnyValueString {
									value = string(v.bytes)
								}
							}
						}
					}
					r[key] = value
				}
				out = append(out, r)
			}
		}
	}
	return out, nil
}

// exportAnswer is what an ExportLogsServiceResponse says.
type exportAnswer struct {
	rejected     int64
	errorMessage string
}

func parseExportResponse(b []byte) (exportAnswer, error) {
	var a exportAnswer
	partials, err := submessages(b, fieldResponsePartial)
	if err != nil {
		return a, err
	}
	for _, p := range partials {
		fs, err := fields(p)
		if err != nil {
			return a, err
		}
		for _, f := range fs {
			switch f.num {
			case fieldPartialRejected:
				a.rejected = int64(f.value)
			case fieldPartialMessage:
				a.errorMessage = string(f.bytes)
			}
		}
	}
	return a, nil
}

// The client.

// logsClient calls the Authorizer's LogsService on its published port.
type logsClient struct {
	conn *grpc.ClientConn
}

func newLogsClient(t *testing.T, addr string) *logsClient {
	t.Helper()
	conn, err := grpc.NewClient("passthrough:///"+addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.ForceCodecV2(rawCodec{})))
	if err != nil {
		t.Fatalf("make a gRPC client for %s: %v", addr, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &logsClient{conn: conn}
}

// export sends one ExportLogsServiceRequest holding records, and returns what the
// response says, or the call's error.
func (c *logsClient) export(t *testing.T, records ...record) (exportAnswer, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req := exportRequest(records...)
	var resp []byte
	if err := c.conn.Invoke(ctx, exportMethod, &req, &resp); err != nil {
		return exportAnswer{}, err
	}
	a, err := parseExportResponse(resp)
	if err != nil {
		t.Fatalf("the Export response isn't an ExportLogsServiceResponse: %v", err)
	}
	return a, nil
}

// mustExport is export, and wants the call to succeed.
func (c *logsClient) mustExport(t *testing.T, what string, records ...record) exportAnswer {
	t.Helper()
	a, err := c.export(t, records...)
	if err != nil {
		t.Fatalf("the export %s failed, want it to succeed: %v", what, err)
	}
	return a
}

// The receiver.

// receiver is a gRPC server in this process that answers every
// LogsService/Export with an empty ExportLogsServiceResponse, and keeps each
// request's bytes.
type receiver struct {
	port string
	mu   sync.Mutex
	got  [][]byte
}

func newReceiver(t *testing.T) *receiver {
	t.Helper()
	ln := hostListener(t)
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("read the receiver's port: %v", err)
	}
	r := &receiver{port: port}
	srv := grpc.NewServer(grpc.ForceServerCodecV2(rawCodec{}), grpc.UnknownServiceHandler(r.handle))
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(srv.Stop)
	return r
}

// host is where a gateway container reaches the receiver, as host:port.
func (r *receiver) host() string { return "host.docker.internal:" + r.port }

func (r *receiver) handle(_ any, stream grpc.ServerStream) error {
	method, _ := grpc.MethodFromServerStream(stream)
	var req []byte
	if err := stream.RecvMsg(&req); err != nil {
		return err
	}
	if method == exportMethod {
		r.mu.Lock()
		r.got = append(r.got, req)
		r.mu.Unlock()
	}
	resp := []byte{}
	return stream.SendMsg(&resp)
}

// exports are the requests received so far, in order.
func (r *receiver) exports() [][]byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.got)
}

// records are every log record received so far.
func (r *receiver) records(t *testing.T) []record {
	t.Helper()
	var out []record
	for _, req := range r.exports() {
		rs, err := exportRecords(req)
		if err != nil {
			t.Fatalf("the receiver got an export that isn't an ExportLogsServiceRequest: %v", err)
		}
		out = append(out, rs...)
	}
	return out
}

// waitForRecord waits up to reportWait for a record whose auro.decision_id is
// decisionID.
func (r *receiver) waitForRecord(t *testing.T, decisionID string) (record, bool) {
	t.Helper()
	deadline := time.Now().Add(reportWait)
	for {
		for _, rec := range r.records(t) {
			if rec[attrDecisionID] == decisionID {
				return rec, true
			}
		}
		if time.Now().After(deadline) {
			return nil, false
		}
		time.Sleep(200 * time.Millisecond)
	}
}
