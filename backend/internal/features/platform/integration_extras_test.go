package platform

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	userA = "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60"
	userB = "7a2b3c4d-1111-4222-8333-944455566677"
	userC = "8b3c4d5e-2222-4333-9444-a55566677788"
	userX = "9c4d5e6f-3333-4444-a555-b66677788899"
)

type fakePeople struct {
	everyone map[string]bool
	holders  map[string]map[string]bool
	people   map[string]Person
	err      error
}

func (f *fakePeople) UserIDs(_ context.Context, app string, roles []string) (map[string]bool, error) {
	if f.err != nil {
		return nil, f.err
	}
	if app != "clims" {
		return map[string]bool{}, nil
	}
	if len(roles) == 0 {
		return f.everyone, nil
	}
	out := map[string]bool{}
	for _, role := range roles {
		holders, ok := f.holders[role]
		if !ok {
			return nil, ErrUnknownRole
		}
		for id := range holders {
			out[id] = true
		}
	}
	return out, nil
}

func (f *fakePeople) Person(_ context.Context, id string) (Person, error) {
	if person, ok := f.people[id]; ok {
		return person, nil
	}
	return Person{}, ErrRequestUserNotFound
}

func (f *fakePeople) Search(_ context.Context, query string, _ int) ([]Person, error) {
	var out []Person
	for _, id := range []string{userA, userB, userC, userX} {
		if person, ok := f.people[id]; ok && strings.Contains(strings.ToLower(person.DisplayName+" "+person.Email), strings.ToLower(query)) {
			out = append(out, person)
		}
	}
	return out, nil
}

func (f *fakePeople) People(ctx context.Context, ids []string) (map[string]Person, error) {
	out := map[string]Person{}
	for _, id := range ids {
		if person, err := f.Person(ctx, id); err == nil {
			out[id] = person
		}
	}
	return out, nil
}

func testPeople() *fakePeople {
	person := func(id, first, email string, enabled bool) Person {
		return Person{ID: id, Username: strings.ToLower(first), FirstName: first, LastName: "Nakato", DisplayName: first + " Nakato", Email: email, Enabled: enabled}
	}
	return &fakePeople{
		everyone: map[string]bool{userA: true, userB: true, userC: true},
		holders:  map[string]map[string]bool{"clims_lab": {userA: true, userB: true}, "clims_admin": {userC: true}},
		people: map[string]Person{
			userA: person(userA, "Grace", "grace@example.org", true),
			userB: person(userB, "Sarah", "sarah@example.org", true),
			userC: person(userC, "Ruth", "ruth@example.org", false),
			userX: person(userX, "Grace", "other@example.org", true),
		},
	}
}

type extrasRepository struct {
	testRepository
	mu           sync.Mutex
	broadcast    *BroadcastInput
	recipients   []BroadcastRecipient
	skipped      int
	replay       *BroadcastResult
	status       *StatusInput
	subscription *SubscriptionInput
	secret       string
	err          error
}

func (r *extrasRepository) FindBroadcast(context.Context, string, string, string) (BroadcastResult, error) {
	if r.replay != nil {
		return *r.replay, nil
	}
	return BroadcastResult{}, errNoBroadcast
}

func (r *extrasRepository) Broadcast(_ context.Context, _ Principal, _ string, input BroadcastInput, recipients []BroadcastRecipient, skipped int) (BroadcastResult, error) {
	r.broadcast, r.recipients, r.skipped = &input, recipients, skipped
	return BroadcastResult{ID: "b1", Recipients: len(recipients), InApp: len(recipients), Skipped: skipped}, r.err
}

func (r *extrasRepository) ReportStatus(_ context.Context, p Principal, input StatusInput) (ApplicationStatus, error) {
	r.status = &input
	return ApplicationStatus{ApplicationID: p.ApplicationID, Status: input.Status, Message: input.Message}, r.err
}

func (r *extrasRepository) ListApplicationStatuses(context.Context) ([]ApplicationStatus, error) {
	return []ApplicationStatus{{ApplicationID: "clims", Status: StatusDegraded}}, nil
}

func (r *extrasRepository) PutSubscription(_ context.Context, _ Principal, input SubscriptionInput, secret string) (Subscription, error) {
	r.subscription, r.secret = &input, secret
	return Subscription{URL: input.URL, Events: input.Events, Created: true, issuedSalt: secret}, r.err
}

func extrasRouter(repo *extrasRepository, people ApplicationPeople, mutate func(*Handler)) func(method, path, body string, headers ...string) (int, string) {
	h := &Handler{Repository: repo, Verifier: testVerifier{token: validToken()}, People: people}
	if mutate != nil {
		mutate(h)
	}
	router := gin.New()
	RegisterRoutes(router.Group("/api/v1"), router.Group("/api/v1"), h, nil)
	return func(method, path, body string, headers ...string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer token")
		req.Header.Set("Content-Type", "application/json")
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
}

func TestBroadcastReachesOnlyPeopleWithAccess(t *testing.T) {
	repo := &extrasRepository{testRepository: testRepository{principal: Principal{ApplicationID: "clims", Scopes: []string{NotificationsBroadcast}}}}
	call := extrasRouter(repo, testPeople(), nil)
	send := func(body string) (int, string) {
		return call("POST", "/api/v1/platform/notifications/broadcast", body, "Idempotency-Key", "outbreak-1")
	}
	// Lab holders (A, B), plus listed C (disabled: skipped) and X (no access: skipped).
	body := `{"title":" Lab closed ","message":"Use the regional lab.","channels":["email","in_app","email"],"audience":{"roles":["CLIMS_LAB"],"userIds":["` + strings.ToUpper(userC) + `","` + userX + `","` + userA + `"]}}`
	code, out := send(body)
	if code != 202 {
		t.Fatalf("broadcast: %d %s", code, out)
	}
	if got := len(repo.recipients); got != 2 || repo.recipients[0].UserID != userA || repo.recipients[1].UserID != userB || repo.recipients[0].Name != "Grace Nakato" {
		t.Fatalf("recipients: %+v", repo.recipients)
	}
	if repo.skipped != 2 || repo.broadcast.Title != "Lab closed" || strings.Join(repo.broadcast.Channels, ",") != "email,in_app" || repo.broadcast.Audience.Roles[0] != "clims_lab" {
		t.Fatalf("normalized: skipped %d %+v", repo.skipped, repo.broadcast)
	}

	for name, tc := range map[string]struct {
		body string
		want int
		code string
	}{
		"no audience":  {`{"title":"t","message":"m","channels":["in_app"],"audience":{}}`, 400, "INVALID_REQUEST"},
		"bad channel":  {`{"title":"t","message":"m","channels":["fax"],"audience":{"roles":["clims_lab"]}}`, 400, "INVALID_REQUEST"},
		"bad user":     {`{"title":"t","message":"m","channels":["in_app"],"audience":{"userIds":["grace"]}}`, 400, "INVALID_REQUEST"},
		"long message": {`{"title":"t","message":"` + strings.Repeat("m", 2001) + `","channels":["in_app"],"audience":{"roles":["clims_lab"]}}`, 400, "INVALID_REQUEST"},
		"unknown role": {`{"title":"t","message":"m","channels":["in_app"],"audience":{"roles":["clims_owner"]}}`, 400, "UNKNOWN_ROLE"},
		"sms off":      {`{"title":"t","message":"m","channels":["sms"],"audience":{"roles":["clims_lab"]}}`, 400, "CHANNEL_UNAVAILABLE"},
	} {
		code, out := send(tc.body)
		if code != tc.want || !strings.Contains(out, tc.code) {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
	if code, _ := call("POST", "/api/v1/platform/notifications/broadcast", body); code != 400 {
		t.Fatalf("missing key: %d", code)
	}

	repo.replay = &BroadcastResult{ID: "b0", Recipients: 2}
	if code, out := send(body); code != 200 || !strings.Contains(out, `"replayed":true`) {
		t.Fatalf("replay: %d %s", code, out)
	}
	repo.replay = nil

	big := testPeople()
	big.holders["clims_lab"] = map[string]bool{}
	for i := 0; i <= MaxBroadcastRecipients; i++ {
		id := strconv.Itoa(i)
		big.everyone[id], big.holders["clims_lab"][id] = true, true
	}
	if code, out := extrasRouter(repo, big, nil)("POST", "/api/v1/platform/notifications/broadcast", `{"title":"t","message":"m","channels":["in_app"],"audience":{"roles":["clims_lab"]}}`, "Idempotency-Key", "k"); code != 400 || !strings.Contains(out, "AUDIENCE_TOO_LARGE") {
		t.Fatalf("too large: %d %s", code, out)
	}
	smsOn := extrasRouter(repo, testPeople(), func(h *Handler) { h.SMSEnabled = true })
	if code, _ := smsOn("POST", "/api/v1/platform/notifications/broadcast", `{"title":"t","message":"m","channels":["sms"],"audience":{"roles":["clims_lab"]}}`, "Idempotency-Key", "k2"); code != 202 {
		t.Fatalf("sms on: %d", code)
	}
	if code, _ := extrasRouter(repo, testPeople(), nil)("POST", "/api/v1/platform/notifications/broadcast", body, "Idempotency-Key", "k3"); code != 202 {
		t.Fatal(code)
	}
	repo.err = ErrBroadcastQuota
	if code, _ := send(body); code != 429 {
		t.Fatalf("quota: %d", code)
	}
}

func TestSMSBodyIsCutToThreeSegments(t *testing.T) {
	if got := smsBody("Lab closed", "Use the regional lab."); got != "Lab closed: Use the regional lab." {
		t.Fatal(got)
	}
	if got := []rune(smsBody("T", strings.Repeat("é", 600))); len(got) != maxSMSBody || got[len(got)-1] != '…' {
		t.Fatalf("%d", len(got))
	}
}

func TestPeopleLookupIsLimitedToTheApplicationsUsers(t *testing.T) {
	repo := &extrasRepository{testRepository: testRepository{principal: Principal{ApplicationID: "clims", Scopes: []string{UsersRead}}}}
	call := extrasRouter(repo, testPeople(), nil)
	if code, out := call("GET", "/api/v1/platform/users/"+strings.ToUpper(userA), ""); code != 200 || !strings.Contains(out, `"displayName":"Grace Nakato"`) || !strings.Contains(out, `"email":"grace@example.org"`) {
		t.Fatalf("member: %d %s", code, out)
	}
	if code, out := call("GET", "/api/v1/platform/users/"+userX, ""); code != 404 || !strings.Contains(out, "USER_NOT_FOUND") {
		t.Fatalf("outsider: %d %s", code, out)
	}
	if code, _ := call("GET", "/api/v1/platform/users/grace", ""); code != 400 {
		t.Fatalf("bad id: %d", code)
	}
	code, out := call("GET", "/api/v1/platform/users?search=grace", "")
	if code != 200 || strings.Contains(out, userX) || !strings.Contains(out, userA) {
		t.Fatalf("search: %d %s", code, out)
	}
	if code, out := call("GET", "/api/v1/platform/users?search=nakato&limit=1", ""); code != 200 || strings.Count(out, `"id"`) != 1 {
		t.Fatalf("limit: %d %s", code, out)
	}
	for _, query := range []string{"search=g", "search=grace&limit=0", "search=grace&limit=51", "search=" + strings.Repeat("g", 101)} {
		if code, _ := call("GET", "/api/v1/platform/users?"+query, ""); code != 400 {
			t.Errorf("%s: %d", query, code)
		}
	}
	if code, _ := extrasRouter(repo, nil, nil)("GET", "/api/v1/platform/users/"+userA, ""); code != 503 {
		t.Fatalf("no directory: %d", code)
	}
	noScope := &extrasRepository{testRepository: testRepository{principal: Principal{ApplicationID: "clims", Scopes: []string{IdentityRead}}}}
	if code, _ := extrasRouter(noScope, testPeople(), nil)("GET", "/api/v1/platform/users/"+userA, ""); code != 403 {
		t.Fatalf("without users:read: %d", code)
	}
}

func TestStatusReports(t *testing.T) {
	repo := &extrasRepository{testRepository: testRepository{principal: Principal{ApplicationID: "clims", Scopes: []string{StatusWrite}}}}
	call := extrasRouter(repo, nil, nil)
	if code, out := call("PUT", "/api/v1/platform/status", `{"status":"degraded","message":" Results are delayed "}`); code != 200 || repo.status.Message != "Results are delayed" {
		t.Fatalf("report: %d %s", code, out)
	}
	for _, body := range []string{`{"status":"unknown"}`, `{"status":"broken"}`, `{"status":"down","message":"` + strings.Repeat("x", 281) + `"}`, `{"status":"down","message":"a\u0000b"}`} {
		if code, _ := call("PUT", "/api/v1/platform/status", body); code != 400 {
			t.Errorf("%s: %d", body, code)
		}
	}
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	fresh := effectiveStatus(ApplicationStatus{Status: StatusDown, Message: "m"}, now.Add(-14*time.Minute), now)
	stale := effectiveStatus(ApplicationStatus{Status: StatusDown, Message: "m"}, now.Add(-16*time.Minute), now)
	if fresh.Status != StatusDown || stale.Status != StatusUnknown || stale.Message != "" || stale.ReportedAt == "" {
		t.Fatalf("fresh %+v stale %+v", fresh, stale)
	}
}

func TestEventSubscriptionValidatesTheCallback(t *testing.T) {
	repo := &extrasRepository{testRepository: testRepository{principal: Principal{ApplicationID: "clims", Scopes: []string{EventsSubscribe}}}}
	secrets := NewEventSecrets("a-portal-event-signing-key-of-32+chars")
	if code, out := extrasRouter(repo, nil, nil)("PUT", "/api/v1/platform/events/subscription", `{"url":"https://clims.example/e","events":["user.disabled"]}`); code != 503 || !strings.Contains(out, "EVENTS_UNAVAILABLE") {
		t.Fatalf("without a signing key: %d %s", code, out)
	}
	refused := ""
	call := extrasRouter(repo, nil, func(h *Handler) {
		h.EventSecrets = secrets
		h.CallbackHostCheck = func(_ context.Context, host string) error {
			if host == "intranet.example" {
				refused = host
				return errors.New("private")
			}
			return nil
		}
	})
	code, out := call("PUT", "/api/v1/platform/events/subscription", `{"url":"https://clims.example/portal/events","events":["user.disabled","user.access_changed","user.disabled"]}`)
	// The repository keeps only a salt; the answer carries the derived secret.
	secret := secrets.For("clims", repo.secret)
	if code != 201 || len(repo.secret) != 32 || strings.Contains(out, repo.secret) || !strings.HasPrefix(secret, "whsec_") || strings.Join(repo.subscription.Events, ",") != "user.access_changed,user.disabled" || !strings.Contains(out, secret) {
		t.Fatalf("create: %d %s %+v", code, out, repo.subscription)
	}
	for name, body := range map[string]string{
		"no events":     `{"url":"https://clims.example/e","events":[]}`,
		"unknown event": `{"url":"https://clims.example/e","events":["user.renamed"]}`,
		"not a link":    `{"url":"clims.example/e","events":["user.disabled"]}`,
		"credentials":   `{"url":"https://a:b@clims.example/e","events":["user.disabled"]}`,
	} {
		if code, _ := call("PUT", "/api/v1/platform/events/subscription", body); code != 400 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if code, out := call("PUT", "/api/v1/platform/events/subscription", `{"url":"https://intranet.example/e","events":["user.disabled"]}`); code != 400 || refused == "" || !strings.Contains(out, "CALLBACK_URL_NOT_ALLOWED") {
		t.Fatalf("private host: %d %s", code, out)
	}
}

func TestSignEventMatchesTheDocumentedScheme(t *testing.T) {
	body := []byte(`{"id":"e1"}`)
	mac := hmac.New(sha256.New, []byte("whsec_test"))
	mac.Write([]byte("1767000000." + string(body)))
	want := "t=1767000000,v1=" + hex.EncodeToString(mac.Sum(nil))
	if got := SignEvent("whsec_test", 1767000000, body); got != want {
		t.Fatalf("%s != %s", got, want)
	}
}

type fakeEventStore struct {
	mu       sync.Mutex
	due      []DueEventDelivery
	outcomes map[string]error
}

func (s *fakeEventStore) LeaseEventDeliveries(context.Context, int) ([]DueEventDelivery, error) {
	due := s.due
	s.due = nil
	return due, nil
}

func (s *fakeEventStore) FinishEventDelivery(_ context.Context, item DueEventDelivery, err error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outcomes[item.ID] = err
	return nil
}

func (s *fakeEventStore) PruneEventDeliveries(context.Context, time.Duration) error { return nil }

func TestEventWorkerSignsAndRecordsOutcomes(t *testing.T) {
	now := time.Unix(1767000000, 0)
	secrets := NewEventSecrets("a-portal-event-signing-key-of-32+chars")
	var seen sync.Map
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get(EventSignatureHeader) != SignEvent(secrets.For("clims", "salt-1"), now.Unix(), body) || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		seen.Store(r.Header.Get(EventIDHeader), r.Header.Get(EventTypeHeader))
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(http.StatusNoContent)
		case "/redirect":
			http.Redirect(w, r, "/ok", http.StatusFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	payload, _ := json.Marshal(EventEnvelope{ID: "d1", Type: EventUserDisabled, Data: map[string]any{"userId": userA}})
	store := &fakeEventStore{outcomes: map[string]error{}, due: []DueEventDelivery{
		{ID: "d1", ApplicationID: "clims", EventType: EventUserDisabled, Payload: payload, URL: server.URL + "/ok", SecretSalt: "salt-1"},
		{ID: "d2", ApplicationID: "clims", EventType: EventUserDisabled, Payload: payload, URL: server.URL + "/fail", SecretSalt: "salt-1"},
		{ID: "d3", ApplicationID: "clims", EventType: EventUserDisabled, Payload: payload, URL: server.URL + "/redirect", SecretSalt: "salt-1"},
		{ID: "d4", ApplicationID: "clims", EventType: EventUserDisabled, Payload: payload, URL: server.URL + "/ok", SecretSalt: "old-salt"},
	}}
	worker := &EventWorker{Store: store, Secrets: secrets, Client: NewEventClient(http.DefaultTransport), Now: func() time.Time { return now }}
	worker.RunOnce(context.Background())
	if err := store.outcomes["d1"]; err != nil {
		t.Fatalf("delivered: %v", err)
	}
	for _, id := range []string{"d2", "d3", "d4"} {
		if store.outcomes[id] == nil {
			t.Errorf("%s should have failed", id)
		}
	}
	if kind, _ := seen.Load("d1"); kind != EventUserDisabled {
		t.Fatalf("headers: %v", kind)
	}
}

func TestEventRetryDelayBacksOff(t *testing.T) {
	if eventRetryDelay(1) != 30*time.Second || eventRetryDelay(2) != time.Minute || eventRetryDelay(9) != time.Hour || eventRetryDelay(20) != time.Hour {
		t.Fatal(eventRetryDelay(1), eventRetryDelay(2), eventRetryDelay(9))
	}
}

func TestApplicationStatusesForSignedInPeople(t *testing.T) {
	repo := &extrasRepository{}
	call := extrasRouter(repo, nil, nil)
	if code, out := call("GET", "/api/v1/application-statuses", ""); code != 200 || !strings.Contains(out, `"status":"degraded"`) {
		t.Fatalf("%d %s", code, out)
	}
}

func TestEventSecretsDependOnKeyApplicationAndSalt(t *testing.T) {
	if NewEventSecrets("  ") != nil {
		t.Fatal("an empty key turns events off")
	}
	a, b := NewEventSecrets("a-portal-event-signing-key-of-32+chars"), NewEventSecrets("another-portal-event-signing-key-32+")
	base := a.For("clims", "s1")
	if base != a.For("clims", "s1") || !strings.HasPrefix(base, "whsec_") || len(base) < 40 {
		t.Fatalf("stable: %s", base)
	}
	for name, other := range map[string]string{"key": b.For("clims", "s1"), "application": a.For("poes", "s1"), "salt": a.For("clims", "s2")} {
		if other == base {
			t.Errorf("%s does not change the secret", name)
		}
	}
}

type fakeAnnouncementStore struct {
	calls   int
	results []int
	err     error
}

func (s *fakeAnnouncementStore) SendAnnouncementEvents(ctx context.Context, limit int, resolve func(context.Context, []string) ([]string, error)) (int, error) {
	s.calls++
	if ids, err := resolve(ctx, []string{"kc-1"}); err != nil || ids != nil {
		return 0, errors.New("default resolver should find nothing")
	}
	if s.err != nil {
		return 0, s.err
	}
	n := s.results[0]
	s.results = s.results[1:]
	return n, nil
}

func TestAnnouncementEventWorkerDrainsInBatches(t *testing.T) {
	store := &fakeAnnouncementStore{results: []int{50, 50, 3}}
	(&AnnouncementEventWorker{Store: store}).RunOnce(context.Background())
	if store.calls != 3 {
		t.Fatalf("calls: %d", store.calls)
	}
	logged := 0
	failing := &fakeAnnouncementStore{err: errors.New("down")}
	(&AnnouncementEventWorker{Store: failing, LogError: func(...any) { logged++ }}).RunOnce(context.Background())
	if failing.calls != 1 || logged != 1 {
		t.Fatalf("failure: %d %d", failing.calls, logged)
	}
}
