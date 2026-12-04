package services

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"app/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Group chat: text messages stored in chat_messages, delivered live to the
// members who have the chat open through a Server-Sent Events stream.
//
// The database is only read when a page of history is asked for, or once
// when a stream (re)connects to catch up on what it missed. Delivering a new
// message to the open streams goes through ChatHub, in memory, so an open
// chat costs no query while nobody posts. That relies on the backend running
// as a single instance, which it does today; a second instance would only
// see its own posters' messages until a relay (Postgres LISTEN/NOTIFY, for
// one) is added.

// ChatMaxMessageLength is the longest message accepted, in runes.
const ChatMaxMessageLength = 1000

// ChatPageSize is how many messages a history page or a catch-up returns.
const ChatPageSize = 50

var (
	ErrChatMessageRequired = errors.New("message text is required")
	ErrChatMessageTooLong  = fmt.Errorf("message must be at most %d characters long", ChatMaxMessageLength)
	ErrChatTooManyStreams  = errors.New("too many chat streams open")
)

type ChatService struct {
	DB  *gorm.DB
	Hub *ChatHub
	// postMu serializes inserting a message and publishing it, so streams
	// receive messages in id order and a message with a lower id is always
	// committed before a higher one is published. A stream can then resume
	// from the last id it received (After) without ever skipping one that
	// committed late. Chat traffic is low enough for one lock to cost nothing.
	postMu sync.Mutex
}

func NewChatService(db *gorm.DB, hub *ChatHub) *ChatService {
	return &ChatService{DB: db, Hub: hub}
}

// Post stores a message from authorID in groupID and hands it to every
// stream open on that group. Membership is the route's job, as everywhere
// else in the services layer. Surrounding whitespace is trimmed; an empty
// message, or one longer than ChatMaxMessageLength, is refused.
func (s *ChatService) Post(groupID, authorID uuid.UUID, text string) (models.ChatMessageEntry, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return models.ChatMessageEntry{}, ErrChatMessageRequired
	}
	if utf8.RuneCountInString(text) > ChatMaxMessageLength {
		return models.ChatMessageEntry{}, ErrChatMessageTooLong
	}

	var author models.Player
	if err := s.DB.Select("id", "name").Take(&author, "id = ?", authorID).Error; err != nil {
		return models.ChatMessageEntry{}, err
	}
	s.postMu.Lock()
	defer s.postMu.Unlock()
	message := models.ChatMessage{GroupID: groupID, AuthorID: authorID, Text: text}
	if err := s.DB.Create(&message).Error; err != nil {
		return models.ChatMessageEntry{}, err
	}

	entry := models.ChatMessageEntry{
		ID:         message.ID,
		AuthorID:   authorID,
		AuthorName: author.Name,
		Text:       message.Text,
		CreatedAt:  message.CreatedAt,
	}
	if s.Hub != nil {
		s.Hub.Publish(groupID, entry)
	}
	return entry, nil
}

// History returns up to limit messages of groupID older than before (every
// message when before is 0), oldest first, so a page can be appended above
// what the client already shows. hasMore reports whether older messages
// remain beyond this page.
func (s *ChatService) History(groupID uuid.UUID, before int64, limit int) (entries []models.ChatMessageEntry, hasMore bool, err error) {
	query := s.entries(groupID)
	if before > 0 {
		query = query.Where("chat_messages.id < ?", before)
	}
	if err := query.Order("chat_messages.id DESC").Limit(limit + 1).Scan(&entries).Error; err != nil {
		return nil, false, err
	}
	if len(entries) > limit {
		entries, hasMore = entries[:limit], true
	}
	slices.Reverse(entries)
	return entries, hasMore, nil
}

// After returns up to limit messages of groupID newer than after, oldest
// first: what a reconnecting stream missed. hasMore reports that more than
// limit were missed, in which case the stream tells the client to reload
// the history instead of replaying them all.
func (s *ChatService) After(groupID uuid.UUID, after int64, limit int) (entries []models.ChatMessageEntry, hasMore bool, err error) {
	err = s.entries(groupID).Where("chat_messages.id > ?", after).
		Order("chat_messages.id ASC").Limit(limit + 1).Scan(&entries).Error
	if err != nil {
		return nil, false, err
	}
	if len(entries) > limit {
		entries, hasMore = entries[:limit], true
	}
	return entries, hasMore, nil
}

func (s *ChatService) entries(groupID uuid.UUID) *gorm.DB {
	return s.DB.Table("chat_messages").
		Select("chat_messages.id, chat_messages.author_id, players.name AS author_name, chat_messages.text, chat_messages.created_at").
		Joins("JOIN players ON players.id = chat_messages.author_id").
		Where("chat_messages.group_id = ?", groupID)
}

// ChatHub fans new messages out to the streams open on each group. It holds
// no history: a stream that falls behind is closed, and the client catches
// up from the database when it reconnects (ChatService.After).
type ChatHub struct {
	mu           sync.Mutex
	groups       map[uuid.UUID]map[*ChatSubscriber]struct{}
	perPlayer    map[uuid.UUID]int
	total        int
	MaxPerPlayer int
	MaxTotal     int
}

// chatSubscriberBuffer is how many messages a stream may lag behind before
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

// ChatSubscriber is one open stream. Messages arrive on C; Done is closed
// when the hub drops the stream (it fell behind, or the player left the
// group), after which nothing more is sent on C.
type ChatSubscriber struct {
	GroupID  uuid.UUID
	PlayerID uuid.UUID
	C        chan models.ChatMessageEntry
	done     chan struct{}
	once     sync.Once
}

func (sub *ChatSubscriber) Done() <-chan struct{} { return sub.done }

func (sub *ChatSubscriber) stop() { sub.once.Do(func() { close(sub.done) }) }

// Subscribe opens a stream on groupID for playerID, refused with
// ErrChatTooManyStreams past MaxPerPlayer streams for that player or
// MaxTotal overall. The caller must Unsubscribe when the stream ends.
func (h *ChatHub) Subscribe(groupID, playerID uuid.UUID) (*ChatSubscriber, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.perPlayer[playerID] >= h.MaxPerPlayer || h.total >= h.MaxTotal {
		return nil, ErrChatTooManyStreams
	}
	sub := &ChatSubscriber{
		GroupID:  groupID,
		PlayerID: playerID,
		C:        make(chan models.ChatMessageEntry, chatSubscriberBuffer),
		done:     make(chan struct{}),
	}
	if h.groups[groupID] == nil {
		h.groups[groupID] = make(map[*ChatSubscriber]struct{})
	}
	h.groups[groupID][sub] = struct{}{}
	h.perPlayer[playerID]++
	h.total++
	return sub, nil
}

// Unsubscribe releases a stream. Calling it twice is harmless.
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
}

// Publish hands entry to every stream open on groupID without ever
// blocking: a stream whose buffer is full is dropped, and its client
// catches up from the database when it reconnects.
func (h *ChatHub) Publish(groupID uuid.UUID, entry models.ChatMessageEntry) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.groups[groupID] {
		select {
		case <-sub.done:
		case sub.C <- entry:
		default:
			sub.stop()
		}
	}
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
