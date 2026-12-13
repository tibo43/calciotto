package services

import (
	"slices"
	"sync"

	"app/internal/models"

	"github.com/google/uuid"
)

// ChatHub fans chat events out to the streams open on each group, in
// memory. It holds no history: a stream that falls behind is closed, and
// the client catches up from the database when it reconnects
// (ChatService.Changes).
//
// Three kinds of event go through it. A message event carries a message in
// full each time it is posted or changes (edit, delete, pin, reaction); the
// other two are ephemeral and never touch the database: who is typing, and
// who has the chat open (presence), derived from the open streams
// themselves.
type ChatHub struct {
	mu           sync.Mutex
	groups       map[uuid.UUID]map[*ChatSubscriber]struct{}
	perPlayer    map[uuid.UUID]int
	total        int
	MaxPerPlayer int
	MaxTotal     int
}

const (
	ChatEventMessage  = "message"
	ChatEventTyping   = "typing"
	ChatEventPresence = "presence"
)

// ChatEvent is one event for a stream. Message is set on a message event,
// PlayerID on a typing event (who is typing) and Online on a presence event
// (every player with the chat open on the group, the recipient included).
type ChatEvent struct {
	Kind     string
	Message  models.ChatMessageEntry
	PlayerID uuid.UUID
	Online   []uuid.UUID
}

// chatSubscriberBuffer is how many events a stream may lag behind before
// the hub drops it rather than block every other member's delivery.
const chatSubscriberBuffer = 32

func NewChatHub() *ChatHub {
	return &ChatHub{
		groups:       make(map[uuid.UUID]map[*ChatSubscriber]struct{}),
		perPlayer:    make(map[uuid.UUID]int),
		MaxPerPlayer: 5,
		MaxTotal:     500,
	}
}

// ChatSubscriber is one open stream. Events arrive on C; Done is closed
// when the hub drops the stream (it fell behind, or the player left the
// group), after which nothing more is sent on C.
type ChatSubscriber struct {
	GroupID  uuid.UUID
	PlayerID uuid.UUID
	C        chan ChatEvent
	done     chan struct{}
	once     sync.Once
}

func (sub *ChatSubscriber) Done() <-chan struct{} { return sub.done }

func (sub *ChatSubscriber) stop() { sub.once.Do(func() { close(sub.done) }) }

func (sub *ChatSubscriber) stopped() bool {
	select {
	case <-sub.done:
		return true
	default:
		return false
	}
}

// Subscribe opens a stream on groupID for playerID, refused with
// ErrChatTooManyStreams past MaxPerPlayer streams for that player or
// MaxTotal overall. The caller must Unsubscribe when the stream ends. The
// player's first stream on the group tells everyone there (themselves
// included) the new presence list.
func (h *ChatHub) Subscribe(groupID, playerID uuid.UUID) (*ChatSubscriber, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.perPlayer[playerID] >= h.MaxPerPlayer || h.total >= h.MaxTotal {
		return nil, ErrChatTooManyStreams
	}
	wasOnline := h.onlineLocked(groupID, playerID)
	sub := &ChatSubscriber{
		GroupID:  groupID,
		PlayerID: playerID,
		C:        make(chan ChatEvent, chatSubscriberBuffer),
		done:     make(chan struct{}),
	}
	if h.groups[groupID] == nil {
		h.groups[groupID] = make(map[*ChatSubscriber]struct{})
	}
	h.groups[groupID][sub] = struct{}{}
	h.perPlayer[playerID]++
	h.total++
	if !wasOnline {
		h.publishPresenceLocked(groupID)
	}
	return sub, nil
}

// Unsubscribe releases a stream. Calling it twice is harmless. When it was
// the player's last stream on the group, the others get the new presence
// list.
func (h *ChatHub) Unsubscribe(sub *ChatSubscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	sub.stop()
	subs, ok := h.groups[sub.GroupID]
	if !ok {
		return
	}
	if _, ok := subs[sub]; !ok {
		return
	}
	delete(subs, sub)
	if len(subs) == 0 {
		delete(h.groups, sub.GroupID)
	}
	if h.perPlayer[sub.PlayerID]--; h.perPlayer[sub.PlayerID] <= 0 {
		delete(h.perPlayer, sub.PlayerID)
	}
	h.total--
	if !h.onlineLocked(sub.GroupID, sub.PlayerID) {
		h.publishPresenceLocked(sub.GroupID)
	}
}

// PublishMessage hands a message, new or changed, to every stream open on
// groupID.
func (h *ChatHub) PublishMessage(groupID uuid.UUID, entry models.ChatMessageEntry) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.publishLocked(groupID, ChatEvent{Kind: ChatEventMessage, Message: entry}, uuid.Nil)
}

// PublishTyping tells every stream open on groupID, except the typist's
// own, that playerID is typing.
func (h *ChatHub) PublishTyping(groupID, playerID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.publishLocked(groupID, ChatEvent{Kind: ChatEventTyping, PlayerID: playerID}, playerID)
}

// publishLocked hands event to every stream open on groupID (except
// skipPlayer's) without ever blocking: a stream whose buffer is full is
// dropped, and its client catches up from the database when it reconnects.
func (h *ChatHub) publishLocked(groupID uuid.UUID, event ChatEvent, skipPlayer uuid.UUID) {
	for sub := range h.groups[groupID] {
		if skipPlayer != uuid.Nil && sub.PlayerID == skipPlayer {
			continue
		}
		select {
		case <-sub.done:
		case sub.C <- event:
		default:
			sub.stop()
		}
	}
}

func (h *ChatHub) publishPresenceLocked(groupID uuid.UUID) {
	h.publishLocked(groupID, ChatEvent{Kind: ChatEventPresence, Online: h.onlineListLocked(groupID)}, uuid.Nil)
}

func (h *ChatHub) onlineLocked(groupID, playerID uuid.UUID) bool {
	for sub := range h.groups[groupID] {
		if sub.PlayerID == playerID && !sub.stopped() {
			return true
		}
	}
	return false
}

func (h *ChatHub) onlineListLocked(groupID uuid.UUID) []uuid.UUID {
	online := []uuid.UUID{}
	for sub := range h.groups[groupID] {
		if !sub.stopped() && !slices.Contains(online, sub.PlayerID) {
			online = append(online, sub.PlayerID)
		}
	}
	slices.SortFunc(online, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return online
}

// Online lists the players with the chat of groupID open (a live stream).
func (h *ChatHub) Online(groupID uuid.UUID) []uuid.UUID {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.onlineListLocked(groupID)
}

// DisconnectMember drops every stream playerID has open on groupID. Wired
// to GroupMembershipService.MemberRemoved, so a player who leaves or is
// removed stops receiving the group's messages at once rather than when
// their stream next reconnects (and is refused).
func (h *ChatHub) DisconnectMember(groupID, playerID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.groups[groupID] {
		if sub.PlayerID == playerID {
			sub.stop()
		}
	}
}

// Open reports how many streams are open: total, and on groupID.
func (h *ChatHub) Open(groupID uuid.UUID) (total, onGroup int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.total, len(h.groups[groupID])
}
