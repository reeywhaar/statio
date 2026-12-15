// Package backup snapshots the database and posts it to a backio agent. See docs/backups.md.
//
// statio holds no credential, no provider, no bucket and no retention policy: it decides when to
// back up and what goes in the archive, and everything after that is the agent's. A compromised
// container cannot read, overwrite or delete a single existing backup, because it has nothing to
// authenticate with and nothing to point at.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"statio/internal/app"
)

// Store is what a backup needs of the database.
type Store interface {
	// SnapshotTo writes one moment of the database, whole, to path.
	SnapshotTo(ctx context.Context, path string) error
	// Changes counts the writes a backup is for since this process started.
	Changes() uint64
	// LastBackup is when the agent last accepted an archive, zero when never.
	LastBackup(ctx context.Context) (time.Time, error)
	SetLastBackup(ctx context.Context, at time.Time) error
	Now() time.Time
}

const (
	// every is how long an archive lasts before the next is due: a day of events is what a lost
	// volume can cost, and sending on every event would be sending all the time.
	every = 24 * time.Hour

	// retry is how long a failed pass waits before the next try.
	retry = time.Hour

	// period is how often the loop looks. Each look is a comparison in memory.
	period = time.Minute

	// uploadTimeout is the agent's own UPLOAD_TIMEOUT default. It answers once the archive is on
	// the remote, so giving up sooner records a failure for an archive that is stored anyway.
	uploadTimeout = 30 * time.Minute

	// storeTimeout bounds reading and writing when the last backup was.
	storeTimeout = 10 * time.Second

	// member is the archive's one file, named as the data directory names the database, so
	// restoring is extracting it there.
	member = "statio.db"

	// scratch prefixes the directory a pass snapshots into.
	scratch = "backup-"
)

// Run posts an archive once a day when something was written, until ctx ends. With url empty
// it only clears what an earlier process left, and returns.
func Run(ctx context.Context, st Store, url, dataDir string, log *slog.Logger) {
	run(ctx, st, url, dataDir, log, period)
}

func run(ctx context.Context, st Store, url, dataDir string, log *slog.Logger, period time.Duration) {
	clearLeftovers(dataDir, log)
	if url == "" {
		return
	}
	ticker := time.NewTicker(period)
	defer ticker.Stop()

	var s schedule
	for {
		s.pass(ctx, st, url, dataDir, log)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// schedule is what the loop knows between passes.
type schedule struct {
	// read is whether last has been read from the store yet.
	read bool
	// last is when the agent last accepted an archive, zero when never.
	last time.Time
	// sent is whether an archive has been accepted since this process started, and changes
	// the count it was taken at. A restart counts as a write: the counter starts at zero and
	// cannot see what was written before it.
	sent    bool
	changes uint64
	// failed is when the last pass failed, zero after one that worked.
	failed time.Time
}

// due is whether an archive should go out now.
func (s schedule) due(now time.Time, changes uint64) bool {
	if !s.failed.IsZero() && now.Sub(s.failed) < retry {
		return false
	}
	if s.last.IsZero() {
		return true
	}
	if now.Sub(s.last) < every {
		return false
	}
	return !s.sent || changes != s.changes
}

func (s *schedule) pass(ctx context.Context, st Store, url, dataDir string, log *slog.Logger) {
	if !s.read {
		rctx, cancel := context.WithTimeout(ctx, storeTimeout)
		last, err := st.LastBackup(rctx)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				log.Error("the last backup's time could not be read", "error", err)
			}
			return
		}
		s.last, s.read = last, true
	}
	// Read before the snapshot is taken, so a write during it counts toward the next.
	changes := st.Changes()
	if !s.due(st.Now(), changes) {
		return
	}
	if err := send(ctx, st, url, dataDir); err != nil {
		if ctx.Err() == nil {
			s.failed = st.Now()
			log.Error("backup failed", "error", err)
		}
		return
	}
	s.last, s.sent, s.changes, s.failed = st.Now(), true, changes, time.Time{}
	log.Info("backup sent", "changes", changes)
	wctx, cancel := context.WithTimeout(ctx, storeTimeout)
	defer cancel()
	if err := st.SetLastBackup(wctx, s.last); err != nil {
		log.Error("the backup's time could not be kept", "error", err)
	}
}

// clearLeftovers removes the scratch of a pass the process died in. Its deferred removal never
// ran, and nothing else would: each one is a whole snapshot left on the volume. Before the url
// check, so turning backups off clears what they left behind too.
func clearLeftovers(dataDir string, log *slog.Logger) {
	left, _ := filepath.Glob(filepath.Join(dataDir, scratch+"*"))
	for _, dir := range left {
		if err := os.RemoveAll(dir); err != nil {
			log.Error("a backup's leftovers could not be removed", "dir", dir, "error", err)
		} else {
			log.Info("removed a backup's leftovers", "dir", dir)
		}
	}
}

func send(ctx context.Context, st Store, url, dataDir string) error {
	dir, err := os.MkdirTemp(dataDir, scratch)
	if err != nil {
		return fmt.Errorf("making the snapshot's directory: %w", err)
	}
	defer os.RemoveAll(dir)

	snapshot := filepath.Join(dir, member)
	if err := st.SnapshotTo(ctx, snapshot); err != nil {
		return fmt.Errorf("taking the snapshot: %w", err)
	}
	archive := filepath.Join(dir, "archive.tar.gz")
	if err := pack(snapshot, archive, st.Now()); err != nil {
		return fmt.Errorf("packing the snapshot: %w", err)
	}
	// Sent from the file, so the pass holds a buffer rather than the database, twice.
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, uploadTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, f)
	if err != nil {
		return err
	}
	// A file is not a body net/http can size on its own, and an agent may refuse a chunked one.
	req.ContentLength = info.Size()
	req.Header.Set("Content-Type", "application/gzip")
	req.Header.Set("User-Agent", app.Name+"/"+app.Version)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("posting the archive: %w", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the agent answered %s", resp.Status)
	}
	return nil
}

// pack writes the snapshot to dst as a gzipped tar, streamed rather than read whole.
//
// Level 1: a pass long enough to overlap the next one is the thing that must not happen, and the
// levels above it spend CPU proportional to the file for a few percent.
//
// Members are mode 0600 and there are no directory entries, so extracting cannot re-chmod a data
// directory that already exists.
func pack(src, dst string, at time.Time) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()

	gz, err := gzip.NewWriterLevel(out, gzip.BestSpeed)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{
		Name:    member,
		Mode:    0o600,
		Size:    info.Size(),
		ModTime: at.UTC(),
	}); err != nil {
		return err
	}
	if _, err := io.Copy(tw, in); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	return out.Close()
}
