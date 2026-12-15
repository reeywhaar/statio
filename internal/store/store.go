// Package store is the database: one file, every query, and the migrations that shape it.
//
// It is the only package that writes SQL. Handlers do not build queries and nothing reaches
// past it into the file. See docs/storage.md.
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"

	"statio/internal/store/migrations"
)

// FileName is the one database.
const FileName = "statio.db"

// Store holds two pools over the same file.
//
// Events are written while somebody reads a year of them. WAL readers do not block writers, so a
// second pool keeps either from queueing behind the other for nothing.
type Store struct {
	// writer is capped at one. SQLite permits one writer regardless, and holding that at the
	// pool rather than discovering it as SQLITE_BUSY is the difference between a queue and a
	// retry loop.
	writer *sql.DB
	reader *sql.DB

	// now is injectable so expiry and retention are driven rather than slept through, and the
	// demo can stand still.
	now func() time.Time

	// changes counts writes a backup is for: events, and users, projects, types, keys and
	// tokens made, changed or deleted. Sessions are the process noticing itself, and do not
	// move it. See docs/backups.md.
	changes atomic.Uint64

	// wake asks the sweep to run now rather than on the hour: something was deleted, or a
	// retention shortened.
	wake chan struct{}

	// idMu keeps the last event id made of the clock, which the next never goes before.
	idMu   sync.Mutex
	lastMs int64
	seq    uint16
}

const readers = 4

// Open opens the database in dir, applies migrations, and verifies its pragmas.
//
// dir must already exist and is never created — see README.md.
func Open(dir string) (*Store, error) {
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%s does not exist: mount it, e.g. docker run -v statio-data:%s", dir, dir)
	case err != nil:
		return nil, fmt.Errorf("%s: %w", dir, err)
	case !info.IsDir():
		return nil, fmt.Errorf("%s is not a directory", dir)
	}

	path := filepath.Join(dir, FileName)

	writer, err := open(path, 1)
	if err != nil {
		return nil, err
	}
	reader, err := open(path, readers)
	if err != nil {
		writer.Close()
		return nil, err
	}

	s := &Store{writer: writer, reader: reader, now: time.Now, wake: make(chan struct{}, 1)}
	if err := migrations.Run(context.Background(), writer); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// open returns one pool with the pragmas set and checked.
func open(path string, maxOpen int) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	db.SetMaxOpenConns(maxOpen)

	for _, p := range []string{
		"journal_mode = WAL",
		"synchronous = NORMAL",
		"foreign_keys = ON",
		// Without this a single large write leaves a permanently huge -wal beside a database
		// that is mostly idle.
		"journal_size_limit = 67108864",
	} {
		if _, err := db.Exec("PRAGMA " + p); err != nil {
			db.Close()
			return nil, fmt.Errorf("pragma %s: %w", p, err)
		}
	}

	// A pragma is a request, not a guarantee, so every one is read back.
	if err := verify(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func verify(db *sql.DB) error {
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return fmt.Errorf("journal_mode is %q, not wal", mode)
	}
	var fk int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil {
		return err
	}
	if fk != 1 {
		return fmt.Errorf("foreign_keys is off")
	}
	return nil
}

// SetClock replaces the clock. Tests drive expiry with it, and the demo stills it.
func (s *Store) SetClock(now func() time.Time) { s.now = now }

// Now is the store's clock, in UTC.
func (s *Store) Now() time.Time { return s.now().UTC() }

// Close checkpoints the WAL and closes both pools.
//
// Readers first: SQLite checkpoints on its own when the last connection goes, and with a reader
// pool still open the writer is not the last, so the checkpoint is asked for explicitly.
// TRUNCATE leaves a stopped instance's directory holding one whole database rather than three
// files that have to be copied together.
func (s *Store) Close() error {
	var first error
	keep := func(err error) {
		if err != nil && first == nil {
			first = err
		}
	}
	if s.reader != nil {
		keep(s.reader.Close())
	}
	if s.writer != nil {
		// Best effort: the data is committed either way.
		if _, err := s.writer.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
			keep(fmt.Errorf("checkpoint: %w", err))
		}
		keep(s.writer.Close())
	}
	return first
}

// wakeSweep asks the sweep to run now. One already asked for is enough.
func (s *Store) wakeSweep() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// SweepWake is when somebody asked the sweep to run now.
func (s *Store) SweepWake() <-chan struct{} { return s.wake }

// changed records a write a backup should carry.
func (s *Store) changed() { s.changes.Add(1) }

// Changes is how many writes a backup should carry there have been since the process started.
func (s *Store) Changes() uint64 { return s.changes.Load() }

// unix is how every moment is stored: seconds in an INTEGER column.
func unix(t time.Time) int64 { return t.UTC().Unix() }

// inTx runs f in one write transaction.
func (s *Store) inTx(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// NewID is an id statio makes: a prefix saying what it names and 12 random hex characters. See
// docs/conventions.md.
func NewID(prefix string) string {
	var b [6]byte
	rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}

// Secret is 32 random bytes as hex: a session's cookie, a link's token, a token's or a key's
// secret part.
func Secret() string {
	var b [32]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Digest is what the database keeps of a secret: its SHA-256, so the file read by somebody else
// signs nobody in and sends no event.
func Digest(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// sameDigest compares two digests in constant time.
func sameDigest(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
