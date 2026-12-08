package version

import (
	"fmt"
	"runtime/debug"
	"strings"
)

// BaseVersion is the semantic base version of yahoo-realtime-mcp.
const BaseVersion = "v0.1.0"

// Optional linker-injected build metadata (fallback when VCS info is unavailable,
// such as in shared-bare linked worktrees).
var (
	sourceRevision string
	sourceModified string
)

// String returns the SemVer 2.0.0 version string with +local.<short-sha>[.dirty] metadata.
func String() string {
	rev := strings.TrimSpace(sourceRevision)
	dirty := strings.EqualFold(strings.TrimSpace(sourceModified), "true")

	if rev == "" {
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, s := range info.Settings {
				switch s.Key {
				case "vcs.revision":
					rev = s.Value
				case "vcs.modified":
					if s.Value == "true" {
						dirty = true
					}
				}
			}
		}
	}

	if rev == "" {
		return BaseVersion
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if dirty {
		return fmt.Sprintf("%s+local.%s.dirty", BaseVersion, rev)
	}
	return fmt.Sprintf("%s+local.%s", BaseVersion, rev)
}
