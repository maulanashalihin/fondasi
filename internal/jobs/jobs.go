package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/mail"
)

const KindMail = "mail"

type MailPayload struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	HTML    string `json:"html"`
	Text    string `json:"text"`
}

func EnqueueMail(ctx context.Context, q *gen.Queries, to, subject, html, text string) error {
	p, _ := json.Marshal(MailPayload{To: to, Subject: subject, HTML: html, Text: text})
	_, err := q.EnqueueJob(ctx, gen.EnqueueJobParams{
		Kind: KindMail, Payload: string(p),
	})
	return err
}

// RunOnce claims a single job and executes it. Returns true if a job ran.
func RunOnce(ctx context.Context, db *sql.DB, q *gen.Queries, sender mail.Sender) bool {
	job, err := q.ClaimJob(ctx)
	if err != nil {
		return false
	}
	switch job.Kind {
	case KindMail:
		var p MailPayload
		if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
			_ = q.DeleteJob(ctx, job.ID)
			return true
		}
		if err := sender.Send(p.To, p.Subject, p.HTML, p.Text); err != nil {
			slog.Warn("job mail failed", "id", job.ID, "attempts", job.Attempts, "error", err.Error())
			if job.Attempts >= 5 {
				_ = q.DeleteJob(ctx, job.ID)
			} else {
				_ = q.FailJob(ctx, job.ID)
			}
			return true
		}
		_ = q.DeleteJob(ctx, job.ID)
		return true
	default:
		_ = q.DeleteJob(ctx, job.ID)
		return true
	}
}

// Start launches a poller until ctx cancels. Drains the queue each tick,
// backing off to 10s when long-idle so the DB gets quiet windows (and
// litestream gets clean frames); busy stays at ~1s email latency.
func Start(ctx context.Context, db *sql.DB, q *gen.Queries, sender mail.Sender) {
	idle := 0
	for {
		worked := false
		for RunOnce(ctx, db, q, sender) {
			worked = true
		}
		if worked {
			idle = 0
			continue
		}
		idle++
		delay := time.Second
		switch {
		case idle <= 2:
			delay = time.Second
		case idle <= 5:
			delay = 2 * time.Second
		case idle <= 8:
			delay = 5 * time.Second
		default:
			delay = 10 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
