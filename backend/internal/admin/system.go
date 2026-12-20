package admin

import (
	"context"
	"encoding/json"
	"os"
	"runtime"
	"runtime/debug"
	"time"
)

// Ops sampler cadence and retention (§5.4); the server's housekeeping runs it whether or not the admin is on.
const (
	SampleInterval  = 5 * time.Minute
	SampleRetention = 400 * 24 * time.Hour
)

// BuildInfo is the build block.
type BuildInfo struct {
	GoVersion   string  `json:"go_version"`
	VCSRevision *string `json:"vcs_revision"`
	VCSTime     *string `json:"vcs_time"`
	VCSModified *bool   `json:"vcs_modified"`
}

// ProcessInfo is the process block.
type ProcessInfo struct {
	StartedAt      string `json:"started_at"`
	UptimeSeconds  int64  `json:"uptime_seconds"`
	Goroutines     int    `json:"goroutines"`
	HeapAllocBytes uint64 `json:"heap_alloc_bytes"`
	SysBytes       uint64 `json:"sys_bytes"`
	GCCycles       uint32 `json:"gc_cycles"`
	NumCPU         int    `json:"num_cpu"`
}

// DatabaseInfo is the database block.
type DatabaseInfo struct {
	Driver     string           `json:"driver"`
	PingMS     float64          `json:"ping_ms"`
	SizeBytes  *int64           `json:"size_bytes"`
	Migrations []string         `json:"migrations"`
	Tables     map[string]int64 `json:"tables"`
}

// Connections is the realtime block.
type Connections struct {
	Connections int `json:"connections"`
}

// RoomCounts is the rooms block.
type RoomCounts struct {
	Open    int `json:"open"`
	Playing int `json:"playing"`
}

// SamplerInfo is the sampler block.
type SamplerInfo struct {
	IntervalSeconds int     `json:"interval_seconds"`
	RetentionDays   int     `json:"retention_days"`
	LastSampleAt    *string `json:"last_sample_at"`
}

// APKInfo says whether an APK is configured and its version.
type APKInfo struct {
	Configured  bool    `json:"configured"`
	VersionName *string `json:"version_name"`
}

// TimersInfo are the game clocks.
type TimersInfo struct {
	TurnSeconds        int64 `json:"turn_seconds"`
	SetupSeconds       int64 `json:"setup_seconds"`
	DiscardSeconds     int64 `json:"discard_seconds"`
	RobberSeconds      int64 `json:"robber_seconds"`
	TradeSeconds       int64 `json:"trade_seconds"`
	TurnHardCapSeconds int64 `json:"turn_hard_cap_seconds"`
	AnimGraceMS        int64 `json:"anim_grace_ms"`
	BotDelayMS         int64 `json:"bot_delay_ms"`
	BotDeadlineMS      int64 `json:"bot_deadline_ms"`
}

// ConfigInfo is the effective configuration, redacted: no DSN, database path, password, hash, client id or token.
type ConfigInfo struct {
	Env                     string     `json:"env"`
	HTTPAddr                string     `json:"http_addr"`
	AdminAddr               string     `json:"admin_addr"`
	DBDriver                string     `json:"db_driver"`
	DBMaxConns              int        `json:"db_max_conns"`
	GoogleLoginEnabled      bool       `json:"google_login_enabled"`
	OIDCClientIDCount       int        `json:"oidc_client_id_count"`
	DevLogin                bool       `json:"dev_login"`
	SessionTTLSeconds       int64      `json:"session_ttl_seconds"`
	LogLevel                string     `json:"log_level"`
	WebDirSet               bool       `json:"web_dir_set"`
	APK                     APKInfo    `json:"apk"`
	Timers                  TimersInfo `json:"timers"`
	TrustedProxies          []string   `json:"trusted_proxies"`
	AdminAllowedCIDRs       []string   `json:"admin_allowed_cidrs"`
	AdminSessionTTLSeconds  int64      `json:"admin_session_ttl_seconds"`
	AdminIdleTimeoutSeconds int64      `json:"admin_idle_timeout_seconds"`
}

// System is AdminSystem.
type System struct {
	GeneratedAt string       `json:"generated_at"`
	Build       BuildInfo    `json:"build"`
	Process     ProcessInfo  `json:"process"`
	Database    DatabaseInfo `json:"database"`
	Realtime    Connections  `json:"realtime"`
	Rooms       RoomCounts   `json:"rooms"`
	Sampler     SamplerInfo  `json:"sampler"`
	Config      ConfigInfo   `json:"config"`
}

// System is the system page (§7.6), cached 15 s.
func (s *Service) System(ctx context.Context) (System, error) {
	v, _, err := cached(s, "system", systemTTL, func() (System, error) { return s.system(ctx) })
	return v, err
}

func (s *Service) system(ctx context.Context) (System, error) {
	now := s.now()
	out := System{GeneratedAt: stamp(now), Build: buildInfo(), Process: s.process(now),
		Realtime: Connections{Connections: s.hub.Count()}, Config: s.configInfo(),
		Sampler: SamplerInfo{IntervalSeconds: int(SampleInterval / time.Second),
			RetentionDays: int(SampleRetention / (24 * time.Hour))}}
	c := s.rooms.AdminCounts(ctx)
	out.Rooms = RoomCounts{Open: c.Open, Playing: c.Playing}
	db := DatabaseInfo{Driver: s.st.Driver(), PingMS: max(0, s.pingMS(ctx))}
	var err error
	if db.SizeBytes, err = s.an.SizeBytes(ctx); err != nil {
		return System{}, err
	}
	if db.Migrations, err = s.an.Migrations(ctx); err != nil {
		return System{}, err
	}
	if db.Tables, err = s.an.TableCounts(ctx); err != nil {
		return System{}, err
	}
	out.Database = db
	last, err := s.an.LastSample(ctx)
	if err != nil {
		return System{}, err
	}
	out.Sampler.LastSampleAt = optStamp(last)
	return out, nil
}

func buildInfo() BuildInfo {
	b := BuildInfo{GoVersion: runtime.Version()}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return b
	}
	for _, st := range info.Settings {
		v := st.Value
		switch st.Key {
		case "vcs.revision":
			b.VCSRevision = &v
		case "vcs.time":
			b.VCSTime = &v
		case "vcs.modified":
			m := v == "true"
			b.VCSModified = &m
		}
	}
	return b
}

func (s *Service) process(now time.Time) ProcessInfo {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ProcessInfo{StartedAt: stamp(s.started), UptimeSeconds: int64(now.Sub(s.started) / time.Second),
		Goroutines: runtime.NumGoroutine(), HeapAllocBytes: ms.HeapAlloc, SysBytes: ms.Sys, GCCycles: ms.NumGC,
		NumCPU: runtime.NumCPU()}
}

func seconds(d time.Duration) int64 { return int64(d / time.Second) }

func millis(d time.Duration) int64 { return int64(d / time.Millisecond) }

func (s *Service) configInfo() ConfigInfo {
	c := s.cfg
	t := c.Timers
	out := ConfigInfo{Env: c.Env, HTTPAddr: c.HTTPAddr, AdminAddr: c.Admin.Addr, DBDriver: s.st.Driver(),
		DBMaxConns: c.DBMaxConns, GoogleLoginEnabled: c.GoogleLoginEnabled(), OIDCClientIDCount: len(c.OIDCClientIDs),
		DevLogin: c.DevLogin, SessionTTLSeconds: seconds(c.SessionTTL), LogLevel: c.LogLevel,
		WebDirSet: c.WebDir != "", APK: apkInfo(c.APKPath),
		Timers: TimersInfo{TurnSeconds: seconds(t.Turn), SetupSeconds: seconds(t.Setup),
			DiscardSeconds: seconds(t.Discard), RobberSeconds: seconds(t.Robber), TradeSeconds: seconds(t.Trade),
			TurnHardCapSeconds: seconds(t.TurnHardCap), AnimGraceMS: millis(t.AnimGrace),
			BotDelayMS: millis(t.BotDelay), BotDeadlineMS: millis(t.BotDeadline)},
		TrustedProxies: []string{}, AdminAllowedCIDRs: []string{},
		AdminSessionTTLSeconds: seconds(c.Admin.SessionTTL), AdminIdleTimeoutSeconds: seconds(c.Admin.IdleTimeout)}
	for _, p := range c.TrustedProxies {
		out.TrustedProxies = append(out.TrustedProxies, p.String())
	}
	for _, p := range c.Admin.AllowedCIDRs {
		out.AdminAllowedCIDRs = append(out.AdminAllowedCIDRs, p.String())
	}
	return out
}

// apkInfo reads the version name from the APK's metadata file written by `make apk`.
func apkInfo(path string) APKInfo {
	if path == "" {
		return APKInfo{}
	}
	info := APKInfo{Configured: true}
	raw, err := os.ReadFile(path + ".json") // #nosec G304 -- operator-configured path, never from a request
	if err != nil {
		return info
	}
	var m struct {
		VersionName string `json:"version_name"`
	}
	if json.Unmarshal(raw, &m) == nil && m.VersionName != "" && len(m.VersionName) <= 32 {
		info.VersionName = &m.VersionName
	}
	return info
}
