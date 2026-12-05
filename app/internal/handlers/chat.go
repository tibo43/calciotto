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

// ChatHandler serves a group's chat: a page of history, posting a message,
// and the Server-Sent Events stream that delivers new messages live. All
// three routes are /groups/:id/chat/*, behind authRequired,
// requireGroupMemberByPathID and RequireFeature(chat), so the group always
// comes from the path and is checked against the caller.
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
}

// History answers GET /groups/:id/chat/messages?before=<id>: the latest
// ChatPageSize messages, or the ones before a message id to page further
// back, oldest first, plus whether older ones remain.
func (h *ChatHandler) History(c *gin.Context) {
	groupID, ok := chatGroupID(c)
	if !ok {
		return
	}
	before, ok := chatCursor(c, "before")
	if !ok {
		return
	}
	messages, hasMore, err := h.Service.History(groupID, before, services.ChatPageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, messageBody("could not load the chat"))
		return
	}
	if messages == nil {
		messages = []models.ChatMessageEntry{}
	}
	c.JSON(http.StatusOK, chatHistoryResponse{Messages: messages, HasMore: hasMore})
}

type chatPostRequest struct {
	Text string `json:"text"`
}

// Post answers POST /groups/:id/chat/messages with {"text": "..."}: the
// stored message, which every open stream on the group (the poster's own
// included) also receives.
func (h *ChatHandler) Post(c *gin.Context) {
	groupID, ok := chatGroupID(c)
	if !ok {
		return
	}
	playerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}
	var req chatPostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid request body"))
		return
	}
	entry, err := h.Service.Post(groupID, playerID, req.Text)
	switch {
	case errors.Is(err, services.ErrChatMessageRequired), errors.Is(err, services.ErrChatMessageTooLong):
		c.JSON(http.StatusBadRequest, errorBody(err))
	case err != nil:
		c.JSON(http.StatusInternalServerError, messageBody("could not send the message"))
	default:
		c.JSON(http.StatusCreated, entry)
	}
}

// Stream answers GET /groups/:id/chat/stream with a text/event-stream:
//
//	event: message   data: a ChatMessageEntry, id: its id
//	event: reset     data: {}  more was missed than a catch-up replays;
//	                           reload the history, then reconnect without after
//	event: reconnect data: {}  StreamLifetime elapsed; reconnect with after
//	: ping                     keeps the connection alive, ignore
//
// A reconnecting client passes the last id it received as ?after=<id> (or
// the Last-Event-ID header) and first gets every message it missed. Without
// it the stream only carries messages posted from now on: the client loads
// the history separately. The stream also ends, with no event, when the
// player leaves the group or falls too far behind; the client then simply
// reconnects with after (and gets 403 if no longer a member).
func (h *ChatHandler) Stream(c *gin.Context) {
	groupID, ok := chatGroupID(c)
	if !ok {
		return
	}
	playerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}
	after, ok := chatResumeCursor(c)
	if !ok {
		return
	}

	// Subscribe before reading what was missed, so nothing posted in between
	// falls through the gap; the overlap is skipped below by id.
	sub, err := h.Service.Hub.Subscribe(groupID, playerID)
	if errors.Is(err, services.ErrChatTooManyStreams) {
		c.JSON(http.StatusTooManyRequests, errorBody(err))
		return
	}
	defer h.Service.Hub.Unsubscribe(sub)

	var missed []models.ChatMessageEntry
	var tooManyMissed bool
	if after > 0 {
		missed, tooManyMissed, err = h.Service.After(groupID, after, services.ChatPageSize)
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
	lastSent := after
	if tooManyMissed {
		if !write("event: reset\ndata: {}\n\n") {
			return
		}
		// The client reloads the history; from here on, only new messages.
		missed, lastSent = nil, 0
	}
	for _, entry := range missed {
		if !write(chatMessageEvent(entry)) {
			return
		}
		lastSent = entry.ID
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
		case entry := <-sub.C:
			if entry.ID <= lastSent {
				continue
			}
			if !write(chatMessageEvent(entry)) {
				return
			}
			lastSent = entry.ID
		}
	}
}

func chatMessageEvent(entry models.ChatMessageEntry) string {
	data, _ := json.Marshal(entry)
	return fmt.Sprintf("id: %d\nevent: message\ndata: %s\n\n", entry.ID, data)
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

// chatResumeCursor is the stream's ?after, falling back to the standard
// Last-Event-ID header a native EventSource sends when it reconnects.
func chatResumeCursor(c *gin.Context) (int64, bool) {
	raw := c.Query("after")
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
