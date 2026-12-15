// Package cli is the command line: the server, the demo, letting somebody in from a shell, and
// the question a container asks of it.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"statio/internal/api"
	"statio/internal/app"
	"statio/internal/backup"
	"statio/internal/config"
	"statio/internal/geo"
	"statio/internal/ingest"
	"statio/internal/rdap"
	"statio/internal/store"
)

const usage = `usage: statio <command>

  serve                          run the server
  demo                           run the server over an invented past; see docs/demo.md
  user reset [name]              a link, good for a day, making an admin, or setting that user's password
  user invite [name] [--admin]   a link, good for a day, letting somebody in
  healthcheck                    ask the running server whether it is well
  version                        print the version this binary was built from
`

// Execute runs the command line and returns a process exit code.
func Execute(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	var err error
	switch args[0] {
	case "serve":
		err = Serve(nil)
	case "demo":
		err = demo()
	case "user":
		err = user(args[1:])
	case "healthcheck":
		err = healthcheck()
	case "version":
		fmt.Println(app.Version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	if errors.Is(err, errUsage) {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, app.Name+":", err)
		return 1
	}
	return 0
}

var errUsage = errors.New("usage")

// newLog is JSON, so a line is a record a collector reads field by field.
func newLog(level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level, ReplaceAttr: readable}))
}

// Prepared is what Serve hands a caller that fills the store first, the demo: the store, open,
// and the clock and the lookups it may stand in for.
type Prepared struct {
	Config   *config.Config
	Log      *slog.Logger
	Store    *store.Store
	Networks *rdap.Lookup
	// Countries is set by the caller to stand in for the country file; nil reads STATIO_GEOIP.
	Countries ingest.Countries
	// Background runs beside the server until it stops.
	Background []func(context.Context)
}

// Serve runs the server until it is told to stop. prepare, when given, runs once the store is
// open and before anything is served.
func Serve(prepare func(context.Context, *Prepared) error) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := newLog(cfg.LogLevel)

	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	networks := rdap.New(st, log)
	defer networks.Close()
	p := &Prepared{Config: cfg, Log: log, Store: st, Networks: networks}
	if prepare != nil {
		if err := prepare(ctx, p); err != nil {
			return err
		}
	}

	var countries *geo.Countries
	if p.Countries == nil {
		countries = geo.New(geo.Mode(cfg.GeoIP), cfg.GeoIPPath, cfg.DataDir, log)
		p.Countries = countries
	}

	if err := offerLink(ctx, cfg, st, log); err != nil {
		return err
	}
	if cfg.PublicURL.Scheme != "https" {
		log.Warn("the public url is http, so the session cookie goes without Secure", "url", cfg.PublicURL.String())
	}

	spa, err := api.NewSPA(bundle(log))
	if err != nil {
		return err
	}
	in := ingest.New(st, p.Countries, log)
	srv := &http.Server{
		Addr:              app.ListenAddr,
		Handler:           api.New(cfg, log, st, spa, in, networks),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Waited on below, so nothing is still writing when the database closes.
	var background sync.WaitGroup
	background.Go(func() { in.Run(ctx) })
	background.Go(func() { sweep(ctx, st, log) })
	background.Go(func() { backup.Run(ctx, st, cfg.BackupURL, cfg.DataDir, log) })
	if countries != nil {
		background.Go(func() { countries.Run(ctx) })
	}
	for _, f := range p.Background {
		background.Go(func() { f(ctx) })
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("statio started", "addr", app.ListenAddr, "version", app.Version,
			"url", cfg.PublicURL.String(), "data", cfg.DataDir, "geoip", cfg.GeoIP, "backups", cfg.BackupURL != "")
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		stop()
		background.Wait()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		// Bounded, or one slow request costs the full kill timeout every deploy.
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		log.Info("statio stopping")
		err := srv.Shutdown(shutdown)
		background.Wait()
		return err
	}
}

// offerLink logs the server's own link when no admin can sign in: the only way into a new
// instance, and the one place a link is logged. See docs/deploy.md.
func offerLink(ctx context.Context, cfg *config.Config, st *store.Store, log *slog.Logger) error {
	ok, err := st.CanSignIn(ctx)
	if err != nil || ok {
		return err
	}
	token, expires, err := st.AdminLink(ctx)
	if err != nil {
		return err
	}
	log.Info("no admin yet: open this link to make one", "link", cfg.PublicURL.String()+api.LinkPath(token),
		"expires", time.Unix(expires, 0).UTC().Format(time.RFC3339))
	return nil
}

// bundle is the built frontend: the image's, or a checkout's own web/dist. Neither is the
// placeholder page, said once at startup.
func bundle(log *slog.Logger) fs.FS {
	for _, dir := range []string{app.WebDir, "web/dist"} {
		if _, err := os.Stat(dir); err == nil {
			return os.DirFS(dir)
		}
	}
	log.Warn("no web directory: browsers get the placeholder page instead of the app", "dir", app.WebDir)
	return nil
}

// sweep deletes what has lapsed or is past its project's retention: at start, every hour, and
// right after something is deleted or a retention shortened.
func sweep(ctx context.Context, st *store.Store, log *slog.Logger) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		if n, err := st.SweepAuth(ctx); err != nil && ctx.Err() == nil {
			log.Error("lapsed sessions and links could not be swept", "error", err.Error())
		} else if n > 0 {
			log.Info("lapsed agent tokens deleted", "count", n)
		}
		if err := st.SweepNetworks(ctx); err != nil && ctx.Err() == nil {
			log.Error("old registry answers could not be swept", "error", err.Error())
		}
		if out, err := st.Sweep(ctx); err != nil && ctx.Err() == nil {
			log.Error("old events could not be swept", "error", err.Error())
		} else if out.Events > 0 || out.Projects > 0 {
			log.Info("old events deleted", "events", out.Events, "visitors", out.Visitors, "projects", out.Projects)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-st.SweepWake():
		}
	}
}

// readable writes a duration as one reads it, "1.2s", rather than as a count of nanoseconds.
func readable(_ []string, a slog.Attr) slog.Attr {
	if a.Value.Kind() == slog.KindDuration {
		return slog.String(a.Key, a.Value.Duration().String())
	}
	return a
}

// healthcheck is what HEALTHCHECK runs: a second process asking the first, so the image needs
// no HTTP client and a wedged server fails it.
func healthcheck() error {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://127.0.0.1" + app.ListenAddr + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz answered %s", resp.Status)
	}
	return nil
}

// user makes a password link from a shell beside the server, which writes the same database.
func user(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()

	var (
		token string
		what  string
	)
	switch args[0] {
	case "reset":
		switch len(args) {
		case 1:
			if token, _, err = st.AdminLink(ctx); err != nil {
				return err
			}
			what = "This link makes an admin, of a new name or an existing user, who chooses the password"
		case 2:
			if token, _, err = st.ResetNamed(ctx, args[1]); err != nil {
				return err
			}
			what = "This link sets " + args[1] + "'s password; until it is used they cannot sign in"
		default:
			return errUsage
		}
	case "invite":
		var (
			name  string
			admin bool
		)
		for _, a := range args[1:] {
			switch {
			case a == "--admin":
				admin = true
			case name == "" && a != "" && a[0] != '-':
				name = a
			default:
				return errUsage
			}
		}
		if token, _, err = st.Invite(ctx, "", name, admin); err != nil {
			return err
		}
		what = "This link lets somebody in"
		if name != "" {
			what += " as " + name
		}
		if admin {
			what += ", an admin"
		}
	default:
		return errUsage
	}
	fmt.Printf("%s. It works once, for a day:\n\n  %s\n\n", what, cfg.PublicURL.String()+api.LinkPath(token))
	return nil
}
