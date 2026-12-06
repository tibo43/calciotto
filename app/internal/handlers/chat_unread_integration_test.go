package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"app/internal/models"
	"app/internal/services"
)

type unreadAnswer struct {
	Groups map[string]services.ChatUnread `json:"groups"`
}

func (f *chatFixture) unread(t *testing.T, token string, markers map[string]int64) unreadAnswer {
	t.Helper()
	rec := f.do(t, http.MethodPost, "/players/me/chat/unread", token, map[string]any{"markers": markers})
	if rec.Code != http.StatusOK {
		t.Fatalf("unread: status %d, body %s", rec.Code, rec.Body.String())
	}
	var answer unreadAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatalf("decoding the unread counts: %v", err)
	}
	return answer
}

// Every group of the caller in one answer: messages from others after the
// device's marker, not their own, not deleted ones; a group without a marker
// counts nothing and gives its newest id; a group the caller is not in is
// never reported, even when asked about.
func TestChat_Integration_UnreadCountsEveryGroup(t *testing.T) {
	f := newChatFixture(t)
	if err := f.membership.AddPlayerToGroup(f.otherGroup, f.bobID); err != nil {
		t.Fatalf("adding bob to the other group: %v", err)
	}
	first := f.post(t, f.alice, "one")
	f.post(t, f.alice, "two")
	deleted := f.post(t, f.alice, "three")
	f.post(t, f.bob, "mine")
	newest := f.post(t, f.alice, "four")
	if rec := f.do(t, http.MethodDelete, fmt.Sprintf("/groups/%s/chat/messages/%d", f.group, deleted.ID), f.alice, nil); rec.Code != http.StatusOK {
		t.Fatalf("deleting a message: status %d, body %s", rec.Code, rec.Body.String())
	}
	other := models.ChatMessage{GroupID: f.otherGroup, AuthorID: f.outsiderID, Text: "elsewhere"}
	if err := f.tx.Create(&other).Error; err != nil {
		t.Fatalf("posting in the other group: %v", err)
	}

	answer := f.unread(t, f.bob, map[string]int64{f.group.String(): first.ID})
	if len(answer.Groups) != 2 {
		t.Fatalf("groups = %v, want bob's two groups", answer.Groups)
	}
	if got := answer.Groups[f.group.String()]; got != (services.ChatUnread{Count: 2, LatestID: newest.ID}) {
		t.Errorf("the group = %+v, want two unread (not bob's own, not the deleted one) and the newest id", got)
	}
	if got := answer.Groups[f.otherGroup.String()]; got != (services.ChatUnread{Count: 0, LatestID: other.ID}) {
		t.Errorf("the other group, no marker = %+v, want nothing counted and its newest id", got)
	}

	// The outsider asks about a group they are not in: not reported.
	answer = f.unread(t, f.outsider, map[string]int64{f.group.String(): 1})
	if _, ok := answer.Groups[f.group.String()]; ok || len(answer.Groups) != 1 {
		t.Errorf("outsider's groups = %v, want only their own", answer.Groups)
	}
}

// The count stops at the cap and says there may be more.
func TestChat_Integration_UnreadCountsCap(t *testing.T) {
	f := newChatFixture(t)
	first := f.post(t, f.alice, "start")
	for i := 0; i < services.ChatUnreadCap+5; i++ {
		if err := f.tx.Create(&models.ChatMessage{GroupID: f.group, AuthorID: f.aliceID, Text: "spam"}).Error; err != nil {
			t.Fatalf("posting: %v", err)
		}
	}
	got := f.unread(t, f.bob, map[string]int64{f.group.String(): first.ID}).Groups[f.group.String()]
	if got.Count != services.ChatUnreadCap || !got.Capped {
		t.Errorf("past the cap = %+v, want %d and capped", got, services.ChatUnreadCap)
	}
	got = f.unread(t, f.bob, map[string]int64{f.group.String(): got.LatestID - int64(services.ChatUnreadCap)}).Groups[f.group.String()]
	if got.Count != services.ChatUnreadCap || got.Capped {
		t.Errorf("exactly at the cap = %+v, want %d and not capped", got, services.ChatUnreadCap)
	}
}

func TestChat_Integration_UnreadCountsRefusals(t *testing.T) {
	f := newChatFixture(t)
	if rec := f.do(t, http.MethodPost, "/players/me/chat/unread", f.carol, map[string]any{"markers": map[string]int64{}}); rec.Code != http.StatusForbidden {
		t.Errorf("without the chat feature: status %d, want 403", rec.Code)
	}
	for name, body := range map[string]any{
		"a key that is not a group id": map[string]any{"markers": map[string]int64{"nope": 1}},
		"a negative marker":            map[string]any{"markers": map[string]int64{f.group.String(): -1}},
		"not an object":                map[string]any{"markers": []int{1}},
	} {
		if rec := f.do(t, http.MethodPost, "/players/me/chat/unread", f.bob, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, rec.Code)
		}
	}
	// No body at all is fine: every group, nothing counted.
	if rec := f.do(t, http.MethodPost, "/players/me/chat/unread", f.bob, map[string]any{}); rec.Code != http.StatusOK {
		t.Errorf("no markers: status %d, body %s", rec.Code, rec.Body.String())
	}
}
