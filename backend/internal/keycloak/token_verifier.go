package keycloak

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// minKeyRefresh limits how often an unknown key id makes the verifier fetch
// the realm's keys again, so tokens signed with made-up key ids cannot make
// the backend call Keycloak on every request.
const minKeyRefresh = 30 * time.Second

// tokenVerifier checks an access token's signature against the realm's public
// keys, and its expiry and issuer, before any claim in it is trusted.
type tokenVerifier struct {
	certsURL   string
	issuers    map[string]bool
	httpClient *http.Client

	mu        sync.Mutex
	keys      map[string]any
	fetchedAt time.Time
}

func newTokenVerifier(certsURL string, issuers []string, httpClient *http.Client) *tokenVerifier {
	allowed := map[string]bool{}
	for _, issuer := range issuers {
		if issuer = strings.TrimRight(strings.TrimSpace(issuer), "/"); issuer != "" {
			allowed[issuer] = true
		}
	}
	return &tokenVerifier{certsURL: certsURL, issuers: allowed, httpClient: httpClient}
}

var errTokenNotTrusted = errors.New("access token is not signed by the realm, expired, or from another issuer")

// verify returns the token's claims once its signature, expiry and issuer
// check out.
func (v *tokenVerifier) verify(token string) (jwt.MapClaims, error) {
	claims := jwt.MapClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, v.key,
		jwt.WithValidMethods([]string{"RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512"}),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second),
	)
	if err != nil || !parsed.Valid {
		return nil, fmt.Errorf("%w: %v", errTokenNotTrusted, err)
	}
	issuer, _ := claims.GetIssuer()
	if len(v.issuers) > 0 && !v.issuers[strings.TrimRight(issuer, "/")] {
		// A signed token from an unexpected issuer usually means
		// KEYCLOAK_EXTERNAL_URL does not match the URL browsers use.
		log.Printf("access token rejected: issuer %q is not one of the configured Keycloak URLs", issuer)
		return nil, fmt.Errorf("%w: issuer %q", errTokenNotTrusted, issuer)
	}
	return claims, nil
}

func (v *tokenVerifier) key(token *jwt.Token) (any, error) {
	kid, _ := token.Header["kid"].(string)
	v.mu.Lock()
	defer v.mu.Unlock()
	if key, ok := v.keys[kid]; ok {
		return key, nil
	}
	if v.keys != nil && time.Since(v.fetchedAt) < minKeyRefresh {
		return nil, fmt.Errorf("unknown signing key %q", kid)
	}
	keys, err := v.fetchKeys()
	if err != nil {
		return nil, err
	}
	v.keys, v.fetchedAt = keys, time.Now()
	if key, ok := v.keys[kid]; ok {
		return key, nil
	}
	return nil, fmt.Errorf("unknown signing key %q", kid)
}

type jsonWebKey struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

func (v *tokenVerifier) fetchKeys() (map[string]any, error) {
	res, err := v.httpClient.Get(v.certsURL)
	if err != nil {
		return nil, fmt.Errorf("fetch realm keys: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch realm keys: status %d", res.StatusCode)
	}
	var set struct {
		Keys []jsonWebKey `json:"keys"`
	}
	if err := json.NewDecoder(res.Body).Decode(&set); err != nil {
		return nil, fmt.Errorf("read realm keys: %w", err)
	}
	keys := map[string]any{}
	for _, k := range set.Keys {
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		if key, err := k.publicKey(); err == nil {
			keys[k.Kid] = key
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("realm publishes no signing keys")
	}
	return keys, nil
}

func (k jsonWebKey) publicKey() (any, error) {
	decode := func(s string) (*big.Int, error) {
		b, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil {
			return nil, err
		}
		return new(big.Int).SetBytes(b), nil
	}
	switch k.Kty {
	case "RSA":
		n, err := decode(k.N)
		if err != nil {
			return nil, err
		}
		e, err := decode(k.E)
		if err != nil {
			return nil, err
		}
		return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
	case "EC":
		curves := map[string]elliptic.Curve{"P-256": elliptic.P256(), "P-384": elliptic.P384(), "P-521": elliptic.P521()}
		curve, ok := curves[k.Crv]
		if !ok {
			return nil, fmt.Errorf("unsupported curve %q", k.Crv)
		}
		x, err := decode(k.X)
		if err != nil {
			return nil, err
		}
		y, err := decode(k.Y)
		if err != nil {
			return nil, err
		}
		return &ecdsa.PublicKey{Curve: curve, X: x, Y: y}, nil
	}
	return nil, fmt.Errorf("unsupported key type %q", k.Kty)
}
