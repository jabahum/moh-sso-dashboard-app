package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// EventDeliveryStore is what the event worker needs from storage.
type EventDeliveryStore interface {
	LeaseEventDeliveries(ctx context.Context, limit int) ([]DueEventDelivery, error)
	FinishEventDelivery(ctx context.Context, item DueEventDelivery, deliveryErr error) error
	PruneEventDeliveries(ctx context.Context, keep time.Duration) error
}

// EventWorker posts queued portal events to applications' callbacks, signed
// with each subscription's secret. A 2xx answer is delivered; anything else
// is retried with backoff, up to MaxEventAttempts.
type EventWorker struct {
	Store    EventDeliveryStore
	Secrets  *EventSecrets
	Client   *http.Client
	Interval time.Duration
	Batch    int
	// Keep is how long finished deliveries stay listed (default 30 days).
	Keep      time.Duration
	Heartbeat func(context.Context)
	LogError  func(args ...any)
	Now       func() time.Time
}

// Start runs until ctx ends.
func (w *EventWorker) Start(ctx context.Context) error {
	interval := w.Interval
	if interval <= 0 {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	lastPrune := time.Time{}
	for {
		if w.Heartbeat != nil {
			w.Heartbeat(ctx)
		}
		w.RunOnce(ctx)
		if time.Since(lastPrune) > time.Hour {
			keep := w.Keep
			if keep <= 0 {
				keep = 30 * 24 * time.Hour
			}
			if err := w.Store.PruneEventDeliveries(ctx, keep); err != nil {
				w.logError("old event deliveries were not removed", "error", err)
			}
			lastPrune = time.Now()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// RunOnce delivers one batch of due events, a few at a time.
func (w *EventWorker) RunOnce(ctx context.Context) {
	batch := w.Batch
	if batch <= 0 {
		batch = 20
	}
	items, err := w.Store.LeaseEventDeliveries(ctx, batch)
	if err != nil {
		w.logError("event deliveries could not be read", "error", err)
		return
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, item := range items {
		wg.Add(1)
		slots <- struct{}{}
		go func(item DueEventDelivery) {
			defer wg.Done()
			defer func() { <-slots }()
			deliveryErr := w.deliver(ctx, item)
			if err := w.Store.FinishEventDelivery(ctx, item, deliveryErr); err != nil {
				w.logError("event delivery outcome was not recorded", "delivery", item.ID, "error", err)
			}
		}(item)
	}
	wg.Wait()
}

func (w *EventWorker) deliver(ctx context.Context, item DueEventDelivery) error {
	now := time.Now
	if w.Now != nil {
		now = w.Now
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, item.URL, bytes.NewReader(item.Payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "moh-portal-events/1")
	req.Header.Set(EventIDHeader, item.ID)
	req.Header.Set(EventTypeHeader, item.EventType)
	req.Header.Set(EventSignatureHeader, SignEvent(w.Secrets.For(item.ApplicationID, item.SecretSalt), now().Unix(), item.Payload))
	client := w.Client
	if client == nil {
		return errors.New("no event delivery client")
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("callback unreachable: %w", err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("callback answered %d", res.StatusCode)
	}
	return nil
}

func (w *EventWorker) logError(msg string, args ...any) {
	if w.LogError != nil {
		w.LogError(append([]any{msg}, args...)...)
	}
}

// NewEventClient is the HTTP client for callbacks: no redirects, and the
// given transport (which refuses non-public addresses in production).
func NewEventClient(transport http.RoundTripper) *http.Client {
	return &http.Client{
		Transport: transport,
		Timeout:   15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// AnnouncementStore finds announcements to send as portal events.
type AnnouncementStore interface {
	SendAnnouncementEvents(ctx context.Context, limit int, resolve func(ctx context.Context, clientUUIDs []string) ([]string, error)) (int, error)
}

// AnnouncementEventWorker queues announcement.published for newly published
// announcements; EventWorker then delivers them.
type AnnouncementEventWorker struct {
	Store AnnouncementStore
	// Resolve turns Keycloak client UUIDs into application ids; nil sends
	// announcements to specific systems to none.
	Resolve   func(ctx context.Context, clientUUIDs []string) ([]string, error)
	Interval  time.Duration
	Heartbeat func(context.Context)
	LogError  func(args ...any)
}

// Start runs until ctx ends.
func (w *AnnouncementEventWorker) Start(ctx context.Context) error {
	interval := w.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if w.Heartbeat != nil {
			w.Heartbeat(ctx)
		}
		w.RunOnce(ctx)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// RunOnce queues events for up to 50 announcements at a time until none is
// left.
func (w *AnnouncementEventWorker) RunOnce(ctx context.Context) {
	resolve := w.Resolve
	if resolve == nil {
		resolve = func(context.Context, []string) ([]string, error) { return nil, nil }
	}
	for ctx.Err() == nil {
		n, err := w.Store.SendAnnouncementEvents(ctx, 50, resolve)
		if err != nil {
			if w.LogError != nil {
				w.LogError("announcement events were not queued", "error", err)
			}
			return
		}
		if n < 50 {
			return
		}
	}
}
