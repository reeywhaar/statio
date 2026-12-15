package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"statio/internal/ingest"
	"statio/internal/store"
)

// eventMax bounds an event's body: servers take 8 to 16 KiB of headers at most, so any request's
// fit.
const eventMax = 64 << 10

// bulkMax bounds a bulk body: a thousand events with whole headers each fit.
const bulkMax = 16 << 20

// keyProject is the project a request's key sends to, or a refusal written: what both event
// routes ask first.
func (s *Server) keyProject(w http.ResponseWriter, r *http.Request) (store.Project, bool) {
	text, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	text = strings.TrimSpace(text)
	if !bearer || text == "" {
		refuse(w, http.StatusUnauthorized, CodeUnauthenticated, "Send one of the project's keys, as Authorization: Bearer statio_key_…. The project's Keys in the interface makes them.")
		return store.Project{}, false
	}
	if store.IsToken(text) {
		refuse(w, http.StatusForbidden, CodeForbidden, "An API token reads and changes projects. Events are sent with one of the project's keys, statio_key_….")
		return store.Project{}, false
	}
	p, ok, err := s.store.VerifyKey(r.Context(), text)
	if err != nil {
		s.fail(w, r, err)
		return store.Project{}, false
	}
	if !ok {
		if s.refused(w, r, "key refused") {
			refuse(w, http.StatusUnauthorized, CodeUnauthenticated, "That key is not one of this server's, or it was deleted.")
		}
		return store.Project{}, false
	}
	if !isJSON(r.Header.Get("Content-Type")) {
		refuse(w, http.StatusUnsupportedMediaType, CodeUnsupportedMediaType, "Send events as application/json.")
		return store.Project{}, false
	}
	return p, true
}

// readBody is a request's body up to max bytes, or a refusal written.
func readBody(w http.ResponseWriter, r *http.Request, max int64, what string) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	if err != nil {
		var over *http.MaxBytesError
		if errors.As(err, &over) {
			refuse(w, http.StatusRequestEntityTooLarge, CodeBodyTooLarge, what)
			return nil, false
		}
		refuse(w, http.StatusBadRequest, CodeInvalid, "The body could not be read.")
		return nil, false
	}
	return body, true
}

// postEvent is a site's server telling statio what happened, with a key. See docs/events.md.
//
// An event the project cannot count is answered 202 all the same, with why: the request did what
// it could, and a site serving a page has nothing better to do with an error.
func (s *Server) postEvent(w http.ResponseWriter, r *http.Request) {
	p, ok := s.keyProject(w, r)
	if !ok {
		return
	}
	body, ok := readBody(w, r, eventMax, "An event is 64 KiB at most.")
	if !ok {
		return
	}
	res, err := s.ingest.Accept(r.Context(), p, body)
	if errors.Is(err, ingest.ErrNotObject) {
		refuse(w, http.StatusBadRequest, CodeInvalid, "The body is one event, a JSON object: see docs/events.md.")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, res)
}

// postEvents is many events at once, a site's history sent later, with a key.
func (s *Server) postEvents(w http.ResponseWriter, r *http.Request) {
	p, ok := s.keyProject(w, r)
	if !ok {
		return
	}
	body, ok := readBody(w, r, bulkMax, "A bulk request is 16 MiB at most.")
	if !ok {
		return
	}
	res, err := s.ingest.AcceptMany(r.Context(), p, body)
	switch {
	case errors.Is(err, ingest.ErrNotArray):
		refuse(w, http.StatusBadRequest, CodeInvalid, "The body is a JSON array of events: see docs/events.md.")
		return
	case errors.Is(err, ingest.ErrTooMany):
		refuse(w, http.StatusBadRequest, CodeInvalid, fmt.Sprintf("A bulk request is %d events at most.", ingest.BulkMax))
		return
	case err != nil:
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, res)
}
