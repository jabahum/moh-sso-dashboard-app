package bearer

import (
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/mohuganda/moh-sso-dashboard/backend/core/appauth/signin"
	"github.com/mohuganda/moh-sso-dashboard/backend/core/platform/client"
)

// decision is the portal's answer for one token: access, or a refusal code.
type decision struct {
	access client.UserAccess
	code   Code // "" when admitted
	until  time.Time
}

type lastGood struct {
	access client.UserAccess
	at     time.Time
}

type inflight struct {
	done chan struct{}
	d    decision
	err  error // portal unavailable; nothing cached
}

// decisions asks the portal for access decisions and caches them per token,
// refusals included, for at most ttl and never past the token's expiry.
// Concurrent requests with the same token share one portal call. With grace
// set it also keeps each subject's last positive decision, to use when the
// portal can't be reached.
type decisions struct {
	portal      signin.PortalAccess
	application string
	ttl, grace  time.Duration
	max         int
	now         func() time.Time

	mu      sync.Mutex
	byToken map[[32]byte]decision
	good    map[string]lastGood
	calls   map[[32]byte]*inflight
}

func newDecisions(portal signin.PortalAccess, application string, ttl, grace time.Duration, max int, now func() time.Time) *decisions {
	return &decisions{
		portal: portal, application: application, ttl: ttl, grace: grace, max: max, now: now,
		byToken: map[[32]byte]decision{}, good: map[string]lastGood{}, calls: map[[32]byte]*inflight{},
	}
}

// decide returns the person's access, or an *Error. usedGrace reports that
// the portal could not be reached and the subject's last positive decision
// was used instead.
func (d *decisions) decide(ctx context.Context, token, subject string, expires time.Time) (access client.UserAccess, usedGrace bool, err error) {
	key := sha256.Sum256([]byte(token))
	now := d.now()
	d.mu.Lock()
	if cached, ok := d.byToken[key]; ok && now.Before(cached.until) {
		d.mu.Unlock()
		return cached.access, false, refusal(cached.code)
	}
	call, running := d.calls[key]
	if !running {
		call = &inflight{done: make(chan struct{})}
		d.calls[key] = call
	}
	d.mu.Unlock()

	if running {
		select {
		case <-call.done:
		case <-ctx.Done():
			return client.UserAccess{}, false, refuse(CodeUnavailable, ctx.Err())
		}
	} else {
		// Callers share this call, so one caller going away must not fail
		// the others; the portal client bounds it with its own timeout.
		call.d, call.err = d.ask(context.WithoutCancel(ctx), token, subject, expires)
		d.mu.Lock()
		delete(d.calls, key)
		if call.err == nil {
			d.store(key, subject, call.d)
		}
		d.mu.Unlock()
		close(call.done)
	}
	if call.err == nil {
		return call.d.access, false, refusal(call.d.code)
	}
	if d.grace > 0 {
		d.mu.Lock()
		last, ok := d.good[subject]
		d.mu.Unlock()
		if ok && d.now().Sub(last.at) <= d.grace {
			return last.access, true, nil
		}
	}
	return client.UserAccess{}, false, call.err
}

// ask calls the portal. A definite answer (access, 401, 403) is a decision;
// anything else is returned as err and never cached.
func (d *decisions) ask(ctx context.Context, token, subject string, expires time.Time) (decision, error) {
	access, err := d.portal.Access(ctx, token, d.application)
	until := d.now().Add(d.ttl)
	if expires.Before(until) {
		until = expires
	}
	switch {
	case errors.Is(err, client.ErrUnauthorized):
		return decision{code: CodeSessionEnded, until: until}, nil
	case errors.Is(err, client.ErrForbidden):
		return decision{code: CodeNotAssigned, until: until}, nil
	case err != nil:
		return decision{}, refuse(CodeUnavailable, err)
	case access.Subject != subject:
		return decision{code: CodeNotAssigned, until: until}, nil
	}
	access.Roles = slices.Clone(access.Roles)
	access.Permissions = slices.Clone(access.Permissions)
	return decision{access: access, until: until}, nil
}

// store caches dec; d.mu must be held.
func (d *decisions) store(key [32]byte, subject string, dec decision) {
	now := d.now()
	if len(d.byToken) >= d.max {
		for k, v := range d.byToken {
			if !now.Before(v.until) {
				delete(d.byToken, k)
			}
		}
		for k := range d.byToken {
			if len(d.byToken) < d.max {
				break
			}
			delete(d.byToken, k)
		}
	}
	d.byToken[key] = dec
	if d.grace <= 0 {
		return
	}
	if dec.code != "" {
		delete(d.good, subject) // a refusal ends any grace
		return
	}
	if len(d.good) >= d.max {
		for s, v := range d.good {
			if now.Sub(v.at) > d.grace {
				delete(d.good, s)
			}
		}
		for s := range d.good {
			if len(d.good) < d.max {
				break
			}
			delete(d.good, s)
		}
	}
	d.good[subject] = lastGood{access: dec.access, at: now}
}

func refusal(code Code) error {
	if code == "" {
		return nil
	}
	return refuse(code, errors.New("portal access decision"))
}
