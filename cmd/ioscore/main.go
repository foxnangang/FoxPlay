//go:build ios

// The CA store an app may read on iOS varies by sandbox: Go's HTTPS clients
// verify against the bundled roots when the system ones fail.
//go:debug x509usefallbackroots=1

// Command ioscore is libfoxplay_core.a, the iOS app's Go core: six C
// functions start, stop, suspend, resume and trim internal/core in the app's
// process. Build it with scripts/build-ios-core.sh (-buildmode=c-archive),
// which wraps it in FoxPlayCore.xcframework with the header foxplay_core.h.
package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"unsafe"

	"douyin/internal/core"

	_ "golang.org/x/crypto/x509roots/fallback" // Registers the CA bundle used by Go HTTPS clients.
)

var (
	mu      sync.Mutex
	running *core.Core
)

func infoJSON(info core.Info) string {
	b, _ := json.Marshal(info)
	return string(b)
}

// FoxPlayCoreStart starts the core once and returns its core.Info as JSON,
// in a C string the caller frees with FoxPlayCoreFreeString.
//
//export FoxPlayCoreStart
func FoxPlayCoreStart(dataDir, cacheDir, configJSON *C.char) *C.char {
	return C.CString(startCore(C.GoString(dataDir), C.GoString(cacheDir), C.GoString(configJSON)))
}

func startCore(dataDir, cacheDir, configJSON string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = infoJSON(core.Info{Error: fmt.Sprint("core panic: ", r)})
		}
	}()
	mu.Lock()
	defer mu.Unlock()
	if running != nil {
		return infoJSON(running.Info())
	}
	// A panic in any goroutine or a fatal signal kills the app's process,
	// past the recover above: the app can show this file on its next start.
	if err := os.MkdirAll(dataDir, 0o700); err == nil {
		if f, err := os.OpenFile(filepath.Join(dataDir, "crash.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
			_ = debug.SetCrashOutput(f, debug.CrashOptions{})
			f.Close() // SetCrashOutput keeps its own descriptor
			debug.SetTraceback("all")
		}
	}
	var cfg core.Config
	if strings.TrimSpace(configJSON) != "" {
		if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
			return infoJSON(core.Info{Error: "configJson: " + err.Error()})
		}
	}
	// iOS kills an app that outgrows its memory budget: the core keeps its
	// heap near 96 MiB and collects early, beside AVPlayer and the images.
	debug.SetGCPercent(25)
	debug.SetMemoryLimit(96 << 20)
	c, err := core.Start(dataDir, cacheDir, cfg)
	if err != nil {
		return infoJSON(core.Info{Error: err.Error()})
	}
	running = c
	return infoJSON(c.Info())
}

//export FoxPlayCoreStop
func FoxPlayCoreStop() {
	mu.Lock()
	defer mu.Unlock()
	if running != nil {
		running.Stop()
		running = nil
	}
}

//export FoxPlayCoreTrim
func FoxPlayCoreTrim(level C.int) {
	mu.Lock()
	c := running
	mu.Unlock()
	if c != nil {
		c.Trim(int(level))
	} else {
		debug.FreeOSMemory()
	}
}

//export FoxPlayCoreSuspend
func FoxPlayCoreSuspend() {
	mu.Lock()
	c := running
	mu.Unlock()
	if c != nil {
		c.Suspend()
	}
}

// FoxPlayCoreResume recovers the running core after iOS background suspension
// and returns its updated core.Info as JSON, in a C string the caller frees
// with FoxPlayCoreFreeString.
//
//export FoxPlayCoreResume
func FoxPlayCoreResume() *C.char {
	return C.CString(resumeCore())
}

func resumeCore() (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = infoJSON(core.Info{Error: fmt.Sprint("core panic: ", r)})
		}
	}()
	mu.Lock()
	c := running
	mu.Unlock()
	if c == nil {
		return infoJSON(core.Info{Error: "core not running"})
	}
	return infoJSON(c.Resume())
}

//export FoxPlayCoreFreeString
func FoxPlayCoreFreeString(s *C.char) {
	C.free(unsafe.Pointer(s))
}

func main() {}
