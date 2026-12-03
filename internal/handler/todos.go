package handler

import (
	"net/http"
	"strconv"

	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/middleware"
	"github.com/maulanashalihin/fondasi/web/templates"
)

const todosPerPage = 10

func toPageItems(rows []gen.ListTodosPageRow) []templates.TodoItem {
	items := make([]templates.TodoItem, 0, len(rows))
	for _, t := range rows {
		items = append(items, templates.TodoItem{ID: t.ID, Title: t.Title, Done: t.Done == 1})
	}
	return items
}

func pageOf(r *http.Request) int {
	p, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if p < 1 {
		p = 1
	}
	return p
}

func totalPages(total int64) int {
	n := int((total + todosPerPage - 1) / todosPerPage)
	if n < 1 {
		n = 1
	}
	return n
}

func (a *App) TodosPage(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	page := pageOf(r)
	rows, _ := a.Q.ListTodosPage(r.Context(), gen.ListTodosPageParams{
		UserID: u.ID, Limit: todosPerPage, Offset: int64((page - 1) * todosPerPage),
	})
	total, _ := a.Q.CountTodos(r.Context(), u.ID)
	templates.Todos(toPageItems(rows), page, totalPages(total), u).Render(r.Context(), w)
}

func (a *App) TodosCreate(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	title := r.FormValue("title")
	if title == "" {
		http.Error(w, "title required", 400)
		return
	}
	if _, err := a.Q.CreateTodo(r.Context(), gen.CreateTodoParams{UserID: u.ID, Title: title}); err != nil {
		http.Error(w, "todo create failed", 500)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		rows, _ := a.Q.ListTodosPage(r.Context(), gen.ListTodosPageParams{
			UserID: u.ID, Limit: todosPerPage, Offset: 0,
		})
		templates.TodoList(toPageItems(rows)).Render(r.Context(), w)
		return
	}
	http.Redirect(w, r, "/todos", http.StatusSeeOther)
}

func (a *App) TodosToggle(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := a.Q.ToggleTodo(r.Context(), gen.ToggleTodoParams{ID: id, UserID: u.ID}); err != nil {
		http.Error(w, "todo toggle failed", 500)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		rows, _ := a.Q.ListTodosPage(r.Context(), gen.ListTodosPageParams{
			UserID: u.ID, Limit: todosPerPage, Offset: 0,
		})
		templates.TodoList(toPageItems(rows)).Render(r.Context(), w)
		return
	}
	http.Redirect(w, r, "/todos", http.StatusSeeOther)
}

func (a *App) TodosDelete(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := a.Q.DeleteTodo(r.Context(), gen.DeleteTodoParams{ID: id, UserID: u.ID}); err != nil {
		http.Error(w, "todo delete failed", 500)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		w.WriteHeader(200)
		w.Write([]byte(""))
		return
	}
	http.Redirect(w, r, "/todos", http.StatusSeeOther)
}
