package geo

import (
	"bytes"
	"compress/gzip"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

var quiet = slog.New(slog.DiscardHandler)

var (
	visitor  = netip.MustParseAddr("203.0.113.9")
	december = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
)

// db is a country file giving the documentation range of visitor to country.
func db(t *testing.T, country string) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "countries.mmdb")
	if err := WriteDB(path, map[netip.Prefix]string{netip.MustParsePrefix("203.0.113.0/24"): country}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func gzipped(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	gz.Write(b)
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// dbip serves DB-IP's monthly files by name, and lists what it was asked for.
type dbip struct {
	*httptest.Server
	mu    sync.Mutex
	files map[string][]byte
	fail  bool
	asked []string
}

func newDBIP(t *testing.T, files map[string][]byte) *dbip {
	t.Helper()
	d := &dbip{files: files}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.asked = append(d.asked, r.URL.Path)
		if d.fail {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		b, ok := d.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(d.Close)
	return d
}

func (d *dbip) requests() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.asked)
}

// fetched lays a month's file in dataDir as if fetched before.
func fetched(t *testing.T, dataDir, month, country string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dataDir, dir), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dataDir, dir, prefix+month+suffix)
	if err := os.WriteFile(path, db(t, country), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func newCountries(dataDir string, server *dbip, now time.Time) *Countries {
	c := New(DBIP, "", dataDir, quiet)
	c.BaseURL = server.URL + "/free"
	c.Now = func() time.Time { return now }
	return c
}

func files(t *testing.T, dataDir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dataDir, dir))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestAWrittenFileIsReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "countries.mmdb")
	err := WriteDB(path, map[netip.Prefix]string{
		netip.MustParsePrefix("192.0.2.0/24"):       "de",
		netip.MustParsePrefix("192.0.2.128/25"):     "FR",
		netip.MustParsePrefix("198.51.100.0/24"):    "JP",
		netip.MustParsePrefix("2001:db8::/33"):      "US",
		netip.MustParsePrefix("2001:db8:8000::/33"): "BR",
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for ip, want := range map[string]string{
		"192.0.2.1":           "DE",
		"192.0.2.200":         "FR", // the narrower range is the narrower's
		"198.51.100.7":        "JP",
		"::ffff:198.51.100.7": "JP",
		"2001:db8::1":         "US",
		"2001:db8:8000::1":    "BR",
		"203.0.113.9":         "",
		"8.8.8.8":             "",
		"2001:db9::1":         "",
	} {
		if got := c.Country(netip.MustParseAddr(ip)); got != want {
			t.Errorf("%s is in %q, wanted %q", ip, got, want)
		}
	}
	if got := c.Country(netip.Addr{}); got != "" {
		t.Errorf("no address is in %q", got)
	}
	var none *Countries
	if got := none.Country(visitor); got != "" {
		t.Errorf("no countries put %s in %q", visitor, got)
	}
}

func TestAFileThatIsNoCountryFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "countries.mmdb")
	whole := db(t, "DE")
	for what, b := range map[string][]byte{
		"garbage": []byte("this is not a database"),
		"half":    whole[:len(whole)/2],
		"nothing": nil,
	} {
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := NewFromFile(path); err == nil {
			t.Errorf("%s was read as a country file", what)
		}
	}
}

func TestWithNoFileThisMonthsIsFetched(t *testing.T) {
	dataDir := t.TempDir()
	server := newDBIP(t, map[string][]byte{"/free/dbip-country-lite-2026-12.mmdb.gz": gzipped(t, db(t, "DE"))})
	c := newCountries(dataDir, server, december)
	if got := c.Country(visitor); got != "" {
		t.Fatalf("before any file, %s is in %q", visitor, got)
	}

	if wait := c.refresh(context.Background()); wait != daily {
		t.Errorf("looks again in %v", wait)
	}
	if got := c.Country(visitor); got != "DE" {
		t.Errorf("%s is in %q", visitor, got)
	}
	if got := files(t, dataDir); !slices.Equal(got, []string{"dbip-country-lite-2026-12.mmdb"}) {
		t.Errorf("the folder holds %v", got)
	}

	// The next start reads it, and asks for nothing.
	again := newCountries(dataDir, server, december)
	if got := again.Country(visitor); got != "DE" {
		t.Errorf("after a restart, %s is in %q", visitor, got)
	}
	if wait := again.refresh(context.Background()); wait != daily || len(server.requests()) != 1 {
		t.Errorf("with this month's file, looked again in %v and asked %v", wait, server.requests())
	}
}

func TestLastMonthsFileIsReadAtStartAndReplacedByThisMonths(t *testing.T) {
	dataDir := t.TempDir()
	fetched(t, dataDir, "2026-11", "DE")
	server := newDBIP(t, map[string][]byte{"/free/dbip-country-lite-2026-12.mmdb.gz": gzipped(t, db(t, "FR"))})
	c := newCountries(dataDir, server, december)

	if got := c.Country(visitor); got != "DE" {
		t.Fatalf("before any fetch, %s is in %q", visitor, got)
	}
	c.refresh(context.Background())
	if got := c.Country(visitor); got != "FR" {
		t.Errorf("%s is in %q", visitor, got)
	}
	if got := files(t, dataDir); !slices.Equal(got, []string{"dbip-country-lite-2026-12.mmdb"}) {
		t.Errorf("the folder holds %v", got)
	}
}

func TestUntilThisMonthsFileIsOutLastMonthsServesAndItIsLookedForDaily(t *testing.T) {
	dataDir := t.TempDir()
	fetched(t, dataDir, "2026-11", "DE")
	server := newDBIP(t, nil)
	c := newCountries(dataDir, server, time.Date(2026, 12, 1, 0, 30, 0, 0, time.UTC))

	if wait := c.refresh(context.Background()); wait != daily {
		t.Errorf("looks again in %v", wait)
	}
	if got := server.requests(); !slices.Equal(got, []string{"/free/dbip-country-lite-2026-12.mmdb.gz"}) {
		t.Errorf("asked for %v", got)
	}
	if got := c.Country(visitor); got != "DE" {
		t.Errorf("%s is in %q", visitor, got)
	}
}

func TestWithNoFileLastMonthsStandsInUntilThisMonthsIsOut(t *testing.T) {
	dataDir := t.TempDir()
	server := newDBIP(t, map[string][]byte{"/free/dbip-country-lite-2026-11.mmdb.gz": gzipped(t, db(t, "DE"))})
	c := newCountries(dataDir, server, time.Date(2026, 12, 1, 0, 30, 0, 0, time.UTC))

	if wait := c.refresh(context.Background()); wait != daily {
		t.Errorf("looks again in %v", wait)
	}
	if got := c.Country(visitor); got != "DE" {
		t.Errorf("%s is in %q", visitor, got)
	}

	// It is looked for again the next day, and replaces last month's.
	server.mu.Lock()
	server.files["/free/dbip-country-lite-2026-12.mmdb.gz"] = gzipped(t, db(t, "FR"))
	server.mu.Unlock()
	c.Now = func() time.Time { return time.Date(2026, 12, 2, 0, 30, 0, 0, time.UTC) }
	c.refresh(context.Background())
	if got := c.Country(visitor); got != "FR" {
		t.Errorf("the next day, %s is in %q", visitor, got)
	}
}

func TestANewMonthFetchesItsFile(t *testing.T) {
	dataDir := t.TempDir()
	fetched(t, dataDir, "2026-12", "DE")
	server := newDBIP(t, map[string][]byte{"/free/dbip-country-lite-2027-01.mmdb.gz": gzipped(t, db(t, "FR"))})
	c := newCountries(dataDir, server, time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC))

	c.refresh(context.Background())
	if got := c.Country(visitor); got != "FR" {
		t.Errorf("%s is in %q", visitor, got)
	}
}

func TestAFailedFetchKeepsTheFileThereWasAndTriesAgainInAnHour(t *testing.T) {
	for what, serve := range map[string]func(*dbip){
		"an error":    func(d *dbip) { d.fail = true },
		"no gzip":     func(d *dbip) { d.files["/free/dbip-country-lite-2026-12.mmdb.gz"] = db(t, "FR") },
		"no database": func(d *dbip) { d.files["/free/dbip-country-lite-2026-12.mmdb.gz"] = gzipped(t, []byte("<html>")) },
		"half of one": func(d *dbip) { d.files["/free/dbip-country-lite-2026-12.mmdb.gz"] = gzipped(t, db(t, "FR")[:200]) },
		"cut short": func(d *dbip) {
			b := gzipped(t, db(t, "FR"))
			d.files["/free/dbip-country-lite-2026-12.mmdb.gz"] = b[:len(b)/2]
		},
	} {
		t.Run(what, func(t *testing.T) {
			dataDir := t.TempDir()
			fetched(t, dataDir, "2026-11", "DE")
			server := newDBIP(t, map[string][]byte{})
			serve(server)
			c := newCountries(dataDir, server, december)

			if wait := c.refresh(context.Background()); wait != retry {
				t.Errorf("looks again in %v", wait)
			}
			if got := c.Country(visitor); got != "DE" {
				t.Errorf("%s is in %q", visitor, got)
			}
			if got := files(t, dataDir); !slices.Equal(got, []string{"dbip-country-lite-2026-11.mmdb"}) {
				t.Errorf("the folder holds %v", got)
			}
		})
	}
}

func TestAFileKeptSomeOtherWayIsReadAgainWhenItChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "GeoLite2-Country.mmdb")
	write := func(b []byte, at time.Time) {
		t.Helper()
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write(db(t, "DE"), december)
	c := New(File, path, t.TempDir(), quiet)
	if got := c.Country(visitor); got != "DE" {
		t.Fatalf("%s is in %q", visitor, got)
	}

	write(db(t, "FR"), december.Add(time.Hour))
	c.reload()
	if got := c.Country(visitor); got != "FR" {
		t.Errorf("after a change, %s is in %q", visitor, got)
	}

	write([]byte("half a file"), december.Add(2*time.Hour))
	c.reload()
	if got := c.Country(visitor); got != "FR" {
		t.Errorf("after a broken change, %s is in %q", visitor, got)
	}

	os.Remove(path)
	c.reload()
	if got := c.Country(visitor); got != "FR" {
		t.Errorf("with the file gone, %s is in %q", visitor, got)
	}
}

func TestOffKnowsNoCountryAndRunsNothing(t *testing.T) {
	c := New(Off, "", t.TempDir(), quiet)
	if got := c.Country(visitor); got != "" {
		t.Errorf("%s is in %q", visitor, got)
	}
	done := make(chan struct{})
	go func() {
		c.Run(context.Background())
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run kept going")
	}
}

func TestRunFetchesAtStartAndStopsWithItsContext(t *testing.T) {
	dataDir := t.TempDir()
	server := newDBIP(t, map[string][]byte{"/free/dbip-country-lite-2026-12.mmdb.gz": gzipped(t, db(t, "DE"))})
	c := newCountries(dataDir, server, december)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		c.Run(ctx)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for c.Country(visitor) != "DE" {
		if time.Now().After(deadline) {
			t.Fatal("the file was not fetched at start")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run kept going after its context ended")
	}
}
