package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/internal/models"
	"app/internal/services"

	"github.com/google/uuid"
)

func (f *chatFixture) messagePath(id int64, suffix string) string {
	return fmt.Sprintf("/groups/%s/chat/messages/%d%s", f.group, id, suffix)
}

// expectEntry checks the status and decodes the message a write answered.
func expectEntry(t *testing.T, rec *httptest.ResponseRecorder, status int, what string) models.ChatMessageEntry {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("%s: status %d, want %d, body %s", what, rec.Code, status, rec.Body.String())
	}
	var entry models.ChatMessageEntry
	if status < 300 {
		if err := json.Unmarshal(rec.Body.Bytes(), &entry); err != nil {
			t.Fatalf("%s: decoding %s: %v", what, rec.Body.String(), err)
		}
	}
	return entry
}

func expectCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code, what string) {
	t.Helper()
	if rec.Code != status || !strings.Contains(rec.Body.String(), `"code":"`+code+`"`) {
		t.Errorf("%s: status %d, body %s, want %d with code %s", what, rec.Code, rec.Body.String(), status, code)
	}
}

// Only the author edits, without a time limit, and the message comes back
// marked edited with a higher revision. The author or an admin deletes; a
// deleted message stays as an empty placeholder that can no longer be
// edited, reacted to or pinned.
func TestChat_Integration_EditAndDelete(t *testing.T) {
	f := newChatFixture(t)
	mine := f.post(t, f.bob, "See you at 8")

	expectCode(t, f.do(t, http.MethodPatch, f.messagePath(mine.ID, ""), f.alice, map[string]string{"text": "hacked"}), http.StatusForbidden, "chat_not_author", "editing someone else's message, even as admin")
	expectCode(t, f.do(t, http.MethodPatch, f.messagePath(mine.ID, ""), f.bob, map[string]string{"text": "  "}), http.StatusBadRequest, "chat_message_required", "editing to a blank text")
	expectCode(t, f.do(t, http.MethodPatch, f.messagePath(999999999, ""), f.bob, map[string]string{"text": "x"}), http.StatusNotFound, "chat_message_not_found", "editing a message that does not exist")

	edited := expectEntry(t, f.do(t, http.MethodPatch, f.messagePath(mine.ID, ""), f.bob, map[string]string{"text": "See you at 9"}), http.StatusOK, "editing")
	if edited.Text != "See you at 9" || edited.EditedAt == nil || edited.Revision <= mine.Revision || edited.ID != mine.ID {
		t.Errorf("edited = %+v, want the new text, edited_at and a higher revision", edited)
	}
	same := expectEntry(t, f.do(t, http.MethodPatch, f.messagePath(mine.ID, ""), f.bob, map[string]string{"text": "See you at 9"}), http.StatusOK, "editing to the same text")
	if same.Revision != edited.Revision {
		t.Errorf("an edit to the same text moved the revision from %d to %d", edited.Revision, same.Revision)
	}

	theirs := f.post(t, f.alice, "Admin message")
	expectCode(t, f.do(t, http.MethodDelete, f.messagePath(theirs.ID, ""), f.bob, nil), http.StatusForbidden, "chat_delete_not_allowed", "a member deleting someone else's message")

	expectEntry(t, f.do(t, http.MethodPut, f.messagePath(mine.ID, "/reaction"), f.alice, map[string]string{"reaction": "like"}), http.StatusOK, "reacting")
	expectEntry(t, f.do(t, http.MethodPost, f.messagePath(mine.ID, "/pin"), f.alice, nil), http.StatusOK, "pinning")
	deleted := expectEntry(t, f.do(t, http.MethodDelete, f.messagePath(mine.ID, ""), f.alice, nil), http.StatusOK, "an admin deleting a member's message")
	if deleted.DeletedAt == nil || deleted.DeletedBy == nil || *deleted.DeletedBy != f.aliceID || deleted.Text != "" || len(deleted.Reactions) != 0 || deleted.PinnedAt != nil {
		t.Errorf("deleted = %+v, want an empty, unpinned placeholder deleted by alice", deleted)
	}
	again := expectEntry(t, f.do(t, http.MethodDelete, f.messagePath(mine.ID, ""), f.bob, nil), http.StatusOK, "deleting it again")
	if again.Revision != deleted.Revision {
		t.Errorf("deleting a deleted message moved its revision")
	}
	expectCode(t, f.do(t, http.MethodPatch, f.messagePath(mine.ID, ""), f.bob, map[string]string{"text": "back"}), http.StatusConflict, "chat_message_deleted", "editing a deleted message")
	expectCode(t, f.do(t, http.MethodPut, f.messagePath(mine.ID, "/reaction"), f.alice, map[string]string{"reaction": "like"}), http.StatusConflict, "chat_message_deleted", "reacting to a deleted message")
	expectCode(t, f.do(t, http.MethodPost, f.messagePath(mine.ID, "/pin"), f.alice, nil), http.StatusConflict, "chat_message_deleted", "pinning a deleted message")

	page := f.history(t, "")
	if len(page.Messages) != 2 || page.Messages[0].DeletedAt == nil {
		t.Errorf("history = %+v, want the placeholder still in its place", page.Messages)
	}
}

// A reply quotes its original; it must be in the same chat and not
// deleted. Mentions keep only the group's members.
func TestChat_Integration_RepliesAndMentions(t *testing.T) {
	f := newChatFixture(t)
	path := "/groups/" + f.group.String() + "/chat/messages"
	original := f.post(t, f.alice, "Who brings the ball?")

	reply := expectEntry(t, f.do(t, http.MethodPost, path, f.bob, map[string]any{"text": "Me", "reply_to_id": original.ID}), http.StatusCreated, "replying")
	if reply.ReplyTo == nil || reply.ReplyTo.ID != original.ID || reply.ReplyTo.Text != original.Text || reply.ReplyTo.AuthorID != f.aliceID {
		t.Errorf("reply = %+v, want it to quote the original", reply.ReplyTo)
	}
	expectCode(t, f.do(t, http.MethodPost, path, f.bob, map[string]any{"text": "?", "reply_to_id": 999999999}), http.StatusBadRequest, "chat_reply_not_found", "replying to a message that does not exist")

	mention := expectEntry(t, f.do(t, http.MethodPost, path, f.bob, map[string]any{
		"text":     "@Alice @Outsider",
		"mentions": []uuid.UUID{f.aliceID, f.outsiderID, f.aliceID},
	}), http.StatusCreated, "mentioning")
	if len(mention.Mentions) != 1 || mention.Mentions[0] != f.aliceID {
		t.Errorf("mentions = %v, want only alice (once): the outsider is not a member", mention.Mentions)
	}
	if plain := f.post(t, f.bob, "no mention"); plain.Mentions == nil || len(plain.Mentions) != 0 {
		t.Errorf("a message without mentions has %v, want an empty list", plain.Mentions)
	}

	expectEntry(t, f.do(t, http.MethodDelete, f.messagePath(original.ID, ""), f.alice, nil), http.StatusOK, "deleting the original")
	quoted := f.history(t, "").Messages[1]
	if quoted.ReplyTo == nil || !quoted.ReplyTo.Deleted || quoted.ReplyTo.Text != "" {
		t.Errorf("after deleting the original, the reply quotes %+v, want it marked deleted without its text", quoted.ReplyTo)
	}
	expectCode(t, f.do(t, http.MethodPost, path, f.bob, map[string]any{"text": "?", "reply_to_id": original.ID}), http.StatusBadRequest, "chat_reply_not_found", "replying to a deleted message")
}

// One reaction per player and message: a new one replaces it, the same one
// again changes nothing, and removing it works once.
func TestChat_Integration_Reactions(t *testing.T) {
	f := newChatFixture(t)
	message := f.post(t, f.alice, "3-1, what a game")
	react := func(token, reaction string) models.ChatMessageEntry {
		return expectEntry(t, f.do(t, http.MethodPut, f.messagePath(message.ID, "/reaction"), token, map[string]string{"reaction": reaction}), http.StatusOK, "reacting "+reaction)
	}

	expectCode(t, f.do(t, http.MethodPut, f.messagePath(message.ID, "/reaction"), f.bob, map[string]string{"reaction": "red_card"}), http.StatusBadRequest, "chat_unknown_reaction", "an unknown reaction")
	react(f.bob, "great")
	got := react(f.alice, "great")
	if len(got.Reactions) != 1 || got.Reactions[0].Reaction != "great" || len(got.Reactions[0].PlayerIDs) != 2 {
		t.Fatalf("reactions = %+v, want one group of two", got.Reactions)
	}
	switched := react(f.bob, "beer")
	if len(switched.Reactions) != 2 || len(switched.Reactions[0].PlayerIDs) != 1 || switched.Reactions[1].Reaction != "beer" {
		t.Errorf("after bob switched: %+v, want great by alice and beer by bob", switched.Reactions)
	}
	if again := react(f.bob, "beer"); again.Revision != switched.Revision {
		t.Errorf("the same reaction again moved the revision")
	}
	removed := expectEntry(t, f.do(t, http.MethodDelete, f.messagePath(message.ID, "/reaction"), f.bob, nil), http.StatusOK, "removing")
	if len(removed.Reactions) != 1 || removed.Revision <= switched.Revision {
		t.Errorf("after removing bob's: %+v (revision %d), want only alice's and a higher revision", removed.Reactions, removed.Revision)
	}
	if noop := expectEntry(t, f.do(t, http.MethodDelete, f.messagePath(message.ID, "/reaction"), f.bob, nil), http.StatusOK, "removing again"); noop.Revision != removed.Revision {
		t.Errorf("removing a reaction twice moved the revision")
	}
}

// Pinning is for admins; the pinned list is the most recently pinned first.
func TestChat_Integration_Pins(t *testing.T) {
	f := newChatFixture(t)
	first := f.post(t, f.bob, "Rules: be on time")
	second := f.post(t, f.bob, "Pitch address")

	if rec := f.do(t, http.MethodPost, f.messagePath(first.ID, "/pin"), f.bob, nil); rec.Code != http.StatusForbidden {
		t.Errorf("a member pinning: status %d, want 403", rec.Code)
	}
	pinned := expectEntry(t, f.do(t, http.MethodPost, f.messagePath(first.ID, "/pin"), f.alice, nil), http.StatusOK, "pinning the first")
	if pinned.PinnedAt == nil || pinned.PinnedBy == nil || *pinned.PinnedBy != f.aliceID {
		t.Errorf("pinned = %+v, want pinned_at and pinned_by alice", pinned)
	}
	expectEntry(t, f.do(t, http.MethodPost, f.messagePath(second.ID, "/pin"), f.alice, nil), http.StatusOK, "pinning the second")

	var list struct {
		Messages []models.ChatMessageEntry `json:"messages"`
	}
	rec := f.do(t, http.MethodGet, "/groups/"+f.group.String()+"/chat/pinned", f.bob, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Messages) != 2 || list.Messages[0].ID != second.ID {
		t.Fatalf("pinned list: %s, want the second then the first", rec.Body.String())
	}
	unpinned := expectEntry(t, f.do(t, http.MethodDelete, f.messagePath(second.ID, "/pin"), f.alice, nil), http.StatusOK, "unpinning")
	if unpinned.PinnedAt != nil {
		t.Errorf("unpinned = %+v, still pinned", unpinned)
	}
}

// Search matches case-insensitively, treats % and _ as text, skips deleted
// messages; around and after open and extend a window away from the latest.
func TestChat_Integration_SearchAndJump(t *testing.T) {
	f := newChatFixture(t)
	ids := make([]int64, 0, services.ChatPageSize*2)
	for i := 0; i < services.ChatPageSize*2; i++ {
		text := fmt.Sprintf("message %d", i)
		if i == 10 {
			text = "Le TERRAIN est à 100% réservé"
		}
		ids = append(ids, f.post(t, f.alice, text).ID)
	}
	gone := f.post(t, f.alice, "terrain annulé")
	expectEntry(t, f.do(t, http.MethodDelete, f.messagePath(gone.ID, ""), f.alice, nil), http.StatusOK, "deleting")

	search := func(q string) *httptest.ResponseRecorder {
		return f.do(t, http.MethodGet, "/groups/"+f.group.String()+"/chat/search?q="+q, f.bob, nil)
	}
	expectCode(t, search("a"), http.StatusBadRequest, "chat_search_too_short", "a one-letter search")
	var found struct {
		Messages []models.ChatMessageEntry `json:"messages"`
	}
	for _, q := range []string{"terrain", "100%25"} {
		rec := search(q)
		if err := json.Unmarshal(rec.Body.Bytes(), &found); err != nil || len(found.Messages) != 1 || found.Messages[0].ID != ids[10] {
			t.Errorf("searching %q: %s, want only message 10", q, rec.Body.String())
		}
	}
	if rec := search("_essage"); !strings.Contains(rec.Body.String(), `"messages":[]`) {
		t.Errorf("searching _essage matched %s: _ must not be a wildcard", rec.Body.String())
	}

	around := f.history(t, fmt.Sprintf("?around=%d", ids[10]))
	if !around.HasNewer || around.HasMore || around.Messages[0].ID != ids[0] {
		t.Errorf("around message 10: first %d, has_more %v, has_newer %v, want from message 0 with newer ones below", around.Messages[0].ID, around.HasMore, around.HasNewer)
	}
	last := around.Messages[len(around.Messages)-1].ID
	below := f.history(t, fmt.Sprintf("?after=%d", last))
	if below.Messages[0].ID <= last || !below.HasMore {
		t.Errorf("after %d: starts at %d, has_more %v", last, below.Messages[0].ID, below.HasMore)
	}
	if rec := f.do(t, http.MethodGet, "/groups/"+f.group.String()+"/chat/messages?around=1&before=2", f.bob, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("two cursors: status %d, want 400", rec.Code)
	}
	if rec := f.do(t, http.MethodGet, "/groups/"+f.group.String()+"/chat/messages?around=999999999", f.bob, nil); rec.Code != http.StatusNotFound {
		t.Errorf("around a missing message: status %d, want 404", rec.Code)
	}
}

// Mute is per player and group, and reads back.
func TestChat_Integration_Mute(t *testing.T) {
	f := newChatFixture(t)
	path := "/groups/" + f.group.String() + "/chat/mute"
	if rec := f.do(t, http.MethodGet, path, f.bob, nil); !strings.Contains(rec.Body.String(), `"muted":false`) {
		t.Fatalf("default: %s", rec.Body.String())
	}
	if rec := f.do(t, http.MethodPut, path, f.bob, map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Errorf("without muted: status %d, want 400", rec.Code)
	}
	for _, muted := range []bool{true, true, false} {
		if rec := f.do(t, http.MethodPut, path, f.bob, map[string]bool{"muted": muted}); rec.Code != http.StatusOK {
			t.Fatalf("setting %v: status %d", muted, rec.Code)
		}
	}
	f.do(t, http.MethodPut, path, f.bob, map[string]bool{"muted": true})
	if rec := f.do(t, http.MethodGet, path, f.bob, nil); !strings.Contains(rec.Body.String(), `"muted":true`) {
		t.Errorf("after muting: %s", rec.Body.String())
	}
	if rec := f.do(t, http.MethodGet, path, f.alice, nil); !strings.Contains(rec.Body.String(), `"muted":false`) {
		t.Errorf("bob's mute leaked to alice: %s", rec.Body.String())
	}
}

// The stream carries every change to a message in full, under its new
// revision; a stream resuming from a revision gets old messages changed
// since. Typing reaches the others, presence lists who has the chat open.
func TestChat_Integration_StreamCarriesChanges(t *testing.T) {
	f := newChatFixture(t)
	server := httptest.NewServer(f.router)
	t.Cleanup(server.Close)

	old := f.post(t, f.alice, "old message")
	latest := f.post(t, f.alice, "latest message")

	_, bobEvents := openChatStream(t, server, f.group, f.bob, "")
	edited := expectEntry(t, f.do(t, http.MethodPatch, f.messagePath(old.ID, ""), f.alice, map[string]string{"text": "old message, edited"}), http.StatusOK, "editing")
	if got := messageEvent(t, nextEvent(t, bobEvents)); got.ID != old.ID || got.Text != "old message, edited" || got.Revision != edited.Revision {
		t.Errorf("the stream carried %+v, want the edited message under its new revision", got)
	}

	expectEntry(t, f.do(t, http.MethodPut, f.messagePath(old.ID, "/reaction"), f.bob, map[string]string{"reaction": "clap"}), http.StatusOK, "reacting")
	reacted := messageEvent(t, nextEvent(t, bobEvents))
	_, resumed := openChatStream(t, server, f.group, f.bob, fmt.Sprintf("?since=%d", latest.Revision))
	if got := messageEvent(t, nextEvent(t, resumed)); got.ID != old.ID || got.Revision != reacted.Revision || len(got.Reactions) != 1 {
		t.Errorf("resuming from the latest message's revision replayed %+v, want the old message with its reaction", got)
	}

	_, aliceEvents := openChatStream(t, server, f.group, f.alice, "")
	presence := nextEventSkipping(t, bobEvents, "ping")
	for presence.event == "message" {
		presence = nextEventSkipping(t, bobEvents, "ping")
	}
	if presence.event != "presence" || !strings.Contains(presence.data, f.aliceID.String()) || !strings.Contains(presence.data, f.bobID.String()) {
		t.Errorf("after alice connected, bob got %+v, want a presence listing both", presence)
	}
	if rec := f.do(t, http.MethodPost, "/groups/"+f.group.String()+"/chat/typing", f.alice, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("typing: status %d", rec.Code)
	}
	if event := nextEvent(t, bobEvents); event.event != "typing" || !strings.Contains(event.data, f.aliceID.String()) {
		t.Errorf("bob got %+v, want alice typing", event)
	}
	select {
	case event := <-aliceEvents:
		if event.event == "typing" {
			t.Errorf("the typist received her own typing event")
		}
	default:
	}
}
