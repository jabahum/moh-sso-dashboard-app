package bearer

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"
)

const (
	maxJWKSBytes  = 1 << 20
	minRSAKeyBits = 2048
)

// errUnknownKey: the token names a key the issuer does not publish.
var errUnknownKey = errors.New("token signed with an unknown key")

// keySet caches the issuer's RS256 signing keys. It refetches them when they
// are older than ttl, and when a token names a key it doesn't hold (key
// rotation), but never more often than every minRefresh, so tokens naming
// made-up keys can't make it hammer the issuer. When a refetch fails it
// keeps using the keys it has.
type keySet struct {
	url        string
	client     *http.Client
	now        func() time.Time
	ttl        time.Duration
	minRefresh time.Duration
	onError    func(error) // fetch failures, also when cached keys cover them

	fetching sync.Mutex // one fetch at a time

	mu          sync.Mutex
	keys        map[string]*rsa.PublicKey
	fetchedAt   time.Time
	lastAttempt time.Time
}

func (s *keySet) lookup(kid string) (*rsa.PublicKey, bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fresh := !s.fetchedAt.IsZero() && s.now().Sub(s.fetchedAt) < s.ttl
	if kid == "" {
		if len(s.keys) == 1 {
			for _, k := range s.keys {
				return k, true, fresh
			}
		}
		return nil, false, fresh
	}
	k, ok := s.keys[kid]
	return k, ok, fresh
}

// key returns the public key for kid.
func (s *keySet) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	if k, ok, fresh := s.lookup(kid); ok && fresh {
		return k, nil
	}
	fetchErr := s.refresh(ctx, kid)
	if k, ok, _ := s.lookup(kid); ok {
		return k, nil
	}
	if fetchErr != nil {
		return nil, fetchErr
	}
	return nil, errUnknownKey
}

// refresh fetches the key set unless another caller just did, or the last
// attempt was less than minRefresh ago.
func (s *keySet) refresh(ctx context.Context, kid string) error {
	s.fetching.Lock()
	defer s.fetching.Unlock()
	if _, ok, fresh := s.lookup(kid); ok && fresh {
		return nil // fetched while this caller waited
	}
	s.mu.Lock()
	wait := !s.lastAttempt.IsZero() && s.now().Sub(s.lastAttempt) < s.minRefresh
	empty := len(s.keys) == 0
	if !wait {
		s.lastAttempt = s.now()
	}
	s.mu.Unlock()
	if wait {
		if empty {
			return errors.New("issuer keys unavailable")
		}
		return nil
	}
	keys, err := s.fetch(ctx)
	if err != nil {
		if s.onError != nil {
			s.onError(err)
		}
		return err
	}
	s.mu.Lock()
	s.keys, s.fetchedAt = keys, s.now()
	s.mu.Unlock()
	return nil
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func (s *keySet) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return nil, fmt.Errorf("issuer keys: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("issuer keys: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("issuer keys: HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxJWKSBytes+1))
	if err != nil || len(body) > maxJWKSBytes {
		return nil, errors.New("issuer keys: unreadable or oversized response")
	}
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, errors.New("issuer keys: invalid JSON")
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		if k.Kty != "RSA" || (k.Use != "" && k.Use != "sig") || (k.Alg != "" && k.Alg != algRS256) {
			continue
		}
		pub, err := rsaKey(k)
		if err != nil {
			continue
		}
		keys[k.Kid] = pub
	}
	if len(keys) == 0 {
		return nil, errors.New("issuer keys: no usable RS256 signing key")
	}
	return keys, nil
}

func rsaKey(k jwk) (*rsa.PublicKey, error) {
	n, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil, err
	}
	e, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil || len(e) == 0 || len(e) > 4 {
		return nil, errors.New("bad exponent")
	}
	exponent := 0
	for _, b := range e {
		exponent = exponent<<8 | int(b)
	}
	modulus := new(big.Int).SetBytes(n)
	if exponent < 3 || exponent%2 == 0 || modulus.BitLen() < minRSAKeyBits {
		return nil, errors.New("weak key")
	}
	return &rsa.PublicKey{N: modulus, E: exponent}, nil
}
