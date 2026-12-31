// Package seedconfig carries the portal's RBAC seed file inside the binary, so
// a server started without RBAC_STARTUP_SEED_PATH uses the same seed as one
// that reads the file.
package seedconfig

import _ "embed"

//go:embed system-rbac.seed.yaml
var SystemRBACSeed []byte
