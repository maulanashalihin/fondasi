package handler

import (
	"fmt"
	"net/http"
	"time"
)

// Events streams lightweight server stats (uptime + queue depth).
// Plain EventSource, no HTMX extension needed:
//
//	const es = new EventSource("/events");
//	es.addEventListener("health", e => console.log(JSON.parse(e.data)));
//
// Ticker 5s; first event is immediate so clients never wait.
func (a *App) Events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	send := func() {
		uptime := ""
		if !a.StartedAt.IsZero() {
			uptime = time.Since(a.StartedAt).Truncate(time.Second).String()
		}
		depth := int64(0)
		if n, err := a.Q.CountJobs(r.Context()); err == nil {
			depth = n
		}
		fmt.Fprintf(w, "event: health\ndata: {\"uptime\":%q,\"queue_depth\":%d}\n\n", uptime, depth)
		fl.Flush()
	}
	send()
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-t.C:
			send()
		}
	}
}
