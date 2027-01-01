//go:build windows

package app

import (
	"reflect"
	"testing"
)

func TestUserEnvWithNativeProfile(t *testing.T) {
	orig := nativeProfileEnv
	t.Cleanup(func() { nativeProfileEnv = orig })
	nativeProfileEnv = struct {
		localAppData string
		appData      string
	}{}

	t.Setenv("LOCALAPPDATA", `D:/app/data/cache`)
	t.Setenv("APPDATA", `D:/app/data/config`)
	captureNativeUserEnv()
	nativeProfileEnv.localAppData = `C:/Users/Fox/AppData/Local`
	nativeProfileEnv.appData = `C:/Users/Fox/AppData/Roaming`

	env, changed := userEnvWithNativeProfile()
	if !changed {
		t.Fatal("expected the redirected environment to be detected")
	}
	got := map[string]string{}
	for _, kv := range env {
		key, value, _ := cutEnv(kv)
		switch key {
		case "LOCALAPPDATA", "APPDATA":
			got[key] = value
		}
	}
	if got["LOCALAPPDATA"] != nativeProfileEnv.localAppData || got["APPDATA"] != nativeProfileEnv.appData {
		t.Fatalf("env = %v, want native profile folders", got)
	}

	t.Setenv("LOCALAPPDATA", nativeProfileEnv.localAppData)
	t.Setenv("APPDATA", nativeProfileEnv.appData)
	if _, changed := userEnvWithNativeProfile(); changed {
		t.Fatal("expected no change when the environment already holds the native folders")
	}
}

func cutEnv(kv string) (string, string, bool) {
	for i := 0; i < len(kv); i++ {
		if kv[i] == '=' {
			return kv[:i], kv[i+1:], true
		}
	}
	return kv, "", false
}

func TestSplitWindowsCommandLine(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`"C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe" --single-argument https://github.com/foxnangang/FoxPlay`,
			[]string{`C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe`, "--single-argument", "https://github.com/foxnangang/FoxPlay"}},
		{`"C:/Program Files/Chrome/chrome.exe"`, []string{`C:/Program Files/Chrome/chrome.exe`}},
		{`  `, nil},
	}
	for _, c := range cases {
		if got := splitWindowsCommandLine(c.in); !reflect.DeepEqual(got, c.want) {
			t.Fatalf("splitWindowsCommandLine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
