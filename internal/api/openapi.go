package api

import (
	_ "embed"
	"net/http"
)

// openapiDoc describes /api/v1 route by route, for a script or an agent about to use it.
//
//go:embed openapi.json
var openapiDoc []byte

func (s *Server) openAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(openapiDoc)
}
