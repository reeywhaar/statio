package store

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Users, their password links and their sessions. See docs/deploy.md.

// Kinds of password link.
const (
	// LinkAdmin is the server's own: the startup line's, or `statio user reset` with no name. It
	// makes an admin, of a new name or an existing user.
	LinkAdmin = "admin"
	// LinkInvitation lets somebody in, under a name it was made for or one they choose.
	LinkInvitation = "invitation"
	// LinkReset is for a user whose password an admin took away.
	LinkReset = "reset"
)

const (
	// LinkLife is how long a password link works, once.
	LinkLife = 24 * time.Hour
	// SessionLife is how long a sign-in lasts without a visit.
	SessionLife = 30 * 24 * time.Hour
	// sessionRefresh is how often a visit moves its end on and notes where it came from, so not
	// every request is a write and a cookie. A visit from another address notes it at once.
	sessionRefresh = time.Hour

	userAgentMax = 400
	ipMax        = 64
	// passwordMin and passwordMax are the length of a password in bytes. bcrypt reads 72 and no
	// more, so a longer one is refused rather than signed in with by any password it starts with.
	passwordMin = 8
	passwordMax = 72
)

// BcryptCost is a var so tests can lower it: a suite that signs in dozens of times would
// otherwise spend its run in the hash it is not testing.
var BcryptCost = 12

var (
	decoyOnce sync.Once
	decoy     []byte
)

// decoyHash is what a name nobody has is checked against, so a refusal takes as long either way
// and how long it took says nothing of which names there are.
func decoyHash() []byte {
	decoyOnce.Do(func() { decoy, _ = bcrypt.GenerateFromPassword([]byte("decoy"), BcryptCost) })
	return decoy
}

var (
	errRefused = Refused("That name and password do not match.")
	// errLinkDead is the one refusal for a link used, revoked, replaced, expired or never made:
	// telling them apart would tell a stranger which tokens were real.
	errLinkDead = NotFound("That link has been used, revoked or has expired. Ask an admin for a new one, or, on the server, run statio user reset in the container.")
	// ErrNoSession is a cookie that names no live session.
	ErrNoSession = errors.New("no such session")
)

// namePattern keeps a name something to type at a sign-in form.
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// UserName lowercases and checks a name.
func UserName(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	if !namePattern.MatchString(name) {
		return "", Invalid("A name is up to 64 letters, digits, dots, dashes and underscores, starting with a letter or digit.")
	}
	return name, nil
}

func hashPassword(password string) (string, error) {
	switch {
	case len(password) < passwordMin:
		return "", Invalid("A password is at least %d characters.", passwordMin)
	case len(password) > passwordMax:
		return "", Invalid("A password is at most %d bytes.", passwordMax)
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost)
	return string(h), err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// User is somebody who signs in.
type User struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Admin bool   `json:"admin"`
	// Zone is the zone they read the dashboard's times in: ZoneUTC or ZoneLocal.
	Zone string `json:"zone"`
}

// The zones a user reads the dashboard's times in: UTC, or their browser's own, which only the
// browser knows. It is the times that change; the dashboard's hours, days and months are UTC's.
const (
	ZoneUTC   = "utc"
	ZoneLocal = "local"
)

// SetZone is the zone the user reads the dashboard's times in, from now on and on every device.
func (s *Store) SetZone(ctx context.Context, id, zone string) (User, error) {
	if zone != ZoneUTC && zone != ZoneLocal {
		return User{}, Invalid("A zone is %s or %s.", ZoneUTC, ZoneLocal)
	}
	res, err := s.writer.ExecContext(ctx, `UPDATE users SET zone = ? WHERE id = ?`, zone, id)
	if err != nil {
		return User{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return User{}, NotFound("There is no such user.")
	}
	s.changed()
	return s.User(ctx, id)
}

// queryer is a pool or a transaction: what reads inside a write see the write.
type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// signsIn is how many admins have a password: the ways into an instance.
func signsIn(ctx context.Context, q queryer) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE admin = 1 AND password_hash != ''`).Scan(&n)
	return n, err
}

// CanSignIn reports whether an admin can: nothing else decides whether the startup line offers
// a link.
func (s *Store) CanSignIn(ctx context.Context) (bool, error) {
	n, err := signsIn(ctx, s.reader)
	return n > 0, err
}

// User is the user with this id.
func (s *Store) User(ctx context.Context, id string) (User, error) {
	var u User
	err := s.reader.QueryRowContext(ctx, `SELECT id, name, admin, zone FROM users WHERE id = ?`, id).Scan(&u.ID, &u.Name, &u.Admin, &u.Zone)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, NotFound("There is no such user.")
	}
	return u, err
}

// AdminLink makes the server's own link and returns its token, readable this once; an earlier
// one stops working.
func (s *Store) AdminLink(ctx context.Context) (string, int64, error) {
	token := Secret()
	expires := unix(s.Now().Add(LinkLife))
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM password_links WHERE kind = ?`, LinkAdmin); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO password_links (id, digest, kind, admin, created_at, expires_at) VALUES (?, ?, ?, 1, ?, ?)`,
			NewID("i_"), Digest(token), LinkAdmin, unix(s.Now()), expires)
		return err
	})
	return token, expires, err
}

// EnsureUser makes a user with this password unless one has the name, and returns them: the
// demo's, so it opens with sign-ins somebody can be told.
func (s *Store) EnsureUser(ctx context.Context, name, password string, admin bool) (User, error) {
	name, err := UserName(name)
	if err != nil {
		return User{}, err
	}
	var u User
	err = s.reader.QueryRowContext(ctx, `SELECT id, name, admin, zone FROM users WHERE name = ?`, name).Scan(&u.ID, &u.Name, &u.Admin, &u.Zone)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return User{}, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}
	u = User{ID: NewID("u_"), Name: name, Admin: admin, Zone: ZoneUTC}
	if _, err := s.writer.ExecContext(ctx, `INSERT INTO users (id, name, password_hash, admin, created_at) VALUES (?, ?, ?, ?, ?)`,
		u.ID, u.Name, hash, u.Admin, unix(s.Now())); err != nil {
		return User{}, err
	}
	s.changed()
	return u, nil
}

// Authenticate is the user a name and password are, or a refusal, in the same time for a wrong
// password, a name nobody has and a user without one.
func (s *Store) Authenticate(ctx context.Context, name, password string) (User, error) {
	var (
		u    User
		hash string
	)
	if name, err := UserName(name); err == nil {
		err := s.reader.QueryRowContext(ctx, `SELECT id, name, admin, zone, password_hash FROM users WHERE name = ?`, name).Scan(&u.ID, &u.Name, &u.Admin, &u.Zone, &hash)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return User{}, err
		}
	}
	if hash == "" {
		bcrypt.CompareHashAndPassword(decoyHash(), []byte(password))
		return User{}, errRefused
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, errRefused
	}
	return u, nil
}

// CheckPassword is nil when password is the user's own.
func (s *Store) CheckPassword(ctx context.Context, userID, password string) error {
	var hash string
	err := s.reader.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if hash == "" || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return Invalid("That is not your current password.")
	}
	return nil
}

// LinkView is what a link's page is told before anybody types a password into it.
type LinkView struct {
	Kind string `json:"kind"`
	// Name is who it is for: a reset's user, or the name an invitation was made for. "" when the
	// page asks for one.
	Name    string `json:"name"`
	Expires int64  `json:"expires"`
}

type link struct {
	id, kind, userID, name, byID string
	admin                        bool
	created, expires             int64
}

// liveLink is the link a token is, while it works.
func (s *Store) liveLink(ctx context.Context, q queryer, token string) (link, error) {
	var (
		l            link
		userID, byID sql.NullString
		dg           string
	)
	err := q.QueryRowContext(ctx, `SELECT id, digest, kind, user_id, name, admin, by_id, created_at, expires_at FROM password_links WHERE digest = ? AND expires_at > ?`,
		Digest(token), unix(s.Now())).Scan(&l.id, &dg, &l.kind, &userID, &l.name, &l.admin, &byID, &l.created, &l.expires)
	if errors.Is(err, sql.ErrNoRows) {
		return link{}, errLinkDead
	}
	if err != nil {
		return link{}, err
	}
	// Found by its digest already; compared again in constant time all the same.
	if subtle.ConstantTimeCompare([]byte(dg), []byte(Digest(token))) != 1 {
		return link{}, errLinkDead
	}
	l.userID, l.byID = userID.String, byID.String
	return l, nil
}

// linkName is who a link is for, when it says.
func linkName(ctx context.Context, q queryer, l link) (string, error) {
	if l.kind != LinkReset {
		return l.name, nil
	}
	var name string
	err := q.QueryRowContext(ctx, `SELECT name FROM users WHERE id = ?`, l.userID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// Link is what a live link is for, or a refusal that it is dead.
func (s *Store) Link(ctx context.Context, token string) (LinkView, error) {
	l, err := s.liveLink(ctx, s.reader, token)
	if err != nil {
		return LinkView{}, err
	}
	name, err := linkName(ctx, s.reader, l)
	if err != nil {
		return LinkView{}, err
	}
	return LinkView{Kind: l.kind, Name: name, Expires: l.expires}, nil
}

// UseLink spends a link on a name and a password, and returns the user who now has it: a new one
// from an invitation, the one a reset is for, and from the server's own, either, made an admin.
//
// The name and password are checked before the link is touched, so a typo leaves it unspent, and
// it is spent in the same transaction as the password, so two requests racing on one link set one.
func (s *Store) UseLink(ctx context.Context, token, name, password string) (User, error) {
	v, err := s.Link(ctx, token)
	if err != nil {
		return User{}, err
	}
	if v.Name == "" {
		if name, err = UserName(name); err != nil {
			return User{}, err
		}
	}
	hash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}
	var out User
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		l, err := s.liveLink(ctx, tx, token)
		if err != nil {
			return err
		}
		var id string
		switch l.kind {
		case LinkReset:
			id = l.userID
		case LinkInvitation:
			if l.name != "" {
				name = l.name
			}
			var taken int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE name = ?`, name).Scan(&taken); err != nil {
				return err
			}
			if taken > 0 {
				return Conflict("There is a user called %s already. Choose another name.", name)
			}
		case LinkAdmin:
			err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE name = ?`, name).Scan(&id)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		if id == "" {
			id = NewID("u_")
			if _, err := tx.ExecContext(ctx, `INSERT INTO users (id, name, admin, created_at) VALUES (?, ?, ?, ?)`, id, name, l.admin, unix(s.Now())); err != nil {
				return err
			}
		} else if l.kind == LinkAdmin {
			if _, err := tx.ExecContext(ctx, `UPDATE users SET admin = 1 WHERE id = ?`, id); err != nil {
				return err
			}
		}
		if err := setPassword(ctx, tx, id, hash, ""); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM password_links WHERE id = ?`, l.id); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT id, name, admin, zone FROM users WHERE id = ?`, id).Scan(&out.ID, &out.Name, &out.Admin, &out.Zone)
	})
	if err == nil {
		s.changed()
	}
	return out, err
}

// setPassword gives a user a password, or takes it away with "", and ends their sessions but the
// one whose cookie's digest is keep, "" for none, and any reset link of theirs: a password set
// any way ends the asking for one.
func setPassword(ctx context.Context, tx *sql.Tx, userID, hash, keep string) error {
	res, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NotFound("There is no such user.")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND digest != ?`, userID, keep); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM password_links WHERE kind = ? AND user_id = ?`, LinkReset, userID)
	return err
}

// SetPassword replaces a user's password, and ends their sessions but keep, the cookie of the one
// asking: what somebody changing a password they think was seen wants.
func (s *Store) SetPassword(ctx context.Context, userID, password, keep string) error {
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error { return setPassword(ctx, tx, userID, hash, Digest(keep)) })
}

// Invitation is a password link an admin made, as the list shows it: never its token.
type Invitation struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Name is who it is for: a reset's user, or the name an invitation was made for. "" when the
	// invitee chooses.
	Name  string `json:"name"`
	Admin bool   `json:"admin"`
	// By is who made it, or "" from the command line or once they are gone.
	By      string `json:"by"`
	Created int64  `json:"created"`
	Expires int64  `json:"expires"`
}

func invitationOf(ctx context.Context, q queryer, l link) (Invitation, error) {
	name, err := linkName(ctx, q, l)
	if err != nil {
		return Invitation{}, err
	}
	v := Invitation{ID: l.id, Kind: l.kind, Name: name, Admin: l.admin, Created: l.created, Expires: l.expires}
	if l.byID != "" {
		if err := q.QueryRowContext(ctx, `SELECT name FROM users WHERE id = ?`, l.byID).Scan(&v.By); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return Invitation{}, err
		}
	}
	return v, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Invite makes a link letting somebody in, under name, or "" for one they choose, and returns
// its token, readable this once. byID is who made it, "" from the command line.
func (s *Store) Invite(ctx context.Context, byID, name string, admin bool) (string, Invitation, error) {
	if strings.TrimSpace(name) != "" {
		var err error
		if name, err = UserName(name); err != nil {
			return "", Invitation{}, err
		}
	} else {
		name = ""
	}
	token := Secret()
	var v Invitation
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if name != "" {
			var taken int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE name = ?`, name).Scan(&taken); err != nil {
				return err
			}
			if taken > 0 {
				return Conflict("There is a user called %s already.", name)
			}
		}
		now := unix(s.Now())
		l := link{id: NewID("i_"), kind: LinkInvitation, name: name, admin: admin, byID: byID, created: now, expires: now + int64(LinkLife/time.Second)}
		if _, err := tx.ExecContext(ctx, `INSERT INTO password_links (id, digest, kind, name, admin, by_id, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			l.id, Digest(token), l.kind, l.name, l.admin, nullable(byID), l.created, l.expires); err != nil {
			return err
		}
		var err error
		v, err = invitationOf(ctx, tx, l)
		return err
	})
	return token, v, err
}

// Reset takes another user's password away, ends their sessions, and returns the token of a link
// they set a new one from, replacing an earlier one. Until it is used they are locked out, and
// after it lapses too. One's own password is changed with the current one instead.
func (s *Store) Reset(ctx context.Context, byID, id string) (string, Invitation, error) {
	if id == byID {
		return "", Invitation{}, Invalid("Your own password is changed with the current one, under Settings.")
	}
	token := Secret()
	var v Invitation
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := setPassword(ctx, tx, id, "", ""); err != nil {
			return err
		}
		now := unix(s.Now())
		l := link{id: NewID("i_"), kind: LinkReset, userID: id, byID: byID, created: now, expires: now + int64(LinkLife/time.Second)}
		if _, err := tx.ExecContext(ctx, `INSERT INTO password_links (id, digest, kind, user_id, by_id, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			l.id, Digest(token), l.kind, id, nullable(byID), l.created, l.expires); err != nil {
			return err
		}
		var err error
		v, err = invitationOf(ctx, tx, l)
		return err
	})
	return token, v, err
}

// ResetNamed is Reset from the command line, for a user named there.
func (s *Store) ResetNamed(ctx context.Context, name string) (string, Invitation, error) {
	name, err := UserName(name)
	if err != nil {
		return "", Invitation{}, err
	}
	var id string
	err = s.reader.QueryRowContext(ctx, `SELECT id FROM users WHERE name = ?`, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", Invitation{}, NotFound("There is no user called %s.", name)
	}
	if err != nil {
		return "", Invitation{}, err
	}
	return s.Reset(ctx, "", id)
}

// RevokeInvitation ends an invitation or a reset link. Whoever a reset was for stays without a
// password, locked out, until another is made.
func (s *Store) RevokeInvitation(ctx context.Context, id string) error {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM password_links WHERE id = ? AND kind != ? AND expires_at > ?`, id, LinkAdmin, unix(s.Now()))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NotFound("There is no such invitation; it may have been used, revoked or have expired.")
	}
	return nil
}

// UserView is a user as the admins' list shows them.
type UserView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Admin   bool   `json:"admin"`
	Created int64  `json:"created"`
	// HasPassword is false for one reset, or locked out.
	HasPassword bool `json:"hasPassword"`
	// LastSeen is when one of their sessions was last used, or 0 with none.
	LastSeen int64 `json:"lastSeen"`
	Projects int   `json:"projects"`
}

const userViewQuery = `
SELECT u.id, u.name, u.admin, u.created_at, u.password_hash != '',
	coalesce((SELECT max(last_seen_at) FROM sessions WHERE user_id = u.id AND expires_at > ?), 0),
	(SELECT count(*) FROM projects WHERE user_id = u.id AND deleted_at = 0)
FROM users u`

func scanUserView(sc interface{ Scan(...any) error }) (UserView, error) {
	var v UserView
	err := sc.Scan(&v.ID, &v.Name, &v.Admin, &v.Created, &v.HasPassword, &v.LastSeen, &v.Projects)
	return v, err
}

// Users is every user, by name, and the invitations and resets that still work, newest first.
func (s *Store) Users(ctx context.Context) ([]UserView, []Invitation, error) {
	now := unix(s.Now())
	rows, err := s.reader.QueryContext(ctx, userViewQuery+` ORDER BY u.name`, now)
	if err != nil {
		return nil, nil, err
	}
	users := []UserView{}
	for rows.Next() {
		v, err := scanUserView(rows)
		if err != nil {
			rows.Close()
			return nil, nil, err
		}
		users = append(users, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	rows, err = s.reader.QueryContext(ctx, `SELECT id, kind, coalesce(user_id, ''), name, admin, coalesce(by_id, ''), created_at, expires_at
		FROM password_links WHERE kind != ? AND expires_at > ? ORDER BY created_at DESC`, LinkAdmin, now)
	if err != nil {
		return nil, nil, err
	}
	var links []link
	for rows.Next() {
		var l link
		if err := rows.Scan(&l.id, &l.kind, &l.userID, &l.name, &l.admin, &l.byID, &l.created, &l.expires); err != nil {
			rows.Close()
			return nil, nil, err
		}
		links = append(links, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	invitations := []Invitation{}
	for _, l := range links {
		v, err := invitationOf(ctx, s.reader, l)
		if err != nil {
			return nil, nil, err
		}
		invitations = append(invitations, v)
	}
	return users, invitations, nil
}

// lastWayIn refuses a change that would leave no admin with a password: the startup line would
// let somebody back in, but a click should not be what makes it needed.
func lastWayIn(ctx context.Context, tx *sql.Tx, id string) error {
	var admin, hasPassword bool
	var name string
	err := tx.QueryRowContext(ctx, `SELECT name, admin, password_hash != '' FROM users WHERE id = ?`, id).Scan(&name, &admin, &hasPassword)
	if errors.Is(err, sql.ErrNoRows) {
		return NotFound("There is no such user.")
	}
	if err != nil {
		return err
	}
	if !admin || !hasPassword {
		return nil
	}
	n, err := signsIn(ctx, tx)
	if err != nil {
		return err
	}
	if n == 1 {
		return Conflict("%s is the only admin who can sign in. Make another user an admin first, or invite one and wait for them to set a password.", name)
	}
	return nil
}

// SetAdmin makes a user an admin, or not.
func (s *Store) SetAdmin(ctx context.Context, id string, admin bool) (UserView, error) {
	var v UserView
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if !admin {
			if err := lastWayIn(ctx, tx, id); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, `UPDATE users SET admin = ? WHERE id = ?`, admin, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return NotFound("There is no such user.")
		}
		v, err = scanUserView(tx.QueryRowContext(ctx, userViewQuery+` WHERE u.id = ?`, unix(s.Now()), id))
		return err
	})
	if err == nil {
		s.changed()
	}
	return v, err
}

// DeleteUser removes a user, their sessions, tokens and the links they made or that were for
// them, and their projects with everything in them: a project is one user's, and nobody could see
// it afterwards. The projects are marked here and their rows go in batches, by the sweep.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := lastWayIn(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET deleted_at = ? WHERE user_id = ? AND deleted_at = 0`, unix(s.Now()), id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM keys WHERE project_seq IN (SELECT seq FROM projects WHERE user_id = ?)`, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
		return err
	})
	if err == nil {
		s.changed()
		s.wakeSweep()
	}
	return err
}

// Client is where a request came from: what a session notes of the browser holding it.
type Client struct {
	IP        string
	UserAgent string
}

// StartSession signs a user in, and returns the cookie, readable this once, and when it ends.
func (s *Store) StartSession(ctx context.Context, userID string, from Client) (string, int64, error) {
	cookie := Secret()
	now := unix(s.Now())
	expires := now + int64(SessionLife/time.Second)
	_, err := s.writer.ExecContext(ctx, `INSERT INTO sessions (id, digest, user_id, created_at, last_seen_at, expires_at, ip, user_agent) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		NewID("s_"), Digest(cookie), userID, now, now, expires, truncate(from.IP, ipMax), truncate(from.UserAgent, userAgentMax))
	if err != nil {
		return "", 0, err
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE users SET last_seen_at = ? WHERE id = ?`, now, userID)
	return cookie, expires, nil
}

// SessionView is a session as a request knows it: when its cookie should now end, 0 when it need
// not be set again.
type SessionView struct {
	ID      string
	Refresh int64
}

// Session is the user a cookie signs in, or ErrNoSession. A visit moves its end on, and notes
// where it came from, an hour after the last that did, or at once from another address.
func (s *Store) Session(ctx context.Context, cookie string, from Client) (User, SessionView, error) {
	var (
		u              User
		v              SessionView
		ip             string
		lastSeen, ends int64
	)
	now := unix(s.Now())
	err := s.reader.QueryRowContext(ctx, `SELECT s.id, s.ip, s.last_seen_at, s.expires_at, u.id, u.name, u.admin, u.zone
		FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.digest = ?`, Digest(cookie)).
		Scan(&v.ID, &ip, &lastSeen, &ends, &u.ID, &u.Name, &u.Admin, &u.Zone)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && ends <= now) {
		return User{}, SessionView{}, ErrNoSession
	}
	if err != nil {
		return User{}, SessionView{}, err
	}
	fromIP := truncate(from.IP, ipMax)
	if now-lastSeen < int64(sessionRefresh/time.Second) && fromIP == ip {
		return u, v, nil
	}
	refresh := now + int64(SessionLife/time.Second)
	if _, err := s.writer.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ?, expires_at = ?, ip = ?, user_agent = ? WHERE id = ?`,
		now, refresh, fromIP, truncate(from.UserAgent, userAgentMax), v.ID); err != nil {
		// Signed in, and the visit not written down: a session that may end an hour early, where
		// one refused because the disk is full would be worse.
		return u, v, nil
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE users SET last_seen_at = ? WHERE id = ?`, now, u.ID)
	v.Refresh = refresh
	return u, v, nil
}

// EndSession signs a cookie's session out. One already gone is not an error: a sign-out is about
// what comes next.
func (s *Store) EndSession(ctx context.Context, cookie string) error {
	_, err := s.writer.ExecContext(ctx, `DELETE FROM sessions WHERE digest = ?`, Digest(cookie))
	return err
}

// SessionInfo is one of a user's sessions, as their list shows it. Device is filled by whoever
// shows it, from UserAgent.
type SessionInfo struct {
	ID        string `json:"id"`
	Current   bool   `json:"current"`
	IP        string `json:"ip"`
	Device    string `json:"device"`
	UserAgent string `json:"userAgent"`
	Created   int64  `json:"created"`
	LastSeen  int64  `json:"lastSeen"`
	Expires   int64  `json:"expires"`
}

// Sessions are a user's live ones, the one used last first; current is the asking one's ID.
func (s *Store) Sessions(ctx context.Context, userID, current string) ([]SessionInfo, error) {
	rows, err := s.reader.QueryContext(ctx, `SELECT id, ip, user_agent, created_at, last_seen_at, expires_at FROM sessions
		WHERE user_id = ? AND expires_at > ? ORDER BY last_seen_at DESC, created_at DESC`, userID, unix(s.Now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SessionInfo{}
	for rows.Next() {
		var x SessionInfo
		if err := rows.Scan(&x.ID, &x.IP, &x.UserAgent, &x.Created, &x.LastSeen, &x.Expires); err != nil {
			return nil, err
		}
		x.Current = x.ID == current
		out = append(out, x)
	}
	return out, rows.Err()
}

// EndSessionByID signs out one of a user's sessions by its ID, the asking one too. Only their own
// are looked through, so another user's is no such session.
func (s *Store) EndSessionByID(ctx context.Context, userID, id string) error {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND id = ?`, userID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NotFound("There is no such session; it may have been signed out already.")
	}
	return nil
}

// EndOtherSessions signs a user out everywhere but keep, the asking cookie, and says how many went.
func (s *Store) EndOtherSessions(ctx context.Context, userID, keep string) (int, error) {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND digest != ?`, userID, Digest(keep))
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// SweepAuth deletes lapsed sessions and links, which are already unusable, and temporary tokens
// past working, and says how many tokens went.
func (s *Store) SweepAuth(ctx context.Context) (int, error) {
	now := unix(s.Now())
	if _, err := s.writer.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now); err != nil {
		return 0, err
	}
	if _, err := s.writer.ExecContext(ctx, `DELETE FROM password_links WHERE expires_at <= ?`, now); err != nil {
		return 0, err
	}
	res, err := s.writer.ExecContext(ctx, `DELETE FROM tokens WHERE temporary = 1 AND expires_at <= ?`, now)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
