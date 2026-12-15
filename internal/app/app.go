// Package app holds what this program is, as distinct from what it was told.
//
// The line against internal/config: whether an operator can change it without rebuilding.
package app

const Name = "statio"

// ListenAddr is fixed inside the container. Remap with `docker run -p 8080:80`.
const ListenAddr = ":80"

// WebDir is where the image puts the built bundle. Fixed by the image layout, so it is what
// this program is rather than what it was told.
const WebDir = "/srv/web"

// Version is stamped at link time:
//
//	-ldflags "-X statio/internal/app.Version=$(git rev-parse --short HEAD)"
var Version = "dev"

// What a token may do: read, or read and write. A session does everything a write token does.
const (
	ScopeRead  = "read"
	ScopeWrite = "write"
)
