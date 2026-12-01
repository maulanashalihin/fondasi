package handler

import (
	"net/http"
	"strconv"

	"fondasi/internal/db/gen"
	"fondasi/internal/middleware"
	"fondasi/web/templates"
)

func toItems(rows []gen.ListTodosRow) []templates.TodoItem {
	items := make([]templates.TodoItem, 0, len(rows))
	for _, t := range rows {
		items = append(items, templates.TodoItem{ID: t.ID, Title: t.Title, Done: t.Done == 1})
	}
	return items
}

func (a *App) TodosPage(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	rows, _ := a.Q.ListTodos(r.Context(), u.ID)
	templates.Todos(toItems(rows), u).Render(r.Context(), w)
}

func (a *App) TodosCreate(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	title := r.FormValue("title")
	if title == "" {
		http.Error(w, "title wajib", 400)
		return
	}
	_, _ = a.Q.CreateTodo(r.Context(), gen.CreateTodoParams{UserID: u.ID, Title: title})
	if r.Header.Get("HX-Request") == "true" {
		rows, _ := a.Q.ListTodos(r.Context(), u.ID)
		templates.TodoList(toItems(rows)).Render(r.Context(), w)
		return
	}
	http.Redirect(w, r, "/todos", http.StatusSeeOther)
}

func (a *App) TodosToggle(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = a.Q.ToggleTodo(r.Context(), gen.ToggleTodoParams{ID: id, UserID: u.ID})
	http.Redirect(w, r, "/todos", http.StatusSeeOther)
}

func (a *App) TodosDelete(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = a.Q.DeleteTodo(r.Context(), gen.DeleteTodoParams{ID: id, UserID: u.ID})
	if r.Header.Get("HX-Request") == "true" {
		w.WriteHeader(200)
		w.Write([]byte(""))
		return
	}
	http.Redirect(w, r, "/todos", http.StatusSeeOther)
}
