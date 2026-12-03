package handler

import (
	"net/http"

	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/middleware"
	"github.com/maulanashalihin/fondasi/web/templates"
)

func (a *App) AdminPage(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	users, _ := a.Q.ListUsers(r.Context(), gen.ListUsersParams{Limit: 100})
	totalUsers, _ := a.Q.CountUsers(r.Context())
	queueDepth, _ := a.Q.CountJobs(r.Context())
	items := make([]templates.AdminUser, 0, len(users))
	for _, x := range users {
		items = append(items, templates.AdminUser{
			ID: x.ID, Email: x.Email, Role: x.Role, Verified: x.EmailVerifiedAt.Valid,
		})
	}
	templates.Admin(items, totalUsers, queueDepth, u).Render(r.Context(), w)
}
