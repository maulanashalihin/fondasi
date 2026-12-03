package handler

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/middleware"
	"github.com/maulanashalihin/fondasi/web/templates"
)

const notesPerPage = 10

func toNoteItems(rows []gen.ListNotesPageRow) []templates.NoteItem {
	items := make([]templates.NoteItem, 0, len(rows))
	for _, n := range rows {
		items = append(items, templates.NoteItem{ID: n.ID, Title: n.Title, Body: n.Body})
	}
	return items
}

func toNoteItemsSearch(rows []gen.SearchNotesPageRow) []templates.NoteItem {
	items := make([]templates.NoteItem, 0, len(rows))
	for _, n := range rows {
		items = append(items, templates.NoteItem{ID: n.ID, Title: n.Title, Body: n.Body})
	}
	return items
}

func (a *App) NotesPage(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	q := r.URL.Query().Get("q")
	page := pageOf(r)
	offset := int64((page - 1) * notesPerPage)
	var items []templates.NoteItem
	var total int64
	if q == "" {
		rows, _ := a.Q.ListNotesPage(r.Context(), gen.ListNotesPageParams{
			UserID: u.ID, Limit: notesPerPage, Offset: offset,
		})
		total, _ = a.Q.CountNotes(r.Context(), u.ID)
		items = toNoteItems(rows)
	} else {
		// instr() = literal substring, so % and _ in q match literally.
		rows, _ := a.Q.SearchNotesPage(r.Context(), gen.SearchNotesPageParams{
			UserID: u.ID, LOWER: q, LOWER_2: q, Limit: notesPerPage, Offset: offset,
		})
		total, _ = a.Q.CountNotesSearch(r.Context(), gen.CountNotesSearchParams{
			UserID: u.ID, LOWER: q, LOWER_2: q,
		})
		items = toNoteItemsSearch(rows)
	}
	// htmx live search: swap only #list. Direct visits and no-JS submits
	// get the full page (same handler, hx-request decides).
	if r.Header.Get("HX-Request") == "true" {
		templates.NoteList(items, q, len(items) == 0).Render(r.Context(), w)
		return
	}
	templates.Notes(items, q, page, totalPages(total), u).Render(r.Context(), w)
}

func (a *App) NotesCreate(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	title := r.FormValue("title")
	body := r.FormValue("body")
	if title == "" {
		http.Error(w, "title required", 400)
		return
	}
	if _, err := a.Q.CreateNote(r.Context(), gen.CreateNoteParams{UserID: u.ID, Title: title, Body: body}); err != nil {
		http.Error(w, "note create failed", 500)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		rows, _ := a.Q.ListNotesPage(r.Context(), gen.ListNotesPageParams{
			UserID: u.ID, Limit: notesPerPage, Offset: 0,
		})
		templates.NoteList(toNoteItems(rows), "", false).Render(r.Context(), w)
		return
	}
	http.Redirect(w, r, "/notes", http.StatusSeeOther)
}

func (a *App) NotesEditPage(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, err := a.Q.GetNote(r.Context(), gen.GetNoteParams{ID: id, UserID: u.ID})
	if err != nil {
		a.NotFound(w, r)
		return
	}
	templates.NoteEdit(templates.NoteItem{ID: n.ID, Title: n.Title, Body: n.Body}, u).Render(r.Context(), w)
}

func (a *App) NotesUpdate(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	title := r.FormValue("title")
	if title == "" {
		http.Error(w, "title required", 400)
		return
	}
	if err := a.Q.UpdateNote(r.Context(), gen.UpdateNoteParams{
		Title: title, Body: r.FormValue("body"), ID: id, UserID: u.ID,
	}); err != nil {
		http.Error(w, "note update failed", 500)
		return
	}
	http.Redirect(w, r, "/notes", http.StatusSeeOther)
}

func (a *App) NotesDelete(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := a.Q.DeleteNote(r.Context(), gen.DeleteNoteParams{ID: id, UserID: u.ID}); err != nil {
		http.Error(w, "note delete failed", 500)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		w.WriteHeader(200)
		w.Write([]byte(""))
		return
	}
	// Preserve the search context when deleting from a filtered list.
	back := "/notes"
	if q := r.URL.Query().Get("q"); q != "" {
		back = "/notes?q=" + url.QueryEscape(q)
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}
