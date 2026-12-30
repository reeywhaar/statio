package api

import (
	"net/http"
	"regexp"

	"statio/internal/store"
)

// idPattern is the shape of an id statio makes, checked before it reaches a query, so a typo is a
// 400 rather than an empty answer.
var idPattern = regexp.MustCompile(`^[a-z]{1,2}_[0-9a-f]{12}$`)

func validID(w http.ResponseWriter, id, what string) bool {
	if !idPattern.MatchString(id) {
		refuse(w, http.StatusBadRequest, CodeInvalid, "That is not "+what+"'s id, which is as p_3f9a1c0d2b7e.")
		return false
	}
	return true
}

// project is the caller's project the path names, or a refusal written.
func (s *Server) project(w http.ResponseWriter, r *http.Request) (store.Project, bool) {
	id := r.PathValue("id")
	if !validID(w, id, "a project") {
		return store.Project{}, false
	}
	p, err := s.store.Project(r.Context(), callerOf(r).user.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return store.Project{}, false
	}
	return p, true
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Projects(r.Context(), callerOf(r).user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": list})
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		Retention string `json:"retention"`
	}
	if !decode(w, r, &req) {
		return
	}
	u := callerOf(r).user
	p, err := s.store.CreateProject(r.Context(), u.ID, req.Name, req.Retention)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("project made", "user", u.ID, "project", p.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"project": store.ProjectSummary{Project: p}})
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	s.answerSummary(w, r, http.StatusOK, r.PathValue("id"))
}

// answerSummary answers with a project as the list of them shows it, which is how every answer
// about one project shows it.
func (s *Server) answerSummary(w http.ResponseWriter, r *http.Request, status int, id string) {
	if !validID(w, id, "a project") {
		return
	}
	p, err := s.store.Summary(r.Context(), callerOf(r).user.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, status, map[string]any{"project": p})
}

func (s *Server) patchProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      *string   `json:"name"`
		Retention *string   `json:"retention"`
		Badges    *[]string `json:"visitorBadges"`
	}
	if !decode(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	if !validID(w, id, "a project") {
		return
	}
	u := callerOf(r).user
	p, err := s.store.UpdateProject(r.Context(), u.ID, id, req.Name, req.Retention, req.Badges)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("project changed", "user", u.ID, "project", p.ID, "retention", p.Retention)
	s.answerSummary(w, r, http.StatusOK, p.ID)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(w, id, "a project") {
		return
	}
	u := callerOf(r).user
	if err := s.store.DeleteProject(r.Context(), u.ID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("project deleted", "user", u.ID, "project", id)
	w.WriteHeader(http.StatusNoContent)
}

// older is how many events a shorter retention would delete, for the dialog to say first.
func (s *Server) older(w http.ResponseWriter, r *http.Request) {
	p, ok := s.project(w, r)
	if !ok {
		return
	}
	n, err := s.store.Older(r.Context(), p, r.URL.Query().Get("retention"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": n})
}

func (s *Server) listTypes(w http.ResponseWriter, r *http.Request) {
	p, ok := s.project(w, r)
	if !ok {
		return
	}
	types, err := s.store.Types(r.Context(), p, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"types": types})
}

// orderTypes puts the project's event types in the order given, and answers with them so.
func (s *Server) orderTypes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Types []string `json:"types"`
	}
	if !decode(w, r, &req) {
		return
	}
	p, ok := s.project(w, r)
	if !ok {
		return
	}
	if err := s.store.SetTypeOrder(r.Context(), p, req.Types); err != nil {
		s.fail(w, r, err)
		return
	}
	types, err := s.store.Types(r.Context(), p, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"types": types})
}

func (s *Server) createType(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug  string `json:"slug"`
		Label string `json:"label"`
		Color int    `json:"color"`
	}
	if !decode(w, r, &req) {
		return
	}
	p, ok := s.project(w, r)
	if !ok {
		return
	}
	t, err := s.store.CreateType(r.Context(), p, req.Slug, req.Label, req.Color)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("event type made", "user", callerOf(r).user.ID, "project", p.ID, "type", t.Slug)
	writeJSON(w, http.StatusCreated, map[string]any{"type": t})
}

func (s *Server) patchType(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug  *string `json:"slug"`
		Label *string `json:"label"`
		Color *int    `json:"color"`
	}
	if !decode(w, r, &req) {
		return
	}
	p, ok := s.project(w, r)
	if !ok || !validID(w, r.PathValue("type"), "an event type") {
		return
	}
	t, err := s.store.UpdateType(r.Context(), p, r.PathValue("type"), req.Slug, req.Label, req.Color)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("event type changed", "user", callerOf(r).user.ID, "project", p.ID, "type", t.Slug)
	writeJSON(w, http.StatusOK, map[string]any{"type": t})
}

func (s *Server) deleteType(w http.ResponseWriter, r *http.Request) {
	p, ok := s.project(w, r)
	if !ok || !validID(w, r.PathValue("type"), "an event type") {
		return
	}
	if err := s.store.DeleteType(r.Context(), p, r.PathValue("type")); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("event type deleted", "user", callerOf(r).user.ID, "project", p.ID, "type", r.PathValue("type"))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listKeys(w http.ResponseWriter, r *http.Request) {
	p, ok := s.project(w, r)
	if !ok {
		return
	}
	keys, err := s.store.Keys(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

// createKey makes a key; its whole text is in this answer and nowhere else.
func (s *Server) createKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &req) {
		return
	}
	p, ok := s.project(w, r)
	if !ok {
		return
	}
	k, secret, err := s.store.CreateKey(r.Context(), p, req.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("key made", "user", callerOf(r).user.ID, "project", p.ID, "key", k.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"key": k, "secret": secret})
}

func (s *Server) deleteKey(w http.ResponseWriter, r *http.Request) {
	p, ok := s.project(w, r)
	if !ok || !validID(w, r.PathValue("key"), "a key") {
		return
	}
	if err := s.store.DeleteKey(r.Context(), p, r.PathValue("key")); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("key deleted", "user", callerOf(r).user.ID, "project", p.ID, "key", r.PathValue("key"))
	w.WriteHeader(http.StatusNoContent)
}
