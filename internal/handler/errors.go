package handler

import (
	"net/http"

	"github.com/maulanashalihin/fondasi/internal/middleware"
	"github.com/maulanashalihin/fondasi/web/templates"
)

func (a *App) NotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
	templates.NotFound(middleware.UserFrom(r)).Render(r.Context(), w)
}
