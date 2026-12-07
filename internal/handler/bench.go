package handler

import (
	"encoding/json"
	"net/http"

	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/validate"
)

// Benchmark harness only (ENABLE_BENCH=true). Not part of the application:
// unauthenticated JSON list/create over a fixed user, mirroring the
// laravel-go-app bench endpoints. Registered on the machine group so no
// session, flash, or CSRF middleware runs — the same isolation as /healthz.

const benchUserID = 1
const benchLimit = 10

// BenchNotesPage serves the newest benchLimit notes as JSON.
func (a *App) BenchNotesPage(w http.ResponseWriter, r *http.Request) {
	rows, _ := a.Q.ListNotesPage(r.Context(), gen.ListNotesPageParams{
		UserID: benchUserID, Limit: benchLimit, Offset: 0,
	})
	writeJSON(w, http.StatusOK, map[string]any{"data": toNoteItems(rows)})
}

// BenchNotesCreate inserts one note as JSON.
func (a *App) BenchNotesCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "invalid JSON"})
		return
	}
	if errs := validate.Note(in.Title, in.Body); errs.Has() {
		msg := errs.Get("title")
		if msg == "" {
			msg = errs.Get("body")
		}
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": msg})
		return
	}
	id, err := a.WQ.CreateNote(r.Context(), gen.CreateNoteParams{UserID: benchUserID, Title: in.Title, Body: in.Body})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "bench create failed"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": id}})
}
