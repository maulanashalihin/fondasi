package handler

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/middleware"
	"github.com/maulanashalihin/fondasi/internal/validate"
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

// ftsQuery builds a safe FTS5 prefix query: "tok1"* AND "tok2"*.
// Non-alphanumeric input is stripped so syntax can never break;
// empty result means "no FTS tokens" -> caller falls back to instr.
func ftsQuery(q string) string {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 100 {
		if len(q) > 100 {
			q = q[:100]
		}
	}
	var toks []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			toks = append(toks, string(cur))
			cur = nil
		}
	}
	for _, r := range q {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur = append(cur, unicode.ToLower(r))
		} else {
			flush()
		}
	}
	flush()
	if len(toks) == 0 {
		return ""
	}
	if len(toks) > 10 {
		toks = toks[:10]
	}
	quoted := make([]string, 0, len(toks))
	for _, t := range toks {
		quoted = append(quoted, `"`+t+`"*`)
	}
	return strings.Join(quoted, " AND ")
}

func (a *App) searchNotes(r *http.Request, userID int64, q string, limit, offset int64) ([]templates.NoteItem, int64) {
	if fq := ftsQuery(q); fq != "" {
		// Raw SQL: sqlc can't parse `notes_fts MATCH ?` (treats table as column).
		rows, err := a.DB.QueryContext(r.Context(),
			`SELECT n.id, n.title, n.body FROM notes n JOIN notes_fts ON notes_fts.rowid = n.id WHERE n.user_id = ? AND notes_fts MATCH ? ORDER BY bm25(notes_fts) LIMIT ? OFFSET ?`,
			userID, fq, limit, offset)
		if err == nil {
			defer rows.Close()
			var items []templates.NoteItem
			for rows.Next() {
				var it templates.NoteItem
				if err := rows.Scan(&it.ID, &it.Title, &it.Body); err == nil {
					items = append(items, it)
				}
			}
			var total int64
			_ = a.DB.QueryRowContext(r.Context(),
				`SELECT COUNT(*) FROM notes n JOIN notes_fts ON notes_fts.rowid = n.id WHERE n.user_id = ? AND notes_fts MATCH ?`,
				userID, fq).Scan(&total)
			return items, total
		}
	}
	// fallback: instr() literal substring (%, _ match literally).
	rows, _ := a.Q.SearchNotesPage(r.Context(), gen.SearchNotesPageParams{
		UserID: userID, LOWER: q, LOWER_2: q, Limit: limit, Offset: offset,
	})
	total, _ := a.Q.CountNotesSearch(r.Context(), gen.CountNotesSearchParams{
		UserID: userID, LOWER: q, LOWER_2: q,
	})
	return toNoteItemsSearch(rows), total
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
		items, total = a.searchNotes(r, u.ID, q, notesPerPage, offset)
	}
	// htmx live search: swap only #list. Direct visits and no-JS submits
	// get the full page (same handler, hx-request decides).
	if r.Header.Get("HX-Request") == "true" {
		templates.NoteList(items, q, len(items) == 0).Render(r.Context(), w)
		return
	}
	if a.Cfg.EnableJSONAPI && wantsJSON(r) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": items, "q": q, "page": page, "total_pages": totalPages(total), "total": total,
		})
		return
	}
	templates.Notes(items, q, page, totalPages(total), u).Render(r.Context(), w)
}

func (a *App) NotesCreate(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	title := r.FormValue("title")
	body := r.FormValue("body")
	if errs := validate.Note(title, body); errs.Has() {
		msg := errs.Get("title")
		if msg == "" {
			msg = errs.Get("body")
		}
		if a.Cfg.EnableJSONAPI && wantsJSON(r) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": msg})
			return
		}
		if r.Header.Get("HX-Request") == "true" {
			templates.ErrorFragment(msg).Render(r.Context(), w)
			return
		}
		http.Error(w, msg, 400)
		return
	}
	id, err := a.WQ.CreateNote(r.Context(), gen.CreateNoteParams{UserID: u.ID, Title: title, Body: body})
	if err != nil {
		if a.Cfg.EnableJSONAPI && wantsJSON(r) {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "note create failed"})
			return
		}
		http.Error(w, "note create failed", 500)
		return
	}
	if a.Cfg.EnableJSONAPI && wantsJSON(r) {
		writeJSON(w, http.StatusCreated, map[string]any{"data": templates.NoteItem{ID: id, Title: title, Body: body}})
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

func (a *App) NotesNewPage(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	templates.NoteNew(u).Render(r.Context(), w)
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
	if errs := validate.Note(title, r.FormValue("body")); errs.Has() {
		msg := errs.Get("title")
		if msg == "" {
			msg = errs.Get("body")
		}
		if a.Cfg.EnableJSONAPI && wantsJSON(r) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": msg})
			return
		}
		http.Error(w, msg, 400)
		return
	}
	if err := a.WQ.UpdateNote(r.Context(), gen.UpdateNoteParams{
		Title: title, Body: r.FormValue("body"), ID: id, UserID: u.ID,
	}); err != nil {
		if a.Cfg.EnableJSONAPI && wantsJSON(r) {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "note update failed"})
			return
		}
		http.Error(w, "note update failed", 500)
		return
	}
	if a.Cfg.EnableJSONAPI && wantsJSON(r) {
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": id, "updated": true}})
		return
	}
	http.Redirect(w, r, "/notes", http.StatusSeeOther)
}

func (a *App) NotesDelete(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := a.WQ.DeleteNote(r.Context(), gen.DeleteNoteParams{ID: id, UserID: u.ID}); err != nil {
		if a.Cfg.EnableJSONAPI && wantsJSON(r) {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "note delete failed"})
			return
		}
		http.Error(w, "note delete failed", 500)
		return
	}
	if a.Cfg.EnableJSONAPI && wantsJSON(r) {
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": id, "deleted": true}})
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
