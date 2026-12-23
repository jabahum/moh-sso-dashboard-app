package documents

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUploadedFilesCannotRunInThePortal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name, storedType, filename string
		inline                     bool
		wantType, wantDisposition  string
		wantSandbox                bool
	}{
		{"a PDF is shown", "application/pdf", "report.pdf", true, "application/pdf", `inline; filename="report.pdf"`, false},
		{"an image is shown", "image/png", "map.png", true, "image/png", `inline; filename="map.png"`, true},
		{"HTML is downloaded, never shown", "text/html", "page.html", true, "text/html", `attachment; filename="page.html"`, true},
		{"SVG is downloaded, never shown", "image/svg+xml", "logo.svg", true, "image/svg+xml", `attachment; filename="logo.svg"`, true},
		{"CSV is shown as plain text", "text/csv; charset=utf-8", "rows.csv", true, "text/plain; charset=utf-8", `inline; filename="rows.csv"`, true},
		{"a download stays a download", "application/pdf", "report.pdf", false, "application/pdf", `attachment; filename="report.pdf"`, false},
		{"an unknown type is downloaded", "", "data.bin", true, "application/octet-stream", `attachment; filename="data.bin"`, true},
		{"quotes and line breaks leave the filename", "text/plain", "a\"b\r\nX-Evil: 1.txt", true, "text/plain; charset=utf-8", `inline; filename="abX-Evil: 1.txt"`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			writeFileHeaders(c, tt.storedType, tt.filename, tt.inline)
			h := recorder.Header()
			if h.Get("Content-Type") != tt.wantType || h.Get("Content-Disposition") != tt.wantDisposition {
				t.Fatalf("type %q, disposition %q", h.Get("Content-Type"), h.Get("Content-Disposition"))
			}
			policy := h.Get("Content-Security-Policy")
			if !strings.Contains(policy, "default-src 'none'") || strings.HasSuffix(policy, "sandbox") != tt.wantSandbox {
				t.Fatalf("policy %q", policy)
			}
			if h.Get("X-Content-Type-Options") != "nosniff" {
				t.Fatal("nosniff missing")
			}
		})
	}
}
