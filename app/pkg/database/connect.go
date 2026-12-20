package database

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"

	"app/internal/models"

	_ "github.com/lib/pq"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// schemaMigrationLockKey is an arbitrary, fixed Postgres advisory-lock key
// used to serialize applySchema across every process that might run it
// concurrently against the same database. Two cases hit this in practice:
// several backend replicas each calling InitDB() on startup in production,
// and `go test ./...` in CI, where each package (internal/services,
// internal/handlers, ...) is its own test binary and runs concurrently by
// default — testutil.OpenDB's sync.Once only dedupes InitDB calls *within*
// one package's binary, not across them. Without serializing, two processes
// can both see a table as "not yet created" and issue a concurrent
// CREATE TABLE, which Postgres doesn't fully serialize on its own: one loses
// a race on the implicit row type it registers in pg_type, surfacing as
// "duplicate key value violates unique constraint pg_type_typname_nsp_index"
// (SQLSTATE 23505) — not an app bug, just two DDL statements arriving at
// once. The numeric value itself is arbitrary; it only needs to be stable
// and unlikely to collide with an unrelated advisory lock in this database
// (nothing else in this codebase takes one).
const schemaMigrationLockKey = 726750310

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// appDSN is what the running app queries through. A managed provider (Neon and
// friends) hands out a single connection URL rather than a set of discrete
// fields, so DATABASE_URL wins whenever it's set; the DB_HOST/DB_PORT/... path
// below stays the default for the local docker-compose Postgres, which has no
// TLS and therefore keeps sslmode=disable.
func appDSN() string {
	if url := os.Getenv("DATABASE_URL"); url != "" {
		return url
	}

	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		getEnv("DB_HOST", "db"),
		getEnv("DB_PORT", "5432"),
		getEnv("DB_USER", "calciotto"),
		os.Getenv("DB_PASSWORD"),
		getEnv("DB_NAME", "calciotto"),
	)
}

// appDialector opens the app's pool with pgx's simple protocol, so no
// statement is ever prepared on the server. By default pgx prepares and
// caches every query per connection, and in production that connection is
// Neon's pooler (DATABASE_URL), which shares a prepared statement between
// every client sending the same query text. After a migration adds a column,
// a `SELECT *` prepared before it fails on every run with "cached plan must
// not change result type" (SQLSTATE 0A000) for as long as the pooler keeps
// the server connection that prepared it. That is what took the
// notifications tick down for about 15 minutes after #76 added
// matches.motm_notified_at, until it cleared on its own. The
// cost is re-planning each query, negligible at this app's traffic. The
// migration connection (DATABASE_URL_UNPOOLED, see migrate) only runs DDL and
// is closed after startup, so it keeps the default.
func appDialector(dsn string) gorm.Dialector {
	return postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true})
}

// migrate applies the schema. When a separate direct URL is configured it opens
// its own short-lived connection for the DDL and closes it again, so exactly one
// pool — the app's — outlives startup; otherwise it reuses the pool it's given.
// Either way, applySchema itself only runs while withSchemaMigrationLock holds
// the advisory lock — see schemaMigrationLockKey for why.
func migrate(appDB *gorm.DB, dsn, unpooled string) error {
	if unpooled == "" || unpooled == dsn {
		return withSchemaMigrationLock(appDB, applySchema)
	}

	db, err := gorm.Open(postgres.Open(unpooled), &gorm.Config{})
	if err != nil {
		return err
	}
	defer func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	}()

	return withSchemaMigrationLock(db, applySchema)
}

// withSchemaMigrationLock pins a single physical connection out of db's pool,
// holds schemaMigrationLockKey on it for the duration of fn, and releases it
// afterwards. A session-level advisory lock is tied to whichever connection
// took it, so fn must keep running on that same connection throughout —
// which is why fn receives a *gorm.DB backed by the pinned *sql.Conn
// (gorm.io/driver/postgres.Config.Conn accepts one directly) rather than the
// pool-backed db passed in, which could hand fn's own queries a different
// physical connection than the one holding the lock. A concurrent caller
// elsewhere — another process, another `go test` package — blocks inside
// pg_advisory_lock until this one releases, so schema application across
// every process sharing this database is fully serialized rather than merely
// made less likely to race.
func withSchemaMigrationLock(db *gorm.DB, fn func(*gorm.DB) error) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}

	ctx := context.Background()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", schemaMigrationLockKey); err != nil {
		return err
	}
	defer func() {
		if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", schemaMigrationLockKey); err != nil {
			log.Printf("warning: failed to release schema migration advisory lock: %v", err)
		}
	}()

	connDB, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{})
	if err != nil {
		return err
	}
	return fn(connDB)
}

func applySchema(db *gorm.DB) error {
	// Before AutoMigrate, which would add the column without the backfill.
	if err := AddPredictionsSettledNotifiedAt(db); err != nil {
		return err
	}

	// Auto-migration des modèles pour créer les tables
	// Match's four scheduling columns (added with the sign-up feature) need no
	// backfill of their own: they are all nullable, and NULL is exactly the
	// "this match was never scheduled" state every pre-existing match is in —
	// unlike GroupMembership.IsFavorite below, whose non-null default(false)
	// broke an invariant and had to be repaired.
	// NotificationPreference needs no backfill: no row for a (player, type)
	// means that notification is on, which is what every existing player
	// should get. See models.NotificationPreference.
	// Before AutoMigrate, which would add the column without its backfill.
	if err := AddMotmNotifiedAt(db); err != nil {
		return err
	}
	// Before AutoMigrate too: it reads teams.colour to fill teams.position.
	if err := ReplaceTeamColourWithPosition(db); err != nil {
		return err
	}
	if err := db.AutoMigrate(&models.Group{}, &models.Player{}, &models.Team{}, &models.Match{}, &models.MatchPlayer{}, &models.MatchRegistration{}, &models.MatchVote{}, &models.MatchPrediction{}, &models.GroupMembership{}, &models.PasswordResetToken{}, &models.AuthSession{}, &models.Passkey{}, &models.PasskeyChallenge{}, &models.PlayerFeature{}, &models.GroupFeature{}, &models.PushSubscription{}, &models.NotificationPreference{}, &models.ChatMessage{}, &models.ChatReaction{}, &models.ChatMute{}, &models.PendingSignup{}); err != nil {
		return err
	}
	if err := db.Exec("CREATE INDEX IF NOT EXISTS idx_matches_group_date_id ON matches (group_id, date DESC, id DESC)").Error; err != nil {
		return err
	}

	log.Println("Tables created successfully!")

	// Player.Name used to carry a uniqueIndex tag (see PlayerService.CreatePlayer's
	// duplicate check). AuthService.SignupNewPlayer deliberately allows two
	// accounts to share a display name, so the tag was dropped from the model —
	// but AutoMigrate only ever adds schema, it never removes an index that's no
	// longer declared. A database created before this change keeps the old
	// idx_players_name constraint forever unless it's dropped explicitly here.
	if err := db.Exec(`DROP INDEX IF EXISTS idx_players_name`).Error; err != nil {
		return err
	}

	// GroupMembership.Role used to have "owner" as its privileged value, with
	// exactly one owner per group. The model now uses "admin" (models.RoleAdmin)
	// and allows several per group — but renaming the Go constant does nothing
	// to rows already stored: AutoMigrate only ever touches schema, never data.
	// Without this rewrite every pre-existing group would keep role = 'owner',
	// which no longer matches models.RoleAdmin, so its creator would be locked
	// out of every admin-gated action (removing a member, changing a role,
	// creating a match, editing scores) with no admin left able to grant it
	// back. Idempotent: after the first run no 'owner' row is left to update.
	if err := db.Exec(`UPDATE group_memberships SET role = 'admin' WHERE role = 'owner'`).Error; err != nil {
		return err
	}

	// GroupMembership.IsFavorite is new: AutoMigrate adds the column with its
	// declared default (false) for every existing row, leaving every
	// pre-existing player with zero favorites — breaking the "always exactly
	// one, as long as you belong to at least one group" invariant the rest of
	// GroupMembershipService relies on (AddPlayerToGroupWithRole only grants it
	// to a brand-new player's very first membership, which doesn't help anyone
	// who already had memberships before this column existed). Backfill: for
	// every player with no favorite yet, promote their oldest membership
	// (DISTINCT ON ... ORDER BY player_id, created_at picks exactly that row
	// per player). Idempotent — after the first run every player already has a
	// favorite, so the NOT EXISTS guard makes this a no-op on every later start.
	if err := db.Exec(`
		UPDATE group_memberships gm
		SET is_favorite = true
		FROM (
			SELECT DISTINCT ON (player_id) id
			FROM group_memberships
			ORDER BY player_id, created_at ASC
		) AS oldest
		WHERE gm.id = oldest.id
		AND NOT EXISTS (
			SELECT 1 FROM group_memberships gm2
			WHERE gm2.player_id = gm.player_id AND gm2.is_favorite = true
		)
	`).Error; err != nil {
		return err
	}

	// Match.CreatedAt is new too, and — unlike the four scheduling columns
	// added alongside it originally — genuinely can't be left NULL: it is a
	// plain time.Time, not a pointer, and GORM errors scanning a NULL column
	// into one on every later read of a pre-existing match. AutoMigrate adds
	// the column with no default, so every row that existed before this
	// backfill runs needs one filled in by hand. Date (the calendar day the
	// match was already recorded for) is the closest available stand-in for
	// "when this row was created" — it isn't the real creation instant, but
	// the Man of the Match voting window this field feeds only cares whether
	// 24 hours have passed, and a match that's been sitting in the database
	// since before this column existed is, for every one of them, already
	// long past that regardless of which of the two timestamps is used.
	// Idempotent — after the first run no NULL is left to update.
	if err := db.Exec(`UPDATE matches SET created_at = date::timestamptz WHERE created_at IS NULL`).Error; err != nil {
		return err
	}

	// Invite codes used to expire 7 days after they were generated. They now
	// stay valid until an admin generates a new one or revokes it, so every
	// code still active gets no expiry. A revoked code (expiry in the past)
	// stays revoked. Idempotent: after the first run nothing matches.
	if err := db.Exec(`UPDATE groups SET invite_expires_at = ? WHERE invite_expires_at > now() AND invite_expires_at < ?`,
		models.InviteNeverExpires, models.InviteNeverExpires).Error; err != nil {
		return err
	}

	if err := SetupChatRevisions(db); err != nil {
		return err
	}

	return BackfillResultRecordedAt(db)
}

// AddPredictionsSettledNotifiedAt adds matches.predictions_settled_notified_at
// to an existing matches table and backfills it in the same transaction, so
// the column can never be there without its backfill, even if the process
// dies halfway. A database that already has the column, or has no matches
// table yet (a fresh one, which AutoMigrate creates with the column), is
// left to AutoMigrate.
func AddPredictionsSettledNotifiedAt(db *gorm.DB) error {
	migrator := db.Migrator()
	if !migrator.HasTable(&models.Match{}) || migrator.HasColumn(&models.Match{}, "PredictionsSettledNotifiedAt") {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`ALTER TABLE matches ADD COLUMN IF NOT EXISTS predictions_settled_notified_at timestamptz`).Error; err != nil {
			return err
		}
		return BackfillPredictionsSettledNotifiedAt(tx)
	})
}

// BackfillPredictionsSettledNotifiedAt marks every match whose result is
// already recorded as settled-and-notified. Until this column existed, the
// score save itself sent predictions_settled; now the tick sends it
// PredictionsSettledDelay after ResultRecordedAt to every match whose
// predictions_settled_notified_at is NULL. Without this, the first tick
// after the deploy would announce again every result recorded in the last
// PredictionsSettledWindow (the tick's own bound, which already leaves
// older results alone). It runs only with the statement that adds the
// column (AddPredictionsSettledNotifiedAt), never on a later start: there,
// a NULL on a recorded result is a notification still waiting for its
// tick, and filling it would swallow it. Each match gets its own
// result_recorded_at, the closest record of when it was settled.
func BackfillPredictionsSettledNotifiedAt(db *gorm.DB) error {
	return db.Exec(`
		UPDATE matches SET predictions_settled_notified_at = result_recorded_at
		WHERE result_recorded_at IS NOT NULL
		  AND predictions_settled_notified_at IS NULL
	`).Error
}

// BackfillResultRecordedAt marks old scheduled matches as recorded.
// Match.ResultRecordedAt is set by MatchService.UpdateMatch the first time
// an admin saves a scheduled match at or after kick-off — but only from the
// release that added it on. A scheduled match played and scored before
// that keeps NULL, which the Pronostic page reads as "Awaiting result"
// forever. Every such match with a composed roster (both teams have a
// player) is treated as already recorded. Bounded by
// resultRecordedAtCutoff rather than "kick-off has passed": on a match
// after the cutoff, NULL is meaningful (the score really isn't in yet), and
// filling it here on every startup would settle it at 0-0. No prediction
// can exist on a match that kicked off before the cutoff, so this changes
// no standing. Idempotent — after the first run no such NULL is left.
func BackfillResultRecordedAt(db *gorm.DB) error {
	return db.Exec(`
		UPDATE matches SET result_recorded_at = scheduled_at
		WHERE result_recorded_at IS NULL
		  AND scheduled_at IS NOT NULL
		  AND scheduled_at < ?
		  AND (SELECT COUNT(DISTINCT team_id) FROM match_players WHERE match_players.match_id = matches.id) = 2
	`, resultRecordedAtCutoff).Error
}

// resultRecordedAtCutoff is when Match.ResultRecordedAt reached production
// (the end of the deploy of the match predictions feature, #33): before it,
// saving a score didn't set the column. See BackfillResultRecordedAt.
var resultRecordedAtCutoff = time.Date(2026, time.November, 11, 15, 41, 0, 0, time.UTC)

func InitDB() (*gorm.DB, error) {
	return initDB(appDSN(), os.Getenv("DATABASE_URL_UNPOOLED"))
}

// InitLocalPerfDB is reserved for fixtures in a disposable local database.
// Both schema migrations and fixture writes use the same loopback connection.
func InitLocalPerfDB() (*gorm.DB, error) {
	if os.Getenv("DATABASE_URL") != "" || os.Getenv("DATABASE_URL_UNPOOLED") != "" {
		return nil, errors.New("unset DATABASE_URL and DATABASE_URL_UNPOOLED before running perfsetup")
	}
	const databaseName = "calciotto_perf"
	host := net.ParseIP(os.Getenv("DB_HOST"))
	if !host.IsLoopback() || os.Getenv("DB_NAME") != databaseName {
		return nil, errors.New("perfsetup requires a loopback IP in DB_HOST and DB_NAME=calciotto_perf")
	}
	port, err := strconv.ParseUint(getEnv("DB_PORT", "5432"), 10, 16)
	if err != nil || port == 0 {
		return nil, errors.New("invalid local DB_PORT")
	}
	dsn := url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(host.String(), strconv.FormatUint(port, 10)),
		User:     url.UserPassword(getEnv("DB_USER", databaseName), os.Getenv("DB_PASSWORD")),
		Path:     "/" + databaseName,
		RawQuery: "sslmode=disable",
	}
	return initDB(dsn.String(), "")
}

func initDB(dsn, unpooled string) (*gorm.DB, error) {
	db, err := gorm.Open(appDialector(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	log.Println("Successfully connected to the database!")

	if err := migrate(db, dsn, unpooled); err != nil {
		log.Fatal(err)
	}

	return db, nil
}
