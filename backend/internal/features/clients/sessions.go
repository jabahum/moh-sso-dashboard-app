package clients

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/internal/keycloak"
)

// ClientSession is one sign-in session that used the client.
type ClientSession struct {
	ID         string   `json:"id"`
	UserID     string   `json:"userId"`
	Username   string   `json:"username"`
	IPAddress  string   `json:"ipAddress"`
	Start      int64    `json:"start"`
	LastAccess int64    `json:"lastAccess"`
	Clients    []string `json:"clients"`
}

// ClientSessionList is one page of a client's sessions. More is true when
// Keycloak has more than the page holds.
type ClientSessionList struct {
	Sessions []ClientSession `json:"sessions"`
	More     bool            `json:"more"`
}

// EndedSessions reports how far signing everyone out of a client has got.
//
// Ended and Failed count sessions so far. Pending sessions were being ended
// when the answer was sent. Complete is false while the work goes on in the
// background (ending, or listing more sessions): refresh the session list
// later. Once Complete, Remaining is how many sessions Keycloak still listed
// when it stopped: 0 means everyone was signed out. It is null when the
// portal could not check again (Keycloak stopped answering, or time ran out).
type EndedSessions struct {
	Ended     int  `json:"ended"`
	Failed    int  `json:"failed"`
	Pending   int  `json:"pending"`
	Complete  bool `json:"complete"`
	Remaining *int `json:"remaining"`
}

// sessionPageSize is how many sessions are asked from Keycloak at once.
var sessionPageSize = 1000

// endSessionWorkers is how many sessions are ended at once.
const endSessionWorkers = 8

// endSessionsAnswerAfter is how long the request waits before answering with
// what is done so far; it stays well inside the server's 15-second limit.
var endSessionsAnswerAfter = 10 * time.Second

// endSessionsBudget is how long signing everyone out may keep going after
// the answer, listing and ending session pages until none are left.
var endSessionsBudget = 2 * time.Minute

func toClientSession(session keycloak.Session) ClientSession {
	clients := make([]string, 0, len(session.Clients))
	for _, clientID := range session.Clients {
		clients = append(clients, clientID)
	}
	sort.Strings(clients)
	return ClientSession{ID: session.ID, UserID: session.UserID, Username: session.Username, IPAddress: session.IP,
		Start: session.Start, LastAccess: session.LastAccess, Clients: clients}
}

// ListClientSessions lists up to sessionPageSize of the client's sessions and
// says whether Keycloak has more.
func (s *Service) ListClientSessions(ctx context.Context, id uuid.UUID) (ClientSessionList, error) {
	sessions, err := s.repo.ClientSessions(ctx, id, 0, sessionPageSize+1)
	if err != nil {
		return ClientSessionList{}, err
	}
	list := ClientSessionList{Sessions: make([]ClientSession, 0, min(len(sessions), sessionPageSize))}
	if len(sessions) > sessionPageSize {
		sessions, list.More = sessions[:sessionPageSize], true
	}
	for _, session := range sessions {
		list.Sessions = append(list.Sessions, toClientSession(session))
	}
	return list, nil
}

// endRun is one "sign everyone out" in progress.
type endRun struct {
	mu        sync.Mutex
	queued    int
	ended     int
	failed    int
	complete  bool
	remaining *int
}

func (r *endRun) snapshot() EndedSessions {
	r.mu.Lock()
	defer r.mu.Unlock()
	return EndedSessions{Ended: r.ended, Failed: r.failed, Pending: r.queued - r.ended - r.failed,
		Complete: r.complete, Remaining: r.remaining}
}

// EndClientSessions ends every session that used the client. A session spans
// every application it signed in to, so those users are signed out of all of them.
//
// Keycloak lists sessions a page at a time, so pages are listed and ended
// until none are left, a page holds only sessions that could not be ended, or
// endSessionsBudget runs out. The answer comes after endSessionsAnswerAfter at
// the latest; the rest keeps going, as the admin asked for it.
func (s *Service) EndClientSessions(ctx context.Context, id uuid.UUID) (EndedSessions, error) {
	if _, err := s.writableClient(id); err != nil {
		return EndedSessions{}, err
	}
	// The first page is listed here so that Keycloak being down is an error.
	pageSize := sessionPageSize
	page, err := s.repo.ClientSessions(ctx, id, 0, pageSize)
	if err != nil {
		return EndedSessions{}, fmt.Errorf("list client sessions: %w", err)
	}
	run := &endRun{}
	done := make(chan struct{})
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), endSessionsBudget)
	go func() {
		defer close(done)
		defer cancel()
		s.endSessionPages(work, id, page, pageSize, run)
	}()

	timer := time.NewTimer(endSessionsAnswerAfter)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
	return run.snapshot(), nil
}

func (s *Service) endSessionPages(ctx context.Context, id uuid.UUID, page []keycloak.Session, pageSize int, run *endRun) {
	tried := map[string]bool{}
	failedIDs := 0
	finish := func(remaining *int) {
		run.mu.Lock()
		run.complete, run.remaining = true, remaining
		run.mu.Unlock()
	}
	for {
		fresh := make([]string, 0, len(page))
		for _, session := range page {
			if !tried[session.ID] {
				tried[session.ID] = true
				fresh = append(fresh, session.ID)
			}
		}
		if len(fresh) == 0 {
			// Empty: everyone is signed out. Otherwise only sessions that
			// could not be ended are left.
			left := len(page)
			finish(&left)
			return
		}
		run.mu.Lock()
		run.queued += len(fresh)
		run.mu.Unlock()
		failedIDs += s.endSessions(fresh, run)

		if ctx.Err() != nil {
			finish(nil)
			return
		}
		// Ended sessions drop out of the list, so the next page starts at 0;
		// ask for room past the ones that could not be ended.
		next, err := s.repo.ClientSessions(ctx, id, 0, pageSize+failedIDs)
		if err != nil {
			finish(nil)
			return
		}
		page = next
	}
}

// endSessions ends the sessions endSessionWorkers at a time and returns how
// many could not be ended.
func (s *Service) endSessions(ids []string, run *endRun) int {
	jobs := make(chan string)
	var workers sync.WaitGroup
	var failed int
	var failedMu sync.Mutex
	for range min(endSessionWorkers, len(ids)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for id := range jobs {
				err := s.repo.EndSession(id)
				run.mu.Lock()
				if err != nil {
					run.failed++
				} else {
					run.ended++
				}
				run.mu.Unlock()
				if err != nil {
					failedMu.Lock()
					failed++
					failedMu.Unlock()
				}
			}
		}()
	}
	for _, id := range ids {
		jobs <- id
	}
	close(jobs)
	workers.Wait()
	return failed
}

func (h *Handler) ListClientSessions(c *gin.Context) {
	id, err := parseClientUUIDParam(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client ID")
		return
	}
	sessions, err := h.service.ListClientSessions(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list the client's sessions")
		return
	}
	response.OK(c, http.StatusOK, sessions)
}

func (h *Handler) EndClientSessions(c *gin.Context) {
	id, err := parseClientUUIDParam(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client ID")
		return
	}
	result, err := h.service.EndClientSessions(c.Request.Context(), id)
	if err != nil {
		if failProtected(c, err) {
			return
		}
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to end the client's sessions")
		return
	}
	h.audit(c, "client.sessions_ended", map[string]any{"client_id": id.String(), "ended": result.Ended, "failed": result.Failed,
		"pending": result.Pending, "complete": result.Complete, "remaining": result.Remaining})
	response.OK(c, http.StatusOK, result)
}
