package service

import (
	"context"
	"errors"
	"net"
	"strings"

	mail "github.com/wneessen/go-mail"
)

// EmailFailure says how the email worker treats a failed send.
type EmailFailure int

const (
	// EmailFailureRetry counts an attempt and tries again after a backoff.
	EmailFailureRetry EmailFailure = iota
	// EmailFailureUnavailable means the mail server could not be reached or
	// asked to wait (rate limit, quota, outage). The worker stops its batch
	// and pauses, so a burst does not use up every email's attempts.
	EmailFailureUnavailable
	// EmailFailureRejected means the server refused the recipient for good,
	// such as an address that does not exist: trying again cannot succeed.
	EmailFailureRejected
)

// ClassifyEmailFailure reads a send error from the SMTP sender.
func ClassifyEmailFailure(err error) EmailFailure {
	var sendErr *mail.SendError
	if errors.As(err, &sendErr) {
		if sendErr.IsTemp() || strings.HasPrefix(sendErr.EnhancedStatusCode(), "5.4.5") ||
			sendErr.Reason == mail.ErrConnCheck {
			// 4xx replies, and 5.4.5 (sending quota used up), pass with time.
			return EmailFailureUnavailable
		}
		if sendErr.Reason == mail.ErrSMTPRcptTo {
			return EmailFailureRejected
		}
		return EmailFailureRetry
	}
	var netErr net.Error
	if errors.As(err, &netErr) || errors.Is(err, context.DeadlineExceeded) {
		return EmailFailureUnavailable
	}
	return EmailFailureRetry
}

// platformSMTPError hides the details of a connected application's failed
// send from logs and callers, but keeps the cause for ClassifyEmailFailure.
type platformSMTPError struct{ cause error }

func (e *platformSMTPError) Error() string { return "platform SMTP operation failed" }
func (e *platformSMTPError) Unwrap() error { return e.cause }
