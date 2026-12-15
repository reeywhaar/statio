// Package geo is where an address is: the country file, fetched and read. It is the only package
// that reads it. See docs/deploy.md and docs/events.md.
//
// The file is an MMDB country database, DB-IP's free one fetched each month or one kept up to
// date some other way, as MaxMind's GeoLite2 Country. It is read into memory whole and checked
// before it replaces the one being read, so a download cut short or a file half written leaves
// countries as they were.
package geo

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/oschwald/maxminddb-golang/v2"

	"statio/internal/app"
)

// Mode is where countries come from.
type Mode string

const (
	DBIP Mode = "dbip" // DB-IP's free file, fetched into the data directory each month
	File Mode = "file" // a file at a path, kept up to date some other way
	Off  Mode = "off"
)

const (
	// DefaultBaseURL is where DB-IP's free files are.
	DefaultBaseURL = "https://download.db-ip.com/free"

	// daily is how often this month's file is looked for until it is out: DB-IP publishes early
	// in the month, and a day or two of last month's costs nothing.
	daily = 24 * time.Hour
	// retry follows a fetch that failed.
	retry = time.Hour
	// fileCheck is how often a file kept some other way is checked for a change.
	fileCheck = time.Hour

	downloadTimeout = 2 * time.Minute
	// maxSize bounds the file unpacked: a country file is a few megabytes, and a gzip bomb is
	// not one.
	maxSize = 256 << 20

	dir    = "geoip"
	prefix = "dbip-country-lite-"
	suffix = ".mmdb"
)

// errNotOut is DB-IP having no file for the month yet.
var errNotOut = errors.New("not published yet")

// Countries answers where an address is from the file it last read.
type Countries struct {
	// BaseURL is where DB-IP's monthly files are fetched from, the file's name appended. Set
	// before Run.
	BaseURL string
	// Now says which month it is. Set before Run.
	Now func() time.Time

	mode   Mode
	path   string // the file, with File
	dir    string // <dataDir>/geoip, with DBIP
	log    *slog.Logger
	client *http.Client

	// seen is the size and time of the file as last tried, with File, so a file that will not
	// read is tried again when it changes rather than every hour.
	seen fileStamp

	db atomic.Pointer[database]
}

type database struct {
	reader *maxminddb.Reader
	month  string // with DBIP, the month of the file, as "2026-12"
}

type fileStamp struct {
	size    int64
	modTime time.Time
}

// missing is the stamp of a file that was not there, so its absence is logged once.
var missing = fileStamp{size: -1}

// New reads the file there is now, the last fetched with DBIP or the one at path with File, so
// countries are known from the start; Run keeps it up to date.
func New(mode Mode, path, dataDir string, log *slog.Logger) *Countries {
	c := &Countries{
		BaseURL: DefaultBaseURL,
		Now:     time.Now,
		mode:    mode,
		path:    path,
		dir:     filepath.Join(dataDir, dir),
		log:     log,
		client:  &http.Client{Timeout: downloadTimeout},
	}
	switch mode {
	case DBIP:
		c.readLatest()
	case File:
		c.reload()
	}
	return c
}

// NewFromFile reads the file at path, once.
func NewFromFile(path string) (*Countries, error) {
	reader, err := read(path)
	if err != nil {
		return nil, err
	}
	c := &Countries{log: slog.New(slog.DiscardHandler)}
	c.db.Store(&database{reader: reader})
	return c, nil
}

// Country is where ip is, as an upper-case ISO 3166 alpha-2 code, or "" when the file does not
// say, when there is no file yet, or with Off.
func (c *Countries) Country(ip netip.Addr) string {
	if c == nil || !ip.IsValid() {
		return ""
	}
	db := c.db.Load()
	if db == nil {
		return ""
	}
	var code string
	if err := db.reader.Lookup(ip.Unmap().WithZone("")).DecodePath(&code, "country", "iso_code"); err != nil {
		return ""
	}
	code = strings.ToUpper(code)
	// ZZ is ISO 3166's "unknown", which some files give for the ranges nobody is in.
	if len(code) != 2 || code[0] < 'A' || code[0] > 'Z' || code[1] < 'A' || code[1] > 'Z' || code == "ZZ" {
		return ""
	}
	return code
}

// Run keeps the file up to date until ctx ends: with DBIP, fetching this month's when it is
// missing; with File, reading the file again when it changes. Otherwise it returns at once.
func (c *Countries) Run(ctx context.Context) {
	switch c.mode {
	case DBIP:
		for sleep(ctx, c.refresh(ctx)) {
		}
	case File:
		for sleep(ctx, fileCheck) {
			c.reload()
		}
	}
}

// sleep waits d, and is whether ctx is still going.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// refresh fetches this month's file unless it is here already, and says when to look again.
// With no file at all, last month's stands in until this month's is out.
func (c *Countries) refresh(ctx context.Context) time.Duration {
	now := c.Now().UTC()
	month := now.Format("2006-01")
	var have string
	if db := c.db.Load(); db != nil {
		have = db.month
	}
	if have >= month {
		return daily
	}
	err := c.fetch(ctx, month)
	if errors.Is(err, errNotOut) && have == "" {
		last := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
		if lastErr := c.fetch(ctx, last); lastErr != nil && !errors.Is(lastErr, errNotOut) {
			err = lastErr
		}
	}
	switch {
	case err == nil:
		return daily
	case errors.Is(err, errNotOut):
		c.log.Info("this month's country file is not out yet", "month", month)
		return daily
	case ctx.Err() != nil:
		return retry
	default:
		c.log.Error("country file not fetched", "month", month, "error", err)
		return retry
	}
}

// fetch downloads the month's file, and reads it in place of the one there was only once it has
// been read whole without an error.
func (c *Countries) fetch(ctx context.Context, month string) error {
	name := prefix + month + suffix
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(c.BaseURL, "/")+"/"+name+".gz", nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", app.Name+"/"+app.Version)
	res, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("fetching %s: %w", name, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%s: %w", name, errNotOut)
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("fetching %s: DB-IP answered %s", name, res.Status)
	}

	// The data directory is the operator's to make; the folder in it is ours.
	if err := os.Mkdir(c.dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("making %s: %w", c.dir, err)
	}
	tmp, err := os.CreateTemp(c.dir, name+".*.tmp")
	if err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	gz, err := gzip.NewReader(res.Body)
	if err != nil {
		return fmt.Errorf("unpacking %s: %w", name, err)
	}
	n, err := io.Copy(tmp, io.LimitReader(gz, maxSize+1))
	if err != nil {
		return fmt.Errorf("downloading %s: %w", name, err)
	}
	if n > maxSize {
		return fmt.Errorf("%s unpacks past %d bytes", name, maxSize)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}

	reader, err := read(tmp.Name())
	if err != nil {
		return fmt.Errorf("reading %s: %w", name, err)
	}
	path := filepath.Join(c.dir, name)
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("keeping %s: %w", name, err)
	}
	c.db.Store(&database{reader: reader, month: month})
	c.log.Info("country file fetched", "file", name)

	others, _ := filepath.Glob(filepath.Join(c.dir, prefix+"*"))
	for _, other := range others {
		if other != path {
			os.Remove(other)
		}
	}
	return nil
}

// readLatest reads the newest file fetched before, falling back to older ones that read.
func (c *Countries) readLatest() {
	files, _ := filepath.Glob(filepath.Join(c.dir, prefix+"*"+suffix))
	// The names hold the month as YYYY-MM, so they sort as the months do.
	slices.Sort(files)
	for _, path := range slices.Backward(files) {
		month := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), prefix), suffix)
		if _, err := time.Parse("2006-01", month); err != nil {
			continue
		}
		reader, err := read(path)
		if err != nil {
			c.log.Error("country file unreadable", "file", filepath.Base(path), "error", err)
			continue
		}
		c.db.Store(&database{reader: reader, month: month})
		return
	}
}

// reload reads the file at path again when its size or time has changed since it was last tried.
func (c *Countries) reload() {
	info, err := os.Stat(c.path)
	if err != nil {
		if c.seen != missing {
			c.log.Error("country file unreadable", "path", c.path, "error", err)
		}
		c.seen = missing
		return
	}
	stamp := fileStamp{size: info.Size(), modTime: info.ModTime()}
	if stamp == c.seen {
		return
	}
	c.seen = stamp
	reader, err := read(c.path)
	if err != nil {
		c.log.Error("country file unreadable", "path", c.path, "error", err)
		return
	}
	c.db.Store(&database{reader: reader})
	c.log.Info("country file read", "path", c.path)
}

// read reads a country file into memory and checks all of it.
func read(path string) (*maxminddb.Reader, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	reader, err := maxminddb.OpenBytes(b)
	if err != nil {
		return nil, err
	}
	if err := reader.Verify(); err != nil {
		return nil, err
	}
	return reader, nil
}

// WriteDB writes a country file giving each range its country, for tests and the demo. A
// narrower range inside a wider one is the narrower's. The file is replaced whole, so a reader
// of path never sees half of it.
func WriteDB(path string, countries map[netip.Prefix]string) error {
	tree, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType:            "statio-Country",
		Description:             map[string]string{"en": "Countries for statio's tests and demo"},
		IncludeReservedNetworks: true,
		IPVersion:               6,
		RecordSize:              24,
	})
	if err != nil {
		return err
	}
	ranges := make([]netip.Prefix, 0, len(countries))
	for p := range countries {
		ranges = append(ranges, p)
	}
	slices.SortFunc(ranges, func(a, b netip.Prefix) int {
		if a.Bits() != b.Bits() {
			return a.Bits() - b.Bits()
		}
		return a.Addr().Compare(b.Addr())
	})
	for _, p := range ranges {
		addr := p.Addr().Unmap()
		bits := p.Bits()
		if p.Addr().Is4In6() {
			bits -= 96
		}
		if !p.IsValid() || bits < 0 {
			return fmt.Errorf("%s is not a range of IPv4 or IPv6 addresses", p)
		}
		network := &net.IPNet{IP: addr.AsSlice(), Mask: net.CIDRMask(bits, addr.BitLen())}
		network.IP = network.IP.Mask(network.Mask)
		record := mmdbtype.Map{"country": mmdbtype.Map{"iso_code": mmdbtype.String(strings.ToUpper(countries[p]))}}
		if err := tree.Insert(network, record); err != nil {
			return fmt.Errorf("inserting %s: %w", p, err)
		}
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := tree.WriteTo(tmp); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
