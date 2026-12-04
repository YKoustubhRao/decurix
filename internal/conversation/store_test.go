package conversation

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/YKoustubhRao/decurix/internal/sqlitedb"
)

func newStore(t *testing.T) *Store {
	t.Helper()

	db, err := sqlitedb.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	s, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestThreadLifecycle(t *testing.T) {
	s := newStore(t)

	s.AppendUserRequest("desktop-1", "", "tidy up /work")

	thread := s.Snapshot("desktop-1")
	if !thread.Running {
		t.Fatal("expected a user request to open a running turn")
	}

	s.AppendStep("desktop-1", "Running: ls -la /work")
	s.AppendStep("desktop-1", "Running: rm -rf /work/tmp")

	if steps := s.Snapshot("desktop-1").Steps; len(steps) != 2 {
		t.Fatalf("expected 2 live steps, got %d", len(steps))
	}

	s.AppendAgentReply("desktop-1", "", KindEntry, "Cleaned up /work.")

	thread = s.Snapshot("desktop-1")

	if thread.Running {
		t.Fatal("expected the agent's reply to close the turn")
	}

	if len(thread.Steps) != 0 {
		t.Fatalf("expected live steps to be cleared, got %d", len(thread.Steps))
	}

	if len(thread.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(thread.Entries))
	}

	// The steps that produced an answer travel with it, so a finished turn
	// can still be expanded to show the work behind it.
	if got := len(thread.Entries[1].Steps); got != 2 {
		t.Fatalf("expected the agent's reply to carry its 2 steps, got %d", got)
	}
}

func TestSecondRequestWhileRunningKeepsTheFirstTurnsSteps(t *testing.T) {
	s := newStore(t)

	s.AppendUserRequest("desktop-1", "", "tidy up /work")
	s.AppendStep("desktop-1", "Running: ls -la /work")

	// A second message sent while the first is still running is not a new
	// turn - the desktop either queues it behind the running task or
	// absorbs it as that task's reply if it pauses (see
	// watchers.command_watcher/absorbQueuedReply) - so it must not wipe the
	// live steps the turn already in flight has reported.
	s.AppendUserRequest("desktop-1", "", "also check disk space")

	thread := s.Snapshot("desktop-1")

	if !thread.Running {
		t.Fatal("expected the turn to still be running")
	}

	if len(thread.Steps) != 1 {
		t.Fatalf("expected the first turn's step to survive a second request, got %d steps", len(thread.Steps))
	}

	if len(thread.Entries) != 2 {
		t.Fatalf("expected both user requests recorded, got %d entries", len(thread.Entries))
	}

	s.AppendStep("desktop-1", "Running: df -h")
	s.AppendAgentReply("desktop-1", "", KindEntry, "Cleaned up /work. Disk space looks fine.")

	thread = s.Snapshot("desktop-1")

	if got := len(thread.Entries[2].Steps); got != 2 {
		t.Fatalf("expected the reply to carry both steps from the turn, got %d", got)
	}
}

func TestStepWithoutUserRequestOpensTurn(t *testing.T) {
	s := newStore(t)

	s.AppendStep("desktop-1", "Running: whoami")

	if !s.Snapshot("desktop-1").Running {
		t.Fatal("expected an unsolicited step to open a turn rather than be dropped")
	}
}

// Steps nobody asked for (a person demonstrating on the screen) are filed
// under an entry of their own when a request follows them: found live, a
// request sent after a demonstration came back with the demonstration's
// clicks attached to its reply, as if the agent had done them to answer it.
func TestARequestAfterUnrequestedStepsDoesNotTakeThemAsItsOwn(t *testing.T) {
	s := newStore(t)

	s.AppendUserRequest("desktop-1", "", "hello")
	s.AppendAgentReply("desktop-1", "", KindEntry, "Hi!")
	// Past the window in which a step still belongs to that reply.
	s.threadFor("desktop-1").entries[1].CreatedAt = time.Now().Add(-time.Minute)

	s.AppendActionStep("desktop-1", `click button "New quotation"`, Action{Kind: "click", Outcome: "done"})
	s.AppendActionStep("desktop-1", `type "Deco Addict" into textbox "Customer"`, Action{Kind: "type", Outcome: "done"})

	s.AppendUserRequest("desktop-1", "task-2", "What is 17 times 23?")

	thread := s.Snapshot("desktop-1")
	if !thread.Running || len(thread.Steps) != 0 {
		t.Fatalf("the request's turn should start with no steps: running %v, %d steps", thread.Running, len(thread.Steps))
	}
	if len(thread.Entries) != 4 {
		t.Fatalf("got %d entries, want hello, Hi!, the unrequested activity, the request", len(thread.Entries))
	}
	filed := thread.Entries[2]
	if filed.Role != RoleAgent || filed.Content != UnrequestedActivity || len(filed.Steps) != 2 {
		t.Fatalf("the demonstration's steps were not filed on their own: %+v", filed)
	}

	s.AppendStep("desktop-1", "Running: echo $((17*23))")
	s.AppendAgentReply("desktop-1", "task-2", KindEntry, "391")

	reply := s.Snapshot("desktop-1").Entries[4]
	if reply.Content != "391" || len(reply.Steps) != 1 {
		t.Fatalf("the reply carries %d steps, want only its own one: %+v", len(reply.Steps), reply.Steps)
	}
}

// A request queued behind a request still joins that turn (the watcher takes
// it as that task's reply or runs it next) - only a turn steps opened alone
// is closed first.
func TestARequestBehindARequestStillJoinsItsTurn(t *testing.T) {
	s := newStore(t)

	s.AppendStep("desktop-1", "Running: whoami") // unrequested, on an empty thread
	s.AppendUserRequest("desktop-1", "", "tidy up /work")
	s.AppendStep("desktop-1", "Running: ls /work")
	s.AppendUserRequest("desktop-1", "", "also check disk space")

	thread := s.Snapshot("desktop-1")
	if len(thread.Steps) != 1 || thread.Steps[0].Text != "Running: ls /work" {
		t.Fatalf("live steps = %+v, want the first request's one", thread.Steps)
	}
	if thread.Entries[0].Content != UnrequestedActivity {
		t.Fatalf("the step before any request was not filed on its own: %+v", thread.Entries[0])
	}
}

func TestLateStepJoinsTheTurnItTrails(t *testing.T) {
	s := newStore(t)

	s.AppendUserRequest("desktop-1", "", "write a poem to koustubh.txt")
	s.AppendStep("desktop-1", "skill:file-write -> planning the file to write...")
	s.AppendAgentReply("desktop-1", "", KindEntry, "Wrote /home/headless/work/koustubh.txt")

	// The desktop's step queue delivers its last line just after the reply.
	s.AppendStep("desktop-1", "skill:file-write -> wrote koustubh.txt - verified on disk")

	thread := s.Snapshot("desktop-1")

	if thread.Running {
		t.Fatal("expected a step trailing a reply not to reopen the finished turn")
	}

	if len(thread.Steps) != 0 {
		t.Fatalf("expected no live steps, got %d", len(thread.Steps))
	}

	if got := len(thread.Entries[1].Steps); got != 2 {
		t.Fatalf("expected the late step on the agent's reply it trails, got %d steps", got)
	}
}

func TestUnknownKindFallsBackToEntry(t *testing.T) {
	s := newStore(t)

	entry := s.AppendAgentReply("desktop-1", "", "not-a-kind", "hello")

	if entry.Kind != KindEntry {
		t.Fatalf("expected an unknown kind to fall back to %q, got %q", KindEntry, entry.Kind)
	}
}

func TestThreadsAreIsolatedPerDesktop(t *testing.T) {
	s := newStore(t)

	s.AppendUserRequest("desktop-1", "", "one")
	s.AppendUserRequest("desktop-2", "", "two")

	if got := len(s.Snapshot("desktop-1").Entries); got != 1 {
		t.Fatalf("expected desktop-1 to hold only its own entry, got %d", got)
	}

	if got := s.Snapshot("desktop-2").Entries[0].Content; got != "two" {
		t.Fatalf("expected desktop-2's own entry, got %q", got)
	}
}

func TestVersionAdvancesAndSubscribersWake(t *testing.T) {
	s := newStore(t)

	updates, unsubscribe := s.Subscribe("desktop-1")
	defer unsubscribe()

	before := s.Snapshot("desktop-1").Version

	s.AppendUserRequest("desktop-1", "", "hello")

	if after := s.Snapshot("desktop-1").Version; after <= before {
		t.Fatalf("expected version to advance past %d, got %d", before, after)
	}

	select {
	case <-updates:
	default:
		t.Fatal("expected a subscriber to be woken by a new entry")
	}
}

func TestClearDiscardsTranscript(t *testing.T) {
	s := newStore(t)

	s.AppendUserRequest("desktop-1", "", "hello")
	s.AppendStep("desktop-1", "Running: whoami")
	s.Clear("desktop-1")

	thread := s.Snapshot("desktop-1")

	if len(thread.Entries) != 0 || len(thread.Steps) != 0 || thread.Running {
		t.Fatalf("expected a cleared thread, got %+v", thread)
	}
}

func TestEntriesAreCapped(t *testing.T) {
	s := newStore(t)

	for i := 0; i < maxEntries+20; i++ {
		s.AppendUserRequest("desktop-1", "", "spam")
	}

	if got := len(s.Snapshot("desktop-1").Entries); got != maxEntries {
		t.Fatalf("expected entries to be capped at %d, got %d", maxEntries, got)
	}
}

// "A restart loses nothing": a finished turn with its steps, a turn still
// running, and a verdict all come back when the store is reopened on the
// same file.
func TestThreadSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), sqlitedb.FileName)

	db, err := sqlitedb.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	s, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}

	s.AppendUserRequest("desktop-1", "task-1", "what is the kernel version?")
	s.AppendStep("desktop-1", "$ uname -r")
	s.AppendActionStep("desktop-1", "click button Save", Action{Kind: "click", Outcome: "done", Before: "/b", After: "/a"})
	s.AppendAgentReply("desktop-1", "task-1", KindEntry, "6.6.87.2")
	s.SetVerdict("desktop-1", "task-1", "correct")
	s.AppendUserRequest("desktop-1", "task-2", "tidy up /work")
	s.AppendStep("desktop-1", "$ ls /work")

	before := s.Snapshot("desktop-1")
	db.Close()

	db, err = sqlitedb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	s, err = NewStore(db)
	if err != nil {
		t.Fatal(err)
	}

	after := s.Snapshot("desktop-1")

	if len(after.Entries) != 3 || !after.Running || len(after.Steps) != 1 {
		t.Fatalf("after reopening: %d entries, running=%v, %d live steps", len(after.Entries), after.Running, len(after.Steps))
	}

	answer := after.Entries[1]

	if answer.Content != "6.6.87.2" || answer.TaskID != "task-1" || answer.Verdict != "correct" {
		t.Fatalf("answer after reopening: %+v", answer)
	}

	if len(answer.Steps) != 2 || answer.Steps[1].Action == nil || answer.Steps[1].Action.After != "/a" {
		t.Fatalf("the answer's steps did not come back intact: %+v", answer.Steps)
	}

	if !after.StartedAt.Equal(before.StartedAt) {
		t.Fatalf("started_at %v, want %v", after.StartedAt, before.StartedAt)
	}

	if after.Version <= before.Version {
		t.Fatalf("version %d after a restart must not repeat one a browser already has (%d)", after.Version, before.Version)
	}
}

func TestVerdictMarksOnlyThatTasksAgentReplies(t *testing.T) {
	s := newStore(t)

	s.AppendUserRequest("desktop-1", "task-1", "df -h")
	s.AppendAgentReply("desktop-1", "task-1", KindEntry, "1.6T available")
	s.AppendUserRequest("desktop-1", "task-2", "uname -r")
	s.AppendAgentReply("desktop-1", "task-2", KindEntry, "6.6")

	s.SetVerdict("desktop-1", "task-1", "wrong")

	entries := s.Snapshot("desktop-1").Entries

	if entries[1].Verdict != "wrong" || entries[0].Verdict != "" || entries[3].Verdict != "" {
		t.Fatalf("verdicts: %q %q %q %q", entries[0].Verdict, entries[1].Verdict, entries[2].Verdict, entries[3].Verdict)
	}
}

// Found live: a restart ended the task record, the agent's "interrupted"
// report was refused as already closed, and the chat said "Working..." for
// good - with the next request's steps added to the dead turn.
func TestEndTurnClosesWorkThatWillNeverBeReported(t *testing.T) {
	store := newStore(t)

	store.AppendUserRequest("d1", "t1", "open example.com")
	store.AppendStep("d1", "Handing off to the browser extension")

	if !store.EndTurn("d1", "The desktop was restarted before this task finished.") {
		t.Fatal("EndTurn found no running turn")
	}

	thread := store.Snapshot("d1")
	last := thread.Entries[len(thread.Entries)-1]
	if thread.Running || last.Kind != KindError || len(last.Steps) != 1 {
		t.Fatalf("thread = running %v, last entry %+v", thread.Running, last)
	}

	// The next request is a turn of its own.
	store.AppendUserRequest("d1", "t2", "wiki addis ababa")
	if steps := store.Snapshot("d1").Steps; len(steps) != 0 {
		t.Errorf("the new turn started with the old one's steps: %+v", steps)
	}

	// Nothing running: nothing to close, and nothing added.
	store.AppendAgentReply("d1", "t2", KindEntry, "done")
	before := len(store.Snapshot("d1").Entries)
	if store.EndTurn("d1", "stopped") || len(store.Snapshot("d1").Entries) != before {
		t.Error("EndTurn added a reply to a thread with no running turn")
	}
}

func TestTaskTaggedLateStepDoesNotReopenTurn(t *testing.T) {
	s := newStore(t)
	s.AppendUserRequest("box", "task-1", "learn")
	s.AppendAgentReply("box", "task-1", KindEntry, "Learned")
	// Past the fallback timing window: the ID, not the clock, owns the event.
	s.mu.Lock()
	s.threadFor("box").entries[1].CreatedAt = time.Now().Add(-time.Hour)
	s.mu.Unlock()
	s.AppendTaskStep("box", "task-1", "looked at the screen", nil)
	thread := s.Snapshot("box")
	if thread.Running || len(thread.Steps) != 0 || len(thread.Entries[1].Steps) != 1 {
		t.Fatalf("late event reopened turn: %+v", thread)
	}
	// Late events from an older task must not contaminate a newer turn.
	s.AppendUserRequest("box", "task-2", "next bill")
	s.AppendTaskStep("box", "task-1", "old action", &Action{Kind: "click"})
	thread = s.Snapshot("box")
	if !thread.Running || len(thread.Steps) != 0 || len(thread.Entries[1].Steps) != 2 {
		t.Fatalf("old event contaminated new turn: %+v", thread)
	}
	s.AppendTaskStep("box", "task-2", "new action", nil)
	if len(s.Snapshot("box").Steps) != 1 {
		t.Fatal("new task lost progress")
	}
}

func TestTaskTaggedStepAfterQueryResumesLiveTurn(t *testing.T) {
	s := newStore(t)
	s.AppendUserRequest("box", "task-1", "learn")
	s.AppendAgentReply("box", "task-1", KindQuery, "Save?")
	s.AppendUserRequest("box", "task-1", "yes")
	s.AppendTaskStep("box", "task-1", "saving", nil)
	thread := s.Snapshot("box")
	if !thread.Running || len(thread.Steps) != 1 {
		t.Fatalf("resumed teaching lost progress: %+v", thread)
	}
}

// Round 5 P1 (2026-10-21): the receipt of a change the person sent mid-run closed the turn, and the chat read
// "finished" while the planned run's stages were reopened and one still ran.
func TestANoteWhileStillWorkingKeepsTheTurnRunning(t *testing.T) {
	s := newStore(t)

	s.AppendUserRequest("desktop-1", "", "October month-end close please.")
	s.AppendStep("desktop-1", "Stage 1 of 7: Bank Rec")
	s.AppendUserRequest("desktop-1", "t-msg", "Bill NS-0457 from Nova Stationers was cancelled - leave it out of everything.")
	s.AppendAgentNote("desktop-1", "t-msg", KindEntry, "Noted: Exclude bill NS-0457 ... re-checking Add Purchase Register.")

	thread := s.Snapshot("desktop-1")
	if !thread.Running {
		t.Fatal("a reply while the desktop is still working closed the turn")
	}
	if len(thread.Steps) != 1 || thread.StartedAt.IsZero() {
		t.Fatalf("the turn's live steps or start were lost: %d steps, started %v", len(thread.Steps), thread.StartedAt)
	}
	if got := thread.Entries[len(thread.Entries)-1]; got.Role != RoleAgent || got.TaskID != "t-msg" {
		t.Fatalf("the note was not recorded as the agent's reply on its task: %+v", got)
	}

	// The run's own final reply ends the turn, with all of its steps.
	s.AppendStep("desktop-1", "Stage 2 of 7: Purchase Register")
	s.AppendAgentReply("desktop-1", "", KindEntry, "Done - every stage was made and checked.")
	thread = s.Snapshot("desktop-1")
	if thread.Running || len(thread.Entries[len(thread.Entries)-1].Steps) != 2 {
		t.Fatalf("the final reply did not close the turn with its steps: running=%v", thread.Running)
	}

	// With nothing running, a note is an ordinary reply.
	s.AppendAgentNote("desktop-1", "", KindEntry, "Hello")
	if s.Snapshot("desktop-1").Running {
		t.Fatal("a note with nothing running opened a turn")
	}
}

// A finished task's answer carries whether its final check judged it, through a restart; nothing else carries it.
func TestAnAnswerKeepsWhetherItWasChecked(t *testing.T) {
	path := filepath.Join(t.TempDir(), sqlitedb.FileName)

	db, err := sqlitedb.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	s, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}

	yes := true
	s.AppendUserRequest("desktop-1", "task-1", "sum the invoices")
	s.AppendAgentOutcome("desktop-1", "task-1", KindEntry, "The total is 4,210.", &yes)
	s.AppendUserRequest("desktop-1", "task-2", "rename the folder")
	s.AppendAgentOutcome("desktop-1", "task-2", KindEntry, "Renamed.", nil)
	s.AppendUserRequest("desktop-1", "task-3", "send the report")
	s.AppendAgentReply("desktop-1", "task-3", KindQuery, "To whom?")
	s.AppendAgentOutcome("desktop-1", "task-3", KindError, "It failed.", &yes)
	db.Close()

	db, err = sqlitedb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	s, err = NewStore(db)
	if err != nil {
		t.Fatal(err)
	}

	entries := s.Snapshot("desktop-1").Entries
	if len(entries) != 7 {
		t.Fatalf("%d entries after reopening, want 7", len(entries))
	}

	if c := entries[1].Checked; c == nil || !*c {
		t.Fatalf("a checked answer came back as %v", c)
	}
	// No word from the desktop is not checked, never unknown.
	if c := entries[3].Checked; c == nil || *c {
		t.Fatalf("an answer with no check came back as %v, want false", c)
	}
	for _, i := range []int{0, 2, 4, 5, 6} {
		if entries[i].Checked != nil {
			t.Fatalf("entry %d (%s %s) carries checked=%v; only an answer may", i, entries[i].Role, entries[i].Kind, *entries[i].Checked)
		}
	}
}
