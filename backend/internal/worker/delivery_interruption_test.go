package worker

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
	"github.com/moh-sso-dashboard/internal/model"
	emailrepo "github.com/moh-sso-dashboard/internal/repository/email"
	deliveryrepo "github.com/moh-sso-dashboard/internal/repository/notification_delivery"
	"github.com/moh-sso-dashboard/internal/service"
	"github.com/sqlc-dev/pqtype"
	mail "github.com/wneessen/go-mail"
)

// outboxRecorder records what the email worker does with each claimed email,
// and whether the context it recorded with was still usable.
type outboxRecorder struct {
	emailrepo.EmailRepository
	items    []emailrepo.OutboxMessage
	sent     []string
	retried  []string
	failed   map[string]int32
	released []string
	deadMark bool
}

func (r *outboxRecorder) ClaimNextBatch(context.Context, int32) ([]emailrepo.OutboxMessage, error) {
	items := r.items
	r.items = nil
	return items, nil
}
func (r *outboxRecorder) ResetStuckJobs(context.Context) (int64, error) { return 0, nil }
func (r *outboxRecorder) DeleteUnreferencedAttachmentBlobs(context.Context, time.Time, int32) (int64, error) {
	return 0, nil
}
func (r *outboxRecorder) MarkSent(ctx context.Context, id string) error {
	r.deadMark = r.deadMark || ctx.Err() != nil
	r.sent = append(r.sent, id)
	return nil
}
func (r *outboxRecorder) MarkRetry(ctx context.Context, id string, _ int32, _ string, _ time.Duration) error {
	r.deadMark = r.deadMark || ctx.Err() != nil
	r.retried = append(r.retried, id)
	return nil
}
func (r *outboxRecorder) MarkFailed(ctx context.Context, id string, attempts int32, _ string) error {
	r.deadMark = r.deadMark || ctx.Err() != nil
	if r.failed == nil {
		r.failed = map[string]int32{}
	}
	r.failed[id] = attempts
	return nil
}
func (r *outboxRecorder) ReleaseClaims(_ context.Context, ids []string) error {
	r.released = append(r.released, ids...)
	return nil
}

// scriptedSender answers each send with the next error and can stop the
// worker after a number of sends.
type scriptedSender struct {
	errs     []error
	sends    int
	stopAt   int
	stop     context.CancelFunc
	deadSend bool
}

func (s *scriptedSender) Send(ctx context.Context, _ model.Message) error {
	s.deadSend = s.deadSend || ctx.Err() != nil
	s.sends++
	if s.stop != nil && s.sends == s.stopAt {
		s.stop()
	}
	if len(s.errs) == 0 {
		return nil
	}
	err := s.errs[0]
	s.errs = s.errs[1:]
	return err
}

func outboxBatch(ids ...string) []emailrepo.OutboxMessage {
	items := make([]emailrepo.OutboxMessage, 0, len(ids))
	for _, id := range ids {
		items = append(items, emailrepo.OutboxMessage{ID: id, MaxAttempts: 5})
	}
	return items
}

// When the worker is told to stop mid-batch, the email being sent finishes
// and is marked SENT (so it is not sent again), and the emails not tried go
// back to the queue without using an attempt.
func TestEmailWorkerFinishesTheSendInProgressAndHandsBackTheRest(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	repo := &outboxRecorder{items: outboxBatch("a", "b", "c")}
	sender := &scriptedSender{stopAt: 1, stop: stop}
	worker := &EmailWorker{repo: repo, sender: sender, logger: logger.NewLogger()}
	worker.process(ctx)

	if sender.deadSend || repo.deadMark {
		t.Fatal("the send in progress or its outcome used the stopped context")
	}
	if len(repo.sent) != 1 || repo.sent[0] != "a" {
		t.Fatalf("sent = %v, want only the email in progress", repo.sent)
	}
	if len(repo.released) != 2 || repo.released[0] != "b" || repo.released[1] != "c" {
		t.Fatalf("released = %v, want the two emails not tried", repo.released)
	}
}

// When the mail server cannot be reached or asks to wait, only the email
// tried uses an attempt; the rest of the batch waits and the worker pauses,
// so a burst does not use up every email's attempts in minutes.
func TestEmailWorkerPausesWhenTheMailServerIsUnavailable(t *testing.T) {
	unreachable := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	repo := &outboxRecorder{items: outboxBatch("a", "b", "c")}
	worker := &EmailWorker{repo: repo, sender: &scriptedSender{errs: []error{unreachable}}, logger: logger.NewLogger()}
	worker.process(context.Background())

	if len(repo.retried) != 1 || repo.retried[0] != "a" {
		t.Fatalf("retried = %v, want only the email tried", repo.retried)
	}
	if len(repo.released) != 2 {
		t.Fatalf("released = %v, want the rest of the batch", repo.released)
	}

	repo.items = outboxBatch("d")
	worker.process(context.Background())
	if repo.items == nil {
		t.Fatal("the worker claimed more mail during its pause")
	}
	worker.pausedUntil = time.Now().Add(-time.Second)
	worker.process(context.Background())
	if repo.items != nil || len(repo.sent) != 1 {
		t.Fatal("the worker did not resume after its pause")
	}
}

// A recipient the server refused for good fails at once instead of being
// tried four more times; a plain error is retried as before.
func TestEmailWorkerFailsARejectedRecipientAtOnce(t *testing.T) {
	rejected := &mail.SendError{Reason: mail.ErrSMTPRcptTo}
	repo := &outboxRecorder{items: outboxBatch("bad", "next")}
	worker := &EmailWorker{repo: repo, sender: &scriptedSender{errs: []error{rejected, errors.New("odd reply")}}, logger: logger.NewLogger()}
	worker.process(context.Background())

	if attempts, ok := repo.failed["bad"]; !ok || attempts != 1 {
		t.Fatalf("failed = %v, want the rejected email failed on its first attempt", repo.failed)
	}
	if len(repo.retried) != 1 || repo.retried[0] != "next" {
		t.Fatalf("retried = %v, want the next email retried", repo.retried)
	}
}

func TestClassifyEmailFailure(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want service.EmailFailure
	}{
		"unreachable":       {&net.OpError{Op: "dial", Err: errors.New("refused")}, service.EmailFailureUnavailable},
		"timed out":         {context.DeadlineExceeded, service.EmailFailureUnavailable},
		"unknown recipient": {&mail.SendError{Reason: mail.ErrSMTPRcptTo}, service.EmailFailureRejected},
		"connection lost":   {&mail.SendError{Reason: mail.ErrConnCheck}, service.EmailFailureUnavailable},
		"data refused":      {&mail.SendError{Reason: mail.ErrSMTPData}, service.EmailFailureRetry},
		"template error":    {errors.New("render template"), service.EmailFailureRetry},
	} {
		if got := service.ClassifyEmailFailure(errors.Join(errors.New("send email"), tc.err)); got != tc.want {
			t.Errorf("%s: got %d, want %d", name, got, tc.want)
		}
	}
}

// deliveryRecorder records what the notification workers do with claimed
// deliveries.
type deliveryRecorder struct {
	deliveryrepo.NotificationDeliveryRepository
	items    []db.NotificationDelivery
	sent     []uuid.UUID
	retried  []uuid.UUID
	failed   []uuid.UUID
	released []uuid.UUID
	resets   []string
	deadMark bool
}

func (r *deliveryRecorder) ClaimPending(context.Context, string, int32) ([]db.NotificationDelivery, error) {
	items := r.items
	r.items = nil
	return items, nil
}
func (r *deliveryRecorder) ResetStuck(_ context.Context, channel string) (int64, error) {
	r.resets = append(r.resets, channel)
	return 0, nil
}
func (r *deliveryRecorder) MarkSentWithProvider(ctx context.Context, arg deliveryrepo.MarkSentWithProviderParams) error {
	r.deadMark = r.deadMark || ctx.Err() != nil
	r.sent = append(r.sent, arg.ID)
	return nil
}
func (r *deliveryRecorder) MarkRetry(ctx context.Context, arg db.MarkNotificationDeliveryRetryParams) error {
	r.deadMark = r.deadMark || ctx.Err() != nil
	r.retried = append(r.retried, arg.ID)
	return nil
}
func (r *deliveryRecorder) MarkFailed(ctx context.Context, arg db.MarkNotificationDeliveryFailedParams) error {
	r.deadMark = r.deadMark || ctx.Err() != nil
	r.failed = append(r.failed, arg.ID)
	return nil
}
func (r *deliveryRecorder) Release(_ context.Context, ids []uuid.UUID) error {
	r.released = append(r.released, ids...)
	return nil
}

func smsDeliveries(n int) []db.NotificationDelivery {
	items := make([]db.NotificationDelivery, 0, n)
	for i := 0; i < n; i++ {
		items = append(items, db.NotificationDelivery{
			ID: uuid.New(), NotificationID: uuid.New(), Channel: "sms", MaxAttempts: 3,
			Recipient: pqtype.NullRawMessage{RawMessage: []byte(`{"phone":"+256700000000"}`), Valid: true},
			Payload:   pqtype.NullRawMessage{RawMessage: []byte(`{"body":"hello"}`), Valid: true},
		})
	}
	return items
}

// scriptedSMS answers each SMS with the next error and can stop the worker.
type scriptedSMS struct {
	service.SMSService
	errs     []error
	sends    int
	stop     context.CancelFunc
	deadSend bool
}

func (s *scriptedSMS) Send(ctx context.Context, _ service.SMSMessage) (service.SMSResult, error) {
	s.deadSend = s.deadSend || ctx.Err() != nil
	s.sends++
	if s.stop != nil {
		s.stop()
	}
	if len(s.errs) > 0 {
		err := s.errs[0]
		s.errs = s.errs[1:]
		if err != nil {
			return service.SMSResult{}, err
		}
	}
	return service.SMSResult{Provider: "test", Status: "Success"}, nil
}

// A stopping SMS worker finishes and records the SMS in progress, and hands
// back the ones it did not try; it also releases deliveries a dead worker
// left PROCESSING.
func TestSMSWorkerFinishesTheSMSInProgressAndHandsBackTheRest(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	items := smsDeliveries(3)
	repo := &deliveryRecorder{items: items}
	sms := &scriptedSMS{stop: stop}
	worker := &NotificationSMSDeliveryWorker{notificationDelivery: repo, smsSvc: sms, logger: logger.NewLogger()}
	if err := worker.process(ctx); err != nil {
		t.Fatal(err)
	}
	if sms.deadSend || repo.deadMark {
		t.Fatal("the SMS in progress or its outcome used the stopped context")
	}
	if sms.sends != 1 || len(repo.sent) != 1 || repo.sent[0] != items[0].ID {
		t.Fatalf("sends=%d sent=%v, want only the SMS in progress", sms.sends, repo.sent)
	}
	if len(repo.released) != 2 || repo.released[0] != items[1].ID {
		t.Fatalf("released = %v, want the two not tried", repo.released)
	}
	if len(repo.resets) != 1 || repo.resets[0] != "sms" {
		t.Fatalf("resets = %v, want one for sms", repo.resets)
	}
}

// A number the provider refused for good fails at once; another refusal is
// retried.
func TestSMSWorkerFailsARejectedNumberAtOnce(t *testing.T) {
	items := smsDeliveries(2)
	repo := &deliveryRecorder{items: items}
	sms := &scriptedSMS{errs: []error{&service.SMSRejectedError{Reason: "InvalidPhoneNumber (403)"}, errors.New("InsufficientBalance (405)")}}
	worker := &NotificationSMSDeliveryWorker{notificationDelivery: repo, smsSvc: sms, logger: logger.NewLogger()}
	if err := worker.process(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(repo.failed) != 1 || repo.failed[0] != items[0].ID {
		t.Fatalf("failed = %v, want the rejected number", repo.failed)
	}
	if len(repo.retried) != 1 || repo.retried[0] != items[1].ID {
		t.Fatalf("retried = %v, want the other refusal", repo.retried)
	}
}

// A stopping notification email worker hands back every delivery it has not
// started.
func TestNotificationEmailWorkerHandsBackDeliveriesWhenStopping(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	stop()
	items := smsDeliveries(2)
	repo := &deliveryRecorder{items: items}
	worker := &NotificationEmailDeliveryWorker{notificationDelivery: repo, logger: logger.NewLogger()}
	if err := worker.process(ctx); err != nil {
		t.Fatal(err)
	}
	if len(repo.released) != 2 || len(repo.sent)+len(repo.retried)+len(repo.failed) != 0 {
		t.Fatalf("released=%v sent=%v retried=%v failed=%v", repo.released, repo.sent, repo.retried, repo.failed)
	}
}
