//go:build windows

package tmdb

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

// userEnvKey reads the persistent user environment so a process launched
// from an older shell still sees a newly set variable.
func userEnvKey() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	for _, name := range []string{"MOVIEGO_TMDB_API_KEY", "TMDB_API_KEY"} {
		if v, _, err := k.GetStringValue(name); err == nil {
			if v = strings.TrimSpace(v); v != "" {
				return v
			}
		}
	}
	return ""
}
