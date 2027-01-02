package audit

import (
	"time"

	"github.com/google/uuid"
)

type ListAuditLogsInput struct {
	StartTime time.Time
	EndTime   time.Time
	Action    string
	UserID    *uuid.UUID
	ClientID  string
	IP        string
	Success   string
	// Source is SourcePortal, SourceApplication or "" for both.
	Source string
	// Actor matches part of the username or user ID, case-insensitively.
	Actor string
	// Module matches the start of the event's module (metadata "module", else
	// the action's first part), case-insensitively.
	Module          string
	CursorCreatedAt *time.Time
	CursorID        *uuid.UUID
	Limit           int32
}

type AuditWindowInput struct {
	StartTime time.Time
	EndTime   time.Time
}

type TopFailureIPsInput struct {
	StartTime time.Time
	EndTime   time.Time
	Limit     int32
}

type ExportAuditLogsInput struct {
	StartTime time.Time
	EndTime   time.Time
	Action    string
	UserID    *uuid.UUID
	ClientID  string
	IP        string
	Success   string
	Source    string
	Actor     string
	Module    string
	// Limit caps the rows returned; 0 returns them all.
	Limit int32
}

// Event sources for the source filter.
const (
	// SourcePortal is the portal's own events.
	SourcePortal = "portal"
	// SourceApplication is events connected applications sent through the
	// platform API (metadata source "application").
	SourceApplication = "application"
)

type AuditLogResponse struct {
	ID        string         `json:"id"`
	CreatedAt string         `json:"createdAt"`
	UserID    string         `json:"userId,omitempty"`
	Username  string         `json:"username"`
	Action    string         `json:"action"`
	Metadata  map[string]any `json:"metadata"`
	IP        string         `json:"ip,omitempty"`
	ClientID  string         `json:"clientId,omitempty"`
	Success   *bool          `json:"success,omitempty"`
}

type AuditActionsResponse struct {
	Actions []string `json:"actions"`
}

// AuditSystem is a system (client ID) seen in recent events. Connected is
// true when it sent its own audit events.
type AuditSystem struct {
	ID        string `json:"id"`
	Connected bool   `json:"connected"`
}

// AuditSystemsResponse lists the systems in a window of events.
type AuditSystemsResponse struct {
	Systems []AuditSystem `json:"systems"`
}

type AuditCursor struct {
	CursorCreatedAt *time.Time `json:"cursor_created_at,omitempty"`
	CursorID        *uuid.UUID `json:"cursor_id,omitempty"`
}

type AuditLogListResponse struct {
	Items      []AuditLogResponse `json:"items"`
	NextCursor AuditCursor        `json:"next_cursor"`
	HasMore    bool               `json:"has_more"`
}

type AuditMetricsOverviewResponse struct {
	TotalEvents      int64 `json:"total_events"`
	TotalFailures    int64 `json:"total_failures"`
	FailedLogins     int64 `json:"failed_logins"`
	SuccessfulLogins int64 `json:"successful_logins"`
}

// AuditFailedLoginsByDayPoint uses Unix milliseconds for the database day bucket start.
type AuditFailedLoginsByDayPoint struct {
	Day   int64 `json:"day"`
	Count int64 `json:"count"`
}

type AuditFailedLoginsByDayResponse struct {
	Series []AuditFailedLoginsByDayPoint `json:"series"`
}

type AuditTopFailureIPPoint struct {
	IP    string `json:"ip"`
	Count int64  `json:"count"`
}

type AuditTopFailureIPsResponse struct {
	Items []AuditTopFailureIPPoint `json:"items"`
}

type AuditExportManifest struct {
	GeneratedAt   string            `json:"generated_at"`
	Range         map[string]string `json:"range"`
	RecordCount   int               `json:"record_count"`
	HashAlgo      string            `json:"hash_algo"`
	PayloadSHA256 string            `json:"payload_sha256"`
}

type AuditExportResponse struct {
	Manifest AuditExportManifest `json:"manifest"`
	Items    []AuditLogResponse  `json:"items"`
}

type AuditMetricsSummary struct {
	TotalEvents      int64 `json:"total_events"`
	TotalFailures    int64 `json:"total_failures"`
	FailedLogins     int64 `json:"failed_logins"`
	SuccessfulLogins int64 `json:"successful_logins"`
}

type AuditCountResponse struct {
	Count int64 `json:"count"`
}

type AuditWindowResponse struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}
