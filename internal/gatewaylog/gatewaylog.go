// Package gatewaylog takes the gateway's reports of allowed model calls over
// OTLP's LogsService (AURO-336). After each response the gateway exports one
// access-log record carrying the allow's decision id, the model id it asked
// the provider for and the one the response named. This package reads those
// three attributes, ignores every other attribute, the body and the resource,
// and writes the reports through decisionlog, which keeps only those of a
// decision the gateway allowed in the last day. It never logs a value a record
// holds (ADR-022), and it's the only package that imports OTLP's types.
package gatewaylog

import (
	"context"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Type-B-Digital/auro/internal/decisionlog"
	collectorlogsv1 "github.com/Type-B-Digital/auro/internal/generated/otlp/collector/logs/v1"
	logsv1 "github.com/Type-B-Digital/auro/internal/generated/otlp/logs/v1"
)

// The attributes the gateway's logging.otlp block adds to each record.
const (
	attrDecisionID = "auro.decision_id"
	attrRequested  = "auro.requested_model"
	attrResolved   = "auro.resolved_model"
)

// maxModel is the longest model id kept, in characters, as the table's checks
// count them.
const maxModel = 256

// unavailableMessage is what the gateway reads when nothing could be written.
// It names no value.
const unavailableMessage = "gatewaylog: the reports couldn't be written"

// Writer is decisionlog.Writer's AppendModelResponses, as this package uses it.
type Writer interface {
	AppendModelResponses(ctx context.Context, rs []decisionlog.ModelResponse) (int, error)
}

// Register adds LogsService to s. w writes the reports, and log takes
// gatewaylog.rejected; nil means slog.Default().
func Register(s grpc.ServiceRegistrar, w Writer, log *slog.Logger) {
	if log == nil {
		log = slog.Default()
	}
	collectorlogsv1.RegisterLogsServiceServer(s, &server{w: w, log: log})
}

type server struct {
	collectorlogsv1.UnimplementedLogsServiceServer
	w   Writer
	log *slog.Logger
}

// Export writes the export's reports in one transaction. Every record it
// refuses, or that the log doesn't keep, counts as rejected. When the write
// fails, nothing is written and the gateway gets UNAVAILABLE.
func (s *server) Export(ctx context.Context, in *collectorlogsv1.ExportLogsServiceRequest) (*collectorlogsv1.ExportLogsServiceResponse, error) {
	var received, refused int
	var rs []decisionlog.ModelResponse
	for _, resource := range in.GetResourceLogs() {
		for _, scope := range resource.GetScopeLogs() {
			for _, rec := range scope.GetLogRecords() {
				received++
				r, ok := report(rec)
				if !ok {
					refused++
					continue
				}
				rs = append(rs, r)
			}
		}
	}
	written := 0
	if len(rs) > 0 {
		n, err := s.w.AppendModelResponses(ctx, rs)
		if err != nil {
			// Not logged, as nothing but the counts is: the Authorizer's RPC
			// log records the status.
			return nil, status.Error(codes.Unavailable, unavailableMessage)
		}
		written = n
	}
	rejected := received - written
	if rejected == 0 {
		// OTLP: a full success leaves partial_success unset.
		return &collectorlogsv1.ExportLogsServiceResponse{}, nil
	}
	s.log.LogAttrs(ctx, slog.LevelWarn, "gatewaylog.rejected",
		slog.Int("received", received), slog.Int("refused", refused), slog.Int("unmatched", len(rs)-written))
	return &collectorlogsv1.ExportLogsServiceResponse{
		PartialSuccess: &collectorlogsv1.ExportLogsPartialSuccess{RejectedLogRecords: int64(rejected)},
	}, nil
}

// report reads a record's three attributes. ok is false when the record is
// refused: it has no decision id, one that isn't a UUID, or a model id the
// table can't store. A model id that's missing or empty is "", stored as null.
func report(rec *logsv1.LogRecord) (decisionlog.ModelResponse, bool) {
	var id, requested, resolved string
	for _, kv := range rec.GetAttributes() {
		switch kv.GetKey() {
		case attrDecisionID:
			id = kv.GetValue().GetStringValue()
		case attrRequested:
			requested = kv.GetValue().GetStringValue()
		case attrResolved:
			resolved = kv.GetValue().GetStringValue()
		}
	}
	decision, err := uuid.Parse(id)
	if err != nil || !storable(requested) || !storable(resolved) {
		return decisionlog.ModelResponse{}, false
	}
	return decisionlog.ModelResponse{DecisionID: decision, Requested: requested, Resolved: resolved}, true
}

// storable is a model id the table takes: at most maxModel characters, and no
// NUL, which Postgres's text refuses. A NUL is valid UTF-8, so protobuf lets it
// through, and one would roll back every report in its export.
func storable(model string) bool {
	return utf8.RuneCountInString(model) <= maxModel && !strings.ContainsRune(model, 0)
}
