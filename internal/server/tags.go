package server

import (
	"net/http"
	"strings"
)

// browseTags keeps the sidebar's existing top-tags contract while providing
// a searchable, unpaginated directory of every tag used in the library.
func (a *Server) browseTags(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) > 512 {
		fail(w, 400, "tag search is too long")
		return
	}
	result, err := a.Store.BrowseTags(r.Context(), query)
	if err != nil {
		handleError(w, err)
		return
	}
	respond(w, 200, result)
}
