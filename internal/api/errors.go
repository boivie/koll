package api

import (
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
)

// codeInternal is the code of a failure that is not a refusal: a bug, a broken
// disk. Its message never carries the underlying error, which goes to the log.
const codeInternal = "internal"

// statusOf maps every domain error code to its HTTP status. It is the only
// place that does.
var statusOf = map[domain.Code]int{
	domain.CodeNotFound:           http.StatusNotFound,
	domain.CodeInvalid:            http.StatusBadRequest,
	domain.CodeConflict:           http.StatusConflict,
	domain.CodeClaimed:            http.StatusConflict,
	domain.CodeNotReady:           http.StatusConflict,
	domain.CodeMissingFields:      http.StatusUnprocessableEntity,
	domain.CodeReasonRequired:     http.StatusUnprocessableEntity,
	domain.CodeForbidden:          http.StatusForbidden,
	domain.CodeForbiddenForAgents: http.StatusForbidden,
	domain.CodeClientTooOld:       http.StatusBadRequest,
	domain.CodeUnauthenticated:    http.StatusUnauthorized,
	domain.CodeSessionEnded:       http.StatusConflict,
	domain.CodeOutsideSession:     http.StatusForbidden,
	domain.CodeNoSession:          http.StatusForbidden,
}

// errorResponse is every error body the API writes. It has the JSON shape of
// types.Error, which is what the CLI decodes; it is a separate type only
// because Huma needs the error to carry its status and an Error method.
type errorResponse struct {
	status  int
	Code    string              `json:"code" doc:"A stable code: not_found, invalid, conflict, claimed, missing_fields, reason_required, forbidden, forbidden_for_agents, client_too_old, unauthenticated, session_ended, outside_session, no_session, internal."`
	Message string              `json:"message" doc:"What went wrong and what to do about it."`
	Details *types.ErrorDetails `json:"details,omitempty"`
}

func (e *errorResponse) Error() string  { return e.Message }
func (e *errorResponse) GetStatus() int { return e.status }

// newHumaError replaces Huma's problem+json errors, so the errors Huma makes
// itself (a malformed body, a failed schema check) have the same shape and
// codes as the domain's.
func newHumaError(status int, msg string, errs ...error) huma.StatusError {
	e := &errorResponse{status: status, Code: string(domain.CodeInvalid), Message: msg}
	switch {
	case status == http.StatusNotFound:
		e.Code = string(domain.CodeNotFound)
	case status == http.StatusUnauthorized:
		e.Code = string(domain.CodeUnauthenticated)
	case status == http.StatusForbidden:
		e.Code = string(domain.CodeForbidden)
	case status >= 500 || status == 0:
		e.Code = codeInternal
		return e
	}
	var fields []types.FieldError
	for _, err := range errs {
		if err == nil {
			continue
		}
		var d *huma.ErrorDetail
		if errors.As(err, &d) {
			fields = append(fields, types.FieldError{Location: d.Location, Message: d.Message})
		} else {
			fields = append(fields, types.FieldError{Message: err.Error()})
		}
	}
	if len(fields) > 0 {
		e.Details = &types.ErrorDetails{Errors: fields}
	}
	return e
}

// fail turns an error from the domain into the response for it, and nil into
// nil. A domain
// refusal keeps its code and message; anything else is logged and answered
// as an internal error.
func (s *server) fail(err error) error {
	if err == nil {
		return nil
	}
	de, ok := domain.AsError(err)
	if !ok {
		s.log.Error("request failed", zap.Error(err))
		return &errorResponse{status: http.StatusInternalServerError, Code: codeInternal,
			Message: "the server failed to handle the request; it has been logged"}
	}
	status, ok := statusOf[de.Code]
	if !ok {
		status = http.StatusInternalServerError
	}
	e := &errorResponse{status: status, Code: string(de.Code), Message: de.Message}
	d := de.Details
	if len(d.MissingFields) > 0 || d.Claimant != "" || len(d.Errors) > 0 || d.CurrentVersion != 0 || len(d.Candidates) > 0 {
		e.Details = &types.ErrorDetails{MissingFields: d.MissingFields, Claimant: d.Claimant,
			CurrentVersion: d.CurrentVersion, Candidates: d.Candidates}
		for _, fe := range d.Errors {
			e.Details.Errors = append(e.Details.Errors, types.FieldError{Location: fe.Location, Message: fe.Message})
		}
	}
	return e
}
