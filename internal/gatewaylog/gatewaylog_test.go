package gatewaylog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/gatewaylog"
	collectorlogsv1 "github.com/Type-B-Digital/auro/internal/generated/otlp/collector/logs/v1"
	commonv1 "github.com/Type-B-Digital/auro/internal/generated/otlp/common/v1"
	logsv1 "github.com/Type-B-Digital/auro/internal/generated/otlp/logs/v1"
)

// writer stands in for decisionlog's Writer. It says it wrote every response
// but unmatched of them, or fails with err.
type writer struct {
	mu        sync.Mutex
	calls     [][]decisionlog.ModelResponse
	unmatched int
	err       error
}

func (w *writer) AppendModelResponses(_ context.Context, rs []decisionlog.ModelResponse) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.calls = append(w.calls, rs)
	if w.err != nil {
		return 0, w.err
	}
	return len(rs) - w.unmatched, nil
}

// logs is a concurrency-safe buffer for one test's JSON log lines.
type logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// start serves LogsService over an in-process connection, writing through w.
func start(t *testing.T, w gatewaylog.Writer) (collectorlogsv1.LogsServiceClient, *logs) {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	s := grpc.NewServer()
	l := &logs{}
	// No time, so a check that a value isn't logged can't match a timestamp.
	noTime := &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}}
	gatewaylog.Register(s, w, slog.New(slog.NewJSONHandler(l, noTime)))
	go func() { _ = s.Serve(lis) }()
	t.Cleanup(s.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return collectorlogsv1.NewLogsServiceClient(conn), l
}

// record is one access-log record with attrs as string attributes, as the
// gateway sends them.
func record(attrs map[string]string) *logsv1.LogRecord {
	r := &logsv1.LogRecord{}
	for k, v := range attrs {
		r.Attributes = append(r.Attributes, &commonv1.KeyValue{
			Key: k, Value: &commonv1.AnyValue{Value: &commonv1.AnyValue_StringValue{StringValue: v}},
		})
	}
	return r
}

func TestExport(t *testing.T) {
	id, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	// good is a report as the gateway sends it, one of its default attributes
	// included, which Export ignores.
	good := func(id uuid.UUID, changes map[string]string) map[string]string {
		m := map[string]string{
			"auro.decision_id": id.String(), "auro.requested_model": "stub-model",
			"auro.resolved_model": "stub-model-2026-12-01", "http.path": "/v1/chat/completions",
		}
		for k, v := range changes {
			if v == "" {
				delete(m, k)
			} else {
				m[k] = v
			}
		}
		return m
	}
	long := strings.Repeat("m", 257)

	for _, c := range []struct {
		name      string
		records   []map[string]string
		unmatched int   // how many the writer doesn't keep
		err       error // the writer's failure
		write     []decisionlog.ModelResponse
		rejected  int64
		logged    []float64 // received, refused and unmatched; nil when nothing is logged
		code      codes.Code
	}{
		{name: "none"},
		{
			name:    "a good one",
			records: []map[string]string{good(id, nil)},
			write:   []decisionlog.ModelResponse{{DecisionID: id, Requested: "stub-model", Resolved: "stub-model-2026-12-01"}},
		},
		{
			name:    "a response that named no model",
			records: []map[string]string{good(id, map[string]string{"auro.resolved_model": ""})},
			write:   []decisionlog.ModelResponse{{DecisionID: id, Requested: "stub-model"}},
		},
		{
			name:     "no decision id",
			records:  []map[string]string{good(id, map[string]string{"auro.decision_id": ""})},
			rejected: 1, logged: []float64{1, 1, 0},
		},
		{
			name:     "a bad UUID",
			records:  []map[string]string{good(id, map[string]string{"auro.decision_id": "decision-0001"})},
			rejected: 1, logged: []float64{1, 1, 0},
		},
		{
			name:     "a long model id",
			records:  []map[string]string{good(id, map[string]string{"auro.resolved_model": long})},
			rejected: 1, logged: []float64{1, 1, 0},
		},
		{
			name:     "a long requested model id",
			records:  []map[string]string{good(id, map[string]string{"auro.requested_model": long})},
			rejected: 1, logged: []float64{1, 1, 0},
		},
		{
			name:    "a model id of 256 characters",
			records: []map[string]string{good(id, map[string]string{"auro.resolved_model": long[1:]})},
			write:   []decisionlog.ModelResponse{{DecisionID: id, Requested: "stub-model", Resolved: long[1:]}},
		},
		{
			// Characters, not bytes, as Postgres's length() counts them.
			name:    "256 characters of two bytes each",
			records: []map[string]string{good(id, map[string]string{"auro.resolved_model": strings.Repeat("é", 256)})},
			write:   []decisionlog.ModelResponse{{DecisionID: id, Requested: "stub-model", Resolved: strings.Repeat("é", 256)}},
		},
		{
			// A provider's "\u0000" arrives as valid UTF-8, which Postgres's text
			// refuses, so the rest of the export must still be written.
			name:     "a NUL in a model id",
			records:  []map[string]string{good(id, nil), good(other, map[string]string{"auro.resolved_model": "stub-model\x00"})},
			write:    []decisionlog.ModelResponse{{DecisionID: id, Requested: "stub-model", Resolved: "stub-model-2026-12-01"}},
			rejected: 1, logged: []float64{2, 1, 0},
		},
		{
			name:     "a NUL in the requested model id",
			records:  []map[string]string{good(id, map[string]string{"auro.requested_model": "stub\x00model"})},
			rejected: 1, logged: []float64{1, 1, 0},
		},
		{
			name:      "an unmatched one",
			records:   []map[string]string{good(id, nil)},
			unmatched: 1,
			write:     []decisionlog.ModelResponse{{DecisionID: id, Requested: "stub-model", Resolved: "stub-model-2026-12-01"}},
			rejected:  1, logged: []float64{1, 0, 1},
		},
		{
			name:      "one export, one write",
			records:   []map[string]string{good(id, nil), good(id, map[string]string{"auro.decision_id": "decision-0001"}), good(other, nil)},
			unmatched: 1,
			write: []decisionlog.ModelResponse{
				{DecisionID: id, Requested: "stub-model", Resolved: "stub-model-2026-12-01"},
				{DecisionID: other, Requested: "stub-model", Resolved: "stub-model-2026-12-01"},
			},
			rejected: 2, logged: []float64{3, 1, 1},
		},
		{
			name:    "a failed write",
			records: []map[string]string{good(id, nil)},
			// An error that names a value, which the answer mustn't repeat.
			err:   errors.New("decisionlog: stub-model-2026-12-01 refused"),
			write: []decisionlog.ModelResponse{{DecisionID: id, Requested: "stub-model", Resolved: "stub-model-2026-12-01"}},
			code:  codes.Unavailable,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := &writer{unmatched: c.unmatched, err: c.err}
			client, l := start(t, w)
			in := &collectorlogsv1.ExportLogsServiceRequest{}
			if c.records != nil {
				var recs []*logsv1.LogRecord
				for _, attrs := range c.records {
					recs = append(recs, record(attrs))
				}
				in.ResourceLogs = []*logsv1.ResourceLogs{{ScopeLogs: []*logsv1.ScopeLogs{{LogRecords: recs}}}}
			}

			got, err := client.Export(t.Context(), in)
			if code := status.Code(err); code != c.code {
				t.Fatalf("Export's status is %s (%v), want %s", code, err, c.code)
			}
			if err != nil {
				if msg := status.Convert(err).Message(); strings.Contains(msg, "stub-model") {
					t.Errorf("the status message %q names a value", msg)
				}
			} else {
				p := got.GetPartialSuccess()
				if p.GetRejectedLogRecords() != c.rejected || p.GetErrorMessage() != "" {
					t.Errorf("partial_success is %v, want %d rejected and no message", p, c.rejected)
				}
				if c.rejected == 0 && p != nil {
					t.Errorf("partial_success is %v, want it unset on a full success", p)
				}
			}

			var want [][]decisionlog.ModelResponse
			if c.write != nil {
				want = [][]decisionlog.ModelResponse{c.write}
			}
			if !reflect.DeepEqual(w.calls, want) {
				t.Errorf("the writer got %v, want %v", w.calls, want)
			}

			text := l.String()
			for _, attrs := range c.records {
				for k, v := range attrs {
					if strings.Contains(text, v) {
						t.Errorf("the log holds %s's value: %s", k, text)
					}
				}
			}
			if c.logged == nil {
				if text != "" {
					t.Errorf("the log is %q, want nothing", text)
				}
				return
			}
			var line map[string]any
			if err := json.Unmarshal([]byte(text), &line); err != nil {
				t.Fatalf("the log isn't one JSON line: %q", text)
			}
			wantLine := map[string]any{
				"level": "WARN", "msg": "gatewaylog.rejected",
				"received": c.logged[0], "refused": c.logged[1], "unmatched": c.logged[2],
			}
			if !reflect.DeepEqual(line, wantLine) {
				t.Errorf("the log line is %v, want %v", line, wantLine)
			}
		})
	}
}
