package bearer

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
)

const (
	algRS256      = "RS256"
	maxTokenBytes = 16 << 10
)

type jwtHeader struct {
	Alg  string   `json:"alg"`
	Kid  string   `json:"kid"`
	Crit []string `json:"crit"`
}

// audience accepts aud as a string or an array of strings.
type audience []string

func (a *audience) UnmarshalJSON(b []byte) error {
	if bytes.Equal(b, []byte("null")) {
		*a = nil
		return nil
	}
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*a = audience{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return errors.New("aud must be a string or an array of strings")
	}
	*a = many
	return nil
}

// numericDate is a JWT NumericDate: seconds since the epoch, possibly with a
// fraction.
type numericDate struct {
	time.Time
	set bool
}

func (d *numericDate) UnmarshalJSON(b []byte) error {
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 1e11 {
		return errors.New("invalid NumericDate")
	}
	sec, frac := math.Modf(f)
	d.Time, d.set = time.Unix(int64(sec), int64(frac*1e9)), true
	return nil
}

type roleList struct {
	Roles []string `json:"roles"`
}

// claims are the Keycloak access-token claims the package reads.
type claims struct {
	Issuer            string              `json:"iss"`
	Subject           string              `json:"sub"`
	Audience          audience            `json:"aud"`
	AuthorizedParty   string              `json:"azp"`
	Type              string              `json:"typ"`
	Expiry            numericDate         `json:"exp"`
	NotBefore         numericDate         `json:"nbf"`
	IssuedAt          numericDate         `json:"iat"`
	AuthTime          numericDate         `json:"auth_time"`
	SessionID         string              `json:"sid"`
	SessionState      string              `json:"session_state"`
	Scope             string              `json:"scope"`
	PreferredUsername string              `json:"preferred_username"`
	Email             string              `json:"email"`
	EmailVerified     bool                `json:"email_verified"`
	Name              string              `json:"name"`
	ResourceAccess    map[string]roleList `json:"resource_access"`
	RealmAccess       roleList            `json:"realm_access"`
}

// verifySignature checks the compact JWS's RS256 signature with the issuer's
// keys and returns its decoded claims. It checks no claim.
func verifySignature(ctx context.Context, keys *keySet, raw string) (claims, error) {
	var c claims
	if len(raw) > maxTokenBytes {
		return c, refuse(CodeInvalidToken, errors.New("token too large"))
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return c, refuse(CodeInvalidToken, errors.New("not a signed JWT"))
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return c, refuse(CodeInvalidToken, errors.New("header is not base64url"))
	}
	var h jwtHeader
	if err := json.Unmarshal(headerJSON, &h); err != nil {
		return c, refuse(CodeInvalidToken, errors.New("header is not JSON"))
	}
	if h.Alg != algRS256 {
		return c, refuse(CodeInvalidToken, errors.New("alg must be RS256"))
	}
	if len(h.Crit) > 0 {
		return c, refuse(CodeInvalidToken, errors.New("unsupported critical header"))
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return c, refuse(CodeInvalidToken, errors.New("signature is not base64url"))
	}
	key, err := keys.key(ctx, h.Kid)
	if errors.Is(err, errUnknownKey) {
		return c, refuse(CodeInvalidToken, err)
	}
	if err != nil {
		return c, refuse(CodeUnavailable, err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature); err != nil {
		return c, refuse(CodeInvalidToken, errors.New("bad signature"))
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return c, refuse(CodeInvalidToken, errors.New("payload is not base64url"))
	}
	if err := json.Unmarshal(payload, &c); err != nil {
		return claims{}, refuse(CodeInvalidToken, errors.New("payload is not valid claims JSON"))
	}
	return c, nil
}
