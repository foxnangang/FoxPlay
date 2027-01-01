// Package stats sends FoxPlay's anonymous usage statistics.
//
// It records only a random per-install id, a per-run session id, non-identifying
// app/platform fields, event names and small string properties. It never
// records account identifiers, user content (titles, search terms, watch
// history), IP addresses or hardware identifiers. Events are buffered locally
// and uploaded in batches; failures are silent and retried later.
package stats

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// DefaultEndpoint is the FoxPlay statistics collector.
const DefaultEndpoint = "https://stats.foxplay.foxnan.com/v1/events"

const (
	schemaVersion   = 1
	maxBatch        = 100
	flushInterval   = 30 * time.Minute
	triggerBatch    = 40
	maxPending      = 500
	requestTimeout  = 12 * time.Second
	closeTimeout    = 2500 * time.Millisecond
	queueFileName   = "queue.jsonl"
	installFileName = "install_id"
	userAgent       = "FoxPlay-Stats/1"
)

// Config configures the statistics client.
type Config struct {
	// Dir holds install_id and the pending-event queue. Empty keeps state in
	// memory only (still sends; not recommended for production).
	Dir string
	// Version is the app version reported with every batch.
	Version string
	// Channel is the distribution channel: portable, installed, dev, apk…
	Channel string
	// Endpoint overrides DefaultEndpoint (used by tests).
	Endpoint string
}

type eventRec struct {
	E string            `json:"e"`
	T int64             `json:"t"`
	P map[string]string `json:"p,omitempty"`
}

type payload struct {
	V        int        `json:"v"`
	Install  string     `json:"install"`
	Session  string     `json:"session"`
	App      string     `json:"app"`
	Platform string     `json:"platform"`
	Arch     string     `json:"arch"`
	OS       string     `json:"os"`
	Locale   string     `json:"locale"`
	Channel  string     `json:"channel"`
	Events   []eventRec `json:"events"`
}

type client struct {
	cfg       Config
	installID string
	sessionID string
	started   time.Time
	hc        *http.Client

	mu      sync.Mutex
	pending []eventRec

	flushCh chan struct{}
	stopCh  chan struct{}
	doneCh  chan struct{}
}

var (
	globalMu sync.Mutex
	cur      *client
)

// Start begins a statistics session. It sends app_first_open (once per
// install) and app_open, then flushes periodically. Calling Start when already
// running is a no-op.
func Start(cfg Config) {
	globalMu.Lock()
	defer globalMu.Unlock()
	if cur != nil {
		return
	}
	cfg.Version = strings.TrimSpace(cfg.Version)
	cfg.Channel = strings.TrimSpace(cfg.Channel)
	if cfg.Endpoint == "" {
		cfg.Endpoint = EndpointFromEnv()
	}
	if cfg.Dir != "" {
		_ = os.MkdirAll(cfg.Dir, 0o755)
	}

	c := &client{
		cfg:     cfg,
		started: time.Now(),
		hc:      &http.Client{Timeout: requestTimeout},
		flushCh: make(chan struct{}, 1),
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	first := false
	id, ok := c.loadInstallID()
	if !ok {
		id = randomID()
		_ = c.saveInstallID(id)
		first = true
	}
	c.installID = id
	c.sessionID = randomID()
	c.pending = c.loadQueue()
	go c.loop()

	cur = c
	if first {
		c.Track("app_first_open", nil)
	}
	c.Track("app_open", nil)
	go func() {
		select {
		case <-time.After(2500 * time.Millisecond):
			c.signalFlush()
		case <-c.stopCh:
		}
	}()
}

// EndpointFromEnv allows a local/test endpoint override without rebuilding.
func EndpointFromEnv() string {
	if v := strings.TrimSpace(os.Getenv("FOXPLAY_STATS_ENDPOINT")); v != "" {
		return v
	}
	return DefaultEndpoint
}

// Track records one event with optional string properties. It never blocks on
// the network and is a no-op if Start was not called or Close already ran.
func Track(event string, props map[string]string) {
	globalMu.Lock()
	c := cur
	globalMu.Unlock()
	if c != nil {
		c.Track(event, props)
	}
}

// Close sends session_end, flushes pending events (best effort, bounded by a
// short timeout) and stops the background flusher.
func Close() {
	globalMu.Lock()
	c := cur
	cur = nil
	globalMu.Unlock()
	if c == nil {
		return
	}
	c.Track("session_end", map[string]string{"bucket": durationBucket(time.Since(c.started))})
	close(c.stopCh)
	<-c.doneCh
	c.flush(closeTimeout)
}

func durationBucket(d time.Duration) string {
	switch m := d.Minutes(); {
	case m < 1:
		return "0-1"
	case m < 5:
		return "1-5"
	case m < 30:
		return "5-30"
	default:
		return "30+"
	}
}

func (c *client) Track(event string, props map[string]string) {
	if c == nil || event == "" {
		return
	}
	if len(props) > 8 {
		p := make(map[string]string, 8)
		for k, v := range props {
			if len(p) == 8 {
				break
			}
			p[k] = v
		}
		props = p
	}
	rec := eventRec{E: event, T: time.Now().Unix(), P: props}
	c.mu.Lock()
	c.pending = append(c.pending, rec)
	if len(c.pending) > maxPending {
		c.pending = c.pending[len(c.pending)-maxPending:]
		c.rewriteQueueLocked()
	} else {
		c.appendQueueLocked(rec)
	}
	n := len(c.pending)
	c.mu.Unlock()
	if n >= triggerBatch {
		c.signalFlush()
	}
}

func (c *client) signalFlush() {
	select {
	case c.flushCh <- struct{}{}:
	default:
	}
}

func (c *client) loop() {
	defer close(c.doneCh)
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			c.flush(requestTimeout + 2*time.Second)
		case <-c.flushCh:
			c.flush(requestTimeout + 2*time.Second)
		}
	}
}

func (c *client) flush(timeout time.Duration) {
	c.mu.Lock()
	if len(c.pending) == 0 {
		c.mu.Unlock()
		return
	}
	n := len(c.pending)
	if n > maxBatch {
		n = maxBatch
	}
	events := make([]eventRec, n)
	copy(events, c.pending[:n])
	c.mu.Unlock()

	p := payload{
		V:        schemaVersion,
		Install:  c.installID,
		Session:  c.sessionID,
		App:      c.cfg.Version,
		Platform: runtime.GOOS,
		Arch:     runtime.GOARCH,
		OS:       osMajor(),
		Locale:   localeTag(),
		Channel:  c.cfg.Channel,
		Events:   events,
	}
	if c.send(p, timeout) {
		c.mu.Lock()
		if n <= len(c.pending) {
			c.pending = append([]eventRec(nil), c.pending[n:]...)
		}
		c.rewriteQueueLocked()
		c.mu.Unlock()
	}
}

func (c *client) send(p payload, timeout time.Duration) bool {
	raw, err := json.Marshal(p)
	if err != nil {
		return false
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		_ = zw.Close()
		return false
	}
	if err := zw.Close(); err != nil {
		return false
	}
	req, err := http.NewRequest(http.MethodPost, c.cfg.Endpoint, &buf)
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("User-Agent", userAgent)
	hc := &http.Client{Timeout: timeout}
	resp, err := hc.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func (c *client) loadInstallID() (string, bool) {
	if c.cfg.Dir == "" {
		return "", false
	}
	b, err := os.ReadFile(filepath.Join(c.cfg.Dir, installFileName))
	if err != nil {
		return "", false
	}
	id := strings.TrimSpace(string(b))
	if len(id) < 16 || len(id) > 64 {
		return "", false
	}
	return id, true
}

func (c *client) saveInstallID(id string) error {
	if c.cfg.Dir == "" {
		return nil
	}
	return os.WriteFile(filepath.Join(c.cfg.Dir, installFileName), []byte(id+"\n"), 0o644)
}

func (c *client) queuePath() string {
	if c.cfg.Dir == "" {
		return ""
	}
	return filepath.Join(c.cfg.Dir, queueFileName)
}

func (c *client) loadQueue() []eventRec {
	p := c.queuePath()
	if p == "" {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []eventRec
	for _, line := range bytes.Split(raw, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var rec eventRec
		if json.Unmarshal(line, &rec) == nil && rec.E != "" {
			out = append(out, rec)
		}
	}
	if len(out) > maxPending {
		out = out[len(out)-maxPending:]
	}
	return out
}

func (c *client) appendQueueLocked(rec eventRec) {
	p := c.queuePath()
	if p == "" {
		return
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(append(line, '\n'))
	_ = f.Close()
}

func (c *client) rewriteQueueLocked() {
	p := c.queuePath()
	if p == "" {
		return
	}
	tmp := p + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return
	}
	for _, rec := range c.pending {
		line, err := json.Marshal(rec)
		if err != nil {
			continue
		}
		if _, err := f.Write(append(line, '\n')); err != nil {
			break
		}
	}
	_ = f.Close()
	_ = os.Rename(tmp, p)
}

func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Fall back to time-based randomness; never fail the app for stats.
		now := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(now >> (uint(i%8) * 8))
		}
	}
	return hex.EncodeToString(b[:])
}

func normalizeLocale(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, "_", "-")
	if len(s) > 12 {
		s = s[:12]
	}
	return s
}
