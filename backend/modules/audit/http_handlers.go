package audit

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

/* =========================================================
 * Handler
 * ========================================================= */

type httpHandler struct {
	service Service
	reader  *CachedReader
}

func newHTTPHandler(service Service, cache Cache) *httpHandler {
	return &httpHandler{
		service: service,
		reader:  NewCachedReader(service, cache),
	}
}

/* =========================================================
 * Helpers
 * ========================================================= */

func mustParseTimeRFC3339(c *httpRequest, key string) (time.Time, bool) {
	v := c.Query(key)
	if v == "" {
		c.fail(http.StatusBadRequest, "VALIDATION_FAILED", key+" is required (RFC3339)")
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		c.fail(http.StatusBadRequest, "INVALID_DATE_FORMAT", "Invalid "+key+" format (RFC3339)")
		return time.Time{}, false
	}
	return t, true
}

func parseUUIDParam(v string) (*uuid.UUID, bool) {
	if v == "" {
		return nil, true
	}
	id, err := uuid.Parse(v)
	if err != nil {
		return nil, false
	}
	return &id, true
}

/* =========================================================
 * List Audit Logs (cursor pagination)
 * ========================================================= */

func (h *httpHandler) ListAuditLogs(c *httpRequest) {
	from, ok := mustParseTimeRFC3339(c, "from")
	if !ok {
		return
	}
	to, ok := mustParseTimeRFC3339(c, "to")
	if !ok {
		return
	}

	// filters
	action := c.Query("action")
	clientID := c.Query("client_id")
	ip := c.Query("ip")
	success := c.Query("success")
	source, ok := parseSource(c)
	if !ok {
		return
	}
	actor, ok := parseTextFilter(c, "actor")
	if !ok {
		return
	}
	module, ok := parseTextFilter(c, "module")
	if !ok {
		return
	}

	var userID *uuid.UUID
	if v := c.Query("user_id"); v != "" {
		id, ok := parseUUIDParam(v)
		if !ok {
			c.fail(http.StatusBadRequest, "INVALID_UUID", "Invalid user_id format")
			return
		}
		userID = id
	}

	// cursor
	var cursorCreatedAt *time.Time
	var cursorID *uuid.UUID

	if v := c.Query("cursor_created_at"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			c.fail(http.StatusBadRequest, "INVALID_DATE_FORMAT", "Invalid cursor_created_at")
			return
		}
		cursorCreatedAt = &t
	}

	if v := c.Query("cursor_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			c.fail(http.StatusBadRequest, "INVALID_UUID", "Invalid cursor_id")
			return
		}
		cursorID = &id
	}

	limit := int32(50)
	if v := c.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			c.fail(http.StatusBadRequest, "VALIDATION_FAILED", "limit must be between 1 and 200")
			return
		}
		limit = int32(n)
	}

	resp, err := h.reader.ListAuditLogs(c.Request.Context(), ListAuditLogsInput{
		StartTime:       from,
		EndTime:         to,
		Action:          action,
		UserID:          userID,
		ClientID:        clientID,
		IP:              ip,
		Success:         success,
		Source:          source,
		Actor:           actor,
		Module:          module,
		CursorCreatedAt: cursorCreatedAt,
		CursorID:        cursorID,
		Limit:           limit,
	}, c.Request.URL.RawQuery)
	if err != nil {
		c.fail(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list audit logs")
		return
	}

	c.ok(http.StatusOK, resp)
}

/* =========================================================
 * Get Single Audit Log
 * ========================================================= */

func (h *httpHandler) GetAuditLog(c *httpRequest) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.fail(http.StatusBadRequest, "INVALID_UUID", "Invalid audit log ID")
		return
	}

	result, err := h.service.GetAuditLog(c.Request.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		c.fail(http.StatusNotFound, "AUDIT_LOG_NOT_FOUND", "Audit log not found")
		return
	}
	if err != nil {
		c.fail(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load the audit log")
		return
	}

	c.ok(http.StatusOK, result)
}

/* =========================================================
 * Audit Metadata / Metrics
 * ========================================================= */

// ListAuditActions lists the actions in the optional from/to window; without
// one it lists every action.
func (h *httpHandler) ListAuditActions(c *httpRequest) {
	var window AuditWindowInput
	if c.Query("from") != "" || c.Query("to") != "" {
		from, ok := mustParseTimeRFC3339(c, "from")
		if !ok {
			return
		}
		to, ok := mustParseTimeRFC3339(c, "to")
		if !ok {
			return
		}
		window = AuditWindowInput{StartTime: from, EndTime: to}
	}
	result, err := h.service.ListAuditActions(c.Request.Context(), window)
	if err != nil {
		c.fail(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list audit actions")
		return
	}

	c.ok(http.StatusOK, result)
}

func (h *httpHandler) ListAuditSystems(c *httpRequest) {
	from, ok := mustParseTimeRFC3339(c, "from")
	if !ok {
		return
	}
	to, ok := mustParseTimeRFC3339(c, "to")
	if !ok {
		return
	}

	result, err := h.service.ListAuditSystems(c.Request.Context(), AuditWindowInput{StartTime: from, EndTime: to})
	if err != nil {
		c.fail(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list audit systems")
		return
	}

	c.ok(http.StatusOK, result)
}

// parseTextFilter reads an optional free-text filter, trimmed and at most 200
// characters.
func parseTextFilter(c *httpRequest, key string) (string, bool) {
	value := strings.TrimSpace(c.Query(key))
	if len(value) > 200 {
		c.fail(http.StatusBadRequest, "VALIDATION_FAILED", key+" must be at most 200 characters")
		return "", false
	}
	return value, true
}

// parseSource reads the optional source filter: portal or application.
func parseSource(c *httpRequest) (string, bool) {
	source := c.Query("source")
	if source != "" && source != SourcePortal && source != SourceApplication {
		c.fail(http.StatusBadRequest, "VALIDATION_FAILED", "source must be portal or application")
		return "", false
	}
	return source, true
}

func (h *httpHandler) AuditMetricsOverview(c *httpRequest) {
	from, ok := mustParseTimeRFC3339(c, "from")
	if !ok {
		return
	}
	to, ok := mustParseTimeRFC3339(c, "to")
	if !ok {
		return
	}

	result, err := h.service.AuditMetricsOverview(c.Request.Context(), AuditWindowInput{StartTime: from, EndTime: to})
	if err != nil {
		c.fail(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to compute audit metrics")
		return
	}

	c.ok(http.StatusOK, result)
}

func (h *httpHandler) FailedLoginsByDay(c *httpRequest) {
	from, ok := mustParseTimeRFC3339(c, "from")
	if !ok {
		return
	}
	to, ok := mustParseTimeRFC3339(c, "to")
	if !ok {
		return
	}

	result, err := h.service.FailedLoginsByDay(c.Request.Context(), AuditWindowInput{StartTime: from, EndTime: to})
	if err != nil {
		c.fail(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to compute failed logins series")
		return
	}

	c.ok(http.StatusOK, result)
}

func (h *httpHandler) TopFailureIPs(c *httpRequest) {
	from, ok := mustParseTimeRFC3339(c, "from")
	if !ok {
		return
	}
	to, ok := mustParseTimeRFC3339(c, "to")
	if !ok {
		return
	}

	limit := int32(10)
	if v := c.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 50 {
			c.fail(http.StatusBadRequest, "VALIDATION_FAILED", "limit must be between 1 and 50")
			return
		}
		limit = int32(n)
	}

	result, err := h.service.TopFailureIPs(c.Request.Context(), TopFailureIPsInput{
		StartTime: from,
		EndTime:   to,
		Limit:     limit,
	})
	if err != nil {
		c.fail(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to compute top IPs")
		return
	}

	c.ok(http.StatusOK, result)
}

/* =========================================================
 * Export (CSV / JSON) – streaming, no envelope
 * ========================================================= */

func (h *httpHandler) ExportAuditLogs(c *httpRequest) {
	from, ok := mustParseTimeRFC3339(c, "from")
	if !ok {
		return
	}
	to, ok := mustParseTimeRFC3339(c, "to")
	if !ok {
		return
	}

	format := c.DefaultQuery("format", "csv")
	action := c.Query("action")
	clientID := c.Query("client_id")
	ip := c.Query("ip")
	success := c.Query("success")
	source, ok := parseSource(c)
	if !ok {
		return
	}
	actor, ok := parseTextFilter(c, "actor")
	if !ok {
		return
	}
	module, ok := parseTextFilter(c, "module")
	if !ok {
		return
	}

	var userID *uuid.UUID
	if v := c.Query("user_id"); v != "" {
		id, ok := parseUUIDParam(v)
		if !ok {
			c.fail(http.StatusBadRequest, "INVALID_UUID", "Invalid user_id format")
			return
		}
		userID = id
	}

	items, err := h.service.ExportAuditLogs(c.Request.Context(), ExportAuditLogsInput{
		StartTime: from,
		EndTime:   to,
		Action:    action,
		UserID:    userID,
		ClientID:  clientID,
		IP:        ip,
		Success:   success,
		Source:    source,
		Actor:     actor,
		Module:    module,
		Limit:     ExportMaxRows + 1,
	})
	if err != nil {
		c.fail(http.StatusInternalServerError, "INTERNAL_ERROR", "Export failed")
		return
	}
	if len(items) > ExportMaxRows {
		c.fail(http.StatusBadRequest, "EXPORT_TOO_LARGE",
			"More than "+strconv.Itoa(ExportMaxRows)+" events match. Narrow the dates or filters and export again.")
		return
	}

	export, err := BuildExport(from, to, items)
	if err != nil {
		c.fail(http.StatusInternalServerError, "INTERNAL_ERROR", "Export failed")
		return
	}

	if format == "json" {
		c.Header("Content-Type", "application/json")
		c.Header("Content-Disposition", "attachment; filename=audit_logs_export.json")
		c.ok(http.StatusOK, export)
		return
	}

	// Headers must precede streaming, including exports larger than CSV's buffer.
	manifestBytes, _ := json.Marshal(export.Manifest)
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", "attachment; filename=audit_logs_export.csv")
	c.Header("X-Audit-Export-Manifest", string(manifestBytes))
	if err := WriteCSV(c.Writer, export.Items); err != nil {
		if c.streamError != nil {
			c.streamError(c.Request, err)
		}
	}
}
