package handlers_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"app/internal/models"
)

// A GIF is a message of its own: the GIPHY id and size come back as sent
// (the title trimmed), with no text; a bad id or size, or text alongside
// it, is refused. A reply to it says the original is a GIF; it cannot be
// edited, and deleting it clears it.
func TestChat_Integration_Gif(t *testing.T) {
	f := newChatFixture(t)
	path := "/groups/" + f.group.String() + "/chat/messages"
	gif := map[string]any{"id": "3o7aD2saalBwwftBIY", "width": 200, "height": 150, "title": "  Celebration GIF  "}

	rec := f.do(t, http.MethodPost, path, f.alice, map[string]any{"text": "", "gif": gif})
	if rec.Code != http.StatusCreated {
		t.Fatalf("posting a GIF: status %d, body %s", rec.Code, rec.Body.String())
	}
	var entry models.ChatMessageEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &entry); err != nil {
		t.Fatalf("decoding the GIF message: %v", err)
	}
	want := models.ChatGif{ID: "3o7aD2saalBwwftBIY", Width: 200, Height: 150, Title: "Celebration GIF"}
	if entry.Gif == nil || *entry.Gif != want || entry.Text != "" {
		t.Fatalf("GIF message = %+v (gif %+v), want %+v and no text", entry, entry.Gif, want)
	}
	if page := f.history(t, ""); len(page.Messages) != 1 || page.Messages[0].Gif == nil || *page.Messages[0].Gif != want {
		t.Errorf("history = %+v, want the GIF read back", page.Messages)
	}
	if plain := f.post(t, f.bob, "nice"); plain.Gif != nil || strings.Contains(f.do(t, http.MethodGet, path, f.bob, nil).Body.String(), `"gif":null`) {
		t.Errorf("a text message carries gif %+v, want none (and no null in the JSON)", plain.Gif)
	}

	for name, body := range map[string]map[string]any{
		"an id with a slash": {"gif": map[string]any{"id": "../x", "width": 200, "height": 150}},
		"an empty id":        {"gif": map[string]any{"id": "", "width": 200, "height": 150}},
		"a zero width":       {"gif": map[string]any{"id": "abc", "width": 0, "height": 150}},
		"a huge height":      {"gif": map[string]any{"id": "abc", "width": 200, "height": 5000}},
	} {
		if rec := f.do(t, http.MethodPost, path, f.alice, body); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"chat_invalid_gif"`) {
			t.Errorf("%s: status %d, body %s, want 400 chat_invalid_gif", name, rec.Code, rec.Body.String())
		}
	}
	if rec := f.do(t, http.MethodPost, path, f.alice, map[string]any{"text": "look", "gif": gif}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"chat_gif_with_text"`) {
		t.Errorf("a GIF with text: status %d, body %s, want 400 chat_gif_with_text", rec.Code, rec.Body.String())
	}

	rec = f.do(t, http.MethodPost, path, f.bob, map[string]any{"text": "ha", "reply_to_id": entry.ID})
	var reply models.ChatMessageEntry
	_ = json.Unmarshal(rec.Body.Bytes(), &reply)
	if reply.ReplyTo == nil || !reply.ReplyTo.Gif || reply.ReplyTo.Text != "" {
		t.Errorf("reply to a GIF quotes %+v, want gif true and no text", reply.ReplyTo)
	}

	messagePath := path + "/" + strconv.FormatInt(entry.ID, 10)
	if rec := f.do(t, http.MethodPatch, messagePath, f.alice, map[string]any{"text": "edited"}); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"chat_gif_not_editable"`) {
		t.Errorf("editing a GIF: status %d, body %s, want 409 chat_gif_not_editable", rec.Code, rec.Body.String())
	}
	rec = f.do(t, http.MethodDelete, messagePath, f.alice, nil)
	var deleted models.ChatMessageEntry
	_ = json.Unmarshal(rec.Body.Bytes(), &deleted)
	if rec.Code != http.StatusOK || deleted.DeletedAt == nil || deleted.Gif != nil {
		t.Errorf("deleting a GIF: status %d, entry %+v, want deleted with no GIF left", rec.Code, deleted)
	}
}
