package bearer

import (
	"errors"
	"net/http"
)

// Code is the error code a refused request carries, in the mobile contract's
// fixed list. Phone apps act on the code, never on the message.
type Code string

const (
	// CodeInvalidToken: no token, or a token that fails verification (bad
	// signature, unknown key, wrong issuer, audience, authorized party or
	// type, or not yet valid). The app should sign the person in again.
	CodeInvalidToken Code = "invalid_token"
	// CodeTokenExpired: a correctly signed token past its exp. The app should
	// refresh the token and retry once.
	CodeTokenExpired Code = "token_expired"
	// CodeSessionEnded: the portal no longer accepts the token (the person
	// signed out, an administrator ended the session, or the account was
	// disabled), or the application revoked the person's sessions after the
	// token was issued. The app should sign the person in again.
	CodeSessionEnded Code = "session_ended"
	// CodeSuspended: the application has disabled or locked the person's
	// linked account.
	CodeSuspended Code = "suspended"
	// CodeNotAssigned: the person may not use this application: the portal
	// refused the access decision, the person lacks the access role, or no
	// local account is linked to them.
	CodeNotAssigned Code = "not_assigned"
	// CodeUnavailable: the application could not decide (the portal, the
	// issuer's keys or the account store did not answer). Retry later.
	CodeUnavailable Code = "unavailable"
)

// Status is the HTTP status for the code: 401 for token problems, 403 for
// access refusals, 503 when the application could not decide.
func (c Code) Status() int {
	switch c {
	case CodeInvalidToken, CodeTokenExpired, CodeSessionEnded:
		return http.StatusUnauthorized
	case CodeSuspended, CodeNotAssigned:
		return http.StatusForbidden
	default:
		return http.StatusServiceUnavailable
	}
}

// Error is a refusal. Match it with errors.Is against the sentinels below, or
// read Code. Its message never contains the token.
type Error struct {
	Code Code
	// Err is the underlying reason, for logs only. Nil for the sentinels.
	Err error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return "bearer: " + string(e.Code)
	}
	return "bearer: " + string(e.Code) + ": " + e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// Is matches any *Error with the same Code.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

// Sentinels, one per Code.
var (
	ErrInvalidToken = &Error{Code: CodeInvalidToken}
	ErrTokenExpired = &Error{Code: CodeTokenExpired}
	ErrSessionEnded = &Error{Code: CodeSessionEnded}
	ErrSuspended    = &Error{Code: CodeSuspended}
	ErrNotAssigned  = &Error{Code: CodeNotAssigned}
	ErrUnavailable  = &Error{Code: CodeUnavailable}
)

func refuse(code Code, cause error) *Error { return &Error{Code: code, Err: cause} }

// CodeOf returns err's Code. An error that is not an *Error is reported as
// CodeUnavailable, so a caller that forwards it fails closed.
func CodeOf(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return CodeUnavailable
}

// ErrorResponse is what to send for a refusal, for any web framework: the
// status, the WWW-Authenticate header (empty when none is due) and the JSON
// body {"error":"<code>"}. Also send Cache-Control: no-store.
func ErrorResponse(err error) (status int, wwwAuthenticate string, body []byte) {
	code := CodeOf(err)
	status = code.Status()
	if status == http.StatusUnauthorized {
		// RFC 6750: every token problem is invalid_token on the wire; the
		// body carries the contract's finer code.
		wwwAuthenticate = `Bearer error="invalid_token"`
	}
	return status, wwwAuthenticate, []byte(`{"error":"` + string(code) + `"}`)
}

// WriteError writes ErrorResponse(err) to w.
func WriteError(w http.ResponseWriter, err error) {
	status, challenge, body := ErrorResponse(err)
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "application/json")
	if challenge != "" {
		h.Set("WWW-Authenticate", challenge)
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
