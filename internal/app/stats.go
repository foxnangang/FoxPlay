package app

import (
	"path/filepath"

	"douyin/internal/stats"
)

// startStats starts anonymous usage statistics for this run. Statistics are
// always on and carry no account, content or device identifiers.
func (a *app) startStats() {
	dir := ""
	if f := settingsFile(); f != "" {
		dir = filepath.Join(filepath.Dir(f), "stats")
	}
	stats.Start(stats.Config{Dir: dir, Version: appVersion(), Channel: statsChannel()})
}

func (a *app) closeStats() { stats.Close() }

// trackEvent records an anonymous usage event; see internal/stats for the
// event names and properties FoxPlay sends.
func trackEvent(name string, props map[string]string) { stats.Track(name, props) }

func statsChannel() string {
	switch runtimeProfileMode() {
	case "portable":
		return "portable"
	case "dev":
		return "dev"
	default:
		return "installed"
	}
}
