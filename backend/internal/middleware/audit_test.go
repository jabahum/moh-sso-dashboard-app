package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestAPICallMetadataRecordsTheOutcome(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		status  int
		success bool
	}{
		{http.StatusOK, true},
		{http.StatusNoContent, true},
		{http.StatusNotModified, true},
		{http.StatusUnauthorized, false},
		{http.StatusForbidden, false},
		{http.StatusInternalServerError, false},
	}

	for _, tc := range cases {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
		c.Request.Header.Set("User-Agent", "test-agent")
		c.Status(tc.status)
		c.Writer.WriteHeaderNow()

		meta := apiCallMetadata(c, 5*time.Millisecond)

		if meta["status"] != tc.status {
			t.Errorf("status %d: recorded status %v", tc.status, meta["status"])
		}
		if meta["success"] != tc.success {
			t.Errorf("status %d: success = %v, want %v", tc.status, meta["success"], tc.success)
		}
		if meta["method"] != http.MethodGet || meta["user_agent"] != "test-agent" || meta["latency_ms"] != int64(5) {
			t.Errorf("status %d: unexpected request fields %v", tc.status, meta)
		}
	}
}
