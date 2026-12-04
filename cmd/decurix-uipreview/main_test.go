// Every preview state renders and its chat reads back as JSON, so the preview tool does not rot as the pages change.
package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/YKoustubhRao/decurix/internal/conversation"
	"github.com/YKoustubhRao/decurix/internal/webui"
)

func TestEveryPreviewStateRenders(t *testing.T) {
	now := time.Now()
	mux := newMux(webui.NewRenderer(), now)

	for id, state := range chatStates(now) {
		page := httptest.NewRecorder()
		mux.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/view/"+id, nil))
		if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), state.desktop.Name) {
			t.Fatalf("/view/%s: %d, name shown: %v", id, page.Code, strings.Contains(page.Body.String(), state.desktop.Name))
		}

		chat := httptest.NewRecorder()
		mux.ServeHTTP(chat, httptest.NewRequest(http.MethodGet, "/api/desktops/chat?id="+id, nil))
		var thread conversation.Thread
		if err := json.Unmarshal(chat.Body.Bytes(), &thread); err != nil || thread.DesktopID != id {
			t.Fatalf("chat of %s: %v (desktop %q)", id, err, thread.DesktopID)
		}
	}

	index := httptest.NewRecorder()
	mux.ServeHTTP(index, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(index.Body.String(), `href="/view/done-unchecked"`) {
		t.Fatal("the index does not list every state")
	}
}

func TestTheDesktopsPreviewRendersEveryCardAndItsOverview(t *testing.T) {
	now := time.Now()
	mux := newMux(webui.NewRenderer(), now)

	page := httptest.NewRecorder()
	mux.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/desktops", nil))
	if page.Code != http.StatusOK {
		t.Fatalf("/desktops: %d", page.Code)
	}
	var overview struct {
		Desktops map[string]map[string]any `json:"desktops"`
	}
	poll := httptest.NewRecorder()
	mux.ServeHTTP(poll, httptest.NewRequest(http.MethodGet, "/api/desktops/overview?ids=x", nil))
	if err := json.Unmarshal(poll.Body.Bytes(), &overview); err != nil {
		t.Fatal(err)
	}
	for _, c := range desktopsFixture(now) {
		if !strings.Contains(page.Body.String(), `data-desktop-id="`+c.desktop.ID+`"`) {
			t.Errorf("no card for %s", c.desktop.ID)
		}
		if overview.Desktops[c.desktop.ID]["activity"] == nil {
			t.Errorf("the overview says nothing of %s", c.desktop.ID)
		}
	}
	if !strings.Contains(page.Body.String(), "Idle (Paused)") {
		t.Error("the paused card has no badge")
	}
}
