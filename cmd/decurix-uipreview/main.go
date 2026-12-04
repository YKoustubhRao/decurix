// Command decurix-uipreview serves the control plane's real page templates with made-up data, one URL per state, so
// a page can be looked at (and screenshotted) in every state it has without a desktop, Docker or a live run:
//
//	go run ./cmd/decurix-uipreview            # then open http://127.0.0.1:8199/
//
// It answers only the routes those pages read, from fixtures.go, and binds to loopback. Nothing it serves is real:
// every name, task and figure in it is invented. See docs/design.md, "Every state is designed".
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"image"
	"image/color"
	"image/png"
	"log"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/YKoustubhRao/decurix/internal/desktop"
	"github.com/YKoustubhRao/decurix/internal/webui"
	"github.com/YKoustubhRao/decurix/web"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8199", "loopback address to serve the previews on")
	flag.Parse()

	host, _, err := net.SplitHostPort(*listen)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		log.Fatalf("decurix-uipreview: %q is not a loopback address; previews stay on this machine", *listen)
	}

	log.Printf("decurix-uipreview: http://%s/", *listen)
	log.Fatal(http.ListenAndServe(*listen, newMux(webui.NewRenderer(), time.Now())))
}

// newMux routes the preview index, the chat page per state, and the few API reads those pages make.
func newMux(renderer *webui.Renderer, now time.Time) *http.ServeMux {
	states := chatStates(now)
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		serveIndex(w, states)
	})

	mux.HandleFunc("/view/", func(w http.ResponseWriter, r *http.Request) {
		state, ok := states[strings.TrimPrefix(r.URL.Path, "/view/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := renderer.RenderDesktopView(w, webui.DesktopViewPageData{Desktop: state.desktop}); err != nil {
			log.Printf("render %s: %v", state.desktop.ID, err)
		}
	})

	mux.HandleFunc("/api/desktops/chat", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, states[r.URL.Query().Get("id")].thread)
	})

	// One snapshot, then the stream stays open and quiet, as a live chat does between changes.
	mux.HandleFunc("/api/desktops/chat/stream", func(w http.ResponseWriter, r *http.Request) {
		frame, _ := json.Marshal(states[r.URL.Query().Get("id")].thread)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\n", frame)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		<-r.Context().Done()
	})

	mux.HandleFunc("/api/querynotes", func(w http.ResponseWriter, r *http.Request) {
		var notes []map[string]any
		for _, s := range states {
			notes = append(notes, s.notes...)
		}
		writeJSON(w, notes)
	})

	mux.HandleFunc("/api/desktops/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"status": states[r.URL.Query().Get("id")].desktop.Status})
	})

	mux.HandleFunc("/api/desktops/send", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"content": r.FormValue("content")})
	})

	mux.HandleFunc("/api/desktops/step-image", serveStepImage)

	addDesktopsPage(mux, renderer, now)

	mux.HandleFunc("/favicon.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write(web.FaviconSVG)
	})

	return mux
}

// serveIndex lists every state as a link.
func serveIndex(w http.ResponseWriter, states map[string]chatState) {
	ids := make([]string, 0, len(states))
	for id := range states {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return states[ids[i]].order < states[ids[j]].order })

	page := template.Must(template.New("index").Parse(`<!DOCTYPE html><meta charset="utf-8"><title>Decurix previews</title>
<style>body{font:14px system-ui;margin:40px;max-width:640px}li{margin:6px 0}</style>
<h1>Previews</h1><p>Made-up data. Light and dark follow the system, or the page's own toggle.</p>
<p><a href="/desktops">Desktops page</a> — a card in each state, one resource alert, the create dialog's host apps.</p>
<h2>Chat page, every state</h2><ul>
{{range .}}<li><a href="/view/{{.ID}}">{{.ID}}</a> — {{.Note}}</li>{{end}}</ul>`))
	type row struct{ ID, Note string }
	rows := make([]row, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, row{id, states[id].note})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = page.Execute(w, rows)
}

// serveStepImage draws a stand-in screenshot: a flat window on a desktop, coloured by the id so before and after
// differ.
func serveStepImage(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	tint := uint8(60)
	if strings.HasSuffix(id, "2") {
		tint = 150
	}
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 320; x++ {
			c := color.RGBA{40, 44, 52, 255}
			if x > 40 && x < 280 && y > 24 && y < 156 {
				c = color.RGBA{235, 235, 230, 255}
				if y < 40 {
					c = color.RGBA{tint, 110, 90, 255}
				}
			}
			img.Set(x, y, c)
		}
	}
	w.Header().Set("Content-Type", "image/png")
	_ = png.Encode(w, img)
}

// writeJSON writes v as JSON.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// running is a desktop in the state the chat page shows its chat for.
func running(id, name string) desktop.Desktop {
	return desktop.Desktop{ID: id, Name: name, Status: "running", Brain: "azure", Harness: desktop.HarnessTheBot}
}
