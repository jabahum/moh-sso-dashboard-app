package identityreconcile

import (
	"context"
	"net"
	"net/http"
	"time"
)

// CheckPublicHost refuses a host that resolves to a non-public address, by
// the same rules and allowlist (IDENTITY_SYNC_ALLOWED_PRIVATE_HOSTS) as
// identity-sync origins. Other outbound callbacks to applications use it.
func CheckPublicHost(ctx context.Context, host string, allowed []string) error {
	return newOriginPolicy(allowed, nil).checkHost(ctx, host)
}

// PublicOnlyTransport returns a transport that connects straight to the host
// (no proxy) and refuses a non-public peer address at connect time, which
// defeats DNS rebinding. Allowlisted hosts are exempt.
func PublicOnlyTransport(allowed []string) *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = newOriginPolicy(allowed, nil).dialContext(&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second})
	return transport
}
