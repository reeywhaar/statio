// Package rdap asks an address's registry who holds it, over RDAP, WHOIS's successor, with no
// key. See docs/dashboard.md.
//
// RIPE is asked first: it answers for its own addresses and redirects to the registry holding any
// other, ARIN, APNIC, LACNIC or AFRINIC. Over TLS 1.2, because the servers this runs on drop
// TLS 1.3 connections to Cloudflare, which APNIC's RDAP sits behind.
//
// A page never waits on a registry. Known answers from the cache, which the store keeps, and asks
// about what is missing or stale in the background, so the next load shows it. A lookup that
// fails, is slow or answers oddly leaves its address without a holder, and is tried again an
// hour later rather than on every load.
package rdap

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"statio/internal/app"
)

const (
	fresh    = 7 * 24 * time.Hour // an address can change hands
	retry    = time.Hour
	timeout  = 5 * time.Second // one lookup, redirects included
	lookups  = 4               // at a time
	queued   = 1024            // waiting their turn; past it, a later load asks again
	maxBytes = 1 << 20         // an answer is a few kilobytes, and one far longer is something else
	saveFor  = 5 * time.Second
	ripe     = "https://rdap.db.ripe.net/ip/"
)

// Network is who holds an address, as its registry says.
type Network struct {
	IP      string
	Owner   string // the organization holding it: "Google LLC"
	Name    string // the network's name: "GOGL"
	Range   string // "8.8.8.0 - 8.8.8.255"
	Country string // where the holder is registered, ISO 3166, when the registry says

	// Failed is a lookup that found nothing, kept so it is tried again an hour later rather
	// than on every load.
	Failed    bool
	FetchedAt time.Time
}

// Cache keeps what registries said. The store is one.
type Cache interface {
	// Networks is what is kept of each of ips, failures too; an address never asked about is
	// missing from it.
	Networks(ctx context.Context, ips []string) (map[string]Network, error)
	SaveNetwork(ctx context.Context, n Network) error
}

// Resolver says who holds one address.
type Resolver func(ctx context.Context, ip netip.Addr) (Network, error)

// Lookup answers from the cache and keeps it filled.
type Lookup struct {
	cache   Cache
	log     *slog.Logger
	now     func() time.Time
	resolve Resolver
	// standIn is a resolver set in place of the registries, which answers for the
	// documentation ranges the demo's visitors live in.
	standIn bool
	url     string // where to ask, the address appended: RIPE's, or a test's
	client  *http.Client

	ctx    context.Context // ends at Close, with whatever is still being asked
	cancel context.CancelFunc
	queue  chan string
	wg     sync.WaitGroup

	mu      sync.Mutex
	pending map[string]bool // queued or being asked, so an address is asked once at a time
	closed  bool
}

// New starts the lookups' workers; Close stops them.
func New(cache Cache, log *slog.Logger) *Lookup {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MaxVersion: tls.VersionTLS12}
	ctx, cancel := context.WithCancel(context.Background())
	l := &Lookup{
		cache: cache,
		log:   log,
		now:   time.Now,
		url:   ripe,
		client: &http.Client{
			Timeout:   timeout,
			Transport: transport,
			// RIPE to the registry holding the address, and maybe on once more.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) > 3 {
					return errors.New("redirected too often")
				}
				return nil
			},
		},
		ctx:     ctx,
		cancel:  cancel,
		queue:   make(chan string, queued),
		pending: map[string]bool{},
	}
	l.resolve = l.ask
	for range lookups {
		l.wg.Go(l.work)
	}
	return l
}

// SetResolver replaces the registries, for the demo, whose invented visitors' addresses are in
// the documentation ranges, which it is then asked about too. Before the first Known.
func (l *Lookup) SetResolver(resolve Resolver) {
	l.resolve = resolve
	l.standIn = true
}

// SetClock replaces the clock, which decides what is stale and stamps what is saved. Before the
// first Known.
func (l *Lookup) SetClock(now func() time.Time) { l.now = now }

// Known is what the cache holds of each of ips that a registry answered for, a stale answer too
// while it is asked again. It never waits on a registry: what is missing or stale is asked about
// in the background, and lands in the cache for the next call.
func (l *Lookup) Known(ctx context.Context, ips []string) map[string]Network {
	var wanted []string
	for _, ip := range ips {
		if l.askable(ip) && !slices.Contains(wanted, ip) {
			wanted = append(wanted, ip)
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	known, err := l.cache.Networks(ctx, wanted)
	if err != nil {
		l.log.Error("networks could not be read", "error", err)
		return nil
	}
	now := l.now()
	for _, ip := range wanted {
		n, ok := known[ip]
		keep := fresh
		if n.Failed {
			keep = retry
		}
		if !ok || now.Sub(n.FetchedAt) >= keep {
			l.enqueue(ip)
		}
	}
	out := make(map[string]Network, len(known))
	for ip, n := range known {
		if !n.Failed {
			out[ip] = n
		}
	}
	return out
}

func (l *Lookup) enqueue(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.pending[ip] {
		return
	}
	select {
	case l.queue <- ip:
		l.pending[ip] = true
	default:
	}
}

// Close stops asking and waits for the lookups under way, each of which is bounded by its own
// timeout; past that it gives up on them.
func (l *Lookup) Close() {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return
	}
	l.closed = true
	close(l.queue)
	l.mu.Unlock()

	done := make(chan struct{})
	go func() {
		l.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout + saveFor + time.Second):
		l.log.Warn("lookups still under way at close")
	}
	l.cancel()
}

func (l *Lookup) work() {
	for ip := range l.queue {
		l.mu.Lock()
		closed := l.closed
		l.mu.Unlock()
		if !closed {
			l.lookUp(ip)
		}
		l.mu.Lock()
		delete(l.pending, ip)
		l.mu.Unlock()
	}
}

// lookUp asks about ip and keeps the answer, a failure too. The address stays out of the log, as
// a visitor's address does everywhere.
func (l *Lookup) lookUp(ip string) {
	addr, _ := netip.ParseAddr(ip)
	ctx, cancel := context.WithTimeout(l.ctx, timeout)
	n, err := l.resolve(ctx, addr.Unmap().WithZone(""))
	cancel()
	if err != nil {
		l.log.Warn("network lookup failed", "error", err)
		n = Network{Failed: true}
	}
	n.IP, n.FetchedAt = ip, l.now()

	ctx, cancel = context.WithTimeout(l.ctx, saveFor)
	defer cancel()
	if err := l.cache.SaveNetwork(ctx, n); err != nil {
		l.log.Error("network could not be saved", "error", err)
	}
}

// ask is the registries' answer.
func (l *Lookup) ask(ctx context.Context, ip netip.Addr) (Network, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.url+url.PathEscape(ip.String()), nil)
	if err != nil {
		return Network{}, err
	}
	req.Header.Set("Accept", "application/rdap+json")
	// Who is asking, as is polite with the registries.
	req.Header.Set("User-Agent", app.Name+"/"+app.Version+" (+https://github.com/reeywhaar/statio)")
	res, err := l.client.Do(req)
	if err != nil {
		// The error names the address in its URL; the registry's host is all the log needs.
		var ue *url.Error
		if errors.As(err, &ue) {
			if u, perr := url.Parse(ue.URL); perr == nil {
				return Network{}, fmt.Errorf("asking %s: %w", u.Host, ue.Err)
			}
			return Network{}, fmt.Errorf("asking the registry: %w", ue.Err)
		}
		return Network{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Network{}, fmt.Errorf("the registry answered %s", res.Status)
	}
	var answer rdapNetwork
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBytes)).Decode(&answer); err != nil {
		return Network{}, fmt.Errorf("reading the registry's answer: %w", err)
	}
	return parse(answer), nil
}

// rdapNetwork is an RDAP answer for an IP network, as much of it as says who holds it.
type rdapNetwork struct {
	Name         string       `json:"name"`
	Country      string       `json:"country"`
	StartAddress string       `json:"startAddress"`
	EndAddress   string       `json:"endAddress"`
	Entities     []rdapEntity `json:"entities"`
	Remarks      []struct {
		Description []string `json:"description"`
	} `json:"remarks"`
}

type rdapEntity struct {
	Handle string            `json:"handle"`
	Roles  []string          `json:"roles"`
	VCard  []json.RawMessage `json:"vcardArray"` // ["vcard", [["fn", {}, "text", "Google LLC"], …]]
}

// parse is who holds a network. The owner is the registrant organization: RIPE and APNIC name it
// by an ORG- handle among registrants that are mostly maintainer accounts, as RIPE-NCC-HM-MNT,
// and ARIN plainly; failing that, the administrative contact, then the network's description,
// then its name.
func parse(net rdapNetwork) Network {
	var registrants []*rdapEntity
	var admin *rdapEntity
	for i := range net.Entities {
		e := &net.Entities[i]
		if slices.Contains(e.Roles, "registrant") {
			registrants = append(registrants, e)
		}
		if admin == nil && slices.Contains(e.Roles, "administrative") {
			admin = e
		}
	}
	org := find(registrants, func(e *rdapEntity) bool { return strings.HasPrefix(e.Handle, "ORG-") })
	if org == nil {
		org = find(registrants, func(e *rdapEntity) bool { return !strings.Contains(strings.ToLower(e.Handle), "mnt") })
	}
	var description string
	for _, r := range net.Remarks {
		if len(r.Description) > 0 {
			description = r.Description[0]
			break
		}
	}
	n := Network{
		Owner:   strings.TrimSpace(cmp.Or(org.fullName(), admin.fullName(), description, net.Name)),
		Name:    net.Name,
		Country: strings.ToUpper(net.Country),
	}
	if net.StartAddress != "" && net.EndAddress != "" {
		n.Range = net.StartAddress + " - " + net.EndAddress
	}
	return n
}

// fullName is the entity's vCard fn, its name in full.
func (e *rdapEntity) fullName() string {
	if e == nil || len(e.VCard) < 2 {
		return ""
	}
	var items [][]json.RawMessage
	if json.Unmarshal(e.VCard[1], &items) != nil {
		return ""
	}
	for _, item := range items {
		var name, value string
		if len(item) >= 4 && json.Unmarshal(item[0], &name) == nil && name == "fn" && json.Unmarshal(item[3], &value) == nil {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func find[T any](list []T, ok func(T) bool) T {
	if i := slices.IndexFunc(list, ok); i >= 0 {
		return list[i]
	}
	var none T
	return none
}

// unroutable are ranges no registry holds for anyone, beside what netip already tells: shared
// address space behind a carrier's NAT, "this network", protocol assignments, benchmarking, the
// reserved block, and NAT64, which is an IPv4 address in disguise.
var unroutable = prefixes("100.64.0.0/10", "0.0.0.0/8", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4", "64:ff9b::/96")

// documentation are the ranges set aside for examples, where the demo's visitors live.
var documentation = prefixes("192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24", "2001:db8::/32", "3fff::/20")

func prefixes(s ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(s))
	for i, p := range s {
		out[i] = netip.MustParsePrefix(p)
	}
	return out
}

func within(addr netip.Addr, ranges []netip.Prefix) bool {
	return slices.ContainsFunc(ranges, func(p netip.Prefix) bool { return p.Contains(addr) })
}

// askable is whether a registry holds ip for anyone: an address, and none of private, loopback,
// link-local, multicast or the unroutable ranges. The documentation ranges are asked of a stand-in
// alone.
func (l *Lookup) askable(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || within(addr, unroutable) {
		return false
	}
	return l.standIn || !within(addr, documentation)
}
