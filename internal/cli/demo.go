package cli

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"statio/internal/config"
	invented "statio/internal/demo"
	"statio/internal/store"
)

// Variables only the demo reads. See docs/demo.md and demo/compose.yml.
const (
	// DemoAtEnv is a moment, as 2026-03-14T15:00:00Z, that stills the demo there.
	DemoAtEnv = "STATIO_DEMO_AT"
	// DemoKeyEnv is the sample site's key, which the site is given too.
	DemoKeyEnv = "STATIO_DEMO_KEY"
	// DemoSiteEnv is where the stand-in for visitors finds the sample site, as http://site:8081.
	DemoSiteEnv = "STATIO_DEMO_SITE"
	// DemoSiteURLEnv is the sample site's public origin, which its events' links start with.
	DemoSiteURLEnv = "STATIO_DEMO_SITE_URL"
)

// demo runs the server over an invented past. See docs/demo.md.
func demo() error {
	cfg, err := demoConfig()
	if err != nil {
		return err
	}
	return Serve(func(ctx context.Context, p *Prepared) error {
		d := invented.New(cfg, p.Log)
		clock := d.Clock()
		p.Store.SetClock(clock)
		p.Networks.SetClock(clock)
		if err := d.Seed(ctx, p.Store); err != nil {
			return fmt.Errorf("inventing the demo's past: %w", err)
		}
		countries, err := d.Countries()
		if err != nil {
			return err
		}
		p.Countries = countries
		// The demo's own file, which credits nobody.
		p.Config.GeoIP = config.GeoIPFile
		p.Networks.SetResolver(d.Network)
		switch {
		case !cfg.At.IsZero():
			p.Log.Info("the demo is stilled", "at", cfg.At.Format(time.RFC3339))
		case cfg.Site == "":
			p.Log.Info("nobody browses the sample site: " + DemoSiteEnv + " is unset")
		default:
			p.Background = append(p.Background, d.Visit)
		}
		if cfg.Key == "" {
			p.Log.Warn(DemoKeyEnv + " is unset, so the sample site has no key to send events with")
		}
		return nil
	})
}

func demoConfig() (invented.Config, error) {
	cfg := invented.Config{
		Key:     strings.TrimSpace(os.Getenv(DemoKeyEnv)),
		Site:    strings.TrimSuffix(strings.TrimSpace(os.Getenv(DemoSiteEnv)), "/"),
		SiteURL: strings.TrimSuffix(strings.TrimSpace(os.Getenv(DemoSiteURLEnv)), "/"),
	}
	if raw := strings.TrimSpace(os.Getenv(DemoAtEnv)); raw != "" {
		at, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return cfg, fmt.Errorf("%s: %q is not a moment, as 2026-03-14T15:00:00Z", DemoAtEnv, raw)
		}
		cfg.At = at
	}
	if cfg.Key != "" && !store.IsKey(cfg.Key) {
		return cfg, fmt.Errorf("%s is shaped as statio_key_, 12 hex characters, _, and a secret", DemoKeyEnv)
	}
	for name, v := range map[string]string{DemoSiteEnv: cfg.Site, DemoSiteURLEnv: cfg.SiteURL} {
		if v == "" {
			continue
		}
		if u, err := url.Parse(v); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return cfg, fmt.Errorf("%s: %q is not an http:// or https:// address", name, v)
		}
	}
	if cfg.SiteURL == "" {
		cfg.SiteURL = "http://site.localhost:8081"
	}
	return cfg, nil
}
