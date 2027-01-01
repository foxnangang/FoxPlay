// Command foxplay-statsd is FoxPlay's self-hosted anonymous usage statistics
// collector and dashboard.
//
// Public:  POST /v1/events  (batched JSON, optional gzip)
//          GET  /healthz
// Admin:   GET  /            (dashboard, HTTP basic auth)
//          GET  /api/overview, /api/trend, /api/features, /api/retention
//
// It stores no IP addresses, no account identifiers and no user content: only
// a hashed random install id, event names, timestamps and non-identifying
// app/platform/version fields. Raw events are deleted after RetentionDays.
package main

import (
	"compress/gzip"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/lib/pq"
)

//go:embed web/index.html
var webFS embed.FS

type config struct {
	Listen        string `json:"listen"`
	DatabaseURL   string `json:"database_url"`
	AdminUser     string `json:"admin_user"`
	AdminPass     string `json:"admin_pass"`
	RetentionDays int    `json:"retention_days"`
}

func main() {
	cfgPath := flag.String("config", "", "path to config.json")
	flag.Parse()
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("foxplay-statsd: %v", err)
	}
	db, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("foxplay-statsd: open db: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	if err := db.PingContext(ctx); err != nil {
		cancel()
		log.Fatalf("foxplay-statsd: ping db: %v", err)
	}
	if err := initSchema(ctx, db); err != nil {
		cancel()
		log.Fatalf("foxplay-statsd: schema: %v", err)
	}
	cancel()

	srv := &server{db: &store{db: db}, cfg: cfg}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("/v1/events", srv.handleCollect)
	mux.Handle("/api/overview", srv.admin(http.HandlerFunc(srv.handleOverview)))
	mux.Handle("/api/trend", srv.admin(http.HandlerFunc(srv.handleTrend)))
	mux.Handle("/api/features", srv.admin(http.HandlerFunc(srv.handleFeatures)))
	mux.Handle("/api/retention", srv.admin(http.HandlerFunc(srv.handleRetention)))
	mux.Handle("/", srv.admin(http.HandlerFunc(srv.handleIndex)))

	stopRetention := make(chan struct{})
	go retentionLoop(db, cfg.RetentionDays, stopRetention)

	httpSrv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		close(stopRetention)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}()
	log.Printf("foxplay-statsd: listening on %s (retention %d days)", cfg.Listen, cfg.RetentionDays)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("foxplay-statsd: %v", err)
	}
}

func loadConfig(path string) (config, error) {
	var cfg config
	if path == "" {
		return cfg, errors.New("missing -config")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Listen == "" {
		cfg.Listen = "127.0.0.1:8098"
	}
	if cfg.DatabaseURL == "" {
		return cfg, errors.New("config.database_url is empty")
	}
	if cfg.AdminUser == "" || cfg.AdminPass == "" {
		return cfg, errors.New("config.admin_user/admin_pass required")
	}
	if cfg.RetentionDays <= 0 {
		cfg.RetentionDays = 180
	}
	return cfg, nil
}

// logRequests logs only method, path and status — never bodies or client IPs.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		if r.URL.Path != "/healthz" {
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (srv *server) admin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		u, p, ok := r.BasicAuth()
		if !ok || !constEqual(u, srv.cfg.AdminUser) || !constEqual(p, srv.cfg.AdminPass) {
			w.Header().Set("WWW-Authenticate", `Basic realm="FoxPlay Stats", charset="UTF-8"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func constEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func (srv *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	raw, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "dashboard missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(raw)
}

func (srv *server) handleCollect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body io.Reader = io.LimitReader(r.Body, maxBodyBytes+1)
	if strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip") {
		zr, err := gzip.NewReader(body)
		if err != nil {
			http.Error(w, "bad gzip", http.StatusBadRequest)
			return
		}
		defer zr.Close()
		body = io.LimitReader(zr, maxBodyBytes+1)
	}
	raw, err := io.ReadAll(body)
	if err != nil {
		http.Error(w, "read failed", http.StatusBadRequest)
		return
	}
	if len(raw) > maxBodyBytes {
		http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		return
	}
	b, err := parseBatch(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := srv.db.ingest(ctx, b); err != nil {
		log.Printf("collect: ingest failed: %v", err)
		http.Error(w, "storage failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = io.WriteString(w, `{"ok":true}`+"\n")
}

func (srv *server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	data, err := srv.db.overview(ctx)
	if err != nil {
		log.Printf("overview: %v", err)
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, data)
}

func (srv *server) handleTrend(w http.ResponseWriter, r *http.Request) {
	days := queryDays(r, 30, 7, 180)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	data, err := srv.db.trend(ctx, days)
	if err != nil {
		log.Printf("trend: %v", err)
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, data)
}

func (srv *server) handleFeatures(w http.ResponseWriter, r *http.Request) {
	days := queryDays(r, 7, 1, 180)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	data, err := srv.db.features(ctx, days)
	if err != nil {
		log.Printf("features: %v", err)
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, data)
}

func (srv *server) handleRetention(w http.ResponseWriter, r *http.Request) {
	days := queryDays(r, 30, 7, 180)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	data, err := srv.db.retention(ctx, days)
	if err != nil {
		log.Printf("retention: %v", err)
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, data)
}

func queryDays(r *http.Request, def, min, max int) int {
	v := def
	if s := r.URL.Query().Get("days"); s != "" {
		if n, err := fmt.Sscanf(s, "%d", &v); n != 1 || err != nil {
			v = def
		}
	}
	if v < min {
		v = min
	}
	if v > max {
		v = max
	}
	return v
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func retentionLoop(db *sql.DB, days int, stop <-chan struct{}) {
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		n, err := deleteExpired(ctx, db, days)
		if err != nil {
			log.Printf("retention: %v", err)
			return
		}
		if n > 0 {
			log.Printf("retention: deleted %d events older than %d days", n, days)
		}
	}
	run()
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			run()
		}
	}
}
