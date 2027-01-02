// Package bearertest runs an in-process token issuer for tests of an API
// that uses package bearer: an https server publishing a Keycloak-style
// JWKS, and RS256 access tokens signed with its current key. Use it only in
// tests.
package bearertest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// RealmPath is the issuer's path on the test server.
const RealmPath = "/realms/test"

// JWKSPath is where the test server publishes the keys, as Keycloak does.
const JWKSPath = RealmPath + "/protocol/openid-connect/certs"

var (
	poolMu sync.Mutex
	pool   []*rsa.PrivateKey
)

// key returns the i-th test key; keys are generated once per test binary.
func key(i int) *rsa.PrivateKey {
	poolMu.Lock()
	defer poolMu.Unlock()
	for len(pool) <= i {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		pool = append(pool, k)
	}
	return pool[i]
}

type signingKey struct {
	kid string
	key *rsa.PrivateKey
}

// Issuer is a running test issuer.
type Issuer struct {
	// URL is the issuer, as tokens carry it in iss.
	URL string
	// JWKSURL is where the keys are published.
	JWKSURL string
	// Client trusts the server's certificate. Pass it as the Verifier's
	// HTTPClient.
	Client *http.Client

	server  *httptest.Server
	fetches atomic.Int64
	next    atomic.Int64

	mu        sync.Mutex
	current   signingKey
	published []signingKey
	fail      bool
}

// NewIssuer starts a test issuer and stops it when the test ends.
func NewIssuer(t testing.TB) *Issuer {
	t.Helper()
	iss := &Issuer{}
	iss.current = iss.newKey()
	iss.published = []signingKey{iss.current}
	iss.server = httptest.NewTLSServer(http.HandlerFunc(iss.serve))
	t.Cleanup(iss.server.Close)
	iss.URL = iss.server.URL + RealmPath
	iss.JWKSURL = iss.server.URL + JWKSPath
	iss.Client = iss.server.Client()
	return iss
}

func (i *Issuer) newKey() signingKey {
	n := int(i.next.Add(1) - 1)
	return signingKey{kid: fmt.Sprintf("test-key-%d", n), key: key(n)}
}

func (i *Issuer) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != JWKSPath {
		http.NotFound(w, r)
		return
	}
	i.fetches.Add(1)
	i.mu.Lock()
	fail, published := i.fail, append([]signingKey(nil), i.published...)
	i.mu.Unlock()
	if fail {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	keys := []map[string]string{}
	for _, k := range published {
		pub := k.key.PublicKey
		keys = append(keys, map[string]string{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": k.kid,
			"n": base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
}

// Rotate signs new tokens with a new key. With keepOld the old key stays
// published, as Keycloak does during a rotation; without it, it is removed.
func (i *Issuer) Rotate(keepOld bool) {
	k := i.newKey()
	i.mu.Lock()
	defer i.mu.Unlock()
	i.current = k
	if keepOld {
		i.published = append(i.published, k)
	} else {
		i.published = []signingKey{k}
	}
}

// SetUnavailable makes the key endpoint answer 503 (true) or serve the keys
// again (false).
func (i *Issuer) SetUnavailable(fail bool) {
	i.mu.Lock()
	i.fail = fail
	i.mu.Unlock()
}

// Fetches returns how many times the keys were fetched.
func (i *Issuer) Fetches() int { return int(i.fetches.Load()) }

// Claims returns an access token's claims as Keycloak issues them to a phone
// client: iss, sub, azp, aud, typ "Bearer", iat and auth_time now, exp in five minutes, a
// session ID, scope and profile claims. Change or delete entries before
// passing them to Token.
func (i *Issuer) Claims(subject, authorizedParty string, audience ...string) map[string]any {
	now := time.Now()
	return map[string]any{
		"iss": i.URL, "sub": subject, "azp": authorizedParty, "aud": audience, "typ": "Bearer",
		"iat": now.Unix(), "auth_time": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		"sid": "session-" + subject, "scope": "openid offline_access identity:read",
		"preferred_username": "user-" + subject, "email": subject + "@example.org", "email_verified": true,
	}
}

// Token signs claims with the current key (RS256, with its kid).
func (i *Issuer) Token(claims map[string]any) string {
	i.mu.Lock()
	k := i.current
	i.mu.Unlock()
	return Sign(k.key, map[string]any{"alg": "RS256", "typ": "JWT", "kid": k.kid}, claims)
}

// Sign builds a compact RS256 JWS with any header and claims, for tests of
// malformed tokens.
func Sign(key *rsa.PrivateKey, header, claims map[string]any) string {
	h, _ := json.Marshal(header)
	c, _ := json.Marshal(claims)
	input := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(c)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		panic(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

var untrusted = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

// UntrustedKey returns an RSA key no test issuer publishes.
func UntrustedKey() *rsa.PrivateKey { return untrusted() }
