package api

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"mime"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/evidence"
)

// typeNotReady is EvidencePacksDownload's own Problem type: the pack exists but
// has no file to give yet.
const typeNotReady = "not-ready"

// EvidencePacksList is the packs, newest first.
func (s *Server) EvidencePacksList(ctx context.Context, req generated.EvidencePacksListRequestObject) (generated.EvidencePacksListResponseObject, error) {
	after, limit, ok := pageArgs(req.Params.Cursor, req.Params.Limit)
	if !ok {
		return generated.EvidencePacksListdefaultApplicationProblemPlusJSONResponse{Body: badCursor, StatusCode: http.StatusBadRequest}, nil
	}
	packs, next, err := s.Evidence.List(ctx, after, limit)
	if err != nil {
		return nil, err
	}
	items := make([]generated.EvidencePack, len(packs))
	for i, p := range packs {
		items[i] = generated.EvidencePack{
			Id:          p.ID,
			PackKey:     p.Key,
			PeriodStart: openapi_types.Date{Time: p.PeriodStart},
			PeriodEnd:   openapi_types.Date{Time: p.PeriodEnd},
			Status:      generated.EvidencePackStatus(p.Status),
			CreatedAt:   p.CreatedAt,
			FinishedAt:  p.FinishedAt,
		}
		// The contract has sha256 only on a ready pack.
		if p.Status == evidence.StatusReady {
			items[i].Sha256 = hexIfAny(p.SHA256)
		}
	}
	return generated.EvidencePacksList200JSONResponse{Items: items, NextCursor: nextCursor(next)}, nil
}

// EvidencePacksDownload is a ready pack's file as an attachment, sent only after
// its SHA-256 matches. A file that is missing, altered or outside the evidence
// directory is a 500 with nothing of the file in it, and an evidence.file_failed
// line for whoever runs Auro. Any other error, such as a failed read of the
// pack's row, goes to api.failed like every other handler's.
func (s *Server) EvidencePacksDownload(ctx context.Context, req generated.EvidencePacksDownloadRequestObject) (generated.EvidencePacksDownloadResponseObject, error) {
	fail := func(status int, typ, title string) (generated.EvidencePacksDownloadResponseObject, error) {
		return generated.EvidencePacksDownloaddefaultApplicationProblemPlusJSONResponse{Body: problem(status, typ, title), StatusCode: status}, nil
	}
	pack, data, err := s.Evidence.File(ctx, req.Id)
	switch {
	case errors.Is(err, evidence.ErrNotFound):
		return fail(http.StatusNotFound, typeNotFound, "Auro has no evidence pack with this id.")
	case errors.Is(err, evidence.ErrNotReady):
		return fail(http.StatusConflict, typeNotReady, "This evidence pack isn't ready to download yet.")
	case errors.Is(err, evidence.ErrMissing), errors.Is(err, evidence.ErrMismatch), errors.As(err, new(*fs.PathError)):
		if info := requestInfoFrom(ctx); info != nil && info.log != nil {
			info.log.Error("evidence.file_failed", "request_id", info.id, "pack_id", req.Id, "err", err)
		}
		return fail(http.StatusInternalServerError, typeInternal, "Auro couldn't send this evidence pack. Ask whoever runs Auro to check its files.")
	case err != nil:
		return nil, err
	}
	return generated.EvidencePacksDownload200ApplicationpdfResponse{
		Body:          bytes.NewReader(data),
		ContentLength: int64(len(data)),
		Headers: generated.EvidencePacksDownload200ResponseHeaders{
			ContentDisposition: mime.FormatMediaType("attachment", map[string]string{"filename": pack.Key + ".pdf"}),
		},
	}, nil
}
