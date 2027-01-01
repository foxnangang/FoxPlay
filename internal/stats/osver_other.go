//go:build !windows

package stats

import (
	"os"
	"runtime"
)

func osMajor() string { return runtime.GOOS }

func localeTag() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			if v == "C" || v == "POSIX" {
				return ""
			}
			return normalizeLocale(v)
		}
	}
	return ""
}
