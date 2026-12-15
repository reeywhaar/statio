// Package demo is statio over an invented past: users, projects and months of their events,
// written into an empty store, the two things statio asks of the world stood in for, and a
// stand-in for visitors browsing the sample site while the demo runs. See docs/demo.md.
//
// Everything else is the real statio. The past goes in through the store as events do; the
// visitors of the present go through the sample site and its key, and the real
// POST /api/v1/events. Nothing leaves the machine: the visitors' addresses are in the ranges set
// aside for documentation, and the country file and the registry are made from the same table of
// invented networks.
package demo

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"statio/internal/geo"
	"statio/internal/rdap"
	"statio/internal/store"
)

// The demo's sign-in, which the README can say.
const (
	User     = "demo"
	Password = "demodemo"
)

// Config is what the demo is told.
type Config struct {
	// At stills the demo: the past ends there, from a seed the moment gives, and the clock stops.
	// Zero, the past ends now and the demo lives.
	At time.Time
	// Key is the sample site's key, which the site is told too; "" for none.
	Key string
	// Site is where the stand-in for visitors finds the sample site, as http://site:8081; ""
	// for nobody browsing it.
	Site string
	// SiteURL is the sample site's public origin, which its events' links start with.
	SiteURL string
	// Days of the past; 0 is 90.
	Days int
}

// Demo is the invented world.
type Demo struct {
	cfg  Config
	log  *slog.Logger
	end  time.Time
	seed uint64
	// step paces the stand-in for visitors: a visit every few steps, a page every step or so.
	step time.Duration
}

// New makes the world for cfg.
func New(cfg Config, log *slog.Logger) *Demo {
	if cfg.Days == 0 {
		cfg.Days = 90
	}
	d := &Demo{cfg: cfg, log: log, step: time.Second}
	if cfg.At.IsZero() {
		d.end = time.Now().UTC()
		// The same past all day, and another tomorrow.
		d.seed = uint64(d.end.Truncate(24 * time.Hour).Unix())
	} else {
		d.end = cfg.At.UTC()
		d.seed = uint64(d.end.Unix())
	}
	return d
}

// Clock is the demo's clock: the still moment, or the time.
func (d *Demo) Clock() func() time.Time {
	if d.cfg.At.IsZero() {
		return time.Now
	}
	end := d.end
	return func() time.Time { return end }
}

// sites are demo's projects, each with the origin its links point to.
func (d *Demo) sites() []struct {
	site   *site
	origin string
} {
	return []struct {
		site   *site
		origin string
	}{
		{&harborTapes, d.cfg.SiteURL},
		{&slowKitchen, "https://slowkitchen.example"},
	}
}

// Seed fills a store that has nothing of demo's yet: the users, demo's projects with their types
// and keys, the past, and what the registry says of every address in it. A store with demo's
// projects in it is left as it is, so a restart keeps the past and the sign-ins.
func (d *Demo) Seed(ctx context.Context, st *store.Store) error {
	began := time.Now()
	// Made a week before the past begins, so the projects are older than their events.
	made := d.end.Add(-time.Duration(d.cfg.Days+7) * 24 * time.Hour)
	st.SetClock(func() time.Time { return made })
	defer st.SetClock(d.Clock())

	demo, err := st.EnsureUser(ctx, User, Password, true)
	if err != nil {
		return fmt.Errorf("making demo: %w", err)
	}
	have, err := st.Projects(ctx, demo.ID)
	if err != nil {
		return err
	}
	if len(have) > 0 {
		d.log.Info("the demo's past is there already", "projects", len(have))
		return nil
	}

	// Two more, so Users has rows: one with a project of her own, one with none.
	ines, err := st.EnsureUser(ctx, "ines", Password, false)
	if err != nil {
		return fmt.Errorf("making ines: %w", err)
	}
	if _, err := st.EnsureUser(ctx, "tomas", Password, false); err != nil {
		return fmt.Errorf("making tomas: %w", err)
	}
	if theirs, err := st.Projects(ctx, ines.ID); err != nil {
		return err
	} else if len(theirs) == 0 {
		p, err := st.CreateProject(ctx, ines.ID, "Pottery Studio", store.RetentionForever)
		if err != nil {
			return err
		}
		if _, err := st.CreateType(ctx, p, "pageview", "Views", 0); err != nil {
			return err
		}
	}

	ips := map[string]bool{}
	events := 0
	for _, s := range d.sites() {
		p, err := st.CreateProject(ctx, demo.ID, s.site.project, s.site.retention)
		if err != nil {
			return fmt.Errorf("making %s: %w", s.site.project, err)
		}
		// The account holders' names, under their ids.
		if _, err := st.UpdateProject(ctx, demo.ID, p.ID, nil, nil, &[]string{"name"}); err != nil {
			return fmt.Errorf("setting %s's badge: %w", s.site.project, err)
		}
		types := map[string]store.EventType{}
		for _, t := range s.site.types {
			if types[t[0]], err = st.CreateType(ctx, p, t[0], t[1], 0); err != nil {
				return err
			}
		}
		if s.site == &harborTapes && d.cfg.Key != "" {
			_, err = st.AddKey(ctx, p, "sample site", d.cfg.Key)
		} else {
			_, _, err = st.CreateKey(ctx, p, "production")
		}
		if err != nil {
			return fmt.Errorf("making %s's key: %w", s.site.project, err)
		}

		invented := past(d.seed, s.site, s.origin, d.end, d.cfg.Days)
		for i := range invented {
			invented[i].Type = types[invented[i].Type.Slug]
			ips[invented[i].IP] = true
		}
		// In batches, each a transaction, so one is a moment's work rather than the whole past.
		for len(invented) > 0 {
			n := min(len(invented), 2000)
			if err := st.RecordMany(ctx, p, invented[:n]); err != nil {
				return fmt.Errorf("writing %s's past: %w", s.site.project, err)
			}
			invented = invented[n:]
			events += n
		}
	}

	// What the registry says of the past's addresses is known from the start, so a page shows
	// it on its first load, as a stilled demo's screenshots need.
	fetched := d.Clock()()
	for ip := range ips {
		n, err := d.Network(ctx, netip.MustParseAddr(ip))
		if err != nil {
			continue
		}
		n.IP, n.FetchedAt = ip, fetched
		if err := st.SaveNetwork(ctx, n); err != nil {
			return err
		}
	}
	d.log.Info("the demo's past invented", "events", events, "addresses", len(ips), "days", d.cfg.Days,
		"until", d.end.Format(time.RFC3339), "took", time.Since(began).Round(time.Millisecond))
	return nil
}

// Countries stands in for the country file: one written from the invented networks, giving each
// block its country, and read back as statio reads any.
func (d *Demo) Countries() (*geo.Countries, error) {
	dir, err := os.MkdirTemp("", "statio-demo-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "countries.mmdb")
	countries := map[netip.Prefix]string{}
	for _, b := range blocks {
		countries[b.prefix] = b.country
	}
	if err := geo.WriteDB(path, countries); err != nil {
		return nil, fmt.Errorf("writing the demo's country file: %w", err)
	}
	return geo.NewFromFile(path)
}

// errNoNetwork is an address outside the invented networks.
var errNoNetwork = errors.New("no invented network holds this address")

// Network stands in for the registries: who holds an address, from the invented networks.
func (d *Demo) Network(_ context.Context, ip netip.Addr) (rdap.Network, error) {
	b, ok := blockOf(ip)
	if !ok {
		return rdap.Network{}, errNoNetwork
	}
	return rdap.Network{
		Owner:   b.owner,
		Name:    b.name,
		Range:   b.prefix.Masked().Addr().String() + " - " + b.last().String(),
		Country: b.country,
	}, nil
}
