package services_test

import (
	"testing"

	"app/internal/models"
	"app/internal/services"

	"github.com/google/uuid"
)

// chatPushEnv is a notificationEnv whose chat service notifies through it
// inline, with members who all have the chat feature unless said otherwise.
type chatPushEnv struct {
	*notificationEnv
	chat *services.ChatService
	hub  *services.ChatHub
}

func newChatPushEnv(t *testing.T) *chatPushEnv {
	t.Helper()
	env := newNotificationEnv(t)
	hub := services.NewChatHub()
	chat := services.NewChatService(env.tx, hub)
	chat.Notifier = env.notifications
	return &chatPushEnv{notificationEnv: env, chat: chat, hub: hub}
}

func (e *chatPushEnv) chatMember(t *testing.T, name string, withChat bool) (uuid.UUID, string) {
	t.Helper()
	id, endpoint := e.member(t, name, true)
	if withChat {
		if err := e.tx.Create(&models.PlayerFeature{PlayerID: id, Feature: models.FeatureChat}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return id, endpoint
}

// A message notifies every other member with the chat feature, once per
// device, under one tag per group; a mention or a reply is a chat_mention
// and goes through a mute, a plain message does not; whoever has the chat
// open gets nothing.
func TestChatNotifications_Integration_Messages(t *testing.T) {
	e := newChatPushEnv(t)
	alice, aliceDevice := e.chatMember(t, "Alice", true)
	bob, bobDevice := e.chatMember(t, "Bob", true)
	carol, carolDevice := e.chatMember(t, "Carol", true)
	_, noFeatureDevice := e.chatMember(t, "NoFeature", false)

	first, err := e.chat.Post(e.groupID, alice, services.ChatPostInput{Text: "Who's in on Sunday?"})
	if err != nil {
		t.Fatal(err)
	}
	for name, device := range map[string]string{"bob": bobDevice, "carol": carolDevice} {
		sent := e.sender.sent[device]
		if len(sent) != 1 || sent[0].Type != services.PushTypeChatMessage || sent[0].Text != "Who's in on Sunday?" || sent[0].Tag != "chat-"+e.groupID.String() {
			t.Errorf("%s received %+v, want one chat_message with the text", name, sent)
		}
	}
	if len(e.sender.sent[aliceDevice]) != 0 || len(e.sender.sent[noFeatureDevice]) != 0 {
		t.Errorf("the author or a member without the feature was notified: %+v / %+v", e.sender.sent[aliceDevice], e.sender.sent[noFeatureDevice])
	}

	e.sender.reset()
	if err := e.chat.SetMuted(e.groupID, bob, true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.chat.Post(e.groupID, carol, services.ChatPostInput{Text: "Me!", ReplyToID: first.ID}); err != nil {
		t.Fatal(err)
	}
	if sent := e.sender.sent[aliceDevice]; len(sent) != 1 || sent[0].Type != services.PushTypeChatMention || !sent[0].Reply {
		t.Errorf("alice, replied to, received %+v, want a chat_mention marked as a reply", sent)
	}
	if sent := e.sender.sent[bobDevice]; len(sent) != 0 {
		t.Errorf("bob muted the chat but received %+v", sent)
	}
	e.sender.reset()
	if _, err := e.chat.Post(e.groupID, carol, services.ChatPostInput{Text: "@Bob you?", Mentions: []uuid.UUID{bob}}); err != nil {
		t.Fatal(err)
	}
	if sent := e.sender.sent[bobDevice]; len(sent) != 1 || sent[0].Type != services.PushTypeChatMention || sent[0].Reply {
		t.Errorf("bob, muted but mentioned, received %+v, want a chat_mention", sent)
	}

	e.sender.reset()
	sub, err := e.hub.Subscribe(e.groupID, alice)
	if err != nil {
		t.Fatal(err)
	}
	defer e.hub.Unsubscribe(sub)
	if _, err := e.chat.Post(e.groupID, carol, services.ChatPostInput{Text: "Alice is watching"}); err != nil {
		t.Fatal(err)
	}
	if sent := e.sender.sent[aliceDevice]; len(sent) != 0 {
		t.Errorf("alice had the chat open but received %+v", sent)
	}
}

// A first reaction notifies the author, a change of reaction or a reaction
// to one's own message does not.
func TestChatNotifications_Integration_Reactions(t *testing.T) {
	e := newChatPushEnv(t)
	alice, aliceDevice := e.chatMember(t, "Alice", true)
	bob, _ := e.chatMember(t, "Bob", true)
	message, err := e.chat.Post(e.groupID, alice, services.ChatPostInput{Text: "Goal of the season"})
	if err != nil {
		t.Fatal(err)
	}
	e.sender.reset()

	if _, err := e.chat.React(e.groupID, bob, message.ID, "great"); err != nil {
		t.Fatal(err)
	}
	sent := e.sender.sent[aliceDevice]
	if len(sent) != 1 || sent[0].Type != services.PushTypeChatReaction || sent[0].Text != "Goal of the season" {
		t.Fatalf("alice received %+v, want one chat_reaction", sent)
	}
	if _, err := e.chat.React(e.groupID, bob, message.ID, "fire"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.chat.React(e.groupID, alice, message.ID, "like"); err != nil {
		t.Fatal(err)
	}
	if sent := e.sender.sent[aliceDevice]; len(sent) != 1 {
		t.Errorf("after a changed reaction and her own: %d notifications, want still 1", len(sent))
	}
}
