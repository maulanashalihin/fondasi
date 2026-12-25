package handler

import (
	"context"

	"github.com/maulanashalihin/fondasi/internal/db"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
)

// createNote inserts one note through the group-commit writer when wired
// (production), falling back to the single-writer pool's per-row autocommit
// in tests that construct App without one.
func (a *App) createNote(ctx context.Context, userID int64, title, body string) (int64, error) {
	if a.GW != nil {
		return a.GW.Insert(ctx, db.NoteInsertSQL, userID, title, body)
	}
	return a.WQ.CreateNote(ctx, gen.CreateNoteParams{UserID: userID, Title: title, Body: body})
}

// createTodo is the todos counterpart of createNote.
func (a *App) createTodo(ctx context.Context, userID int64, title string) (int64, error) {
	if a.GW != nil {
		return a.GW.Insert(ctx, db.TodoInsertSQL, userID, title)
	}
	return a.WQ.CreateTodo(ctx, gen.CreateTodoParams{UserID: userID, Title: title})
}
