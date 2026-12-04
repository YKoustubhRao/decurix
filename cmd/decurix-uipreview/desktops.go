// The Desktops page (index.html) for decurix-uipreview: made-up desktops in each state a card has (working,
// needing a person, paused, resting to save memory, crashed, stopped) with one resource alert, and the reads the page
// makes (its overview poll, thumbnails, the host apps the create dialog lists, the events stream). Every name, task
// and figure here is invented.
package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/YKoustubhRao/decurix/internal/desktop"
	"github.com/YKoustubhRao/decurix/internal/webui"
)

// previewDesktop is one card of the Desktops preview: the desktop the page renders and what its overview poll says.
type previewDesktop struct {
	desktop desktop.Desktop
	card    map[string]any
}

// desktopsFixture builds the Desktops preview's cards, timed relative to now.
func desktopsFixture(now time.Time) []previewDesktop {
	at := func(d time.Duration) string { return now.Add(-d).UTC().Format(time.RFC3339) }
	vm := func(id, name, status, brain string, cpus, mem int64) desktop.Desktop {
		return desktop.Desktop{ID: id, Name: name, Status: status, Brain: brain, Harness: desktop.HarnessTheBot,
			CPUs: cpus, MemoryMB: mem, CreatedAt: at(72 * time.Hour), StartedAt: at(2 * time.Hour)}
	}
	activity := func(d desktop.Desktop, running bool, request, step string, state, label, why string) map[string]any {
		a := map[string]any{"running": running, "status": d.Status, "crash": d.Crash, "cpus": d.CPUs,
			"memory_mb": d.MemoryMB, "created_at": d.CreatedAt,
			"card": map[string]any{"state": state, "label": label, "why": why}}
		if running {
			a["request"], a["step"] = request, step
			a["started_at"], a["signal_at"] = now.Add(-4*time.Minute), now.Add(-10*time.Second)
		}
		return a
	}

	working := vm("pv-working", "Purchase bills", "running", "azure", 2, 4096)
	needsYou := vm("pv-needs-you", "GST returns", "running", "claude", 2, 4096)
	paused := vm("pv-paused", "Bank reconciliation", "paused", "azure", 2, 4096)
	resting := vm("pv-resting", "Vendor mail", "stopped", "ollama", 2, 4096)
	resting.RestReason, resting.RestNote = "idle", "Stopped after 30 minutes paused, to save memory"
	crashed := vm("pv-crashed", "Payroll sheets", "stopped", "azure", 1, 2048)
	crashed.Crash = "it ran out of memory"
	stopped := vm("pv-stopped", "Plain VM", "stopped", "none", 1, 2048)

	return []previewDesktop{
		{working, map[string]any{
			"activity": activity(working, true, "Enter the 12 purchase bills in the shared folder into Ledgerly",
				"Typing the supplier on bill 7 of 12", "working", "working", ""),
			"tasks": []any{}, "memory": []any{},
			"alert": map[string]any{"desktop_id": working.ID, "desktop_name": working.Name, "cpu_percent": 94.0,
				"memory_percent": 91.0, "current_cpus": 2, "current_memory_mb": 4096, "predicted_cpus": 4,
				"predicted_memory_mb": 6144, "reason": "high", "triggered_at": now.Add(-time.Minute)},
		}},
		{needsYou, map[string]any{
			"activity": activity(needsYou, true, "File GSTR-1 for Kaveri Supplies for October",
				"Waiting for your answer", "needs-you", "needs you", "Asked which invoice series to file"),
			"tasks": []any{}, "memory": []any{},
		}},
		{paused, map[string]any{
			"activity": activity(paused, false, "", "", "paused", "paused", ""), "tasks": []any{}, "memory": []any{},
		}},
		{resting, map[string]any{
			"activity": activity(resting, false, "", "", "stopped", "stopped", ""), "tasks": []any{}, "memory": []any{},
			"rest_reason": resting.RestReason, "rest_note": resting.RestNote,
		}},
		{crashed, map[string]any{
			"activity": activity(crashed, false, "", "", "crashed", "crashed", "Crashed: "+crashed.Crash),
			"tasks": []any{}, "memory": []any{},
		}},
		{stopped, map[string]any{
			"activity": activity(stopped, false, "", "", "stopped", "stopped", ""), "tasks": []any{}, "memory": []any{},
		}},
	}
}

// addDesktopsPage routes the Desktops preview and the reads its page makes onto mux.
func addDesktopsPage(mux *http.ServeMux, renderer *webui.Renderer, now time.Time) {
	cards := desktopsFixture(now)

	mux.HandleFunc("/desktops", func(w http.ResponseWriter, r *http.Request) {
		data := webui.PageData{DefaultDesktopCPUs: 2, DefaultDesktopMemoryMB: 4096, DesktopNames: map[string]string{}}
		for _, c := range cards {
			data.Desktops = append(data.Desktops, c.desktop)
			data.DesktopNames[c.desktop.ID] = c.desktop.Name
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := renderer.RenderIndex(w, data); err != nil {
			log.Printf("render desktops: %v", err)
		}
	})

	mux.HandleFunc("/api/desktops/overview", func(w http.ResponseWriter, r *http.Request) {
		byID := map[string]any{}
		for _, c := range cards {
			byID[c.desktop.ID] = c.card
		}
		writeJSON(w, map[string]any{"desktops": byID, "notes": []any{}})
	})

	mux.HandleFunc("/api/desktops/screenshot", serveStepImage)

	mux.HandleFunc("/api/host-apps/detect", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, []map[string]any{
			{"id": "spreadsheet", "name": "Spreadsheet", "category": "Office", "description": "Opens .xlsx files",
				"detected": true, "mode": "data"},
			{"id": "ledger", "name": "Ledger desk", "category": "Accounts", "description": "Runs on this computer",
				"detected": true, "mode": "host_gui"},
			{"id": "notes", "name": "Notes", "category": "Tools", "detected": true, "mode": "unavailable",
				"unavailable_reason": "It needs a sign-in this computer cannot lend a VM"},
		})
	})

	// The events stream says hello and then stays quiet, as it does between changes.
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: hello\ndata: {}\n\n")
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		<-r.Context().Done()
	})

	mux.HandleFunc("/api/llm", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{})
	})

	// What every page's header reads (theme.html): Docker up, no model chip, no news of finished tasks.
	mux.HandleFunc("/api/docker/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"checked": true, "reachable": true})
	})
	mux.HandleFunc("/api/model", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{})
	})
	mux.HandleFunc("/api/tasks/finished", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"latest": 0})
	})
}
