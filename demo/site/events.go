package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// event is what statio is sent, as docs/events.md describes it. Visitor is the id alone, or
// with data once the visitor has signed in.
type event struct {
	Type    string  `json:"type"`
	Name    string  `json:"name"`
	Link    string  `json:"link,omitempty"`
	Tag     string  `json:"tag,omitempty"`
	Visitor any     `json:"visitor"`
	Request request `json:"request"`
}

// knownVisitor is a visitor the site knows: its id for them, and what it says of them.
type knownVisitor struct {
	ID   string            `json:"id"`
	Data map[string]string `json:"data"`
}

// request is what this site knows of the visitor's request.
type request struct {
	IP      string      `json:"ip"`
	URL     string      `json:"url"`
	Headers http.Header `json:"headers"`
}

// send tells statio about e in the background, with two seconds to do it in. One that fails is
// logged and let go: a pageview is worth less than holding a page for it, and a retry after a
// timeout is the likeliest way to count one twice.
func (s *site) send(r *http.Request, e event) {
	if s.statioURL == "" || s.statioKey == "" {
		return
	}
	headers := r.Header.Clone()
	// The visitor's sign-in to this site is this site's alone.
	headers.Del("Cookie")
	headers.Del("Authorization")
	e.Request = request{IP: s.clientIP(r), URL: s.siteURL + r.URL.RequestURI(), Headers: headers}
	body, err := json.Marshal(e)
	if err != nil {
		s.log.Error("event not sent", "type", e.Type, "error", err)
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.statioURL+"/api/v1/events", bytes.NewReader(body))
		if err != nil {
			s.log.Error("event not sent", "type", e.Type, "error", err)
			return
		}
		req.Header.Set("Authorization", "Bearer "+s.statioKey)
		req.Header.Set("Content-Type", "application/json")
		res, err := s.client.Do(req)
		if err != nil {
			s.log.Warn("event not sent", "type", e.Type, "error", err)
			return
		}
		defer res.Body.Close()
		// statio says why it dropped an event it could not count, for a site's own log.
		var answer struct {
			Accepted bool   `json:"accepted"`
			Code     string `json:"code"`
			Message  string `json:"message"`
		}
		json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&answer)
		if res.StatusCode != http.StatusAccepted || !answer.Accepted {
			s.log.Warn("event not counted", "type", e.Type, "status", res.StatusCode, "code", answer.Code, "message", answer.Message)
		}
	}()
}
