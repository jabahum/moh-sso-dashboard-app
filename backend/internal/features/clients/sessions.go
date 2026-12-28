package clients

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/response"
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

// EndedSessions reports how many of the client's sessions were ended.
// Pending sessions were still being ended when the answer was sent; they
// finish in the background.
type EndedSessions struct {
	Ended   int `json:"ended"`
	Failed  int `json:"failed"`
	Pending int `json:"pending"`
}

// endSessionWorkers is how many sessions are ended at once.
const endSessionWorkers = 8

// endSessionsAnswerAfter is how long the request waits before answering with
// what is done so far; it stays well inside the server's 15-second limit.
var endSessionsAnswerAfter = 10 * time.Second

func (s *Service) ListClientSessions(ctx context.Context, id uuid.UUID) ([]ClientSession, error) {
	sessions, err := s.repo.ClientSessions(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]ClientSession, 0, len(sessions))
	for _, session := range sessions {
		clients := make([]string, 0, len(session.Clients))
		for _, clientID := range session.Clients {
			clients = append(clients, clientID)
		}
		sort.Strings(clients)
		out = append(out, ClientSession{ID: session.ID, UserID: session.UserID, Username: session.Username, IPAddress: session.IP,
			Start: session.Start, LastAccess: session.LastAccess, Clients: clients})
	}
	return out, nil
}

// EndClientSessions ends every session that used the client. A session spans
// every application it signed in to, so those users are signed out of all of them.
func (s *Service) EndClientSessions(ctx context.Context, id uuid.UUID) (EndedSessions, error) {
	if _, err := s.writableClient(id); err != nil {
		return EndedSessions{}, err
	}
	sessions, err := s.repo.ClientSessions(ctx, id)
	if err != nil {
		return EndedSessions{}, fmt.Errorf("list client sessions: %w", err)
	}
	var ended, failed atomic.Int64
	jobs := make(chan string)
	var workers sync.WaitGroup
	for range min(endSessionWorkers, len(sessions)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for id := range jobs {
				if err := s.repo.EndSession(id); err != nil {
					failed.Add(1)
					continue
				}
				ended.Add(1)
			}
		}()
	}
	done := make(chan struct{})
	go func() {
		for _, session := range sessions {
			jobs <- session.ID
		}
		close(jobs)
		workers.Wait()
		close(done)
	}()

	// Answer once everything is done, or after endSessionsAnswerAfter with
	// what is done so far; the rest keeps going, as the admin asked for it.
	timer := time.NewTimer(endSessionsAnswerAfter)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
	result := EndedSessions{Ended: int(ended.Load()), Failed: int(failed.Load())}
	result.Pending = len(sessions) - result.Ended - result.Failed
	return result, nil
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
	h.audit(c, "client.sessions_ended", map[string]any{"client_id": id.String(), "ended": result.Ended, "failed": result.Failed})
	response.OK(c, http.StatusOK, result)
}
