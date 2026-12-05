package services_test

import (
	"errors"
	"testing"

	"app/internal/models"
	"app/internal/services"

	"github.com/google/uuid"
)

func receive(t *testing.T, sub *services.ChatSubscriber) (models.ChatMessageEntry, bool) {
	t.Helper()
	select {
	case entry := <-sub.C:
		return entry, true
	default:
		return models.ChatMessageEntry{}, false
	}
}

func isDone(sub *services.ChatSubscriber) bool {
	select {
	case <-sub.Done():
		return true
	default:
		return false
	}
}

// A message reaches every stream open on its group, and none open on
// another group.
func TestChatHub_PublishReachesOnlyTheGroup(t *testing.T) {
	hub := services.NewChatHub()
	groupA, groupB := uuid.New(), uuid.New()
	alice, err := hub.Subscribe(groupA, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	bob, _ := hub.Subscribe(groupA, uuid.New())
	carol, _ := hub.Subscribe(groupB, uuid.New())

	hub.Publish(groupA, models.ChatMessageEntry{ID: 7, Text: "hello"})

	for name, sub := range map[string]*services.ChatSubscriber{"alice": alice, "bob": bob} {
		if entry, ok := receive(t, sub); !ok || entry.ID != 7 {
			t.Errorf("%s received %+v (%v), want message 7", name, entry, ok)
		}
	}
	if entry, ok := receive(t, carol); ok {
		t.Errorf("a stream on another group received %+v", entry)
	}
}

// Past MaxPerPlayer streams for one player, or MaxTotal overall, Subscribe
// refuses; releasing a stream frees its slot, and releasing twice is harmless.
func TestChatHub_LimitsOpenStreams(t *testing.T) {
	hub := services.NewChatHub()
	hub.MaxPerPlayer, hub.MaxTotal = 2, 3
	group, player := uuid.New(), uuid.New()

	first, _ := hub.Subscribe(group, player)
	if _, err := hub.Subscribe(group, player); err != nil {
		t.Fatalf("second stream refused: %v", err)
	}
	if _, err := hub.Subscribe(uuid.New(), player); !errors.Is(err, services.ErrChatTooManyStreams) {
		t.Fatalf("third stream for one player: err %v, want ErrChatTooManyStreams", err)
	}
	if _, err := hub.Subscribe(group, uuid.New()); err != nil {
		t.Fatalf("another player's stream refused: %v", err)
	}
	if _, err := hub.Subscribe(group, uuid.New()); !errors.Is(err, services.ErrChatTooManyStreams) {
		t.Fatalf("stream past MaxTotal: err %v, want ErrChatTooManyStreams", err)
	}

	hub.Unsubscribe(first)
	hub.Unsubscribe(first)
	if total, onGroup := hub.Open(group); total != 2 || onGroup != 2 {
		t.Fatalf("after releasing one stream twice: %d open, %d on the group, want 2 and 2", total, onGroup)
	}
	if !isDone(first) {
		t.Error("a released stream is not marked done")
	}
	if _, err := hub.Subscribe(group, player); err != nil {
		t.Fatalf("a freed slot was not reusable: %v", err)
	}
}

// A stream that stops reading is dropped once its buffer is full, instead
// of blocking delivery to the others.
func TestChatHub_DropsAStreamThatFallsBehind(t *testing.T) {
	hub := services.NewChatHub()
	group := uuid.New()
	slow, _ := hub.Subscribe(group, uuid.New())
	fast, _ := hub.Subscribe(group, uuid.New())

	for id := int64(1); id <= 100; id++ {
		hub.Publish(group, models.ChatMessageEntry{ID: id})
		if _, ok := receive(t, fast); !ok {
			t.Fatalf("the reading stream missed message %d", id)
		}
	}
	if !isDone(slow) {
		t.Fatal("the stream that never read was not dropped")
	}
	if isDone(fast) {
		t.Fatal("the stream that kept reading was dropped")
	}
}

// DisconnectMember ends one player's streams on one group, and nobody else's.
func TestChatHub_DisconnectMember(t *testing.T) {
	hub := services.NewChatHub()
	group, other, player := uuid.New(), uuid.New(), uuid.New()
	mine, _ := hub.Subscribe(group, player)
	mineElsewhere, _ := hub.Subscribe(other, player)
	someoneElse, _ := hub.Subscribe(group, uuid.New())

	hub.DisconnectMember(group, player)

	if !isDone(mine) {
		t.Error("the removed member's stream is still open")
	}
	if isDone(mineElsewhere) || isDone(someoneElse) {
		t.Error("a stream on another group, or another member's, was closed")
	}
}
