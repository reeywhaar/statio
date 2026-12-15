package api

import (
	"net/http"
)

// listUsers is every user, and the invitations and resets that still work.
func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, invitations, err := s.store.Users(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users, "invitations": invitations})
}

// invite makes a link letting somebody in. The link is in this answer and nowhere else.
func (s *Server) invite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string `json:"name"`
		Admin bool   `json:"admin"`
	}
	if !decode(w, r, &req) {
		return
	}
	by := callerOf(r).user
	token, inv, err := s.store.Invite(r.Context(), by.ID, req.Name, req.Admin)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("invitation made", "user", by.ID, "invitation", inv.ID, "admin", inv.Admin)
	writeJSON(w, http.StatusCreated, map[string]any{"invitation": inv, "link": s.linkURL(token)})
}

func (s *Server) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	if err := s.store.RevokeInvitation(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("invitation revoked", "user", callerOf(r).user.ID, "invitation", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

// resetUser takes another user's password away and answers with a link they set a new one from.
func (s *Server) resetUser(w http.ResponseWriter, r *http.Request) {
	by := callerOf(r).user
	token, inv, err := s.store.Reset(r.Context(), by.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("password reset", "user", by.ID, "of", r.PathValue("id"))
	writeJSON(w, http.StatusCreated, map[string]any{"invitation": inv, "link": s.linkURL(token)})
}

func (s *Server) patchUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Admin *bool `json:"admin"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Admin == nil {
		refuse(w, http.StatusBadRequest, CodeInvalid, "Say whether they are an admin: {\"admin\": true} or false.")
		return
	}
	v, err := s.store.SetAdmin(r.Context(), r.PathValue("id"), *req.Admin)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("admin changed", "user", callerOf(r).user.ID, "of", v.ID, "admin", v.Admin)
	writeJSON(w, http.StatusOK, map[string]any{"user": v})
}

// deleteUser removes a user and their projects with everything in them.
func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("user deleted", "user", callerOf(r).user.ID, "of", id)
	w.WriteHeader(http.StatusNoContent)
}
