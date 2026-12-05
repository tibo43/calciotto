package database

import (
	"fmt"

	"app/internal/models"

	"gorm.io/gorm"
)

// SetupChatRevisions creates the sequence ChatMessage.Revision is drawn from
// and backfills the messages posted before revisions existed. AutoMigrate
// adds the column with 0 on every existing row; each of those gets its own
// id as revision (ids already order the thread), and the sequence then moves
// past the highest one so the next write gets a higher revision than any
// stored. Idempotent: once no row has revision 0 it only makes sure the
// sequence exists.
func SetupChatRevisions(db *gorm.DB) error {
	if err := db.Exec(fmt.Sprintf(`CREATE SEQUENCE IF NOT EXISTS %s`, models.ChatMessageRevisionSequence)).Error; err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE chat_messages SET revision = id WHERE revision = 0`)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		return tx.Exec(fmt.Sprintf(
			`SELECT setval('%s', GREATEST((SELECT MAX(revision) FROM chat_messages), (SELECT last_value FROM %s)))`,
			models.ChatMessageRevisionSequence, models.ChatMessageRevisionSequence)).Error
	})
}
