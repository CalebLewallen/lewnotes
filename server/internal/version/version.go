// Package version carries the build version of lewnotes-core.
package version

// Version is overridden at build time with
// -ldflags "-X github.com/caleblewallen/lewnotes/server/internal/version.Version=<version>".
var Version = "dev"

// APIVersion identifies the HTTP API contract. Clients compare it against the
// value they were built for.
const APIVersion = 1

// MinCLIVersion is the oldest CLI release compatible with this server build.
// Bump it whenever a server change breaks older CLI clients, and add a
// matching entry to BreakingChanges.
var MinCLIVersion = "0.2.0"

// BreakingChanges describes server changes that require a newer CLI. Keep
// entries short and user-facing.
var BreakingChanges = []string{}
