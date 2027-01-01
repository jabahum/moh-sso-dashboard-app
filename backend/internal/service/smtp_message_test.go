package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net"
	netmail "net/mail"
	"strings"
	"testing"

	"github.com/moh-sso-dashboard/internal/config"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
	"github.com/moh-sso-dashboard/internal/model"
)

// fakeSMTPServer accepts one message on a local port and returns what the
// client sent after DATA.
func fakeSMTPServer(t *testing.T) (port int, received <-chan []byte) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	out := make(chan []byte, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		write := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
		write("220 localhost ESMTP test")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			command := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(command, "EHLO"):
				write("250-localhost")
				write("250 8BITMIME")
			case command == "DATA":
				write("354 go ahead")
				var data bytes.Buffer
				for {
					dataLine, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					if dataLine == ".\r\n" {
						break
					}
					data.WriteString(strings.TrimPrefix(dataLine, "."))
				}
				out <- data.Bytes()
				write("250 queued")
			case command == "QUIT":
				write("221 bye")
				return
			default:
				write("250 ok")
			}
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port, out
}

type memoryBlobs map[string][]byte

func (m memoryBlobs) PutEmailAttachmentBlob(_ context.Context, arg db.PutEmailAttachmentBlobParams) error {
	m[arg.ID] = arg.Data
	return nil
}

func (m memoryBlobs) GetEmailAttachmentBlob(_ context.Context, id string) ([]byte, error) {
	return m[id], nil
}

type mimePart struct {
	header textprotoHeader
	body   []byte
}

type textprotoHeader interface{ Get(string) string }

// mimeParts flattens a multipart body into its leaf parts, decoded.
func mimeParts(t *testing.T, contentType string, body io.Reader) []mimePart {
	t.Helper()
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(mediaType, "multipart/") {
		data, err := io.ReadAll(body)
		if err != nil {
			t.Fatal(err)
		}
		return []mimePart{{body: data}}
	}
	var parts []mimePart
	reader := multipart.NewReader(body, params["boundary"])
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			return parts
		}
		if err != nil {
			t.Fatal(err)
		}
		partType := part.Header.Get("Content-Type")
		if strings.HasPrefix(partType, "multipart/") {
			parts = append(parts, mimeParts(t, partType, part)...)
			continue
		}
		var data io.Reader = part
		if strings.EqualFold(part.Header.Get("Content-Transfer-Encoding"), "base64") {
			data = base64.NewDecoder(base64.StdEncoding, part)
		}
		decoded, err := io.ReadAll(data)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, mimePart{header: part.Header, body: decoded})
	}
}

// The SMTP sender sends from the portal's account, keeps the portal's
// headers, embeds an inline image under its Content-ID and keeps each file's
// content type.
func TestSMTPSendEmbedsInlineImagesAndKeepsContentTypes(t *testing.T) {
	port, received := fakeSMTPServer(t)
	cfg := &config.Config{}
	cfg.SMTP.Host = "127.0.0.1"
	cfg.SMTP.Port = port
	cfg.SMTP.FromEmail = "noreply@health.example"
	cfg.SMTP.FromName = "MOH Integrated Health Portal"
	sender, err := NewSMTPService(cfg, nil, logger.NewLogger())
	if err != nil {
		t.Fatal(err)
	}
	png := []byte("\x89PNG\r\n\x1a\nlogo")
	blobs := memoryBlobs{"logo-blob": png}
	sender.SetAttachmentBlobs(blobs)

	err = sender.Send(context.Background(), model.Message{
		To:       []model.Address{{Name: "Amina", Email: "amina@health.example"}},
		Subject:  "Weekly summary",
		TextBody: "See the summary.",
		HTMLBody: `<p><img src="cid:logo"> See the summary.</p>`,
		Headers:  map[string]string{"X-MOH-Source": "admin-email"},
		Attachments: []model.Attachment{
			{FileName: "logo.png", ContentType: "image/png", BlobID: "logo-blob", Inline: true, ContentID: "logo"},
			{FileName: "cases.csv", ContentType: "text/csv", DataBase64: base64.StdEncoding.EncodeToString([]byte("week,cases\n1,4\n"))},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := <-received

	message, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	from, err := netmail.ParseAddress(message.Header.Get("From"))
	if err != nil {
		t.Fatal(err)
	}
	if from.Address != "noreply@health.example" || from.Name != "MOH Integrated Health Portal" {
		t.Fatalf("From = %+v, want the portal's account", from)
	}
	if message.Header.Get("X-MOH-Source") != "admin-email" {
		t.Fatalf("portal header lost: %v", message.Header)
	}

	var inline, csv *mimePart
	parts := mimeParts(t, message.Header.Get("Content-Type"), message.Body)
	for i := range parts {
		part := &parts[i]
		if part.header == nil {
			continue
		}
		switch {
		case strings.Contains(part.header.Get("Content-Disposition"), "logo.png"):
			inline = part
		case strings.Contains(part.header.Get("Content-Disposition"), "cases.csv"):
			csv = part
		}
	}
	if inline == nil || csv == nil {
		t.Fatalf("missing parts in:\n%s", raw)
	}
	if disposition, _, _ := mime.ParseMediaType(inline.header.Get("Content-Disposition")); disposition != "inline" {
		t.Fatalf("logo disposition = %q, want inline", disposition)
	}
	if got := inline.header.Get("Content-Id"); got != "<logo>" {
		t.Fatalf("logo Content-ID = %q, want <logo>", got)
	}
	if !strings.HasPrefix(inline.header.Get("Content-Type"), "image/png") || !bytes.Equal(inline.body, png) {
		t.Fatalf("logo part: %q %q", inline.header.Get("Content-Type"), inline.body)
	}
	if disposition, _, _ := mime.ParseMediaType(csv.header.Get("Content-Disposition")); disposition != "attachment" {
		t.Fatalf("csv disposition = %q, want attachment", disposition)
	}
	if !strings.HasPrefix(csv.header.Get("Content-Type"), "text/csv") {
		t.Fatalf("csv content type = %q", csv.header.Get("Content-Type"))
	}
}
