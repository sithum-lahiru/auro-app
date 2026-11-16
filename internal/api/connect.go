package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/authorizerclient"
	"github.com/Type-B-Digital/auro/internal/connect"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// connectPath is where Connect's runs live. Only Connect's token reaches the
// operations under it (requireConnect).
const connectPath = "/api/v1/connect-runs"

// Connect's operations' own Problem types (connect.tsp).
const (
	typeRunInProgress = "run-in-progress"
	typeRunNotRunning = "run-not-running"
	typeWrongKind     = "wrong-kind"
)

// connectOnly answers a console session that asks for Connect's runs.
func connectOnly(w http.ResponseWriter, _ *http.Request) {
	writeProblem(w, http.StatusForbidden, typeNoRole, connectOnlyTitle)
}

// errUnavailable marks an error as one a later attempt can get past, so apiHandler
// answers 503 and Connect tries again on its next tick. Any other error answers
// 500 internal. Its text names neither the database nor the Authorizer, since
// the error it wraps says which.
var errUnavailable = errors.New("api: unavailable")

// errNoStore is what a Server built without Connect's store answers.
var errNoStore = errors.New("api: no store for Connect's runs")

// connectProblem is the Problem for a refusal from the connect area. A database
// error the area marked connect.ErrUnavailable comes back wrapped in
// errUnavailable, for a 503. Any other comes back as it is, for a 500, since
// retrying won't fix it.
func connectProblem(err error) (generated.Problem, error) {
	switch {
	case errors.Is(err, connect.ErrNotFound):
		return problem(http.StatusNotFound, typeNotFound, "Auro has no such run."), nil
	case errors.Is(err, connect.ErrNotRunning):
		return problem(http.StatusConflict, typeRunNotRunning, "This run has finished, so it takes no more writes."), nil
	case errors.Is(err, connect.ErrWrongKind):
		return problem(http.StatusConflict, typeWrongKind, "This run reads another kind of source."), nil
	case errors.Is(err, connect.ErrRunInProgress):
		return problem(http.StatusConflict, typeRunInProgress, "Another run of this source is still running."), nil
	case errors.Is(err, connect.ErrRetired):
		// The same answer as a refused token, so a retired Connect learns nothing.
		return problem(http.StatusUnauthorized, typeNoSession, "Auro doesn't accept this token here."), nil
	case errors.Is(err, connect.ErrEmptyCatalogue):
		return problem(http.StatusBadRequest, typeInvalidRequest, "Auro couldn't read this request."), nil
	case errors.Is(err, connect.ErrUnavailable):
		return generated.Problem{}, fmt.Errorf("%w: %w", errUnavailable, err)
	}
	return generated.Problem{}, err
}

func (s *Server) store() (*connect.Store, error) {
	if s.Connect == nil {
		return nil, fmt.Errorf("%w: %w", errUnavailable, errNoStore)
	}
	return s.Connect, nil
}

func connectRun(r connect.Run) generated.ConnectRun {
	return generated.ConnectRun{
		Id: r.ID, SourceId: r.SourceID, Kind: generated.ConnectSourceKind(r.Kind),
		Status: generated.ConnectRunStatus(r.Status), Cursor: r.Cursor,
		StartedAt: r.StartedAt, FinishedAt: r.FinishedAt,
	}
}

func (s *Server) ConnectRunsCreate(ctx context.Context, req generated.ConnectRunsCreateRequestObject) (generated.ConnectRunsCreateResponseObject, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	run, err := st.Open(ctx, req.Body.Vendor, string(req.Body.Kind), req.Body.AccountRef)
	if err != nil {
		p, err := connectProblem(err)
		if err != nil {
			return nil, err
		}
		return generated.ConnectRunsCreatedefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: int(p.Status)}, nil
	}
	return generated.ConnectRunsCreate201JSONResponse(connectRun(run)), nil
}

func (s *Server) ConnectRunsPutLabels(ctx context.Context, req generated.ConnectRunsPutLabelsRequestObject) (generated.ConnectRunsPutLabelsResponseObject, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	labels := make([]connect.Label, len(req.Body.Labels))
	for i, l := range req.Body.Labels {
		labels[i] = connect.Label{ExternalID: l.ExternalId, Name: l.Name, Priority: l.Priority, ParentExternalID: l.ParentExternalId}
	}
	upserted, retired, err := st.PutLabels(ctx, uuid.UUID(req.Id), labels)
	if err != nil {
		p, err := connectProblem(err)
		if err != nil {
			return nil, err
		}
		return generated.ConnectRunsPutLabelsdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: int(p.Status)}, nil
	}
	// At most 1000 labels in a batch, so both counts fit.
	return generated.ConnectRunsPutLabels200JSONResponse{Upserted: int32(upserted), Retired: int32(retired)}, nil
}

// errAuthorizer marks a 503 as the Authorizer's, so its Problem says so.
var errAuthorizer = errors.New("api: the Authorizer is unavailable")

// ConnectRunsPutInteractions records the batch and has each interaction decided
// (design.md, "Interactions"). Without a Decider it checks the run, then answers
// 503. A batch Decide would refuse is 400 naming the index and the field. A failed
// Decide is 503 when a later call can get past it, and otherwise 500, and both
// log the gRPC code and never the request.
func (s *Server) ConnectRunsPutInteractions(ctx context.Context, req generated.ConnectRunsPutInteractionsRequestObject) (generated.ConnectRunsPutInteractionsResponseObject, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	answer := func(p generated.Problem) (generated.ConnectRunsPutInteractionsResponseObject, error) {
		return generated.ConnectRunsPutInteractionsdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: int(p.Status)}, nil
	}
	if s.Decider == nil {
		p := problem(http.StatusServiceUnavailable, typeUnavailable, "Auro can't reach its Authorizer, so it can't record Connect's interactions.")
		if err := st.CheckInteractionsRun(ctx, uuid.UUID(req.Id)); err != nil {
			if p, err = connectProblem(err); err != nil {
				return nil, err
			}
		}
		return answer(p)
	}

	batch := make([]connect.Interaction, len(req.Body.Interactions))
	for i, in := range req.Body.Interactions {
		batch[i] = connect.Interaction{
			ThreadRef: in.ThreadRef, MessageRef: in.MessageRef, OccurredAt: in.OccurredAt,
			Agent: actor(in.Agent), Items: make([]connect.Item, len(in.Items)), AppClass: in.AppClass,
		}
		if in.Person != nil {
			p := actor(*in.Person)
			batch[i].Person = &p
		}
		for j, it := range in.Items {
			batch[i].Items[j] = connect.Item{Ref: it.Ref, ResourceKey: it.ResourceKey, LabelAtRead: it.LabelAtRead, LabelAtCheck: it.LabelAtCheck}
		}
	}
	results, err := st.Record(ctx, uuid.UUID(req.Id), batch, s.Decider)
	var invalid *connect.InvalidError
	var failed *connect.DecideError
	switch {
	case errors.As(err, &invalid):
		p := problem(http.StatusBadRequest, typeInvalidRequest, "Auro couldn't read this request.")
		// Connect reads the index and the field from the start of this sentence
		// (python/connect/src/auro_connect/api.py, _DETAIL). Change the two together.
		detail := fmt.Sprintf("Interaction %d: %s.", invalid.Index, strings.TrimPrefix(invalid.Err.Error(), policy.ErrInvalid.Error()+": "))
		p.Detail = &detail
		return answer(p)
	case errors.Is(err, context.Canceled):
		// Connect stopped waiting, so nobody reads this, and it's no fault to log.
		return answer(problem(http.StatusServiceUnavailable, typeUnavailable, "Connect stopped waiting, so Auro stopped the batch."))
	case errors.As(err, &failed) && errors.Is(err, authorizerclient.ErrUnavailable):
		return nil, fmt.Errorf("%w: %w: %w", errUnavailable, errAuthorizer, err)
	case errors.As(err, &failed):
		return nil, err
	case err != nil:
		p, err := connectProblem(err)
		if err != nil {
			return nil, err
		}
		return answer(p)
	}
	out := generated.ConnectRunsPutInteractions200JSONResponse{Results: make([]generated.ConnectInteractionResult, len(results))}
	for i, r := range results {
		out.Results[i] = generated.ConnectInteractionResult{
			ThreadRef: r.ThreadRef, MessageRef: r.MessageRef, InteractionId: r.InteractionID,
			Status: generated.ConnectInteractionStatus(r.Status), DecisionId: r.DecisionID,
		}
	}
	return out, nil
}

func actor(a generated.ConnectActor) connect.Actor {
	return connect.Actor{Type: policy.PrincipalType(a.Type), Issuer: a.Issuer, Subject: a.Subject}
}

func (s *Server) ConnectRunsSucceed(ctx context.Context, req generated.ConnectRunsSucceedRequestObject) (generated.ConnectRunsSucceedResponseObject, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	run, err := st.Succeed(ctx, uuid.UUID(req.Id), req.Body.CursorAfter, req.Body.RecordsRead)
	if err != nil {
		p, err := connectProblem(err)
		if err != nil {
			return nil, err
		}
		return generated.ConnectRunsSucceeddefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: int(p.Status)}, nil
	}
	return generated.ConnectRunsSucceed200JSONResponse(connectRun(run)), nil
}

func (s *Server) ConnectRunsFail(ctx context.Context, req generated.ConnectRunsFailRequestObject) (generated.ConnectRunsFailResponseObject, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	run, err := st.Fail(ctx, uuid.UUID(req.Id), req.Body.Code, req.Body.RecordsRead)
	if err != nil {
		p, err := connectProblem(err)
		if err != nil {
			return nil, err
		}
		return generated.ConnectRunsFaildefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: int(p.Status)}, nil
	}
	return generated.ConnectRunsFail200JSONResponse(connectRun(run)), nil
}
