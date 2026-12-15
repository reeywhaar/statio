package demo

import (
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

// liveVisitor is an invented visitor of the present: a browser with cookies of its own, so the
// sample site knows them again when they come back.
type liveVisitor struct {
	client   *http.Client
	agent    string
	ip       string
	language string
	// name is what they sign in with, one in eight, once; "" for nobody.
	name     string
	signedIn bool
}

// Visit browses the sample site as invented visitors until ctx ends: a visit every few seconds,
// now and then a crawler. Each page, like and play goes through the site, which sends it to statio
// as any site would.
func (d *Demo) Visit(ctx context.Context) {
	r := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 1))
	var regulars []*liveVisitor
	answering := false
	for {
		if !sleep(ctx, d.step*time.Duration(2+r.IntN(6))) {
			return
		}
		var err error
		if r.Float64() < 0.1 {
			err = d.crawl(ctx, r)
		} else {
			var v *liveVisitor
			if len(regulars) > 0 && r.Float64() < 0.35 {
				v = pick(r, regulars)
			} else {
				v = newLiveVisitor(r)
				regulars = append(regulars, v)
				if len(regulars) > 200 {
					regulars = regulars[1:]
				}
			}
			err = d.browse(ctx, r, v)
		}
		// Said when it changes, rather than at every visit.
		switch {
		case ctx.Err() != nil:
		case err != nil && answering:
			d.log.Warn("the sample site stopped answering the stand-in for visitors", "error", err)
			answering = false
		case err != nil && !answering:
			d.log.Debug("the sample site does not answer the stand-in for visitors", "error", err)
		case err == nil && !answering:
			d.log.Info("the stand-in for visitors is browsing the sample site", "site", d.cfg.Site)
			answering = true
		}
	}
}

func newLiveVisitor(r *rand.Rand) *liveVisitor {
	jar, _ := cookiejar.New(nil)
	b := pickBlock(r)
	v := &liveVisitor{
		client:   &http.Client{Jar: jar, Timeout: 5 * time.Second},
		agent:    pickAgent(r, people).value,
		ip:       b.host(r).String(),
		language: languages[b.country],
	}
	if r.Float64() < 0.125 {
		v.name = pick(r, members)
	}
	return v
}

// browse is one visit: a page or a few, from somewhere, maybe a like or a play.
func (d *Demo) browse(ctx context.Context, r *rand.Rand, v *liveVisitor) error {
	g := &pastOf{r: r, site: &harborTapes}
	src := g.ordinary()
	p := harborTapes.pages[r.IntN(len(harborTapes.pages))]
	if src.landing != nil {
		p = *src.landing
	}
	referer := src.referrer
	for i := range 1 + r.IntN(4) {
		target := d.cfg.Site + p.path
		if i == 0 && !src.campaign.Empty() {
			target += "?" + url.Values{
				"utm_source": {src.campaign.Source}, "utm_medium": {src.campaign.Medium}, "utm_campaign": {src.campaign.Name},
			}.Encode()
		}
		if err := v.do(ctx, http.MethodGet, target, referer, http.StatusOK); err != nil {
			return err
		}
		// A browser names the page it is on, here as the visitor saw it.
		referer = strings.TrimSuffix(d.cfg.SiteURL, "/") + p.path
		// Signed in after the first page, as a person reads a little before they do; the site
		// answers with the page again, and every event after says who they are.
		if v.name != "" && !v.signedIn {
			if err := v.form(ctx, d.cfg.Site+"/sign-in", referer, url.Values{"name": {v.name}}); err != nil {
				return err
			}
			v.signedIn = true
		}
		if p.post() && r.Float64() < 0.12 {
			if !sleep(ctx, d.step) {
				return nil
			}
			if err := v.do(ctx, http.MethodPost, d.cfg.Site+"/like/"+strings.TrimPrefix(p.path, "/posts/"), referer, http.StatusNoContent); err != nil {
				return err
			}
		}
		if p.music() {
			for _, t := range harborTapes.tracks {
				if r.Float64() < 0.4 {
					if !sleep(ctx, d.step) {
						return nil
					}
					if err := v.do(ctx, http.MethodPost, d.cfg.Site+"/play/"+t.slug, referer, http.StatusNoContent); err != nil {
						return err
					}
				}
			}
		}
		if !sleep(ctx, d.step*time.Duration(1+r.IntN(4))) {
			return nil
		}
		p = harborTapes.pages[r.IntN(len(harborTapes.pages))]
	}
	return nil
}

// crawl is a bot reading a page, from its network, with no cookies kept.
func (d *Demo) crawl(ctx context.Context, r *rand.Rand) error {
	c := pick(r, crawlers)
	bot := &liveVisitor{
		client: &http.Client{Timeout: 5 * time.Second},
		agent:  c.agent.value,
		ip:     blockNamed(c.network).host(r).String(),
	}
	p := harborTapes.pages[r.IntN(len(harborTapes.pages))]
	return bot.do(ctx, http.MethodGet, d.cfg.Site+p.path, "", http.StatusOK)
}

// do asks the site as v, through a proxy that names v's address, as the demo's own network is.
func (v *liveVisitor) do(ctx context.Context, method, target, referer string, want int) error {
	req, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", v.agent)
	req.Header.Set("X-Forwarded-For", v.ip)
	if v.language != "" {
		req.Header.Set("Accept-Language", v.language+",en;q=0.8")
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	res, err := v.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, res.Body)
	if res.StatusCode != want {
		return fmt.Errorf("%s %s answered %s", method, req.URL.Path, res.Status)
	}
	return nil
}

// form posts a form to the site as v, and follows where it sends them.
func (v *liveVisitor) form(ctx context.Context, target, referer string, values url.Values) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", v.agent)
	req.Header.Set("X-Forwarded-For", v.ip)
	req.Header.Set("Referer", referer)
	res, err := v.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, res.Body)
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("POST %s answered %s", req.URL.Path, res.Status)
	}
	return nil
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
