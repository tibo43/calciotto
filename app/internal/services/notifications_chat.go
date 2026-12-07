package services

import (
	"log"
	"slices"
	"strconv"

	"app/internal/models"

	"github.com/google/uuid"
)

// Chat push notifications (see ChatNotifier), three types a player can each
// turn off from the Profile card:
//   - chat_message: a new message in a group's chat, for every member with
//     the chat feature except its author, unless they muted that group's
//     chat (models.ChatMute). One tag per group, so a burst of messages
//     replaces one notification on the phone instead of stacking.
//   - chat_mention: a new message that mentions them or replies to one of
//     their messages. Sent even when the group is muted.
//   - chat_reaction: someone reacted to one of their messages (the first
//     reaction of that player only). The payload does not name the
//     reaction: its drawing and label live in the frontend.
//
// Nobody is notified of a message they were watching live: whoever had the
// chat open on that group when it happened (ChatHub.Online) is skipped.
// Edits, deletions and pins send nothing.

const (
	PushTypeChatMessage  = "chat_message"
	PushTypeChatMention  = "chat_mention"
	PushTypeChatReaction = "chat_reaction"
)

// chatPushPreviewLength is how much of the message a push shows, in runes.
const chatPushPreviewLength = 120

func chatURL(groupID uuid.UUID, messageID int64) string {
	return "/chat?group=" + groupID.String() + "&message=" + strconv.FormatInt(messageID, 10)
}

// ChatMessagePosted implements ChatNotifier.
func (s *NotificationService) ChatMessagePosted(groupID uuid.UUID, entry models.ChatMessageEntry, online []uuid.UUID) {
	s.Dispatch(func() {
		if err := s.chatMessagePosted(groupID, entry, online); err != nil {
			log.Printf("[push] chat notifications for message %d failed: %v", entry.ID, err)
		}
	})
}

func (s *NotificationService) chatMessagePosted(groupID uuid.UUID, entry models.ChatMessageEntry, online []uuid.UUID) error {
	var members []uuid.UUID
	if err := s.DB.Model(&models.GroupMembership{}).
		Where("group_id = ? AND player_id <> ?", groupID, entry.AuthorID).
		Pluck("player_id", &members).Error; err != nil {
		return err
	}
	recipients, err := s.chatRecipients(members, online)
	if err != nil || len(recipients) == 0 {
		return err
	}
	var muted []uuid.UUID
	if err := s.DB.Model(&models.ChatMute{}).
		Where("group_id = ? AND player_id IN ?", groupID, recipients).
		Pluck("player_id", &muted).Error; err != nil {
		return err
	}
	var repliedTo uuid.UUID
	if entry.ReplyTo != nil {
		repliedTo = entry.ReplyTo.AuthorID
	}
	base := PushMessage{
		URL:        chatURL(groupID, entry.ID),
		GroupName:  s.groupName(groupID),
		PlayerName: entry.AuthorName,
		Text:       truncateRunes(entry.Text, chatPushPreviewLength),
		Gif:        entry.Gif != nil,
	}
	messages := map[uuid.UUID]PushMessage{}
	for _, id := range recipients {
		message := base
		switch {
		case slices.Contains(entry.Mentions, id):
			message.Type = PushTypeChatMention
			message.Tag = "chat-" + groupID.String() + "-mention-" + strconv.FormatInt(entry.ID, 10)
		case id == repliedTo:
			message.Type = PushTypeChatMention
			message.Reply = true
			message.Tag = "chat-" + groupID.String() + "-mention-" + strconv.FormatInt(entry.ID, 10)
		case slices.Contains(muted, id):
			continue
		default:
			message.Type = PushTypeChatMessage
			message.Tag = "chat-" + groupID.String()
		}
		messages[id] = message
	}
	s.send(groupID, messages)
	return nil
}

// ChatReactionAdded implements ChatNotifier.
func (s *NotificationService) ChatReactionAdded(groupID uuid.UUID, entry models.ChatMessageEntry, reactorID uuid.UUID, online []uuid.UUID) {
	s.Dispatch(func() {
		if err := s.chatReactionAdded(groupID, entry, reactorID, online); err != nil {
			log.Printf("[push] chat reaction notification for message %d failed: %v", entry.ID, err)
		}
	})
}

func (s *NotificationService) chatReactionAdded(groupID uuid.UUID, entry models.ChatMessageEntry, reactorID uuid.UUID, online []uuid.UUID) error {
	if entry.AuthorID == reactorID {
		return nil
	}
	recipients, err := s.chatRecipients([]uuid.UUID{entry.AuthorID}, online)
	if err != nil || len(recipients) == 0 {
		return err
	}
	var reactor models.Player
	if err := s.DB.Select("name").Take(&reactor, "id = ?", reactorID).Error; err != nil {
		return err
	}
	s.send(groupID, sameMessageFor(recipients, PushMessage{
		Type:       PushTypeChatReaction,
		URL:        chatURL(groupID, entry.ID),
		Tag:        "chat-" + groupID.String() + "-reaction-" + strconv.FormatInt(entry.ID, 10),
		GroupName:  s.groupName(groupID),
		PlayerName: reactor.Name,
		Text:       truncateRunes(entry.Text, chatPushPreviewLength),
		Gif:        entry.Gif != nil,
	}))
	return nil
}

// chatRecipients keeps the players who have the chat feature (launched, or
// their own player_features row) and are not watching it live.
func (s *NotificationService) chatRecipients(candidates, online []uuid.UUID) ([]uuid.UUID, error) {
	offline := make([]uuid.UUID, 0, len(candidates))
	for _, id := range candidates {
		if !slices.Contains(online, id) {
			offline = append(offline, id)
		}
	}
	if len(offline) == 0 || slices.Contains(models.LaunchedFeatures, models.FeatureChat) {
		return offline, nil
	}
	var enabled []uuid.UUID
	err := s.DB.Model(&models.PlayerFeature{}).
		Where("feature = ? AND player_id IN ?", models.FeatureChat, offline).
		Pluck("player_id", &enabled).Error
	return enabled, err
}
