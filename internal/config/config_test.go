package config

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(t *testing.T, kv map[string]string) {
	t.Helper()
	for _, k := range []string{PublicURLEnv, DataDirEnv, LogLevelEnv, GeoIPEnv, BackupURLEnv, TrustedProxiesEnv} {
		t.Setenv(k, kv[k])
	}
}

func TestAContainerWithoutThePublicURLRefusesToStart(t *testing.T) {
	env(t, nil)
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), PublicURLEnv) {
		t.Fatalf("err %v", err)
	}
}

func TestThePublicURLIsASchemeAndAHost(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://Statio.Example.com/": true, "http://localhost:8080": true,
		"statio.example.com": false, "https://statio.example.com/stats": false, "https://x.com/?a=1": false,
	} {
		env(t, map[string]string{PublicURLEnv: raw})
		cfg, err := Load()
		if (err == nil) != ok {
			t.Errorf("%q: %v", raw, err)
		}
		if err == nil && strings.ToLower(cfg.PublicURL.String()) != cfg.PublicURL.String() {
			t.Errorf("%q not lowercased: %s", raw, cfg.PublicURL)
		}
	}
}

func TestCountriesComeFromDBIPAFileOrNowhere(t *testing.T) {
	file := filepath.Join(t.TempDir(), "countries.mmdb")
	os.WriteFile(file, []byte("x"), 0o600)
	for raw, want := range map[string]string{"": GeoIPDBIP, "dbip": GeoIPDBIP, "OFF": GeoIPOff, file: GeoIPFile} {
		env(t, map[string]string{PublicURLEnv: "https://statio.example.com", GeoIPEnv: raw})
		cfg, err := Load()
		if err != nil || cfg.GeoIP != want {
			t.Errorf("%q: %v %v", raw, cfg, err)
		}
	}
	for _, raw := range []string{"maxmind", "relative.mmdb", "/no/such/file.mmdb"} {
		env(t, map[string]string{PublicURLEnv: "https://statio.example.com", GeoIPEnv: raw})
		if _, err := Load(); err == nil {
			t.Errorf("%q was taken", raw)
		}
	}
}

func TestTrustedProxiesArePrivateUnlessSaidOtherwise(t *testing.T) {
	env(t, map[string]string{PublicURLEnv: "https://statio.example.com"})
	cfg, err := Load()
	if err != nil || !cfg.TrustedProxies.Trusts(netip.MustParseAddr("172.18.0.2")) || cfg.TrustedProxies.Trusts(netip.MustParseAddr("203.0.113.9")) {
		t.Fatalf("%v %v", cfg, err)
	}
	if p, err := ParseProxies("none"); err != nil || len(p) != 0 {
		t.Fatalf("none: %v %v", p, err)
	}
	if _, err := ParseProxies("none private"); err == nil {
		t.Fatal("none went with others")
	}
}
