package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var quiet = slog.New(slog.DiscardHandler)

// content stands in for a database's bytes.
const content = "SQLite format 3\x00 and every event since"

// fakeStore is the database's side, with a clock the test moves.
type fakeStore struct {
	mu      sync.Mutex
	now     time.Time
	last    time.Time
	sets    int // SetLastBackup calls
	looks   int // Now calls: every pass makes at least one
	changes atomic.Uint64
	dir     string // where the last snapshot was written
}

func newStore(now time.Time) *fakeStore { return &fakeStore{now: now} }

func (s *fakeStore) SnapshotTo(_ context.Context, path string) error {
	s.mu.Lock()
	s.dir = filepath.Dir(path)
	s.mu.Unlock()
	return os.WriteFile(path, []byte(content), 0o600)
}

func (s *fakeStore) Changes() uint64 { return s.changes.Load() }

func (s *fakeStore) LastBackup(context.Context) (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last, nil
}

func (s *fakeStore) SetLastBackup(_ context.Context, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = at
	s.sets++
	return nil
}

func (s *fakeStore) Now() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.looks++
	return s.now
}

func (s *fakeStore) set(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

func (s *fakeStore) get() (last time.Time, sets, looks int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last, s.sets, s.looks
}

// agent is a backio agent that answers with status, counting what it was sent.
type agent struct {
	*httptest.Server
	status   atomic.Int64
	received atomic.Int64
	mu       sync.Mutex
	req      *http.Request
	body     []byte
}

func newAgent(t *testing.T) *agent {
	t.Helper()
	a := &agent{}
	a.status.Store(http.StatusOK)
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		a.mu.Lock()
		a.req, a.body = r, b
		a.mu.Unlock()
		a.received.Add(1)
		w.WriteHeader(int(a.status.Load()))
	}))
	t.Cleanup(a.Close)
	return a
}

// start runs the loop, looking every millisecond, until the test ends.
func start(t *testing.T, st Store, url, dir string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		run(ctx, st, url, dir, quiet, time.Millisecond)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("the loop did not stop")
		}
	})
}

// waitFor polls cond for a few seconds at most.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("waited in vain for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// archives waits until the agent has accepted n archives and the loop has recorded each.
func archives(t *testing.T, st *fakeStore, a *agent, n int) {
	t.Helper()
	waitFor(t, "the archives", func() bool {
		_, sets, _ := st.get()
		return a.received.Load() == int64(n) && sets == n
	})
}

// settle lets the loop look a few more times, for a test that expects nothing to happen.
func settle(t *testing.T, st *fakeStore) {
	t.Helper()
	_, _, looks := st.get()
	waitFor(t, "the loop to look", func() bool {
		_, _, now := st.get()
		return now >= looks+3
	})
}

var noon = time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)

func TestAnArchiveIsOneDatabaseSentWithItsSize(t *testing.T) {
	dir := t.TempDir()
	st := newStore(noon)
	a := newAgent(t)

	if err := send(context.Background(), st, a.URL, dir); err != nil {
		t.Fatal(err)
	}
	if a.received.Load() != 1 {
		t.Fatalf("the agent got %d archives", a.received.Load())
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	// Sized up front: an agent may refuse a chunked body.
	if a.req.ContentLength != int64(len(a.body)) || len(a.req.TransferEncoding) > 0 {
		t.Errorf("sent %d bytes as %d, %v", len(a.body), a.req.ContentLength, a.req.TransferEncoding)
	}
	if a.req.Method != http.MethodPost || a.req.Header.Get("Content-Type") != "application/gzip" ||
		!strings.HasPrefix(a.req.Header.Get("User-Agent"), "statio/") {
		t.Errorf("sent as %s %v", a.req.Method, a.req.Header)
	}

	tr := tarOf(t, a.body)
	var names []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name)
		if h.Typeflag != tar.TypeReg || h.Mode != 0o600 {
			t.Errorf("%s is of type %c and mode %o", h.Name, h.Typeflag, h.Mode)
		}
		if b, _ := io.ReadAll(tr); string(b) != content {
			t.Errorf("%s holds %q", h.Name, b)
		}
	}
	if len(names) != 1 || names[0] != "statio.db" {
		t.Errorf("the archive holds %v", names)
	}

	// The snapshot is written in the data directory, and the pass cleans up after itself.
	st.mu.Lock()
	defer st.mu.Unlock()
	if !strings.HasPrefix(st.dir, filepath.Join(dir, scratch)) {
		t.Errorf("the snapshot was written in %s", st.dir)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, scratch+"*")); len(left) > 0 {
		t.Errorf("left behind %v", left)
	}
}

func TestAFailingAgentIsReported(t *testing.T) {
	a := newAgent(t)
	a.status.Store(http.StatusInternalServerError)
	if err := send(context.Background(), newStore(noon), a.URL, t.TempDir()); err == nil {
		t.Fatal("a refusing agent was reported as a success")
	}
}

// A pass the process died in leaves its snapshot behind; the next start removes it, backups on
// or off, and leaves the database alone.
func TestLeftoversAreRemovedOnStart(t *testing.T) {
	dir := t.TempDir()
	left := filepath.Join(dir, scratch+"123")
	if err := os.MkdirAll(left, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(left, member), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, member), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	Run(context.Background(), newStore(noon), "", dir, quiet)

	if _, err := os.Stat(left); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the leftover is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, member)); err != nil {
		t.Errorf("the database went with it: %v", err)
	}
}

func TestADatabaseNeverBackedUpIsBackedUpAtStart(t *testing.T) {
	st := newStore(noon)
	a := newAgent(t)
	start(t, st, a.URL, t.TempDir())

	archives(t, st, a, 1)
	if last, _, _ := st.get(); !last.Equal(noon) {
		t.Errorf("kept the backup as of %v", last)
	}
}

func TestALastArchiveOverADayOldIsReplacedAtStart(t *testing.T) {
	st := newStore(noon)
	st.last = noon.Add(-25 * time.Hour)
	a := newAgent(t)
	start(t, st, a.URL, t.TempDir())

	archives(t, st, a, 1)
}

// The count of writes starts at zero with the process, so whatever was written before a restart
// is unseen, and the restart stands for it.
func TestARecentArchiveWaitsOutItsDayAndARestartCountsAsAWrite(t *testing.T) {
	st := newStore(noon)
	st.last = noon.Add(-time.Hour)
	a := newAgent(t)
	start(t, st, a.URL, t.TempDir())

	settle(t, st)
	st.set(noon.Add(22*time.Hour + 59*time.Minute))
	settle(t, st)
	if a.received.Load() != 0 {
		t.Fatalf("sent %d archives within the day", a.received.Load())
	}

	st.set(noon.Add(23 * time.Hour))
	archives(t, st, a, 1)
}

func TestADayWithNothingWrittenSendsNothing(t *testing.T) {
	st := newStore(noon)
	a := newAgent(t)
	start(t, st, a.URL, t.TempDir())
	archives(t, st, a, 1)

	st.set(noon.Add(3 * every))
	settle(t, st)
	if a.received.Load() != 1 {
		t.Fatalf("sent %d archives with nothing written", a.received.Load())
	}

	st.changes.Add(1)
	archives(t, st, a, 2)

	// A write within the day waits for it.
	st.changes.Add(1)
	st.set(noon.Add(4*every - time.Minute))
	settle(t, st)
	if a.received.Load() != 2 {
		t.Fatalf("sent %d archives within the day", a.received.Load())
	}
	st.set(noon.Add(4 * every))
	archives(t, st, a, 3)
}

func TestAFailedPassIsTriedAgainAnHourLater(t *testing.T) {
	st := newStore(noon)
	a := newAgent(t)
	a.status.Store(http.StatusBadGateway)
	start(t, st, a.URL, t.TempDir())

	waitFor(t, "the first try", func() bool { return a.received.Load() == 1 })
	settle(t, st)
	st.set(noon.Add(59 * time.Minute))
	settle(t, st)
	if a.received.Load() != 1 {
		t.Fatalf("tried %d times within the hour", a.received.Load())
	}
	if last, sets, _ := st.get(); sets != 0 || !last.IsZero() {
		t.Fatalf("a refused archive was kept as a backup at %v", last)
	}

	a.status.Store(http.StatusOK)
	st.set(noon.Add(time.Hour))
	waitFor(t, "the second try", func() bool { _, sets, _ := st.get(); return sets == 1 })
	if a.received.Load() != 2 {
		t.Errorf("tried %d times", a.received.Load())
	}
	if last, _, _ := st.get(); !last.Equal(noon.Add(time.Hour)) {
		t.Errorf("kept the backup as of %v", last)
	}
}

func tarOf(t *testing.T, raw []byte) *tar.Reader {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return tar.NewReader(gz)
}
