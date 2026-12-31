package system_rbac

import "context"

type startupDiscoveryKey struct{}

// WithStartupDiscovery makes automatic discovery and seed runs insert-only:
// they add systems, roles, groups, health contexts and realm-role grants that
// are new, and leave existing ones as administrators left them. Explicit
// administrator sync and import keep their existing semantics.
func WithStartupDiscovery(ctx context.Context) context.Context {
	return context.WithValue(ctx, startupDiscoveryKey{}, true)
}
func IsStartupDiscovery(ctx context.Context) bool {
	value, _ := ctx.Value(startupDiscoveryKey{}).(bool)
	return value
}
