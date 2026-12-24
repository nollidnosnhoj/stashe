package main

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"os"
)

// Air starts a new process on each successful rebuild. The browser reconnects
// automatically and reloads only when the process ID token changes.
var reloadToken = func() string {
	if os.Getenv("STASHE_DEV_RELOAD") == "1" {
		return rand.Text()
	}
	return ""
}()

func registerReload(m *http.ServeMux) {
	m.HandleFunc("GET /_dev/reload", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "retry: 500\ndata: %s\n\n", reloadToken)
		if http.NewResponseController(w).Flush() == nil {
			<-r.Context().Done()
		}
	})
	m.HandleFunc("GET /_dev/reload.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		fmt.Fprint(w, `
const pageToken = document.currentScript.dataset.token
const reloadEvents = new EventSource('/_dev/reload')
reloadEvents.onmessage = event => {
  if (event.data !== pageToken) {
    reloadEvents.close()
    location.reload()
  }
}
`)
	})
}
