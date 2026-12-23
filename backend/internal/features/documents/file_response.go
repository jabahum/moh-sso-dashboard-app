package documents

import (
	"fmt"
	"mime"
	"strings"

	"github.com/gin-gonic/gin"
)

// fileContentSecurityPolicy goes on every uploaded file the portal serves. The
// files are served from the portal's own origin, so a file that a browser
// renders, such as HTML or SVG, must not be able to run scripts or load
// anything: it is a document to look at, not part of the portal.
const fileContentSecurityPolicy = "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; frame-ancestors 'self'; sandbox"

// inlineContentTypes are the types shown in the browser by View. Anything
// else, including HTML, SVG and XML, is downloaded instead.
var inlineContentTypes = map[string]string{
	"application/pdf": "application/pdf",
	"image/png":       "image/png",
	"image/jpeg":      "image/jpeg",
	"image/gif":       "image/gif",
	"image/webp":      "image/webp",
	"text/plain":      "text/plain; charset=utf-8",
	"text/csv":        "text/plain; charset=utf-8",
}

// writeFileHeaders sets the headers for an uploaded file. inline asks for it
// to be shown in the browser; it is honoured only for the types above.
func writeFileHeaders(c *gin.Context, storedType, filename string, inline bool) {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(storedType))
	if err != nil || mediaType == "" {
		mediaType = "application/octet-stream"
	}
	mediaType = strings.ToLower(mediaType)

	// Downloads keep their type, so a spreadsheet opens in the right program;
	// "attachment" stops the browser rendering it.
	contentType := mediaType
	disposition := "attachment"
	if served, ok := inlineContentTypes[mediaType]; ok && inline {
		contentType, disposition = served, "inline"
	}

	if name := safeFilename(filename); name != "" {
		disposition = fmt.Sprintf(`%s; filename="%s"`, disposition, name)
	}
	c.Header("Content-Type", contentType)
	c.Header("Content-Disposition", disposition)
	c.Header("X-Content-Type-Options", "nosniff")
	// A PDF viewer does not work in a sandboxed page, so PDFs get the policy
	// without the sandbox; PDF scripts run in the viewer, not the page.
	policy := fileContentSecurityPolicy
	if mediaType == "application/pdf" {
		policy = strings.TrimSuffix(policy, "; sandbox")
	}
	c.Header("Content-Security-Policy", policy)
}

// safeFilename keeps a filename usable in a quoted header value.
func safeFilename(filename string) string {
	return strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(filename))
}
