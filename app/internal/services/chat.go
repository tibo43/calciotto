package services

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"app/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Group chat: messages stored in chat_messages, delivered live to the
// members who have the chat open through a Server-Sent Events stream.
//
// The database is only read when a page of history is asked for, or once
// when a stream (re)connects to catch up on what it missed. Delivering a
// message to the open streams goes through ChatHub, in memory, so an open
// chat costs no query while nobody writes. That relies on the backend
// running as a single instance, which it does today; a second instance
// would only see its own writers' events until a relay (Postgres
// LISTEN/NOTIFY, for one) is added.
//
// Every write to a message gives it a new revision (see
// models.ChatMessage), and the stream sends the whole message each time.
// A client therefore keeps one cursor, the highest revision it has seen,
// and replaces any message it holds when a higher revision of it arrives.

// ChatMaxMessageLength is the longest message accepted, in runes.
const ChatMaxMessageLength = 1000

// ChatPageSize is how many messages a history page or a catch-up returns.
const ChatPageSize = 50

// ChatMaxMentions caps how many members one message may mention.
const ChatMaxMentions = 20

// ChatSearchMinLength and ChatSearchMaxLength bound a search query, in
// runes; ChatSearchLimit is how many results one search returns.
const (
	ChatSearchMinLength = 2
	ChatSearchMaxLength = 100
	ChatSearchLimit     = 20
)

var (
	ErrChatMessageRequired  = errors.New("message text is required")
	ErrChatMessageTooLong   = fmt.Errorf("message must be at most %d characters long", ChatMaxMessageLength)
	ErrChatTooManyStreams   = errors.New("too many chat streams open")
	ErrChatTooManyMentions  = fmt.Errorf("a message can mention at most %d members", ChatMaxMentions)
	ErrChatMessageNotFound  = errors.New("message not found")
	ErrChatReplyNotFound    = errors.New("the message replied to is not in this chat")
	ErrChatMessageDeleted   = errors.New("this message has been deleted")
	ErrChatNotAuthor        = errors.New("only the author can edit this message")
	ErrChatDeleteNotAllowed = errors.New("only the author or a group admin can delete this message")
	ErrChatUnknownReaction  = errors.New("unknown reaction")
	ErrChatSearchTooShort   = fmt.Errorf("a search needs at least %d characters", ChatSearchMinLength)
	ErrChatSearchTooLong    = fmt.Errorf("a search is at most %d characters long", ChatSearchMaxLength)
	ErrChatInvalidGif       = errors.New("invalid GIF")
	ErrChatGifWithText      = errors.New("a GIF is sent without text")
	ErrChatGifNotEditable   = errors.New("a GIF cannot be edited")
)

// A GIF (models.ChatGif) is a GIPHY id, letters and digits only, shown at
// most ChatGifMaxSide pixels on a side; its title is cut to
// ChatGifTitleLength runes.
const (
	ChatGifMaxSide     = 2000
	ChatGifTitleLength = 200
)

var chatGifID = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)

// validateChatGif checks a GIF and returns it with its title trimmed and
// cut. Only the id reaches a URL (built by the frontend on GIPHY's media
// host), which is why it is held to letters and digits.
func validateChatGif(gif *models.ChatGif) (*models.ChatGif, error) {
	if gif == nil {
		return nil, nil
	}
	if !chatGifID.MatchString(gif.ID) || gif.Width < 1 || gif.Width > ChatGifMaxSide || gif.Height < 1 || gif.Height > ChatGifMaxSide {
		return nil, ErrChatInvalidGif
	}
	clean := *gif
	clean.Title = truncateRunes(strings.TrimSpace(gif.Title), ChatGifTitleLength)
	return &clean, nil
}

// ChatNotifier is told about the chat events that may send a push. Both
// calls return at once (the work runs in the background). online is who had
// the chat open when the event happened: they saw it live and get no push.
type ChatNotifier interface {
	ChatMessagePosted(groupID uuid.UUID, entry models.ChatMessageEntry, online []uuid.UUID)
	ChatReactionAdded(groupID uuid.UUID, entry models.ChatMessageEntry, reactorID uuid.UUID, online []uuid.UUID)
}

type ChatService struct {
	DB       *gorm.DB
	Hub      *ChatHub
	Notifier ChatNotifier
	// writeMu serializes every write to chat_messages with publishing its
	// result, so revisions are committed and published in increasing order.
	// A stream can then resume from the last revision it received (Changes)
	// without ever skipping one that committed late. Chat traffic is low
	// enough for one lock to cost nothing.
	writeMu sync.Mutex
}

func NewChatService(db *gorm.DB, hub *ChatHub) *ChatService {
	return &ChatService{DB: db, Hub: hub}
}

// ChatPostInput is a new message: its text, the message it replies to (0
// for none) and the members it mentions. The client writes "@Name" in the
// text and sends the ids alongside, since names are neither unique nor
// stable.
//
// Gif, when set, makes the message a GIF: it then carries no text and no
// mentions.
type ChatPostInput struct {
	Text      string
	ReplyToID int64
	Mentions  []uuid.UUID
	Gif       *models.ChatGif
}

// ChatEditInput is an edit: the new text and the new mentions, which
// replace the old ones.
type ChatEditInput struct {
	Text     string
	Mentions []uuid.UUID
}

func validateChatText(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", ErrChatMessageRequired
	}
	if utf8.RuneCountInString(text) > ChatMaxMessageLength {
		return "", ErrChatMessageTooLong
	}
	return text, nil
}

// memberMentions keeps the mentioned ids that are members of groupID,
// without duplicates, in the order given. A mention of someone who is not
// (or no longer) a member is dropped rather than refused: the client's
// member list may be a little stale.
func (s *ChatService) memberMentions(groupID uuid.UUID, ids []uuid.UUID) (models.UUIDList, error) {
	unique := models.UUIDList{}
	for _, id := range ids {
		if id != uuid.Nil && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) > ChatMaxMentions {
		return nil, ErrChatTooManyMentions
	}
	if len(unique) == 0 {
		return unique, nil
	}
	var members []uuid.UUID
	if err := s.DB.Model(&models.GroupMembership{}).
		Where("group_id = ? AND player_id IN ?", groupID, []uuid.UUID(unique)).
		Pluck("player_id", &members).Error; err != nil {
		return nil, err
	}
	kept := models.UUIDList{}
	for _, id := range unique {
		if slices.Contains(members, id) {
			kept = append(kept, id)
		}
	}
	return kept, nil
}

// Post stores a message from authorID in groupID and hands it to every
// stream open on that group. Membership is the route's job, as everywhere
// else in the services layer. Surrounding whitespace is trimmed; an empty
// message, or one longer than ChatMaxMessageLength, is refused. A reply must
// point to a message of the same group that is not deleted.
//
// A GIF message carries the GIF and nothing else: text alongside it is
// refused, mentions are dropped.
func (s *ChatService) Post(groupID, authorID uuid.UUID, input ChatPostInput) (models.ChatMessageEntry, error) {
	gif, err := validateChatGif(input.Gif)
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	var text string
	mentions := models.UUIDList{}
	if gif != nil {
		if strings.TrimSpace(input.Text) != "" {
			return models.ChatMessageEntry{}, ErrChatGifWithText
		}
	} else {
		if text, err = validateChatText(input.Text); err != nil {
			return models.ChatMessageEntry{}, err
		}
		if mentions, err = s.memberMentions(groupID, input.Mentions); err != nil {
			return models.ChatMessageEntry{}, err
		}
	}
	var replyTo *int64
	if input.ReplyToID != 0 {
		var count int64
		if err := s.DB.Model(&models.ChatMessage{}).
			Where("id = ? AND group_id = ? AND deleted_at IS NULL", input.ReplyToID, groupID).
			Count(&count).Error; err != nil {
			return models.ChatMessageEntry{}, err
		}
		if count == 0 {
			return models.ChatMessageEntry{}, ErrChatReplyNotFound
		}
		replyTo = &input.ReplyToID
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	var id int64
	err = s.DB.Raw(
		`INSERT INTO chat_messages (group_id, author_id, text, reply_to_id, mentions, gif, revision, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, nextval('`+models.ChatMessageRevisionSequence+`'), ?) RETURNING id`,
		groupID, authorID, text, replyTo, mentions, gif, time.Now(),
	).Scan(&id).Error
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	entry, err := s.publish(groupID, id)
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	if s.Notifier != nil {
		s.Notifier.ChatMessagePosted(groupID, entry, s.online(groupID))
	}
	return entry, nil
}

// Edit replaces the text and mentions of one of playerID's own messages and
// marks it edited. There is no time limit, and only the fact that it was
// edited is kept, not the previous text. Editing to the same text and
// mentions changes nothing.
func (s *ChatService) Edit(groupID, playerID uuid.UUID, messageID int64, input ChatEditInput) (models.ChatMessageEntry, error) {
	text, err := validateChatText(input.Text)
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	mentions, err := s.memberMentions(groupID, input.Mentions)
	if err != nil {
		return models.ChatMessageEntry{}, err
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	message, err := s.load(groupID, messageID)
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	if message.DeletedAt != nil {
		return models.ChatMessageEntry{}, ErrChatMessageDeleted
	}
	if message.AuthorID != playerID {
		return models.ChatMessageEntry{}, ErrChatNotAuthor
	}
	if message.Gif != nil {
		return models.ChatMessageEntry{}, ErrChatGifNotEditable
	}
	if message.Text == text && slices.Equal(message.Mentions, mentions) {
		return s.entry(groupID, messageID)
	}
	if err := s.bump(s.DB, messageID, map[string]any{"text": text, "mentions": mentions, "edited_at": time.Now()}); err != nil {
		return models.ChatMessageEntry{}, err
	}
	return s.publish(groupID, messageID)
}

// Delete removes a message for everyone, as its author or as an admin of
// the group. The row stays as a placeholder (see models.ChatMessage): its
// text, mentions and reactions are cleared and it is unpinned. Deleting a
// message already deleted changes nothing.
func (s *ChatService) Delete(groupID, playerID uuid.UUID, messageID int64) (models.ChatMessageEntry, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	message, err := s.load(groupID, messageID)
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	if message.DeletedAt != nil {
		return s.entry(groupID, messageID)
	}
	if message.AuthorID != playerID {
		var membership models.GroupMembership
		err := s.DB.Select("role").Where("group_id = ? AND player_id = ?", groupID, playerID).Take(&membership).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && membership.Role != models.RoleAdmin) {
			return models.ChatMessageEntry{}, ErrChatDeleteNotAllowed
		}
		if err != nil {
			return models.ChatMessageEntry{}, err
		}
	}
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("message_id = ?", messageID).Delete(&models.ChatReaction{}).Error; err != nil {
			return err
		}
		return s.bump(tx, messageID, map[string]any{
			"text":       "",
			"mentions":   models.UUIDList{},
			"gif":        gorm.Expr("NULL"),
			"deleted_at": time.Now(),
			"deleted_by": playerID,
			"pinned_at":  nil,
			"pinned_by":  nil,
		})
	})
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	return s.publish(groupID, messageID)
}

// React sets playerID's reaction to a message, replacing the one they had.
// The same reaction again changes nothing. The author is notified of a
// first reaction only, not of a player switching from one to another.
func (s *ChatService) React(groupID, playerID uuid.UUID, messageID int64, reaction string) (models.ChatMessageEntry, error) {
	if !slices.Contains(models.ChatReactionKeys, reaction) {
		return models.ChatMessageEntry{}, ErrChatUnknownReaction
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	message, err := s.load(groupID, messageID)
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	if message.DeletedAt != nil {
		return models.ChatMessageEntry{}, ErrChatMessageDeleted
	}
	var existing models.ChatReaction
	err = s.DB.Where("message_id = ? AND player_id = ?", messageID, playerID).Take(&existing).Error
	first := errors.Is(err, gorm.ErrRecordNotFound)
	if err != nil && !first {
		return models.ChatMessageEntry{}, err
	}
	if !first && existing.Reaction == reaction {
		return s.entry(groupID, messageID)
	}
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		row := models.ChatReaction{MessageID: messageID, PlayerID: playerID, Reaction: reaction, CreatedAt: time.Now()}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "message_id"}, {Name: "player_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"reaction", "created_at"}),
		}).Create(&row).Error; err != nil {
			return err
		}
		return s.bump(tx, messageID, nil)
	})
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	entry, err := s.publish(groupID, messageID)
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	if first && s.Notifier != nil && message.AuthorID != playerID {
		s.Notifier.ChatReactionAdded(groupID, entry, playerID, s.online(groupID))
	}
	return entry, nil
}

// Unreact removes playerID's reaction to a message. Having none is a no-op
// success, like withdrawing a Man of the Match vote that was never cast.
func (s *ChatService) Unreact(groupID, playerID uuid.UUID, messageID int64) (models.ChatMessageEntry, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.load(groupID, messageID); err != nil {
		return models.ChatMessageEntry{}, err
	}
	var removed bool
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Where("message_id = ? AND player_id = ?", messageID, playerID).Delete(&models.ChatReaction{})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		removed = true
		return s.bump(tx, messageID, nil)
	})
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	if !removed {
		return s.entry(groupID, messageID)
	}
	return s.publish(groupID, messageID)
}

// SetPinned pins or unpins a message. Admin-only, which the route enforces.
// A deleted message cannot be pinned; pinning a pinned message, or
// unpinning one that is not, changes nothing.
func (s *ChatService) SetPinned(groupID, adminID uuid.UUID, messageID int64, pinned bool) (models.ChatMessageEntry, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	message, err := s.load(groupID, messageID)
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	if pinned && message.DeletedAt != nil {
		return models.ChatMessageEntry{}, ErrChatMessageDeleted
	}
	if (message.PinnedAt != nil) == pinned {
		return s.entry(groupID, messageID)
	}
	changes := map[string]any{"pinned_at": nil, "pinned_by": nil}
	if pinned {
		changes = map[string]any{"pinned_at": time.Now(), "pinned_by": adminID}
	}
	if err := s.bump(s.DB, messageID, changes); err != nil {
		return models.ChatMessageEntry{}, err
	}
	return s.publish(groupID, messageID)
}

// Pinned lists the group's pinned messages, the most recently pinned first.
func (s *ChatService) Pinned(groupID uuid.UUID) ([]models.ChatMessageEntry, error) {
	return s.scan(s.entries(groupID).Where("m.pinned_at IS NOT NULL").Order("m.pinned_at DESC"))
}

// Typing tells the others with the chat open that playerID is typing.
// Nothing is stored.
func (s *ChatService) Typing(groupID, playerID uuid.UUID) {
	if s.Hub != nil {
		s.Hub.PublishTyping(groupID, playerID)
	}
}

// bump applies changes (may be nil) to a message and gives it the next
// revision. Called with writeMu held.
func (s *ChatService) bump(db *gorm.DB, messageID int64, changes map[string]any) error {
	updates := map[string]any{"revision": gorm.Expr("nextval('" + models.ChatMessageRevisionSequence + "')")}
	for column, value := range changes {
		updates[column] = value
	}
	return db.Model(&models.ChatMessage{}).Where("id = ?", messageID).Updates(updates).Error
}

// publish reads a message in full after a write and hands it to the open
// streams. Called with writeMu held.
func (s *ChatService) publish(groupID uuid.UUID, messageID int64) (models.ChatMessageEntry, error) {
	entry, err := s.entry(groupID, messageID)
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	if s.Hub != nil {
		s.Hub.PublishMessage(groupID, entry)
	}
	return entry, nil
}

func (s *ChatService) online(groupID uuid.UUID) []uuid.UUID {
	if s.Hub == nil {
		return nil
	}
	return s.Hub.Online(groupID)
}

// load reads the stored row of a message of groupID; a message of another
// group is ErrChatMessageNotFound, the same as one that does not exist.
func (s *ChatService) load(groupID uuid.UUID, messageID int64) (models.ChatMessage, error) {
	var message models.ChatMessage
	err := s.DB.Where("id = ? AND group_id = ?", messageID, groupID).Take(&message).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return message, ErrChatMessageNotFound
	}
	return message, err
}

// History returns up to limit messages of groupID older than before (the
// latest ones when before is 0), oldest first, so a page can be prepended
// above what the client already shows. hasMore reports whether older
// messages remain beyond this page.
func (s *ChatService) History(groupID uuid.UUID, before int64, limit int) (entries []models.ChatMessageEntry, hasMore bool, err error) {
	query := s.entries(groupID)
	if before > 0 {
		query = query.Where("m.id < ?", before)
	}
	entries, err = s.scan(query.Order("m.id DESC").Limit(limit + 1))
	if err != nil {
		return nil, false, err
	}
	if len(entries) > limit {
		entries, hasMore = entries[:limit], true
	}
	slices.Reverse(entries)
	return entries, hasMore, nil
}

// Newer returns up to limit messages of groupID newer than after, oldest
// first: the page below a window the client opened with Around. hasMore
// reports whether newer messages remain beyond this page.
func (s *ChatService) Newer(groupID uuid.UUID, after int64, limit int) (entries []models.ChatMessageEntry, hasMore bool, err error) {
	entries, err = s.scan(s.entries(groupID).Where("m.id > ?", after).Order("m.id ASC").Limit(limit + 1))
	if err != nil {
		return nil, false, err
	}
	if len(entries) > limit {
		entries, hasMore = entries[:limit], true
	}
	return entries, hasMore, nil
}

// Around returns a page of about limit messages centred on messageID,
// oldest first, to jump to a message that is not loaded (a search result,
// the original of a reply, a pinned message). hasOlder and hasNewer report
// whether messages remain on either side.
func (s *ChatService) Around(groupID uuid.UUID, messageID int64, limit int) (entries []models.ChatMessageEntry, hasOlder, hasNewer bool, err error) {
	if _, err := s.load(groupID, messageID); err != nil {
		return nil, false, false, err
	}
	half := limit / 2
	older, hasOlder, err := s.History(groupID, messageID, half)
	if err != nil {
		return nil, false, false, err
	}
	newer, hasNewer, err := s.Newer(groupID, messageID-1, limit-half)
	if err != nil {
		return nil, false, false, err
	}
	return append(older, newer...), hasOlder, hasNewer, nil
}

// Changes returns up to limit messages of groupID whose revision is above
// since, in revision order: what a reconnecting stream missed, new messages
// and changed old ones alike. hasMore reports that more than limit changed,
// in which case the stream tells the client to reload instead of replaying
// them all.
func (s *ChatService) Changes(groupID uuid.UUID, since int64, limit int) (entries []models.ChatMessageEntry, hasMore bool, err error) {
	entries, err = s.scan(s.entries(groupID).Where("m.revision > ?", since).Order("m.revision ASC").Limit(limit + 1))
	if err != nil {
		return nil, false, err
	}
	if len(entries) > limit {
		entries, hasMore = entries[:limit], true
	}
	return entries, hasMore, nil
}

// Search returns the group's messages containing query (case-insensitive,
// deleted ones excluded), newest first, at most ChatSearchLimit.
func (s *ChatService) Search(groupID uuid.UUID, query string) ([]models.ChatMessageEntry, error) {
	query = strings.TrimSpace(query)
	switch length := utf8.RuneCountInString(query); {
	case length < ChatSearchMinLength:
		return nil, ErrChatSearchTooShort
	case length > ChatSearchMaxLength:
		return nil, ErrChatSearchTooLong
	}
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query) + "%"
	return s.scan(s.entries(groupID).
		Where(`m.deleted_at IS NULL AND m.text ILIKE ? ESCAPE '\'`, pattern).
		Order("m.id DESC").Limit(ChatSearchLimit))
}

// SetMuted mutes or unmutes the group's chat for playerID (see
// models.ChatMute). Already in that state is a no-op success.
func (s *ChatService) SetMuted(groupID, playerID uuid.UUID, muted bool) error {
	if !muted {
		return s.DB.Where("group_id = ? AND player_id = ?", groupID, playerID).Delete(&models.ChatMute{}).Error
	}
	row := models.ChatMute{GroupID: groupID, PlayerID: playerID, CreatedAt: time.Now()}
	return s.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

// IsMuted reports whether playerID muted the group's chat.
func (s *ChatService) IsMuted(groupID, playerID uuid.UUID) (bool, error) {
	var count int64
	err := s.DB.Model(&models.ChatMute{}).Where("group_id = ? AND player_id = ?", groupID, playerID).Count(&count).Error
	return count > 0, err
}

// entry reads one message of groupID in full.
func (s *ChatService) entry(groupID uuid.UUID, messageID int64) (models.ChatMessageEntry, error) {
	entries, err := s.scan(s.entries(groupID).Where("m.id = ?", messageID))
	if err != nil {
		return models.ChatMessageEntry{}, err
	}
	if len(entries) == 0 {
		return models.ChatMessageEntry{}, ErrChatMessageNotFound
	}
	return entries[0], nil
}

// chatRow is one scanned message, its quoted original flattened alongside.
type chatRow struct {
	ID              int64
	Revision        int64
	AuthorID        uuid.UUID
	AuthorName      string
	Text            string
	CreatedAt       time.Time
	EditedAt        *time.Time
	DeletedAt       *time.Time
	DeletedBy       *uuid.UUID
	PinnedAt        *time.Time
	PinnedBy        *uuid.UUID
	Mentions        models.UUIDList
	Gif             *models.ChatGif
	ReplyToID       *int64
	ReplyAuthorID   *uuid.UUID
	ReplyAuthorName *string
	ReplyText       *string
	ReplyGif        bool
	ReplyDeletedAt  *time.Time
}

func (s *ChatService) entries(groupID uuid.UUID) *gorm.DB {
	return s.DB.Table("chat_messages AS m").
		Select(`m.id, m.revision, m.author_id, p.name AS author_name, m.text, m.created_at,
			m.edited_at, m.deleted_at, m.deleted_by, m.pinned_at, m.pinned_by, m.mentions, m.gif, m.reply_to_id,
			r.author_id AS reply_author_id, rp.name AS reply_author_name, r.text AS reply_text,
			(r.gif IS NOT NULL) AS reply_gif, r.deleted_at AS reply_deleted_at`).
		Joins("JOIN players p ON p.id = m.author_id").
		Joins("LEFT JOIN chat_messages r ON r.id = m.reply_to_id").
		Joins("LEFT JOIN players rp ON rp.id = r.author_id").
		Where("m.group_id = ?", groupID)
}

// scan runs a query built on entries and attaches each message's reactions,
// read in one more query rather than joined, so a message with several
// reactions is still one row.
func (s *ChatService) scan(query *gorm.DB) ([]models.ChatMessageEntry, error) {
	var rows []chatRow
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	entries := make([]models.ChatMessageEntry, 0, len(rows))
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		entry := models.ChatMessageEntry{
			ID:         row.ID,
			Revision:   row.Revision,
			AuthorID:   row.AuthorID,
			AuthorName: row.AuthorName,
			Text:       row.Text,
			CreatedAt:  row.CreatedAt,
			EditedAt:   row.EditedAt,
			DeletedAt:  row.DeletedAt,
			DeletedBy:  row.DeletedBy,
			PinnedAt:   row.PinnedAt,
			PinnedBy:   row.PinnedBy,
			Mentions:   row.Mentions,
			Gif:        row.Gif,
			Reactions:  []models.ChatReactionGroup{},
		}
		if entry.Mentions == nil {
			entry.Mentions = models.UUIDList{}
		}
		if row.ReplyToID != nil && row.ReplyAuthorID != nil {
			preview := &models.ChatReplyPreview{ID: *row.ReplyToID, AuthorID: *row.ReplyAuthorID, Deleted: row.ReplyDeletedAt != nil}
			preview.Gif = row.ReplyGif && !preview.Deleted
			if row.ReplyAuthorName != nil {
				preview.AuthorName = *row.ReplyAuthorName
			}
			if row.ReplyText != nil && !preview.Deleted {
				preview.Text = truncateRunes(*row.ReplyText, models.ChatReplyPreviewLength)
			}
			entry.ReplyTo = preview
		}
		entries = append(entries, entry)
		ids = append(ids, row.ID)
	}
	if len(ids) == 0 {
		return entries, nil
	}
	var reactions []models.ChatReaction
	if err := s.DB.Where("message_id IN ?", ids).Order("created_at ASC, player_id ASC").Find(&reactions).Error; err != nil {
		return nil, err
	}
	index := make(map[int64]int, len(entries))
	for i, entry := range entries {
		index[entry.ID] = i
	}
	for _, reaction := range reactions {
		entry := &entries[index[reaction.MessageID]]
		found := false
		for i := range entry.Reactions {
			if entry.Reactions[i].Reaction == reaction.Reaction {
				entry.Reactions[i].PlayerIDs = append(entry.Reactions[i].PlayerIDs, reaction.PlayerID)
				found = true
				break
			}
		}
		if !found {
			entry.Reactions = append(entry.Reactions, models.ChatReactionGroup{Reaction: reaction.Reaction, PlayerIDs: []uuid.UUID{reaction.PlayerID}})
		}
	}
	return entries, nil
}

// truncateRunes cuts s to at most n runes, marking a cut with "…".
func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}
