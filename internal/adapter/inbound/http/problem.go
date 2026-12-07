package httpadapter

import (
	"context"
	"encoding/json"
	"net/http"

	"joon/internal/adapter/inbound/http/api"
)

// newProblem builds an RFC 7807 problem detail, attaching the request id.
func newProblem(ctx context.Context, status int, typ, title, detail string) api.Problem {
	p := api.Problem{Status: status, Type: typ, Title: title}
	if detail != "" {
		d := detail
		p.Detail = &d
	}
	if id := RequestIDFrom(ctx); id != "" {
		rid := id
		p.RequestId = &rid
	}
	return p
}

func badRequest(ctx context.Context, detail string) api.BadRequestApplicationProblemPlusJSONResponse {
	return api.BadRequestApplicationProblemPlusJSONResponse(
		newProblem(ctx, http.StatusBadRequest, "validation", "Invalid request", detail),
	)
}

func notFoundProblem(ctx context.Context, detail string) api.NotFoundApplicationProblemPlusJSONResponse {
	return api.NotFoundApplicationProblemPlusJSONResponse(
		newProblem(ctx, http.StatusNotFound, "not_found", "Not found", detail),
	)
}

func conflictProblem(ctx context.Context, detail string) api.ConflictApplicationProblemPlusJSONResponse {
	return api.ConflictApplicationProblemPlusJSONResponse(
		newProblem(ctx, http.StatusConflict, "conflict", "Conflict", detail),
	)
}

func unauthorizedProblem(ctx context.Context) api.UnauthorizedApplicationProblemPlusJSONResponse {
	return api.UnauthorizedApplicationProblemPlusJSONResponse(
		newProblem(ctx, http.StatusUnauthorized, "unauthenticated", "Authentication required", "login required"),
	)
}

// writeProblem serializes a problem detail with the correct media type.
func writeProblem(w http.ResponseWriter, p api.Problem) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}
