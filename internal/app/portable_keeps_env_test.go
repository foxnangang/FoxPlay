package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo"

	"douyin/internal/appdirs"
)

// TestPortableKeepsProcessEnvForChildProcesses pins down that portable mode
// no longer rewrites APPDATA/LOCALAPPDATA (the default browser would inherit
// them and start with a fresh profile) and instead redirects WebView2 and
// mygo caches through their own overrides.
func TestPortableKeepsProcessEnvForChildProcesses(t *testing.T) {
	home := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(home, "AppData"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "LocalAppData"))
	t.Setenv("MYGO_WEBVIEW_BASE", "")
	t.Setenv("MYGO_CACHE_DIR", "")
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", "")

	origSet := portableSetMygoPath
	origState := portableState.Load()
	t.Cleanup(func() {
		portableSetMygoPath = origSet
		portableState.Store(origState)
	})
	portableSetMygoPath = func(mygo.PathName, string) {}

	cfg := filepath.Join(home, "data", "config")
	cache := filepath.Join(home, "data", "cache")
	state := &portablePaths{
		active:     true,
		anchorDir:  filepath.Join(home, "data"),
		dataDir:    filepath.Join(home, "data"),
		configRoot: cfg,
		cacheRoot:  cache,
		webviewDir: redirectedWebViewDir(cache),
	}
	portableState.Store(state)
	applyRedirectedPaths(cfg, cache, filepath.Join(home, "data", "userdata"), filepath.Join(home, "data", "logs"))

	if got := os.Getenv("LOCALAPPDATA"); got != filepath.Join(home, "LocalAppData") {
		t.Fatalf("LOCALAPPDATA = %q, want the user's real folder", got)
	}
	if got := os.Getenv("APPDATA"); got != filepath.Join(home, "AppData") {
		t.Fatalf("APPDATA = %q, want the user's real folder", got)
	}
	if _, set := os.LookupEnv("WEBVIEW2_USER_DATA_FOLDER"); set {
		t.Fatal("portable mode must not set WEBVIEW2_USER_DATA_FOLDER")
	}
	if runtime.GOOS == "windows" {
		if got := os.Getenv("MYGO_WEBVIEW_BASE"); got != cache {
			t.Fatalf("MYGO_WEBVIEW_BASE = %q, want %q", got, cache)
		}
		if got := os.Getenv("MYGO_CACHE_DIR"); got != cache {
			t.Fatalf("MYGO_CACHE_DIR = %q, want %q", got, cache)
		}
	}
	if got := webViewBaseDir(); got != cache {
		t.Fatalf("webViewBaseDir() = %q, want %q", got, cache)
	}
	if dir, err := appdirs.ConfigDir(); err != nil || dir != cfg {
		t.Fatalf("appdirs.ConfigDir() = %q, %v; want %q", dir, err, cfg)
	}
	if dir, err := appdirs.CacheDir(); err != nil || dir != cache {
		t.Fatalf("appdirs.CacheDir() = %q, %v; want %q", dir, err, cache)
	}
}
