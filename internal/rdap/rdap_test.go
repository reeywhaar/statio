package rdap

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var quiet = slog.New(slog.DiscardHandler)

// fakeCache is the store's side, in memory.
type fakeCache struct {
	mu    sync.Mutex
	rows  map[string]Network
	reads int
	saved chan Network
}

func newCache() *fakeCache {
	return &fakeCache{rows: map[string]Network{}, saved: make(chan Network, 100)}
}

func (c *fakeCache) Networks(_ context.Context, ips []string) (map[string]Network, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	out := map[string]Network{}
	for _, ip := range ips {
		if n, ok := c.rows[ip]; ok {
			out[ip] = n
		}
	}
	return out, nil
}

func (c *fakeCache) SaveNetwork(_ context.Context, n Network) error {
	c.mu.Lock()
	c.rows[n.IP] = n
	c.mu.Unlock()
	c.saved <- n
	return nil
}

func (c *fakeCache) put(n Network) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rows[n.IP] = n
}

func (c *fakeCache) readCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads
}

// next is the next network saved, waited for a few seconds at most.
func (c *fakeCache) next(t *testing.T) Network {
	t.Helper()
	select {
	case n := <-c.saved:
		return n
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was saved")
		return Network{}
	}
}

func newLookup(t *testing.T, cache Cache) *Lookup {
	t.Helper()
	l := New(cache, quiet)
	t.Cleanup(l.Close)
	return l
}

// registry serves RDAP answers by path, and counts what it was asked.
func registry(t *testing.T, answers map[string]string) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var asked atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.Header.Get("Accept") != "application/rdap+json" {
			t.Errorf("asked for %q", r.Header.Get("Accept"))
		}
		body, ok := answers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/rdap+json")
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

const ripeAnswer = `{
  "rdapConformance": ["rdap_level_0", "cidr0", "nro_rdap_profile_0"],
  "objectClassName": "ip network",
  "handle": "193.0.0.0 - 193.0.23.255",
  "startAddress": "193.0.0.0",
  "endAddress": "193.0.23.255",
  "ipVersion": "v4",
  "name": "RIPE-NCC",
  "type": "ASSIGNED PA",
  "country": "nl",
  "entities": [
    {"objectClassName": "entity", "handle": "RIPE-NCC-MNT", "roles": ["registrant"]},
    {"objectClassName": "entity", "handle": "ORG-RIEN1-RIPE", "roles": ["registrant"],
     "vcardArray": ["vcard", [["version", {}, "text", "4.0"], ["fn", {}, "text", "Reseaux IP Europeens Network Coordination Centre (RIPE NCC)"], ["kind", {}, "text", "org"]]]},
    {"objectClassName": "entity", "handle": "BN2763-RIPE", "roles": ["administrative", "technical"],
     "vcardArray": ["vcard", [["version", {}, "text", "4.0"], ["fn", {}, "text", "RIPE NCC Operations"], ["kind", {}, "text", "group"]]]}
  ],
  "remarks": [{"description": ["RIPE Network Coordination Centre", "Amsterdam, Netherlands"]}]
}`

const arinAnswer = `{
  "rdapConformance": ["nro_rdap_profile_0", "rdap_level_0", "cidr0", "arin_originas0"],
  "objectClassName": "ip network",
  "handle": "NET-8-8-8-0-2",
  "startAddress": "8.8.8.0",
  "endAddress": "8.8.8.255",
  "ipVersion": "v4",
  "name": "GOGL",
  "type": "DIRECT ALLOCATION",
  "parentHandle": "NET-8-0-0-0-0",
  "entities": [
    {"objectClassName": "entity", "handle": "GOGL", "roles": ["registrant"],
     "vcardArray": ["vcard", [["version", {}, "text", "4.0"], ["fn", {}, "text", "Google LLC"], ["adr", {"label": "1600 Amphitheatre Parkway\nMountain View\nCA\n94043\nUnited States"}, "text", ["", "", "", "", "", "", ""]], ["kind", {}, "text", "org"]]]},
    {"objectClassName": "entity", "handle": "ABUSE5250-ARIN", "roles": ["abuse"],
     "vcardArray": ["vcard", [["version", {}, "text", "4.0"], ["fn", {}, "text", "Abuse"], ["kind", {}, "text", "group"]]]}
  ]
}`

func TestAPageNeverWaitsAndTheAnswerIsThereOnTheNextLoad(t *testing.T) {
	srv, _ := registry(t, map[string]string{"/ip/193.0.6.139": ripeAnswer})
	cache := newCache()
	l := newLookup(t, cache)
	l.url = srv.URL + "/ip/"

	if got := l.Known(context.Background(), []string{"193.0.6.139"}); len(got) != 0 {
		t.Fatalf("the first load knew %v", got)
	}
	saved := cache.next(t)
	if saved.IP != "193.0.6.139" || saved.Failed || saved.FetchedAt.IsZero() {
		t.Errorf("saved %+v", saved)
	}

	got := l.Known(context.Background(), []string{"193.0.6.139"})["193.0.6.139"]
	want := Network{
		IP:      "193.0.6.139",
		Owner:   "Reseaux IP Europeens Network Coordination Centre (RIPE NCC)",
		Name:    "RIPE-NCC",
		Range:   "193.0.0.0 - 193.0.23.255",
		Country: "NL",
	}
	got.FetchedAt = time.Time{}
	if got != want {
		t.Errorf("the next load knew %+v\nwanted %+v", got, want)
	}
}

func TestRIPERedirectsToTheRegistryHoldingTheAddress(t *testing.T) {
	arin, _ := registry(t, map[string]string{"/registry/ip/8.8.8.8": arinAnswer})
	ripe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, arin.URL+"/registry/ip/8.8.8.8", http.StatusMovedPermanently)
	}))
	defer ripe.Close()

	cache := newCache()
	l := newLookup(t, cache)
	l.url = ripe.URL + "/ip/"
	l.Known(context.Background(), []string{"8.8.8.8"})

	got := cache.next(t)
	if got.Owner != "Google LLC" || got.Name != "GOGL" || got.Range != "8.8.8.0 - 8.8.8.255" || got.Failed {
		t.Errorf("found %+v", got)
	}
}

func TestOnlyAddressesARegistryHoldsAreAsked(t *testing.T) {
	srv, asked := registry(t, nil)
	cache := newCache()
	l := newLookup(t, cache)
	l.url = srv.URL + "/ip/"

	never := []string{
		"10.1.2.3", "172.16.0.1", "192.168.1.1", "127.0.0.1", "169.254.1.1", "100.64.0.1",
		"0.1.2.3", "198.18.0.1", "240.0.0.1", "255.255.255.255", "224.0.0.1",
		"::1", "fe80::1", "fd00::1", "ff02::1", "::", "::ffff:10.0.0.1", "64:ff9b::808:808",
		"192.0.2.1", "198.51.100.7", "203.0.113.9", "2001:db8::1",
		"", "not an address",
	}
	if got := l.Known(context.Background(), never); len(got) != 0 {
		t.Errorf("knew %v", got)
	}
	l.Close()
	if asked.Load() != 0 || cache.readCount() != 0 {
		t.Errorf("the registry was asked %d times and the cache %d", asked.Load(), cache.readCount())
	}
}

func TestAStandInIsAskedAboutTheDocumentationRangesAndNeverAboutPrivateOnes(t *testing.T) {
	cache := newCache()
	l := newLookup(t, cache)
	var asked sync.Map
	l.SetResolver(func(ctx context.Context, ip netip.Addr) (Network, error) {
		asked.Store(ip.String(), true)
		return Network{Owner: "Invented Networks", Country: "DE"}, nil
	})

	l.Known(context.Background(), []string{"203.0.113.9", "2001:db8::1", "10.0.0.1", "192.168.1.1", "::1"})
	for range 2 {
		cache.next(t)
	}
	l.Close()
	var got []string
	asked.Range(func(k, _ any) bool { got = append(got, k.(string)); return true })
	slices.Sort(got)
	if !slices.Equal(got, []string{"2001:db8::1", "203.0.113.9"}) {
		t.Errorf("the stand-in was asked about %v", got)
	}
}

// pending is what is queued or being asked about now.
func pending(l *Lookup) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for ip := range l.pending {
		out = append(out, ip)
	}
	slices.Sort(out)
	return out
}

func TestAnAnswerIsKeptAWeekAndAFailureAnHour(t *testing.T) {
	start := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	now := start
	cache := newCache()
	cache.put(Network{IP: "8.8.8.8", Owner: "Google LLC", FetchedAt: start})
	cache.put(Network{IP: "1.1.1.1", Failed: true, FetchedAt: start})

	l := newLookup(t, cache)
	l.SetClock(func() time.Time { return now })
	release := make(chan struct{})
	l.SetResolver(func(ctx context.Context, ip netip.Addr) (Network, error) {
		<-release
		return Network{Owner: "someone"}, nil
	})
	ips := []string{"8.8.8.8", "1.1.1.1"}

	now = start.Add(59 * time.Minute)
	got := l.Known(context.Background(), ips)
	if p := pending(l); len(p) != 0 {
		t.Errorf("asked again within the hour about %v", p)
	}
	if _, ok := got["1.1.1.1"]; ok || got["8.8.8.8"].Owner != "Google LLC" {
		t.Errorf("knew %v; the failure is no answer", got)
	}

	now = start.Add(time.Hour)
	l.Known(context.Background(), ips)
	if p := pending(l); !slices.Equal(p, []string{"1.1.1.1"}) {
		t.Errorf("an hour on, asked about %v", p)
	}

	now = start.Add(7 * 24 * time.Hour)
	// A stale answer is still shown while it is asked again.
	if got := l.Known(context.Background(), ips); got["8.8.8.8"].Owner != "Google LLC" {
		t.Errorf("a week on, knew %v", got)
	}
	if p := pending(l); !slices.Equal(p, []string{"1.1.1.1", "8.8.8.8"}) {
		t.Errorf("a week on, asked about %v", p)
	}
	close(release)
	for range 2 {
		if n := cache.next(t); !n.FetchedAt.Equal(now) {
			t.Errorf("%s stamped %v rather than by the clock", n.IP, n.FetchedAt)
		}
	}
}

func TestAnAddressIsAskedAboutOnceWhileItsLookupIsUnderWay(t *testing.T) {
	cache := newCache()
	l := newLookup(t, cache)
	var calls atomic.Int64
	release := make(chan struct{})
	l.SetResolver(func(ctx context.Context, ip netip.Addr) (Network, error) {
		calls.Add(1)
		<-release
		return Network{Owner: "someone"}, nil
	})

	for range 5 {
		l.Known(context.Background(), []string{"203.0.113.9", "203.0.113.9"})
	}
	close(release)
	cache.next(t)
	l.Close()
	if calls.Load() != 1 {
		t.Errorf("asked %d times", calls.Load())
	}
}

func TestFourLookupsRunAtATime(t *testing.T) {
	cache := newCache()
	l := newLookup(t, cache)
	var running, most atomic.Int64
	release := make(chan struct{})
	l.SetResolver(func(ctx context.Context, ip netip.Addr) (Network, error) {
		n := running.Add(1)
		for {
			m := most.Load()
			if n <= m || most.CompareAndSwap(m, n) {
				break
			}
		}
		<-release
		running.Add(-1)
		return Network{Owner: "someone"}, nil
	})

	var ips []string
	for i := range 10 {
		ips = append(ips, netip.AddrFrom4([4]byte{203, 0, 113, byte(i + 1)}).String())
	}
	l.Known(context.Background(), ips)
	deadline := time.Now().Add(5 * time.Second)
	for running.Load() < lookups && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	close(release)
	for range ips {
		cache.next(t)
	}
	if most.Load() != lookups {
		t.Errorf("%d ran at once", most.Load())
	}
}

func TestAFailedLookupIsKeptAsOneAndKnownAsNothing(t *testing.T) {
	cache := newCache()
	l := newLookup(t, cache)
	l.SetResolver(func(ctx context.Context, ip netip.Addr) (Network, error) {
		return Network{}, errors.New("no answer")
	})

	l.Known(context.Background(), []string{"203.0.113.9"})
	if n := cache.next(t); !n.Failed || n.IP != "203.0.113.9" || n.FetchedAt.IsZero() {
		t.Errorf("saved %+v", n)
	}
	if got := l.Known(context.Background(), []string{"203.0.113.9"}); len(got) != 0 {
		t.Errorf("knew %v", got)
	}
}

func TestALookupGivesUpAfterFiveSeconds(t *testing.T) {
	cache := newCache()
	l := newLookup(t, cache)
	l.SetResolver(func(ctx context.Context, ip netip.Addr) (Network, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > timeout {
			t.Errorf("a lookup may take %v", time.Until(deadline))
		}
		return Network{}, nil
	})
	l.Known(context.Background(), []string{"203.0.113.9"})
	cache.next(t)
}

func TestCloseWaitsForTheLookupsUnderWay(t *testing.T) {
	cache := newCache()
	l := newLookup(t, cache)
	started := make(chan struct{})
	l.SetResolver(func(ctx context.Context, ip netip.Addr) (Network, error) {
		close(started)
		time.Sleep(50 * time.Millisecond)
		return Network{Owner: "someone"}, nil
	})
	l.Known(context.Background(), []string{"203.0.113.9"})
	<-started
	l.Close()
	cache.mu.Lock()
	n, ok := cache.rows["203.0.113.9"]
	cache.mu.Unlock()
	if !ok || n.Owner != "someone" {
		t.Errorf("closed before the lookup under way was saved: %+v", n)
	}
	// Closed, it asks for nothing more.
	l.Known(context.Background(), []string{"203.0.113.10"})
	if p := pending(l); len(p) != 0 {
		t.Errorf("queued %v after close", p)
	}
}

func TestRegistriesAreAskedOverTLS12(t *testing.T) {
	serve := func(minVersion uint16, version *atomic.Uint32) *httptest.Server {
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			version.Store(uint32(r.TLS.Version))
			w.Write([]byte(arinAnswer))
		}))
		srv.TLS = &tls.Config{MinVersion: minVersion}
		srv.StartTLS()
		t.Cleanup(srv.Close)
		return srv
	}
	trusting := func(srv *httptest.Server) (*Lookup, *fakeCache) {
		cache := newCache()
		l := newLookup(t, cache)
		pool := x509.NewCertPool()
		pool.AddCert(srv.Certificate())
		l.client.Transport.(*http.Transport).TLSClientConfig.RootCAs = pool
		l.url = srv.URL + "/ip/"
		return l, cache
	}

	var version atomic.Uint32
	l, cache := trusting(serve(tls.VersionTLS12, &version))
	l.Known(context.Background(), []string{"8.8.8.8"})
	if n := cache.next(t); n.Failed || version.Load() != tls.VersionTLS12 {
		t.Errorf("asked over %s: %+v", tls.VersionName(uint16(version.Load())), n)
	}

	var never atomic.Uint32
	l, cache = trusting(serve(tls.VersionTLS13, &never))
	l.Known(context.Background(), []string{"8.8.8.8"})
	if n := cache.next(t); !n.Failed {
		t.Errorf("a registry that speaks only TLS 1.3 answered: %+v", n)
	}
}

func TestTheOwnerIsTheRegistrantOrganization(t *testing.T) {
	for _, c := range []struct {
		what string
		net  rdapNetwork
		want string
	}{
		{"an ORG- handle among maintainers", rdapNetwork{Name: "NET", Entities: []rdapEntity{
			entity("RIPE-NCC-HM-MNT", "registrant", "Maintainer"),
			entity("ORG-EXA1-RIPE", "registrant", "Example GmbH"),
		}}, "Example GmbH"},
		{"a plain registrant", rdapNetwork{Name: "GOGL", Entities: []rdapEntity{
			entity("GOGL", "registrant", "Google LLC"),
		}}, "Google LLC"},
		{"the administrative contact", rdapNetwork{Name: "NET", Entities: []rdapEntity{
			entity("META-MNT", "registrant", "Maintainer"),
			entity("AC1-AP", "administrative", "Example Admin"),
		}}, "Example Admin"},
		{"the description", rdapNetwork{Name: "NET", Remarks: []struct {
			Description []string `json:"description"`
		}{{Description: []string{"Example Hosting"}}}}, "Example Hosting"},
		{"the name", rdapNetwork{Name: "EXAMPLE-NET"}, "EXAMPLE-NET"},
	} {
		if got := parse(c.net).Owner; got != c.want {
			t.Errorf("%s: %q, wanted %q", c.what, got, c.want)
		}
	}
}

func entity(handle, role, name string) rdapEntity {
	vcard := `[["version", {}, "text", "4.0"], ["fn", {}, "text", "` + name + `"]]`
	return rdapEntity{Handle: handle, Roles: []string{role}, VCard: []json.RawMessage{json.RawMessage(`"vcard"`), json.RawMessage(vcard)}}
}
