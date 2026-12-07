package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"app/internal/models"
	"app/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

// ChatHandler serves a group's chat: history, posting, editing, deleting,
// reactions, pins, search, typing, mute, and the Server-Sent Events stream
// that delivers it all live. Every route is /groups/:id/chat/*, behind
// authRequired, requireGroupMemberByPathID and RequireChatFeature (pinning
// also behind the group admin check), so the group always comes from the
// path and is checked against the caller.
type ChatHandler struct {
	Service *services.ChatService

	// StreamLifetime is how long one stream stays open before the server
	// ends it with a "reconnect" event. Authentication and membership are
	// only checked when a stream opens, so this bounds how long a revoked
	// session (logout, password reset, deleted account) keeps receiving.
	// Leaving or being removed from the group is immediate instead (see
	// ChatHub.DisconnectMember).
	StreamLifetime time.Duration
	// PingInterval is how often an idle stream sends a comment line, so
	// proxies don't close it as idle.
	PingInterval time.Duration
}

func NewChatHandler(service *services.ChatService) *ChatHandler {
	return &ChatHandler{Service: service, StreamLifetime: 15 * time.Minute, PingInterval: 20 * time.Second}
}

type chatHistoryResponse struct {
	Messages []models.ChatMessageEntry `json:"messages"`
	HasMore  bool                      `json:"has_more"`
	HasNewer bool                      `json:"has_newer"`
}

// History answers GET /groups/:id/chat/messages with one page of messages,
// oldest first, taking at most one of three cursors:
//
//	(none)        the latest ChatPageSize messages; has_newer is false
//	?before=<id>  the page above a message, to scroll further back
//	?after=<id>   the page below a message, to scroll back down after a jump
//	?around=<id>  a page centred on a message, to jump to it (search
//	              result, quoted original, pinned message); 404 when it is
//	              not in this group's chat
//
// has_more says older messages remain above the page, has_newer that newer
// ones remain below it (a client that jumped away from the latest messages
// keeps ignoring the stream's new messages until it has scrolled back down).
func (h *ChatHandler) History(c *gin.Context) {
	groupID, ok := chatGroupID(c)
	if !ok {
		return
	}
	before, ok := chatCursor(c, "before")
	if !ok {
		return
	}
	after, ok := chatCursor(c, "after")
	if !ok {
		return
	}
	around, ok := chatCursor(c, "around")
	if !ok {
		return
	}
	set := 0
	for _, cursor := range []int64{before, after, around} {
		if cursor > 0 {
			set++
		}
	}
	if set > 1 {
		c.JSON(http.StatusBadRequest, messageBody("use at most one of before, after and around"))
		return
	}
	var response chatHistoryResponse
	var err error
	switch {
	case after > 0:
		response.Messages, response.HasNewer, err = h.Service.Newer(groupID, after, services.ChatPageSize)
		response.HasMore = true
	case around > 0:
		response.Messages, response.HasMore, response.HasNewer, err = h.Service.Around(groupID, around, services.ChatPageSize)
	default:
		response.Messages, response.HasMore, err = h.Service.History(groupID, before, services.ChatPageSize)
	}
	if err != nil {
		h.respondError(c, err)
		return
	}
	if response.Messages == nil {
		response.Messages = []models.ChatMessageEntry{}
	}
	c.JSON(http.StatusOK, response)
}

type chatPostRequest struct {
	Text      string      `json:"text"`
	ReplyToID int64       `json:"reply_to_id"`
	Mentions  []uuid.UUID `json:"mentions"`
	// Gif makes the message a GIF picked from GIPHY; text must then be empty.
	Gif *models.ChatGif `json:"gif"`
}

// Post answers POST /groups/:id/chat/messages with
// {"text": "...", "reply_to_id": 12, "mentions": ["<player id>", ...]}
// (reply_to_id and mentions optional): the stored message, which every open
// stream on the group (the poster's own included) also receives.
func (h *ChatHandler) Post(c *gin.Context) {
	groupID, playerID, ok := chatCaller(c)
	if !ok {
		return
	}
	var req chatPostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid request body"))
		return
	}
	entry, err := h.Service.Post(groupID, playerID, services.ChatPostInput{Text: req.Text, ReplyToID: req.ReplyToID, Mentions: req.Mentions, Gif: req.Gif})
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, entry)
}

type chatEditRequest struct {
	Text     string      `json:"text"`
	Mentions []uuid.UUID `json:"mentions"`
}

// Edit answers PATCH /groups/:id/chat/messages/:messageId with
// {"text": "...", "mentions": [...]}: the caller's own message, edited.
// 403 for someone else's message, 409 for a deleted one.
func (h *ChatHandler) Edit(c *gin.Context) {
	groupID, playerID, messageID, ok := chatMessageTarget(c)
	if !ok {
		return
	}
	var req chatEditRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid request body"))
		return
	}
	entry, err := h.Service.Edit(groupID, playerID, messageID, services.ChatEditInput{Text: req.Text, Mentions: req.Mentions})
	h.respondEntry(c, entry, err)
}

// Delete answers DELETE /groups/:id/chat/messages/:messageId: the message,
// now a "deleted" placeholder. The author or an admin of the group only.
func (h *ChatHandler) Delete(c *gin.Context) {
	groupID, playerID, messageID, ok := chatMessageTarget(c)
	if !ok {
		return
	}
	entry, err := h.Service.Delete(groupID, playerID, messageID)
	h.respondEntry(c, entry, err)
}

type chatReactRequest struct {
	Reaction string `json:"reaction"`
}

// React answers PUT /groups/:id/chat/messages/:messageId/reaction with
// {"reaction": "like"}: the caller's reaction, replacing any they had.
// Unreact answers DELETE on the same path. Both return the message.
func (h *ChatHandler) React(c *gin.Context) {
	groupID, playerID, messageID, ok := chatMessageTarget(c)
	if !ok {
		return
	}
	var req chatReactRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid request body"))
		return
	}
	entry, err := h.Service.React(groupID, playerID, messageID, req.Reaction)
	h.respondEntry(c, entry, err)
}

func (h *ChatHandler) Unreact(c *gin.Context) {
	groupID, playerID, messageID, ok := chatMessageTarget(c)
	if !ok {
		return
	}
	entry, err := h.Service.Unreact(groupID, playerID, messageID)
	h.respondEntry(c, entry, err)
}

// Pin answers POST /groups/:id/chat/messages/:messageId/pin and Unpin
// DELETE on the same path, admin-only (the route checks it): the message.
func (h *ChatHandler) Pin(c *gin.Context)   { h.setPinned(c, true) }
func (h *ChatHandler) Unpin(c *gin.Context) { h.setPinned(c, false) }

func (h *ChatHandler) setPinned(c *gin.Context, pinned bool) {
	groupID, playerID, messageID, ok := chatMessageTarget(c)
	if !ok {
		return
	}
	entry, err := h.Service.SetPinned(groupID, playerID, messageID, pinned)
	h.respondEntry(c, entry, err)
}

// Pinned answers GET /groups/:id/chat/pinned: {"messages": [...]}, the most
// recently pinned first.
func (h *ChatHandler) Pinned(c *gin.Context) {
	groupID, ok := chatGroupID(c)
	if !ok {
		return
	}
	entries, err := h.Service.Pinned(groupID)
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"messages": entries})
}

// Search answers GET /groups/:id/chat/search?q=<text>: {"messages": [...]},
// the matching messages, newest first, at most services.ChatSearchLimit.
func (h *ChatHandler) Search(c *gin.Context) {
	groupID, ok := chatGroupID(c)
	if !ok {
		return
	}
	entries, err := h.Service.Search(groupID, c.Query("q"))
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"messages": entries})
}

// Typing answers POST /groups/:id/chat/typing with 204, telling the others
// with the chat open that the caller is typing. A client sends it at most
// every few seconds while the player types, and shows someone as typing for
// a few seconds after their last one.
func (h *ChatHandler) Typing(c *gin.Context) {
	groupID, playerID, ok := chatCaller(c)
	if !ok {
		return
	}
	h.Service.Typing(groupID, playerID)
	c.Status(http.StatusNoContent)
}

type chatMuteBody struct {
	Muted *bool `json:"muted"`
}

// Mute answers GET /groups/:id/chat/mute with {"muted": bool}, and PUT on
// the same path with {"muted": bool} sets it and answers the same.
func (h *ChatHandler) Mute(c *gin.Context) {
	groupID, playerID, ok := chatCaller(c)
	if !ok {
		return
	}
	muted, err := h.Service.IsMuted(groupID, playerID)
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"muted": muted})
}

func (h *ChatHandler) SetMute(c *gin.Context) {
	groupID, playerID, ok := chatCaller(c)
	if !ok {
		return
	}
	var req chatMuteBody
	if err := c.ShouldBindJSON(&req); err != nil || req.Muted == nil {
		c.JSON(http.StatusBadRequest, messageBody("muted (true or false) is required"))
		return
	}
	if err := h.Service.SetMuted(groupID, playerID, *req.Muted); err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"muted": *req.Muted})
}

// chatUnreadMaxMarkers bounds the body of POST /players/me/chat/unread: a
// player has a handful of groups, never hundreds.
const chatUnreadMaxMarkers = 200

type chatUnreadRequest struct {
	Markers map[string]int64 `json:"markers"`
}

// Unread answers POST /players/me/chat/unread. The body carries the last
// message id the device has seen in each group ({"markers": {"<group id>":
// 123}}); the answer is {"groups": {"<group id>": {count, capped,
// latest_id}}} for every group the caller belongs to (see
// ChatService.UnreadCounts). A POST because the markers are the device's,
// sent each time, rather than state the server keeps.
func (h *ChatHandler) Unread(c *gin.Context) {
	playerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}
	var req chatUnreadRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Markers) > chatUnreadMaxMarkers {
		c.JSON(http.StatusBadRequest, messageBody("invalid unread markers"))
		return
	}
	markers := make(map[uuid.UUID]int64, len(req.Markers))
	for raw, marker := range req.Markers {
		groupID, err := uuid.Parse(raw)
		if err != nil || marker < 0 {
			c.JSON(http.StatusBadRequest, messageBody("invalid unread markers"))
			return
		}
		markers[groupID] = marker
	}
	counts, err := h.Service.UnreadCounts(playerID, markers)
	if err != nil {
		h.respondError(c, err)
		return
	}
	groups := make(map[string]services.ChatUnread, len(counts))
	for groupID, unread := range counts {
		groups[groupID.String()] = unread
	}
	c.JSON(http.StatusOK, gin.H{"groups": groups})
}

// respondError maps the chat service's errors to a status. Anything
// unexpected (a lost database) is a 500.
func (h *ChatHandler) respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrChatMessageRequired), errors.Is(err, services.ErrChatMessageTooLong),
		errors.Is(err, services.ErrChatTooManyMentions), errors.Is(err, services.ErrChatReplyNotFound),
		errors.Is(err, services.ErrChatUnknownReaction), errors.Is(err, services.ErrChatSearchTooShort),
		errors.Is(err, services.ErrChatSearchTooLong), errors.Is(err, services.ErrChatInvalidGif),
		errors.Is(err, services.ErrChatGifWithText):
		c.JSON(http.StatusBadRequest, errorBody(err))
	case errors.Is(err, services.ErrChatMessageNotFound):
		c.JSON(http.StatusNotFound, errorBody(err))
	case errors.Is(err, services.ErrChatNotAuthor), errors.Is(err, services.ErrChatDeleteNotAllowed):
		c.JSON(http.StatusForbidden, errorBody(err))
	case errors.Is(err, services.ErrChatMessageDeleted), errors.Is(err, services.ErrChatGifNotEditable):
		c.JSON(http.StatusConflict, errorBody(err))
	default:
		c.JSON(http.StatusInternalServerError, messageBody("the chat request failed"))
	}
}

func (h *ChatHandler) respondEntry(c *gin.Context, entry models.ChatMessageEntry, err error) {
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, entry)
}

// Stream answers GET /groups/:id/chat/stream with a text/event-stream:
//
//	event: message    data: a ChatMessageEntry, id: its revision. Sent when
//	                  a message is posted and again, in full, every time it
//	                  changes (edit, delete, pin, reaction): replace the one
//	                  held if this revision is higher. A changed message
//	                  older than everything loaded can be ignored.
//	event: typing     data: {"player_id": "..."}  someone else is typing
//	event: presence   data: {"online": [ids]}  who has the chat open, sent
//	                  on connect and whenever it changes
//	event: reset      data: {}  more changed than a catch-up replays;
//	                            reload the history, then reconnect with the
//	                            highest revision it holds
//	event: reconnect  data: {}  StreamLifetime elapsed; reconnect with since
//	: ping                      keeps the connection alive, ignore
//
// A client opens it with ?since=<the highest revision it holds> (or the
// Last-Event-ID header, which an EventSource sends by itself) and first gets
// every message that changed after it. Without it the stream only carries
// what happens from now on. The stream also ends, with no event, when the
// player leaves the group or falls too far behind; the client then simply
// reconnects with since (and gets 403 if no longer a member).
func (h *ChatHandler) Stream(c *gin.Context) {
	groupID, playerID, ok := chatCaller(c)
	if !ok {
		return
	}
	since, ok := chatResumeCursor(c)
	if !ok {
		return
	}

	// Subscribe before reading what was missed, so nothing written in
	// between falls through the gap; the overlap is skipped below by
	// revision.
	sub, err := h.Service.Hub.Subscribe(groupID, playerID)
	if errors.Is(err, services.ErrChatTooManyStreams) {
		c.JSON(http.StatusTooManyRequests, errorBody(err))
		return
	}
	defer h.Service.Hub.Unsubscribe(sub)

	var missed []models.ChatMessageEntry
	var tooManyMissed bool
	if since > 0 {
		missed, tooManyMissed, err = h.Service.Changes(groupID, since, services.ChatPageSize)
		if err != nil {
			c.JSON(http.StatusInternalServerError, messageBody("could not load the chat"))
			return
		}
	}

	// The server's WriteTimeout (main.go) would cut the stream after 35s.
	// Each write sets a fresh deadline instead, so a stream lives as long as
	// it keeps writing (a ping at least every PingInterval) and a dead
	// client still fails its next write in bounded time.
	rc := http.NewResponseController(c.Writer)
	header := c.Writer.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache, no-transform")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	write := func(chunk string) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(h.PingInterval + 10*time.Second))
		if _, err := c.Writer.WriteString(chunk); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

	if !write("retry: 3000\n\n") {
		return
	}
	if !write(chatPresenceEvent(h.Service.Hub.Online(groupID))) {
		return
	}
	lastSent := since
	if tooManyMissed {
		if !write("event: reset\ndata: {}\n\n") {
			return
		}
		// The client reloads the history; from here on, only new changes.
		missed, lastSent = nil, 0
	}
	for _, entry := range missed {
		if !write(chatMessageEvent(entry)) {
			return
		}
		lastSent = entry.Revision
	}

	lifetime := time.NewTimer(h.StreamLifetime)
	defer lifetime.Stop()
	ping := time.NewTicker(h.PingInterval)
	defer ping.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-sub.Done():
			return
		case <-lifetime.C:
			write("event: reconnect\ndata: {}\n\n")
			return
		case <-ping.C:
			if !write(": ping\n\n") {
				return
			}
		case event := <-sub.C:
			var chunk string
			switch event.Kind {
			case services.ChatEventMessage:
				if event.Message.Revision <= lastSent {
					continue
				}
				chunk = chatMessageEvent(event.Message)
				lastSent = event.Message.Revision
			case services.ChatEventTyping:
				data, _ := json.Marshal(gin.H{"player_id": event.PlayerID})
				chunk = fmt.Sprintf("event: typing\ndata: %s\n\n", data)
			case services.ChatEventPresence:
				chunk = chatPresenceEvent(event.Online)
			default:
				continue
			}
			if !write(chunk) {
				return
			}
		}
	}
}

func chatMessageEvent(entry models.ChatMessageEntry) string {
	data, _ := json.Marshal(entry)
	return fmt.Sprintf("id: %d\nevent: message\ndata: %s\n\n", entry.Revision, data)
}

func chatPresenceEvent(online []uuid.UUID) string {
	if online == nil {
		online = []uuid.UUID{}
	}
	data, _ := json.Marshal(gin.H{"online": online})
	return fmt.Sprintf("event: presence\ndata: %s\n\n", data)
}

// chatCaller reads the group from the path and the player from the token.
func chatCaller(c *gin.Context) (uuid.UUID, uuid.UUID, bool) {
	groupID, ok := chatGroupID(c)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	playerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return uuid.Nil, uuid.Nil, false
	}
	return groupID, playerID, true
}

// chatMessageTarget is chatCaller plus the :messageId path parameter.
func chatMessageTarget(c *gin.Context) (uuid.UUID, uuid.UUID, int64, bool) {
	groupID, playerID, ok := chatCaller(c)
	if !ok {
		return uuid.Nil, uuid.Nil, 0, false
	}
	messageID, err := strconv.ParseInt(c.Param("messageId"), 10, 64)
	if err != nil || messageID <= 0 {
		c.JSON(http.StatusBadRequest, messageBody("invalid message id"))
		return uuid.Nil, uuid.Nil, 0, false
	}
	return groupID, playerID, messageID, true
}

func chatGroupID(c *gin.Context) (uuid.UUID, bool) {
	groupID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid group id"))
		return uuid.Nil, false
	}
	return groupID, true
}

// chatCursor reads an optional message id from the query string: 0 when
// absent, 400 when not a positive integer.
func chatCursor(c *gin.Context, name string) (int64, bool) {
	return parseChatCursor(c, c.Query(name))
}

// chatResumeCursor is the stream's ?since (a revision), falling back to
// the standard Last-Event-ID header a native EventSource sends when it
// reconnects (each message event's id is its revision).
func chatResumeCursor(c *gin.Context) (int64, bool) {
	raw := c.Query("since")
	if raw == "" {
		raw = c.GetHeader("Last-Event-ID")
	}
	return parseChatCursor(c, raw)
}

func parseChatCursor(c *gin.Context, raw string) (int64, bool) {
	if raw == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, messageBody("invalid message cursor"))
		return 0, false
	}
	return id, true
}

// RequireChatFeature answers 403 unless the caller has the chat feature
// (models.FeatureChat: launched, or switched on by a player_features row).
// Wired after authRequired.
func RequireChatFeature(players *services.PlayerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		playerID, ok := playerIDFromContext(c)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, messageBody("missing authentication"))
			return
		}
		enabled, err := players.HasFeature(playerID, models.FeatureChat)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, errorBody(err))
			return
		}
		if !enabled {
			c.AbortWithStatusJSON(http.StatusForbidden, messageBody("the chat is not enabled for this account"))
			return
		}
		c.Next()
	}
}

// PlayerRateLimit is RateLimit keyed on the authenticated player rather than
// the client IP, for a write a signed-in player can repeat (posting in the
// chat). Wired after authRequired.
func PlayerRateLimit(r rate.Limit, burst int) gin.HandlerFunc {
	limiter := newIPRateLimiter(r, burst)
	return func(c *gin.Context) {
		playerID, ok := playerIDFromContext(c)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, messageBody("missing authentication"))
			return
		}
		if !limiter.allow(playerID.String()) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, messageBody("too many requests, please try again later"))
			return
		}
		c.Next()
	}
}
