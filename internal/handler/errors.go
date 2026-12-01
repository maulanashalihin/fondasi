package handler

import (
	"net/http"

	"fondasi/internal/middleware"
	"fondasi/web/templates"
)

func (a *App) NotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
	templates.NotFound(middleware.UserFrom(r)).Render(r.Context(), w)
}
