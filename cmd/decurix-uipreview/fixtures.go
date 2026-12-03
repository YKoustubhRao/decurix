// Fixtures for decurix-uipreview: one made-up chat per state the chat page has. Every name, file and figure here is
// invented for the preview.
package main

import (
	"fmt"
	"time"

	"github.com/YKoustubhRao/decurix/internal/conversation"
	"github.com/YKoustubhRao/decurix/internal/desktop"
)

// chatState is one preview: the desktop the page is for, the chat it shows, and any open notes the page reads.
type chatState struct {
	order   int
	note    string
	desktop desktop.Desktop
	thread  conversation.Thread
	notes   []map[string]any
}

// chatStates builds every preview state, timed relative to now.
func chatStates(now time.Time) map[string]chatState {
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	yes, no := true, false
	n := 0
	id := func() string { n++; return fmt.Sprintf("e%d", n) }
	user := func(task, text string, at time.Time) conversation.Entry {
		return conversation.Entry{ID: id(), Role: "user", Kind: "entry", Content: text, TaskID: task, CreatedAt: at}
	}
	agent := func(task, kind, text string, at time.Time, steps ...conversation.Step) conversation.Entry {
		return conversation.Entry{ID: id(), Role: "agent", Kind: kind, Content: text, TaskID: task, CreatedAt: at, Steps: steps}
	}
	step := func(text string, at time.Time) conversation.Step {
		return conversation.Step{ID: id(), Text: text, CreatedAt: at}
	}
	action := func(text, outcome string, at time.Time) conversation.Step {
		s := step(text, at)
		s.Action = &conversation.Action{Kind: "click", Outcome: outcome,
			Before: "/api/desktops/step-image?id=a1", After: "/api/desktops/step-image?id=a2"}
		if outcome == "needs_approval" {
			s.Action.After = ""
		}
		return s
	}
	thread := func(running bool, started time.Time, live []conversation.Step, entries ...conversation.Entry) conversation.Thread {
		t := conversation.Thread{Entries: entries, Steps: live, Running: running, Version: 1}
		if running {
			t.StartedAt = started
		}
		if t.Steps == nil {
			t.Steps = []conversation.Step{}
		}
		if t.Entries == nil {
			t.Entries = []conversation.Entry{}
		}
		return t
	}

	workSteps := []conversation.Step{
		step("$ ls ~/work/inbox", ago(95*time.Second)),
		step("skill:terminal -> command (bash): python3 read_invoices.py march/", ago(80*time.Second)),
		step("Read 14 invoices; 2 have no GST number", ago(61*time.Second)),
		action("Open the Ledgerly window", "done", ago(40*time.Second)),
		step("Typing the March totals into the sheet", ago(12*time.Second)),
	}

	answer := "Done. The March sheet is filled in.\n\n" +
		"**What I did**\n" +
		"- Read 14 invoices from `~/work/inbox/march`\n" +
		"- Added 12 rows to *Purchases 2026* (2 skipped, below)\n" +
		"- Totals match the invoices: **₹4,82,310**\n\n" +
		"Skipped, no GST number:\n" +
		"1. INV-0412 from Shree Traders\n" +
		"2. INV-0419 from Kaveri Supplies\n\n" +
		"```\nPurchases 2026.xlsx  sheet March  rows 2-13\n```\n" +
		"The steps are in the [task record](/tasks/t-done)."

	states := []struct {
		id, note string
		d        desktop.Desktop
		t        conversation.Thread
		notes    []map[string]any
	}{
		{"empty", "a running desktop with no chat yet", running("empty", "accounts-1"), thread(false, now, nil), nil},
		{"working", "a task running: the live turn, its latest step, a screenshot",
			running("working", "accounts-1"),
			thread(true, ago(100*time.Second), workSteps,
				user("t-work", "Fill the March purchases sheet from the invoices in the inbox", ago(100*time.Second))), nil},
		{"done-checked", "a finished answer its final check judged, with markdown",
			running("done-checked", "accounts-1"),
			thread(false, now, nil,
				user("t-done", "Fill the March purchases sheet from the invoices in the inbox", ago(9*time.Minute)),
				withChecked(agent("t-done", "entry", answer, ago(3*time.Minute), workSteps...), &yes)), nil},
		{"done-unchecked", "a finished answer nothing checked",
			running("done-unchecked", "accounts-1"),
			thread(false, now, nil,
				user("t-unc", "Rename the client folders to the new format", ago(6*time.Minute)),
				withChecked(agent("t-unc", "entry", "Renamed 31 folders to `CLIENT - YEAR`.", ago(2*time.Minute), workSteps[:2]...), &no)), nil},
		{"approval", "a gate-worded approval with Approve and Deny",
			running("approval", "accounts-1"),
			thread(false, now, nil,
				user("t-appr", "Pay the two approved vendor bills", ago(4*time.Minute)),
				agent("t-appr", "approval", "The approval gate asks: Pay ₹38,400 to Kaveri Supplies from the current account?\n\nThe worker says: both bills are approved in the sheet; this is the first.",
					ago(1*time.Minute), action("Click Pay on the bank page", "needs_approval", ago(70*time.Second)))),
			[]map[string]any{{"id": "n-appr", "desktop_id": "approval", "kind": "approval", "gated": true, "created_at": ago(time.Minute)}}},
		{"question", "the worker asks a question",
			running("question", "accounts-1"),
			thread(false, now, nil,
				user("t-q", "Send the GST summary to the client", ago(5*time.Minute)),
				agent("t-q", "query", "Which address should it go to? The client file has two: accounts@ and owner@.", ago(40*time.Second), workSteps[:3]...)),
			[]map[string]any{{"id": "n-q", "desktop_id": "question", "kind": "query", "created_at": ago(40 * time.Second)}}},
		{"failed", "the task failed",
			running("failed", "accounts-1"),
			thread(false, now, nil,
				user("t-f", "Download the bank statement for March", ago(7*time.Minute)),
				agent("t-f", "error", "Stopped: the bank page asked for an OTP and none came within 5 minutes. Nothing was downloaded.", ago(2*time.Minute), workSteps[:1]...)),
			nil},
		{"long", "several turns, long words and code, to check wrapping",
			running("long", "a-desktop-with-a-very-long-name-that-should-truncate"),
			thread(false, now, nil,
				user("t-l1", "What is in ~/work?", ago(50*time.Minute)),
				withChecked(agent("t-l1", "entry", "Three folders: `inbox`, `out` and `archive-2025-financial-year-closing-documents-final-v2`.", ago(49*time.Minute)), &yes),
				user("t-l2", "Show me the script you used last time, and then run it again on the April folder please, keeping the same output name pattern", ago(20*time.Minute)),
				withChecked(agent("t-l2", "entry", "Here it is:\n\n```python\nimport csv, pathlib\nfor f in sorted(pathlib.Path('april').glob('*.pdf')):\n    print(f.name)\n```\nRan it: 9 files, written to `out/april.csv`.", ago(18*time.Minute), workSteps...), &yes)), nil},
		{"asleep", "a paused desktop: Wake", desktop.Desktop{ID: "asleep", Name: "accounts-2", Status: "paused", Brain: "azure"}, thread(false, now, nil), nil},
		{"stopped", "a stopped desktop: Start", desktop.Desktop{ID: "stopped", Name: "accounts-3", Status: "stopped", Brain: "ollama"}, thread(false, now, nil), nil},
		{"provisioning", "a desktop still being made", desktop.Desktop{ID: "provisioning", Name: "accounts-4", Status: "provisioning", Brain: "claude"}, thread(false, now, nil), nil},
	}

	out := make(map[string]chatState, len(states))
	for i, s := range states {
		s.t.DesktopID = s.id
		out[s.id] = chatState{order: i, note: s.note, desktop: s.d, thread: s.t, notes: s.notes}
	}
	return out
}

// withChecked sets whether an answer's final check judged it.
func withChecked(e conversation.Entry, checked *bool) conversation.Entry {
	e.Checked = checked
	return e
}
