package app

import (
	"os"
	"strings"
)

// nativeProfileEnv remembers the user's real profile folders (%LOCALAPPDATA%,
// %APPDATA%) from before portable or dev-profile mode points them into the
// app's data directory. External programs such as the default browser must
// not inherit the redirected folders: Edge would otherwise create a fresh,
// signed-out profile inside the app's data folder.
var nativeProfileEnv struct {
	localAppData string
	appData      string
}

// captureNativeUserEnv records the real profile folders. Call it at the very
// start of startup, before initPortablePaths redirects the environment.
func captureNativeUserEnv() {
	nativeProfileEnv.localAppData = os.Getenv("LOCALAPPDATA")
	nativeProfileEnv.appData = os.Getenv("APPDATA")
}

// userEnvWithNativeProfile returns os.Environ() with LOCALAPPDATA and APPDATA
// pointing at the real user folders again, and whether the process
// environment differed from them (portable or dev-profile redirection is
// active).
func userEnvWithNativeProfile() ([]string, bool) {
	if nativeProfileEnv.localAppData == "" && nativeProfileEnv.appData == "" {
		return nil, false
	}
	env := os.Environ()
	changed := false
	hasLocal, hasRoaming := false, false
	for i, kv := range env {
		key, value, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		want := ""
		switch {
		case strings.EqualFold(key, "LOCALAPPDATA"):
			want = nativeProfileEnv.localAppData
			hasLocal = true
		case strings.EqualFold(key, "APPDATA"):
			want = nativeProfileEnv.appData
			hasRoaming = true
		default:
			continue
		}
		if want == "" || value == want {
			continue
		}
		env[i] = key + "=" + want
		changed = true
	}
	if !changed {
		return env, false
	}
	if !hasLocal && nativeProfileEnv.localAppData != "" {
		env = append(env, "LOCALAPPDATA="+nativeProfileEnv.localAppData)
	}
	if !hasRoaming && nativeProfileEnv.appData != "" {
		env = append(env, "APPDATA="+nativeProfileEnv.appData)
	}
	return env, true
}
