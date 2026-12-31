package announcements

import (
	"database/sql"
	"errors"
	"net/url"
	"strings"
	"unicode"
)

// ErrInvalidAnnouncementLink is returned for a link that is not a web or
// mail address or a portal path.
var ErrInvalidAnnouncementLink = errors.New("link must be a web address (https://…), a mailto: address or a portal path starting with /")

const maxAnnouncementLinkLength = 2048

// NormalizeAnnouncementLink checks a related link and returns the form to
// store: https and http web addresses, mailto: addresses and portal paths
// ("/apps/…") are accepted; a web address without a scheme ("www.who.int")
// gets https://. Anything else, such as javascript: or data: links, is
// rejected with ErrInvalidAnnouncementLink. An empty link stays empty.
func NormalizeAnnouncementLink(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if len(value) > maxAnnouncementLinkLength {
		return "", ErrInvalidAnnouncementLink
	}
	for _, r := range value {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", ErrInvalidAnnouncementLink
		}
	}
	if strings.HasPrefix(value, "/") {
		// "//host" and "/\host" are read by browsers as another site.
		if strings.HasPrefix(value, "//") || strings.HasPrefix(value, "/\\") {
			return "", ErrInvalidAnnouncementLink
		}
		return value, nil
	}
	if strings.Contains(value, "\\") {
		return "", ErrInvalidAnnouncementLink
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", ErrInvalidAnnouncementLink
	}
	if parsed.Scheme == "" || (parsed.Opaque != "" && !strings.EqualFold(parsed.Scheme, "mailto") && looksLikeHost(parsed.Scheme)) {
		// No scheme: accept it only as a host name, as in "www.who.int/page".
		host := value
		if i := strings.IndexAny(host, "/?#"); i >= 0 {
			host = host[:i]
		}
		if !looksLikeHost(host) {
			return "", ErrInvalidAnnouncementLink
		}
		value = "https://" + value
		if parsed, err = url.Parse(value); err != nil {
			return "", ErrInvalidAnnouncementLink
		}
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		if parsed.Hostname() == "" || parsed.User != nil {
			return "", ErrInvalidAnnouncementLink
		}
	case "mailto":
		if parsed.Opaque == "" || !strings.Contains(parsed.Opaque, "@") {
			return "", ErrInvalidAnnouncementLink
		}
	default:
		return "", ErrInvalidAnnouncementLink
	}
	return value, nil
}

// looksLikeHost reports whether s could be a host name, optionally with a
// port: dot-separated labels of letters, digits and hyphens.
func looksLikeHost(s string) bool {
	if i := strings.LastIndex(s, ":"); i >= 0 {
		port := s[i+1:]
		if port == "" || strings.Trim(port, "0123456789") != "" {
			return false
		}
		s = s[:i]
	}
	if !strings.Contains(s, ".") || strings.HasPrefix(s, ".") || strings.HasSuffix(s, ".") {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if !(r == '-' || r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r))) {
				return false
			}
		}
	}
	return true
}

// safeStoredLink returns a stored link in its normalized form, or nothing
// when it was saved before links were checked and is not acceptable.
func safeStoredLink(value sql.NullString) sql.NullString {
	if !value.Valid {
		return value
	}
	link, err := NormalizeAnnouncementLink(value.String)
	if err != nil || link == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: link, Valid: true}
}

func normalizeLinkInput(value sql.NullString) (sql.NullString, error) {
	if !value.Valid {
		return value, nil
	}
	link, err := NormalizeAnnouncementLink(value.String)
	if err != nil {
		return sql.NullString{}, err
	}
	return sql.NullString{String: link, Valid: link != ""}, nil
}
