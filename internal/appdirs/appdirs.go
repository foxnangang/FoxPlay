// Package appdirs resolves the per-user config and cache roots the app uses.
// Portable and dev builds keep them inside their own data folder; every other
// build falls back to the OS defaults (os.UserConfigDir / os.UserCacheDir).
package appdirs

import (
	"os"
	"sync"
)

var (
	mu       sync.RWMutex
	resolver func() (config, cache string)
)

// SetResolver registers the function reporting the active redirected roots
// (empty strings when the default locations are in use). The desktop app
// installs it once at init; tests restore it with the app state.
func SetResolver(fn func() (config, cache string)) {
	mu.Lock()
	resolver = fn
	mu.Unlock()
}

func roots() (string, string) {
	mu.RLock()
	fn := resolver
	mu.RUnlock()
	if fn == nil {
		return "", ""
	}
	return fn()
}

// ConfigDir returns the config root: the folder that holds "Douyin",
// "TikTok", settings and similar data.
func ConfigDir() (string, error) {
	if dir, _ := roots(); dir != "" {
		return dir, nil
	}
	return os.UserConfigDir()
}

// CacheDir returns the cache root.
func CacheDir() (string, error) {
	if _, dir := roots(); dir != "" {
		return dir, nil
	}
	return os.UserCacheDir()
}
