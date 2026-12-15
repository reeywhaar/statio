// Package config is the environment, parsed once. See README.md.
package config

import (
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Environment variables read by this package.
const (
	// PublicURLEnv is the address a browser opens. It decides whether the session cookie is
	// Secure and what password links and agent access links start with, and is never inferred
	// from a request, whose Host a client writes.
	PublicURLEnv = "STATIO_PUBLIC_URL"

	// DataDirEnv is where statio.db lives.
	DataDirEnv = "STATIO_DATA_DIR"

	// LogLevelEnv sets the slog level: debug, info, warn or error.
	LogLevelEnv = "STATIO_LOG_LEVEL"

	// GeoIPEnv is where countries come from: dbip, a path to an .mmdb file, or off.
	GeoIPEnv = "STATIO_GEOIP"

	// BackupURLEnv is a backio agent's POST endpoint, the whole address rather than a host: the
	// path is the agent's to choose. Unset, nothing is backed up.
	BackupURLEnv = "STATIO_BACKUP_URL"

	// TrustedProxiesEnv is whose X-Forwarded-For is believed: addresses and ranges, "private"
	// for the private and loopback ranges, or "none". Unset, "private".
	TrustedProxiesEnv = "STATIO_TRUSTED_PROXIES"
)

// Defaults for everything that has one.
const DefaultDataDir = "/data"

// Where countries come from.
const (
	GeoIPDBIP = "dbip"
	GeoIPFile = "file"
	GeoIPOff  = "off"
)

// Config is everything the process was told at startup.
type Config struct {
	// PublicURL is normalized: lowercased, no trailing slash, no path, query or fragment.
	PublicURL *url.URL

	DataDir  string
	LogLevel slog.Level

	// Secure is PublicURL being https, derived once rather than at each Set-Cookie.
	Secure bool

	// GeoIP is GeoIPDBIP, GeoIPFile or GeoIPOff; GeoIPPath is the file's, for GeoIPFile.
	GeoIP     string
	GeoIPPath string

	// BackupURL is where an archive of the database is posted, or empty for no backups at all.
	BackupURL string

	// TrustedProxies are the peers whose X-Forwarded-For says who the caller is. Empty, nobody's.
	TrustedProxies Proxies
}

// Proxies are the addresses a request may come through and still name its caller.
type Proxies []netip.Prefix

// Trusts reports whether addr is one of them.
func (p Proxies) Trusts(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, prefix := range p {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// private is what "private" stands for: where a proxy on the same host or Docker network
// connects from.
var private = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7", "127.0.0.0/8", "::1/128"}

// ParseProxies reads a list of addresses, ranges, "private" and "none", split by commas or spaces.
func ParseProxies(raw string) (Proxies, error) {
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	var out Proxies
	for _, f := range fields {
		switch {
		case f == "none":
			if len(fields) > 1 {
				return nil, fmt.Errorf("%s: \"none\" goes alone, not with %q", TrustedProxiesEnv, raw)
			}
			return Proxies{}, nil
		case f == "private":
			for _, r := range private {
				out = append(out, netip.MustParsePrefix(r))
			}
		case strings.Contains(f, "/"):
			prefix, err := netip.ParsePrefix(f)
			if err != nil {
				return nil, fmt.Errorf("%s: %q is not a range", TrustedProxiesEnv, f)
			}
			out = append(out, prefix.Masked())
		default:
			addr, err := netip.ParseAddr(f)
			if err != nil {
				return nil, fmt.Errorf("%s: %q is not an address, a range, \"private\" or \"none\"", TrustedProxiesEnv, f)
			}
			addr = addr.Unmap()
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	return out, nil
}

// Load reads the environment. Errors are written for somebody looking at a container that
// refused to start.
func Load() (*Config, error) {
	raw := strings.TrimSpace(os.Getenv(PublicURLEnv))
	if raw == "" {
		return nil, fmt.Errorf("%s is required: set it to the address you open in a browser, e.g. https://statio.example.com", PublicURLEnv)
	}
	public, err := parsePublicURL(raw)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		PublicURL: public,
		DataDir:   DefaultDataDir,
		LogLevel:  slog.LevelInfo,
		Secure:    public.Scheme == "https",
		GeoIP:     GeoIPDBIP,
		BackupURL: strings.TrimSpace(os.Getenv(BackupURLEnv)),
	}
	if dir := strings.TrimSpace(os.Getenv(DataDirEnv)); dir != "" {
		cfg.DataDir = dir
	}
	if cfg.BackupURL != "" {
		u, err := url.Parse(cfg.BackupURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("%s: %q is not an http:// or https:// address, as a backio agent's http://backup:8080/backup", BackupURLEnv, cfg.BackupURL)
		}
	}

	switch geo := strings.TrimSpace(os.Getenv(GeoIPEnv)); {
	case geo == "" || strings.EqualFold(geo, GeoIPDBIP):
	case strings.EqualFold(geo, GeoIPOff):
		cfg.GeoIP = GeoIPOff
	case filepath.IsAbs(geo):
		info, err := os.Stat(geo)
		if err != nil {
			return nil, fmt.Errorf("%s: %s cannot be read: %w", GeoIPEnv, geo, err)
		}
		if info.IsDir() {
			return nil, fmt.Errorf("%s: %s is a directory, and it should be an .mmdb country database", GeoIPEnv, geo)
		}
		cfg.GeoIP, cfg.GeoIPPath = GeoIPFile, geo
	default:
		return nil, fmt.Errorf("%s: %q is not dbip, off, or the absolute path of an .mmdb country database", GeoIPEnv, geo)
	}

	proxies := strings.TrimSpace(os.Getenv(TrustedProxiesEnv))
	if proxies == "" {
		proxies = "private"
	}
	if cfg.TrustedProxies, err = ParseProxies(proxies); err != nil {
		return nil, err
	}

	// A startup error rather than a fall back to info: a level that quietly works is one
	// nobody finds until the log lacks what they came for.
	if v := strings.TrimSpace(os.Getenv(LogLevelEnv)); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(strings.ToLower(v))); err != nil {
			return nil, fmt.Errorf("%s: %q is not a level (debug, info, warn, error)", LogLevelEnv, v)
		}
	}
	return cfg, nil
}

// parsePublicURL validates and normalizes.
//
// A trailing slash is trimmed: it is the commonest way to write one down. A path is refused —
// this serves from the root, and a prefix would produce links that half work.
func parsePublicURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %q is not a URL: %w", PublicURLEnv, raw, err)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("%s: %q needs an http:// or https:// scheme", PublicURLEnv, raw)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("%s: %q names no host", PublicURLEnv, raw)
	}
	u.Host = strings.ToLower(u.Host)
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%s: %q should be a scheme and a host, with no query or fragment", PublicURLEnv, raw)
	}
	if p := strings.Trim(u.Path, "/"); p != "" {
		return nil, fmt.Errorf("%s: %q has a path in it, and this serves from the root", PublicURLEnv, raw)
	}
	u.Path = ""
	u.User = nil
	return u, nil
}
