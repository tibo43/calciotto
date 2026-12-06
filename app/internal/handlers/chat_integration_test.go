package handlers_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"app/internal/handlers"
	"app/internal/models"
	"app/internal/services"
	"app/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

const testChatJWTSecret = "zzz-integration-test-chat-secret"

type chatFixture struct {
	tx         *gorm.DB
	router     *gin.Engine
	handler    *handlers.ChatHandler
	hub        *services.ChatHub
	membership *services.GroupMembershipService
	group      uuid.UUID
	otherGroup uuid.UUID
	aliceID    uuid.UUID // admin of the group
	bobID      uuid.UUID
	outsiderID uuid.UUID
	alice      string
	bob        string
	carol      string // member of the group, without the chat feature
	outsider   string // has the feature, member of otherGroup only
}

func newChatFixture(t *testing.T) *chatFixture {
	t.Helper()
	db := testutil.OpenDB(t)
	tx := testutil.BeginTx(t, db)

	playerService := services.NewPlayerService(tx)
	authService := services.NewAuthService(tx, testChatJWTSecret)
	groupService := services.NewGroupService(tx)
	membership := services.NewGroupMembershipService(tx)
	hub := services.NewChatHub()
	membership.MemberRemoved = hub.DisconnectMember
	handler := handlers.NewChatHandler(services.NewChatService(tx, hub))

	gin.SetMode(gin.TestMode)
	router := gin.New()
	auth := handlers.AuthMiddleware(authService)
	member := handlers.RequireGroupMembershipByPathParam(membership, "id")
	chat := handlers.RequireChatFeature(playerService)
	admin := handlers.RequireGroupAdminByPathParam(membership, "id")
	router.GET("/groups/:id/chat/messages", auth, member, chat, handler.History)
	router.POST("/groups/:id/chat/messages", auth, handlers.PlayerRateLimit(rate.Inf, 1), member, chat, handler.Post)
	router.PATCH("/groups/:id/chat/messages/:messageId", auth, member, chat, handler.Edit)
	router.DELETE("/groups/:id/chat/messages/:messageId", auth, member, chat, handler.Delete)
	router.PUT("/groups/:id/chat/messages/:messageId/reaction", auth, member, chat, handler.React)
	router.DELETE("/groups/:id/chat/messages/:messageId/reaction", auth, member, chat, handler.Unreact)
	router.POST("/groups/:id/chat/messages/:messageId/pin", auth, admin, chat, handler.Pin)
	router.DELETE("/groups/:id/chat/messages/:messageId/pin", auth, admin, chat, handler.Unpin)
	router.GET("/groups/:id/chat/pinned", auth, member, chat, handler.Pinned)
	router.GET("/groups/:id/chat/search", auth, member, chat, handler.Search)
	router.POST("/groups/:id/chat/typing", auth, member, chat, handler.Typing)
	router.GET("/groups/:id/chat/mute", auth, member, chat, handler.Mute)
	router.PUT("/groups/:id/chat/mute", auth, member, chat, handler.SetMute)
	router.GET("/groups/:id/chat/stream", auth, member, chat, handler.Stream)
	router.POST("/players/me/chat/unread", auth, chat, handler.Unread)

	group, err := groupService.CreateGroup("Zzz Integration Chat Group", services.DefaultTeamSpecs)
	if err != nil {
		t.Fatalf("failed to create group: %v", err)
	}
	other, err := groupService.CreateGroup("Zzz Integration Chat Other Group", services.DefaultTeamSpecs)
	if err != nil {
		t.Fatalf("failed to create the other group: %v", err)
	}

	f := &chatFixture{tx: tx, router: router, handler: handler, hub: hub, membership: membership, group: group.ID, otherGroup: other.ID}
	player := func(name string, groupID uuid.UUID, withChat bool) (uuid.UUID, string) {
		idStr, token := authenticatedRenamePlayer(t, playerService, authService, "Zzz Integration Chat "+name, "chat-"+strings.ToLower(name)+"@example.com")
		id := uuid.MustParse(idStr)
		role := models.RoleMember
		if name == "Alice" {
			role = models.RoleAdmin
		}
		if err := membership.AddPlayerToGroupWithRole(groupID, id, role); err != nil {
			t.Fatalf("failed to add %s to the group: %v", name, err)
		}
		if withChat {
			if err := tx.Create(&models.PlayerFeature{PlayerID: id, Feature: models.FeatureChat}).Error; err != nil {
				t.Fatalf("failed to enable the chat for %s: %v", name, err)
			}
		}
		return id, token
	}
	f.aliceID, f.alice = player("Alice", group.ID, true)
	f.bobID, f.bob = player("Bob", group.ID, true)
	_, f.carol = player("Carol", group.ID, false)
	f.outsiderID, f.outsider = player("Outsider", other.ID, true)
	return f
}

func (f *chatFixture) do(t *testing.T, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		encoded, _ := json.Marshal(body)
		reader = bytes.NewReader(encoded)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *chatFixture) post(t *testing.T, token, text string) models.ChatMessageEntry {
	t.Helper()
	rec := f.do(t, http.MethodPost, "/groups/"+f.group.String()+"/chat/messages", token, map[string]string{"text": text})
	if rec.Code != http.StatusCreated {
		t.Fatalf("posting %q: status %d, body %s", text, rec.Code, rec.Body.String())
	}
	var entry models.ChatMessageEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &entry); err != nil {
		t.Fatalf("decoding the posted message: %v", err)
	}
	return entry
}

type chatHistory struct {
	Messages []models.ChatMessageEntry `json:"messages"`
	HasMore  bool                      `json:"has_more"`
	HasNewer bool                      `json:"has_newer"`
}

func (f *chatFixture) history(t *testing.T, query string) chatHistory {
	t.Helper()
	rec := f.do(t, http.MethodGet, "/groups/"+f.group.String()+"/chat/messages"+query, f.bob, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("history%s: status %d, body %s", query, rec.Code, rec.Body.String())
	}
	var page chatHistory
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decoding the history: %v", err)
	}
	return page
}

// Only a member with the chat feature gets in, on every route; the message
// is validated and comes back with its author's name.
func TestChat_Integration_AccessAndPosting(t *testing.T) {
	f := newChatFixture(t)
	path := "/groups/" + f.group.String() + "/chat/messages"

	for name, token := range map[string]string{"a member without the feature": f.carol, "a non-member": f.outsider} {
		for _, route := range []struct{ method, path string }{{http.MethodGet, path}, {http.MethodPost, path}, {http.MethodGet, "/groups/" + f.group.String() + "/chat/stream"}} {
			if rec := f.do(t, route.method, route.path, token, map[string]string{"text": "hi"}); rec.Code != http.StatusForbidden {
				t.Errorf("%s on %s %s: status %d, want 403", name, route.method, route.path, rec.Code)
			}
		}
	}
	if rec := f.do(t, http.MethodGet, path, f.carol, nil); !strings.Contains(rec.Body.String(), `"code":"chat_not_enabled"`) {
		t.Errorf("without the feature: body %s, want the chat_not_enabled code", rec.Body.String())
	}

	if rec := f.do(t, http.MethodPost, path, f.alice, map[string]string{"text": "   "}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"chat_message_required"`) {
		t.Errorf("blank message: status %d, body %s", rec.Code, rec.Body.String())
	}
	long := strings.Repeat("é", services.ChatMaxMessageLength+1)
	if rec := f.do(t, http.MethodPost, path, f.alice, map[string]string{"text": long}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"params":{"max":1000}`) {
		t.Errorf("message one rune too long: status %d, body %s", rec.Code, rec.Body.String())
	}
	if rec := f.do(t, http.MethodPost, path, f.alice, map[string]string{"text": strings.Repeat("é", services.ChatMaxMessageLength)}); rec.Code != http.StatusCreated {
		t.Errorf("message at the limit (in runes, not bytes): status %d, body %s", rec.Code, rec.Body.String())
	}

	entry := f.post(t, f.alice, "  See you Sunday  ")
	if entry.Text != "See you Sunday" || entry.AuthorID != f.aliceID || entry.AuthorName != "Zzz Integration Chat Alice" || entry.ID == 0 {
		t.Errorf("posted message = %+v, want the trimmed text by alice", entry)
	}
}

// History pages backwards with ?before, oldest first within a page, and
// only ever shows the group's own messages.
func TestChat_Integration_HistoryPaging(t *testing.T) {
	f := newChatFixture(t)
	if err := f.tx.Create(&models.ChatMessage{GroupID: f.otherGroup, AuthorID: f.aliceID, Text: "other group"}).Error; err != nil {
		t.Fatal(err)
	}
	if page := f.history(t, ""); len(page.Messages) != 0 || page.HasMore {
		t.Fatalf("empty chat = %+v, want no message", page)
	}

	total := services.ChatPageSize + 3
	ids := make([]int64, 0, total)
	for i := 0; i < total; i++ {
		ids = append(ids, f.post(t, f.alice, fmt.Sprintf("message %d", i)).ID)
	}

	latest := f.history(t, "")
	if len(latest.Messages) != services.ChatPageSize || !latest.HasMore {
		t.Fatalf("latest page: %d messages, has_more %v, want %d and true", len(latest.Messages), latest.HasMore, services.ChatPageSize)
	}
	if latest.Messages[0].ID != ids[3] || latest.Messages[len(latest.Messages)-1].ID != ids[total-1] {
		t.Errorf("latest page spans %d..%d, want %d..%d", latest.Messages[0].ID, latest.Messages[len(latest.Messages)-1].ID, ids[3], ids[total-1])
	}

	older := f.history(t, fmt.Sprintf("?before=%d", latest.Messages[0].ID))
	if len(older.Messages) != 3 || older.HasMore || older.Messages[0].ID != ids[0] || older.Messages[2].Text != "message 2" {
		t.Errorf("older page = %+v, want the first three messages and nothing more", older)
	}

	if rec := f.do(t, http.MethodGet, "/groups/"+f.group.String()+"/chat/messages?before=abc", f.bob, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("?before=abc: status %d, want 400", rec.Code)
	}
}

type sseEvent struct {
	id, event, data string
}

// openChatStream connects to the stream over a real HTTP server (the
// recorder can't be read while the handler is still writing) and returns
// its events as they arrive. The stream reads the database only while
// connecting, so the test waits for the first event before using the
// transaction again.
func openChatStream(t *testing.T, server *httptest.Server, groupID uuid.UUID, token, query string) (*http.Response, <-chan sseEvent) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, server.URL+"/groups/"+groupID.String()+"/chat/stream"+query, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("opening the stream: %v", err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	if resp.StatusCode != http.StatusOK {
		return resp, nil
	}

	events := make(chan sseEvent, 64)
	go func() {
		defer close(events)
		scanner := bufio.NewScanner(resp.Body)
		var current sseEvent
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case line == "":
				if current != (sseEvent{}) {
					events <- current
				}
				current = sseEvent{}
			case strings.HasPrefix(line, "id: "):
				current.id = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "event: "):
				current.event = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				current.data = strings.TrimPrefix(line, "data: ")
			case strings.HasPrefix(line, "retry: "):
				current.event = "retry"
			case strings.HasPrefix(line, ":"):
				current.event = "ping"
			}
		}
	}()
	if first := nextEvent(t, events); first.event != "retry" {
		t.Fatalf("first event = %+v, want the retry hint", first)
	}
	if second := nextEventSkipping(t, events, "ping"); second.event != "presence" {
		t.Fatalf("second event = %+v, want the presence list", second)
	}
	return resp, events
}

// nextEvent returns the next event other than a ping or a presence update
// (presence changes whenever a test opens or closes another stream).
func nextEvent(t *testing.T, events <-chan sseEvent) sseEvent {
	t.Helper()
	return nextEventSkipping(t, events, "ping", "presence")
}

func nextEventSkipping(t *testing.T, events <-chan sseEvent, skip ...string) sseEvent {
	t.Helper()
	for {
		select {
		case event, ok := <-events:
			if !ok {
				return sseEvent{event: "closed"}
			}
			if !slices.Contains(skip, event.event) {
				return event
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no event within 5s")
		}
	}
}

func messageEvent(t *testing.T, event sseEvent) models.ChatMessageEntry {
	t.Helper()
	if event.event != "message" {
		t.Fatalf("event = %+v, want a message", event)
	}
	var entry models.ChatMessageEntry
	if err := json.Unmarshal([]byte(event.data), &entry); err != nil {
		t.Fatalf("decoding %q: %v", event.data, err)
	}
	if event.id != fmt.Sprint(entry.Revision) {
		t.Errorf("event id %q does not match message revision %d", event.id, entry.Revision)
	}
	return entry
}

// A posted message reaches every stream open on the group, the poster's
// own included, and none open on another group; a stream resuming with
// ?since first gets what it missed.
func TestChat_Integration_StreamDeliversAndResumes(t *testing.T) {
	f := newChatFixture(t)
	server := httptest.NewServer(f.router)
	// A cleanup rather than a defer: cleanups run last-in first-out, so every
	// stream's body (closed in openChatStream's own cleanup) is closed before
	// Close, which waits for open connections to finish.
	t.Cleanup(server.Close)

	_, aliceEvents := openChatStream(t, server, f.group, f.alice, "")
	_, bobEvents := openChatStream(t, server, f.group, f.bob, "")
	_, outsiderEvents := openChatStream(t, server, f.otherGroup, f.outsider, "")

	first := f.post(t, f.alice, "first")
	for name, events := range map[string]<-chan sseEvent{"alice": aliceEvents, "bob": bobEvents} {
		if got := messageEvent(t, nextEvent(t, events)); got.ID != first.ID || got.Text != "first" || got.AuthorName != "Zzz Integration Chat Alice" {
			t.Errorf("%s received %+v, want %+v", name, got, first)
		}
	}
	select {
	case event := <-outsiderEvents:
		if event.event != "ping" && event.event != "presence" {
			t.Errorf("a stream on another group received %+v", event)
		}
	case <-time.After(200 * time.Millisecond):
	}

	second := f.post(t, f.bob, "second")
	third := f.post(t, f.bob, "third")
	_, resumed := openChatStream(t, server, f.group, f.bob, fmt.Sprintf("?since=%d", first.Revision))
	for _, want := range []models.ChatMessageEntry{second, third} {
		if got := messageEvent(t, nextEvent(t, resumed)); got.ID != want.ID {
			t.Errorf("resumed stream replayed %d, want %d", got.ID, want.ID)
		}
	}
	fourth := f.post(t, f.alice, "fourth")
	if got := messageEvent(t, nextEvent(t, resumed)); got.ID != fourth.ID {
		t.Errorf("resumed stream then received %d, want the live %d", got.ID, fourth.ID)
	}
}

// Missing more than a catch-up replays sends a reset instead; a stream
// ends with a reconnect event when its lifetime is up, and right away when
// its player leaves the group, whose next connection is refused.
func TestChat_Integration_StreamResetReconnectAndLeave(t *testing.T) {
	f := newChatFixture(t)
	server := httptest.NewServer(f.router)
	// A cleanup rather than a defer: cleanups run last-in first-out, so every
	// stream's body (closed in openChatStream's own cleanup) is closed before
	// Close, which waits for open connections to finish.
	t.Cleanup(server.Close)

	first := f.post(t, f.alice, "first")
	for i := 0; i < services.ChatPageSize+1; i++ {
		f.post(t, f.alice, fmt.Sprintf("flood %d", i))
	}
	_, reset := openChatStream(t, server, f.group, f.bob, fmt.Sprintf("?since=%d", first.Revision))
	if event := nextEvent(t, reset); event.event != "reset" {
		t.Fatalf("after missing %d messages: event %+v, want reset", services.ChatPageSize+1, event)
	}
	live := f.post(t, f.alice, "after the reset")
	if got := messageEvent(t, nextEvent(t, reset)); got.ID != live.ID {
		t.Errorf("after the reset the stream received %d, want the live %d", got.ID, live.ID)
	}

	f.handler.StreamLifetime = 100 * time.Millisecond
	_, short := openChatStream(t, server, f.group, f.bob, "")
	if event := nextEvent(t, short); event.event != "reconnect" {
		t.Errorf("at the end of its lifetime: event %+v, want reconnect", event)
	}
	f.handler.StreamLifetime = time.Hour

	_, leaving := openChatStream(t, server, f.group, f.alice, "")
	if err := f.membership.LeaveGroup(f.group, f.aliceID); err != nil {
		t.Fatalf("alice leaving: %v", err)
	}
	if event := nextEvent(t, leaving); event.event != "closed" {
		t.Errorf("after leaving the group: event %+v, want the stream closed", event)
	}
	if resp, _ := openChatStream(t, server, f.group, f.alice, ""); resp.StatusCode != http.StatusForbidden {
		t.Errorf("reconnecting after leaving: status %d, want 403", resp.StatusCode)
	}
	deadline := time.Now().Add(2 * time.Second)
	for total, _ := f.hub.Open(f.group); total != 1; total, _ = f.hub.Open(f.group) {
		if time.Now().After(deadline) {
			t.Fatalf("%d streams still registered, want only the reset one", total)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The production server cuts any response after WriteTimeout (main.go), and
// has a ReadTimeout too; the stream must outlive both.
func TestChat_Integration_StreamOutlivesServerTimeouts(t *testing.T) {
	f := newChatFixture(t)
	f.handler.PingInterval = 200 * time.Millisecond
	server := httptest.NewUnstartedServer(f.router)
	server.Config.WriteTimeout = time.Second
	server.Config.ReadTimeout = time.Second
	server.Start()
	t.Cleanup(server.Close)

	_, events := openChatStream(t, server, f.group, f.bob, "")
	time.Sleep(2500 * time.Millisecond)
	posted := f.post(t, f.alice, "still there?")
	if got := messageEvent(t, nextEvent(t, events)); got.ID != posted.ID {
		t.Errorf("after both timeouts elapsed the stream received %d, want %d", got.ID, posted.ID)
	}
}
