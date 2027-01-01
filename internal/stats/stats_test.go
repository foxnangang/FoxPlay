package stats

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

type capture struct {
	mu      sync.Mutex
	batches []payload
}

func (c *capture) handler(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		var rd io.Reader = r.Body
		if r.Header.Get("Content-Encoding") == "gzip" {
			zr, err := gzip.NewReader(r.Body)
			if err != nil {
				http.Error(w, "gzip", http.StatusBadRequest)
				return
			}
			defer zr.Close()
			rd = zr
		}
		raw, _ := io.ReadAll(rd)
		var p payload
		if err := json.Unmarshal(raw, &p); err != nil {
			http.Error(w, "json", http.StatusBadRequest)
			return
		}
		c.mu.Lock()
		c.batches = append(c.batches, p)
		c.mu.Unlock()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}
}

func (c *capture) allEvents() []eventRec {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []eventRec
	for _, b := range c.batches {
		out = append(out, b.Events...)
	}
	return out
}

func (c *capture) count(name string) int {
	n := 0
	for _, e := range c.allEvents() {
		if e.E == name {
			n++
		}
	}
	return n
}

func TestStartTrackClose(t *testing.T) {
	cap := &capture{}
	srv := httptest.NewServer(cap.handler(http.StatusAccepted))
	defer srv.Close()

	Start(Config{Dir: t.TempDir(), Version: "9.9.9", Channel: "test", Endpoint: srv.URL})
	Track("play_start", map[string]string{"mode": "douyin"})
	Close()

	evs := cap.allEvents()
	if len(evs) == 0 {
		t.Fatal("no events uploaded")
	}
	if cap.count("app_first_open") != 1 || cap.count("app_open") != 1 {
		t.Fatalf("lifecycle events = %v, want app_first_open and app_open once", evs)
	}
	if cap.count("play_start") != 1 {
		t.Fatalf("play_start missing: %v", evs)
	}
	if cap.count("session_end") != 1 {
		t.Fatalf("session_end missing: %v", evs)
	}
	b := cap.batches[0]
	if b.Install == "" || len(b.Install) != 32 || b.Session == "" || b.Session == b.Install {
		t.Fatalf("bad ids: install=%q session=%q", b.Install, b.Session)
	}
	if b.V != schemaVersion || b.App != "9.9.9" || b.Channel != "test" || b.Platform == "" {
		t.Fatalf("bad common fields: %+v", b)
	}
	var propFound bool
	for _, e := range evs {
		if e.E == "play_start" && e.P["mode"] == "douyin" {
			propFound = true
		}
	}
	if !propFound {
		t.Fatalf("play_start props lost: %v", evs)
	}
}

func TestInstallIDPersistsAndFirstOpenOnce(t *testing.T) {
	dir := t.TempDir()
	cap := &capture{}
	srv := httptest.NewServer(cap.handler(http.StatusAccepted))
	defer srv.Close()

	Start(Config{Dir: dir, Version: "1.0.0", Endpoint: srv.URL})
	Close()
	if cap.count("app_first_open") != 1 {
		t.Fatalf("first run want one app_first_open, got %v", cap.allEvents())
	}
	firstID := cap.batches[0].Install

	cap.mu.Lock()
	cap.batches = nil
	cap.mu.Unlock()

	Start(Config{Dir: dir, Version: "1.0.0", Endpoint: srv.URL})
	Close()
	if cap.count("app_first_open") != 0 {
		t.Fatalf("second run must not send app_first_open: %v", cap.allEvents())
	}
	if cap.count("app_open") != 1 {
		t.Fatalf("second run want app_open: %v", cap.allEvents())
	}
	if got := cap.batches[0].Install; got != firstID {
		t.Fatalf("install id changed: %q -> %q", firstID, got)
	}
}

func TestQueueRetriesNextRun(t *testing.T) {
	dir := t.TempDir()
	bad := &capture{}
	badSrv := httptest.NewServer(bad.handler(http.StatusServiceUnavailable))
	defer badSrv.Close()

	Start(Config{Dir: dir, Version: "1.0.0", Endpoint: badSrv.URL})
	Track("queued_event", map[string]string{"k": "v"})
	Close()
	if bad.count("queued_event") == 0 {
		t.Log("event may still be pending; verifying next run delivers it")
	}

	good := &capture{}
	goodSrv := httptest.NewServer(good.handler(http.StatusAccepted))
	defer goodSrv.Close()
	Start(Config{Dir: dir, Version: "1.0.0", Endpoint: goodSrv.URL})
	Close()
	if good.count("queued_event") != 1 {
		t.Fatalf("queued event not retried on next run: %v", good.allEvents())
	}
}

func TestTrackWithoutStart(t *testing.T) {
	GetGlobal := func() *client {
		globalMu.Lock()
		defer globalMu.Unlock()
		return cur
	}
	if GetGlobal() != nil {
		t.Fatal("client already running")
	}
	Track("ignored", nil)
	Close()
}
