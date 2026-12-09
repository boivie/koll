package domain

import (
	"errors"
	"fmt"
)

// Code is an error's stable, machine-readable kind. Clients branch on it, so a
// code is never renamed; the API maps each to an HTTP status and the CLI to an
// exit code, each in one place.
type Code string

// The codes. Every refusal a command can make is one of these.
const (
	CodeNotFound           Code = "not_found"
	CodeInvalid            Code = "invalid"
	CodeConflict           Code = "conflict"
	CodeClaimed            Code = "claimed"
	CodeNotReady           Code = "not_ready" // a step it comes after is not done, or its task is not active
	CodeMissingFields      Code = "missing_fields"
	CodeReasonRequired     Code = "reason_required"
	CodeForbidden          Code = "forbidden"
	CodeForbiddenForAgents Code = "forbidden_for_agents"
	CodeClientTooOld       Code = "client_too_old"
	// CodeUnauthenticated is a request with no credentials, or with ones that
	// are unknown, revoked, expired or belong to a disabled member.
	CodeUnauthenticated Code = "unauthenticated"
	// CodeSessionEnded is a request sent in a task session that has ended:
	// taken over, switched from, deactivated, ended by a human, or its
	// token revoked. The message says which, when and by what.
	CodeSessionEnded Code = "session_ended"
	// CodeOutsideSession is a write, sent in a task session, to another task.
	CodeOutsideSession Code = "outside_session"
	// CodeNoSession is a session-only token writing to a task it has no live
	// session on, or reading its queue outside a session.
	CodeNoSession Code = "no_session"
)

// Codes lists every code, so the places that map them can be checked for
// completeness.
func Codes() []Code {
	return []Code{
		CodeNotFound, CodeInvalid, CodeConflict, CodeClaimed, CodeNotReady, CodeMissingFields,
		CodeReasonRequired, CodeForbidden, CodeForbiddenForAgents, CodeClientTooOld,
		CodeUnauthenticated, CodeSessionEnded, CodeOutsideSession, CodeNoSession,
	}
}

// Error is the one error type the domain returns for a request it refuses.
// Anything else a command returns is a fault (a bug, a broken disk), not a
// refusal.
type Error struct {
	Code    Code
	Message string
	Details Details
}

// Details carries what some codes need beyond a message.
type Details struct {
	MissingFields []string     // missing_fields: the keys still empty
	Claimant      string       // claimed: who holds the claim
	Errors        []FieldError // invalid: every problem, so all can be fixed at once
	// CurrentVersion is, on a conflict, the version the row is at now.
	CurrentVersion int
	// Candidates are, on an ambiguous short reference, the full paths it
	// could mean.
	Candidates []string
}

// FieldError is one validation problem.
type FieldError struct {
	Location string
	Message  string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }

// Errorf makes an Error with a formatted message.
func Errorf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// AsError finds the Error in err's chain.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
