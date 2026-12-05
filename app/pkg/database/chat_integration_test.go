package database_test

import (
	"testing"

	"app/internal/models"
	"app/internal/services"
	"app/internal/testutil"
	"app/pkg/database"
)

// Messages posted before revisions existed have revision 0 once AutoMigrate
// adds the column: SetupChatRevisions gives each its id, and the sequence
// then hands out a revision above every stored one. Running it again
// changes nothing.
func TestSetupChatRevisions_BackfillsOldMessages(t *testing.T) {
	tx := testutil.BeginTx(t, testutil.OpenDB(t))
	group, err := services.NewGroupService(tx).CreateGroup("Zzz Chat Revisions", services.DefaultTeamSpecs)
	if err != nil {
		t.Fatal(err)
	}
	author, err := services.NewPlayerService(tx).CreatePlayer("Zzz Chat Revisions Author")
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, text := range []string{"before revisions", "also before"} {
		var id int64
		if err := tx.Raw(`INSERT INTO chat_messages (group_id, author_id, text, revision, created_at) VALUES (?, ?, ?, 0, now()) RETURNING id`, group.ID, author, text).Scan(&id).Error; err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}

	for run := 0; run < 2; run++ {
		if err := database.SetupChatRevisions(tx); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
	}
	var messages []models.ChatMessage
	if err := tx.Where("id IN ?", ids).Order("id").Find(&messages).Error; err != nil {
		t.Fatal(err)
	}
	for _, message := range messages {
		if message.Revision != message.ID {
			t.Errorf("message %d has revision %d, want its id", message.ID, message.Revision)
		}
	}
	var next int64
	if err := tx.Raw(`SELECT nextval('` + models.ChatMessageRevisionSequence + `')`).Scan(&next).Error; err != nil {
		t.Fatal(err)
	}
	if next <= ids[len(ids)-1] {
		t.Errorf("next revision %d is not above the backfilled %d", next, ids[len(ids)-1])
	}
}
