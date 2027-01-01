package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	maxBodyBytes       = 128 << 10
	maxEventsPerBatch  = 100
	maxPropsPerEvent   = 8
	maxPropValueLength = 80
)

var (
	eventNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,47}$`)
	propKeyRe   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
)

type server struct {
	db  *store
	cfg config
}

type batch struct {
	V        int     `json:"v"`
	Install  string  `json:"install"`
	Session  string  `json:"session"`
	App      string  `json:"app"`
	Platform string  `json:"platform"`
	Arch     string  `json:"arch"`
	OS       string  `json:"os"`
	Locale   string  `json:"locale"`
	Channel  string  `json:"channel"`
	Events   []event `json:"events"`
}

type event struct {
	E string            `json:"e"`
	T int64             `json:"t"`
	P map[string]string `json:"p,omitempty"`
}

func parseBatch(raw []byte) (batch, error) {
	var b batch
	if err := json.Unmarshal(raw, &b); err != nil {
		return b, errors.New("bad json")
	}
	b.Install = clip(b.Install, 80)
	b.Session = clip(b.Session, 80)
	b.App = clip(b.App, 32)
	b.Platform = clip(b.Platform, 24)
	b.Arch = clip(b.Arch, 16)
	b.OS = clip(b.OS, 16)
	b.Locale = clip(b.Locale, 16)
	b.Channel = clip(b.Channel, 16)
	if len(b.Install) < 8 {
		return b, errors.New("missing install")
	}
	if b.Session == "" {
		b.Session = b.Install
	}
	if b.V != 0 && b.V != 1 {
		return b, errors.New("unsupported version")
	}
	if len(b.Events) == 0 || len(b.Events) > maxEventsPerBatch {
		return b, errors.New("bad event count")
	}
	now := time.Now().Unix()
	clean := b.Events[:0]
	for _, ev := range b.Events {
		if !eventNameRe.MatchString(ev.E) {
			continue
		}
		if ev.T <= 0 || ev.T > now+7*86400 || ev.T < now-14*86400 {
			ev.T = now
		}
		if len(ev.P) > 0 {
			p := make(map[string]string, len(ev.P))
			for k, v := range ev.P {
				if !propKeyRe.MatchString(k) || v == "" {
					continue
				}
				p[k] = clip(v, maxPropValueLength)
				if len(p) >= maxPropsPerEvent {
					break
				}
			}
			ev.P = p
		}
		clean = append(clean, ev)
	}
	b.Events = clean
	if len(b.Events) == 0 {
		return b, errors.New("no valid events")
	}
	return b, nil
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[:n]
	}
	return s
}

func hashID(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// store wraps the PostgreSQL database.
type store struct {
	db *sql.DB
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS installs (
	install_hash  text PRIMARY KEY,
	first_seen    timestamptz NOT NULL DEFAULT now(),
	last_seen     timestamptz NOT NULL DEFAULT now(),
	first_version text NOT NULL DEFAULT '',
	platform      text NOT NULL DEFAULT '',
	arch          text NOT NULL DEFAULT '',
	os            text NOT NULL DEFAULT '',
	locale        text NOT NULL DEFAULT '',
	channel       text NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS events (
	id           bigserial PRIMARY KEY,
	ts           timestamptz NOT NULL,
	install_hash text NOT NULL,
	session_hash text NOT NULL,
	event        text NOT NULL,
	props        jsonb NOT NULL DEFAULT '{}'::jsonb,
	app_version  text NOT NULL DEFAULT '',
	platform     text NOT NULL DEFAULT '',
	arch         text NOT NULL DEFAULT '',
	os           text NOT NULL DEFAULT '',
	locale       text NOT NULL DEFAULT '',
	channel      text NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS events_ts_idx ON events (ts);
CREATE INDEX IF NOT EXISTS events_event_ts_idx ON events (event, ts);
CREATE INDEX IF NOT EXISTS events_install_ts_idx ON events (install_hash, ts);
`

func initSchema(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, schemaSQL)
	return err
}

func deleteExpired(ctx context.Context, db *sql.DB, days int) (int64, error) {
	res, err := db.ExecContext(ctx, `DELETE FROM events WHERE ts < now() - make_interval(days => $1)`, days)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *store) ingest(ctx context.Context, b batch) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	installHash := hashID("install:" + b.Install)
	sessionHash := hashID("session:" + b.Session)
	var maxT int64
	for _, ev := range b.Events {
		if ev.T > maxT {
			maxT = ev.T
		}
	}
	firstTS := time.Unix(maxT, 0)
	if _, err := tx.ExecContext(ctx, `
INSERT INTO installs (install_hash, first_seen, last_seen, first_version, platform, arch, os, locale, channel)
VALUES ($1, $2, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (install_hash) DO UPDATE
SET last_seen = GREATEST(installs.last_seen, EXCLUDED.last_seen)`,
		installHash, firstTS, b.App, b.Platform, b.Arch, b.OS, b.Locale, b.Channel); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO events (ts, install_hash, session_hash, event, props, app_version, platform, arch, os, locale, channel)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, ev := range b.Events {
		props, _ := json.Marshal(ev.P)
		if len(ev.P) == 0 {
			props = []byte("{}")
		}
		if _, err := stmt.ExecContext(ctx, time.Unix(ev.T, 0), installHash, sessionHash, ev.E,
			string(props), b.App, b.Platform, b.Arch, b.OS, b.Locale, b.Channel); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type overviewResp struct {
	Totals      overviewTotals `json:"totals"`
	Platforms   []platformRow  `json:"platforms"`
	Versions    []versionRow   `json:"versions"`
	GeneratedAt string         `json:"generated_at"`
}

type overviewTotals struct {
	Installs int64 `json:"installs"`
	Active7  int64 `json:"active_7d"`
	Active30 int64 `json:"active_30d"`
	Active90 int64 `json:"active_90d"`
	TodayNew int64 `json:"today_new"`
	TodayDAU int64 `json:"today_dau"`
}

type platformRow struct {
	Platform string `json:"platform"`
	Installs int64  `json:"installs"`
	Active30 int64  `json:"active_30d"`
}

type versionRow struct {
	Version string `json:"version"`
	Users   int64  `json:"users"`
}

func queryInt(ctx context.Context, db *sql.DB, query string, args ...any) (int64, error) {
	var n int64
	err := db.QueryRowContext(ctx, query, args...).Scan(&n)
	return n, err
}

func (s *store) overview(ctx context.Context) (overviewResp, error) {
	var out overviewResp
	var err error
	if out.Totals.Installs, err = queryInt(ctx, s.db, `SELECT count(*) FROM installs`); err != nil {
		return out, err
	}
	if out.Totals.Active7, err = queryInt(ctx, s.db, `SELECT count(*) FROM installs WHERE last_seen >= now() - interval '7 days'`); err != nil {
		return out, err
	}
	if out.Totals.Active30, err = queryInt(ctx, s.db, `SELECT count(*) FROM installs WHERE last_seen >= now() - interval '30 days'`); err != nil {
		return out, err
	}
	if out.Totals.Active90, err = queryInt(ctx, s.db, `SELECT count(*) FROM installs WHERE last_seen >= now() - interval '90 days'`); err != nil {
		return out, err
	}
	if out.Totals.TodayNew, err = queryInt(ctx, s.db, `SELECT count(*) FROM installs WHERE (first_seen AT TIME ZONE 'Asia/Shanghai')::date = (now() AT TIME ZONE 'Asia/Shanghai')::date`); err != nil {
		return out, err
	}
	if out.Totals.TodayDAU, err = queryInt(ctx, s.db, `SELECT count(DISTINCT install_hash) FROM events WHERE (ts AT TIME ZONE 'Asia/Shanghai')::date = (now() AT TIME ZONE 'Asia/Shanghai')::date`); err != nil {
		return out, err
	}

	rows, err := s.db.QueryContext(ctx, `
SELECT coalesce(platform, ''), count(*), count(*) FILTER (WHERE last_seen >= now() - interval '30 days')
FROM installs GROUP BY 1 ORDER BY 2 DESC`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var p platformRow
		if err := rows.Scan(&p.Platform, &p.Installs, &p.Active30); err != nil {
			rows.Close()
			return out, err
		}
		out.Platforms = append(out.Platforms, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	vrows, err := s.db.QueryContext(ctx, `
SELECT app_version, count(DISTINCT install_hash)
FROM events
WHERE ts >= now() - interval '30 days' AND app_version <> ''
GROUP BY 1 ORDER BY 2 DESC LIMIT 12`)
	if err != nil {
		return out, err
	}
	for vrows.Next() {
		var v versionRow
		if err := vrows.Scan(&v.Version, &v.Users); err != nil {
			vrows.Close()
			return out, err
		}
		out.Versions = append(out.Versions, v)
	}
	vrows.Close()
	if err := vrows.Err(); err != nil {
		return out, err
	}
	out.GeneratedAt = time.Now().Format(time.RFC3339)
	return out, nil
}

type dayStat struct {
	Date string `json:"date"`
	New  int64  `json:"new"`
	DAU  int64  `json:"dau"`
}

func (s *store) trend(ctx context.Context, days int) ([]dayStat, error) {
	rows, err := s.db.QueryContext(ctx, `
WITH days AS (
	SELECT generate_series(
		(now() AT TIME ZONE 'Asia/Shanghai')::date - ($1::int - 1),
		(now() AT TIME ZONE 'Asia/Shanghai')::date,
		'1 day')::date AS d
),
n AS (
	SELECT (first_seen AT TIME ZONE 'Asia/Shanghai')::date AS d, count(*) AS c
	FROM installs
	WHERE first_seen >= now() - ($1::int * interval '1 day')
	GROUP BY 1
),
a AS (
	SELECT (ts AT TIME ZONE 'Asia/Shanghai')::date AS d, count(DISTINCT install_hash) AS c
	FROM events
	WHERE ts >= now() - ($1::int * interval '1 day')
	GROUP BY 1
)
SELECT to_char(days.d, 'YYYY-MM-DD'), coalesce(n.c, 0), coalesce(a.c, 0)
FROM days
LEFT JOIN n ON n.d = days.d
LEFT JOIN a ON a.d = days.d
ORDER BY 1`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []dayStat{}
	for rows.Next() {
		var d dayStat
		if err := rows.Scan(&d.Date, &d.New, &d.DAU); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

type featuresResp struct {
	Days    int         `json:"days"`
	Events  []eventStat `json:"events"`
	Modes   []namedStat `json:"modes"`
	Plays   []namedStat `json:"plays"`
	Plugins []namedStat `json:"plugins"`
	Search  namedStat   `json:"search"`
}

type eventStat struct {
	Event   string  `json:"event"`
	Count   int64   `json:"count"`
	Users   int64   `json:"users"`
	PerUser float64 `json:"per_user"`
}

type namedStat struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
	Users int64  `json:"users"`
}

func (s *store) features(ctx context.Context, days int) (featuresResp, error) {
	out := featuresResp{Days: days, Events: []eventStat{}, Modes: []namedStat{}, Plays: []namedStat{}, Plugins: []namedStat{}}
	rows, err := s.db.QueryContext(ctx, `
SELECT event, count(*), count(DISTINCT install_hash)
FROM events
WHERE ts >= now() - make_interval(days => $1)
GROUP BY 1 ORDER BY 2 DESC`, days)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var e eventStat
		if err := rows.Scan(&e.Event, &e.Count, &e.Users); err != nil {
			rows.Close()
			return out, err
		}
		if e.Users > 0 {
			e.PerUser = float64(e.Count) / float64(e.Users)
		}
		if e.Event == "search" {
			out.Search = namedStat{Name: "search", Count: e.Count, Users: e.Users}
		}
		out.Events = append(out.Events, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	propBreakdown := func(eventName, prop string) ([]namedStat, error) {
		r, err := s.db.QueryContext(ctx, `
SELECT coalesce(props->>$3, ''), count(*), count(DISTINCT install_hash)
FROM events
WHERE event = $1 AND ts >= now() - make_interval(days => $2)
GROUP BY 1 ORDER BY 2 DESC LIMIT 30`, eventName, days, prop)
		if err != nil {
			return nil, err
		}
		defer r.Close()
		list := []namedStat{}
		for r.Next() {
			var n namedStat
			if err := r.Scan(&n.Name, &n.Count, &n.Users); err != nil {
				return nil, err
			}
			list = append(list, n)
		}
		return list, r.Err()
	}
	if out.Modes, err = propBreakdown("mode_open", "mode"); err != nil {
		return out, err
	}
	if out.Plays, err = propBreakdown("play_start", "mode"); err != nil {
		return out, err
	}
	if out.Plugins, err = propBreakdown("plugin_install", "plugin"); err != nil {
		return out, err
	}
	return out, nil
}

type cohortStat struct {
	Cohort string  `json:"cohort"`
	Size   int64   `json:"size"`
	D1     float64 `json:"d1_rate"`
	D7     float64 `json:"d7_rate"`
	New    int64   `json:"-"`
	D1N    int64   `json:"-"`
	D7N    int64   `json:"-"`
}

func (s *store) retention(ctx context.Context, days int) ([]cohortStat, error) {
	rows, err := s.db.QueryContext(ctx, `
WITH cohorts AS (
	SELECT install_hash, (first_seen AT TIME ZONE 'Asia/Shanghai')::date AS cohort
	FROM installs
	WHERE first_seen >= now() - make_interval(days => $1)
),
act AS (
	SELECT DISTINCT install_hash, (ts AT TIME ZONE 'Asia/Shanghai')::date AS d
	FROM events
	WHERE ts >= now() - make_interval(days => ($1::int + 8))
)
SELECT to_char(c.cohort, 'YYYY-MM-DD'), count(*),
	count(*) FILTER (WHERE EXISTS (SELECT 1 FROM act a WHERE a.install_hash = c.install_hash AND a.d = c.cohort + 1)),
	count(*) FILTER (WHERE EXISTS (SELECT 1 FROM act a WHERE a.install_hash = c.install_hash AND a.d = c.cohort + 7))
FROM cohorts c
GROUP BY c.cohort ORDER BY c.cohort DESC LIMIT 30`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []cohortStat{}
	for rows.Next() {
		var c cohortStat
		if err := rows.Scan(&c.Cohort, &c.Size, &c.D1N, &c.D7N); err != nil {
			return nil, err
		}
		if c.Size > 0 {
			c.D1 = float64(c.D1N) * 100 / float64(c.Size)
			c.D7 = float64(c.D7N) * 100 / float64(c.Size)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func fmtErr(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%v", err)
}
