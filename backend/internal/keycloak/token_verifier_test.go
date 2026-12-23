package keycloak

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testIssuer = "https://auth.example.org/realms/moh"

func realmKeys(t *testing.T, key *rsa.PrivateKey, kid string, fetches *atomic.Int32) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fetches.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": kid, "kty": "RSA", "use": "sig", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(server.Close)
	return server
}

func signed(t *testing.T, key *rsa.PrivateKey, kid string, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	s, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOnlyTokensTheRealmSignedAreTrusted(t *testing.T) {
	realmKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	otherKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	var fetches atomic.Int32
	server := realmKeys(t, realmKey, "realm-key", &fetches)
	verifier := newTokenVerifier(server.URL, []string{testIssuer}, server.Client())

	valid := jwt.MapClaims{"iss": testIssuer, "sub": "u1", "exp": time.Now().Add(time.Minute).Unix(),
		"realm_access": map[string]any{"roles": []string{"admin"}}}
	if claims, err := verifier.verify(signed(t, realmKey, "realm-key", valid)); err != nil || claims["sub"] != "u1" {
		t.Fatalf("realm token: %v %v", claims, err)
	}

	forged := signed(t, otherKey, "realm-key", valid)
	expired := signed(t, realmKey, "realm-key", jwt.MapClaims{"iss": testIssuer, "exp": time.Now().Add(-time.Hour).Unix()})
	noExpiry := signed(t, realmKey, "realm-key", jwt.MapClaims{"iss": testIssuer})
	otherRealm := signed(t, realmKey, "realm-key", jwt.MapClaims{"iss": "https://evil.example/realms/moh", "exp": time.Now().Add(time.Minute).Unix()})
	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, valid).SignedString(jwt.UnsafeAllowNoneSignatureType)
	for name, token := range map[string]string{
		"signed with another key": forged, "expired": expired, "without expiry": noExpiry,
		"from another issuer": otherRealm, "unsigned": unsigned, "not a token": "abc.def",
	} {
		if _, err := verifier.verify(token); err == nil {
			t.Errorf("%s token was trusted", name)
		}
	}

	// Made-up key ids do not make the backend fetch the keys on every request.
	before := fetches.Load()
	for range 5 {
		_, _ = verifier.verify(signed(t, otherKey, "made-up", valid))
	}
	if fetches.Load() != before {
		t.Fatalf("fetched the keys %d more times for unknown key ids", fetches.Load()-before)
	}
}

func TestMeRejectsAForgedTokenBeforeAskingKeycloak(t *testing.T) {
	realmKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	otherKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	var fetches, userinfo atomic.Int32
	keys := realmKeys(t, realmKey, "realm-key", &fetches)
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/moh/protocol/openid-connect/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		userinfo.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]string{"sub": "u1", "user_id": "u1"})
	})
	kc := httptest.NewServer(mux)
	t.Cleanup(kc.Close)

	client := NewWebClient(kc.URL, "moh", "portal", "", nil, nil)
	client.verifier = newTokenVerifier(keys.URL, []string{kc.URL + "/realms/moh"}, keys.Client())
	forged := signed(t, otherKey, "realm-key", jwt.MapClaims{"iss": kc.URL + "/realms/moh", "sub": "u1",
		"exp": time.Now().Add(time.Minute).Unix(), "realm_access": map[string]any{"roles": []string{"admin"}}})
	if _, err := client.Me(forged); err == nil {
		t.Fatal("a forged token was accepted")
	}
	if userinfo.Load() != 0 {
		t.Fatal("a forged token reached Keycloak's userinfo")
	}
}
