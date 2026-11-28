package services_test

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app/internal/models"
	"app/internal/services"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// countingEnv is a notificationEnv whose services go through a second handle
// on the same transaction that counts every SQL statement it runs, wired the
// way main.go wires them (writes invalidate the tick's schedule).
type countingEnv struct {
	*notificationEnv
	queries       atomic.Int64
	registrations *services.MatchRegistrationService
}

func newCountingEnv(t *testing.T) *countingEnv {
	t.Helper()
	env := newNotificationEnv(t)
	c := &countingEnv{notificationEnv: env}
	counted, err := gorm.Open(postgres.New(postgres.Config{Conn: env.tx.Statement.ConnPool}), &gorm.Config{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	count := func(*gorm.DB) { c.queries.Add(1) }
	callbacks := counted.Callback()
	for name, register := range map[string]func(string, func(*gorm.DB)) error{
		"query":  func(n string, f func(*gorm.DB)) error { return callbacks.Query().Before("gorm:query").Register(n, f) },
		"create": func(n string, f func(*gorm.DB)) error { return callbacks.Create().Before("gorm:create").Register(n, f) },
		"update": func(n string, f func(*gorm.DB)) error { return callbacks.Update().Before("gorm:update").Register(n, f) },
		"delete": func(n string, f func(*gorm.DB)) error { return callbacks.Delete().Before("gorm:delete").Register(n, f) },
		"row":    func(n string, f func(*gorm.DB)) error { return callbacks.Row().Before("gorm:row").Register(n, f) },
		"raw":    func(n string, f func(*gorm.DB)) error { return callbacks.Raw().Before("gorm:raw").Register(n, f) },
	} {
		if err := register("test:count_"+name, count); err != nil {
			t.Fatalf("register %s callback: %v", name, err)
		}
	}

	env.matches = services.NewMatchService(counted)
	env.notifications = services.NewNotificationService(counted, env.sender, env.matches)
	env.notifications.Dispatch = func(work func()) { work() }
	env.matches.Notifier = env.notifications
	env.matches.ScheduleChanged = env.notifications.InvalidateSchedule
	c.registrations = services.NewMatchRegistrationService(counted)
	c.registrations.ScheduleChanged = env.notifications.InvalidateSchedule
	return c
}

// tick runs TickIfDue at `at` and reports its result and how many SQL
// statements it ran.
func (c *countingEnv) tick(t *testing.T, at time.Time) (services.TickResult, int64) {
	t.Helper()
	before := c.queries.Load()
	result, err := c.notifications.TickIfDue(at)
	if err != nil {
		t.Fatalf("TickIfDue: %v", err)
	}
	return result, c.queries.Load() - before
}

// wantSkipped asserts a tick at `at` ran no SQL at all.
func (c *countingEnv) wantSkipped(t *testing.T, at time.Time) {
	t.Helper()
	result, queries := c.tick(t, at)
	if !result.Skipped || queries != 0 {
		t.Errorf("tick at %v: skipped = %v after %d SQL statements, want skipped with none", at, result.Skipped, queries)
	}
}

// wantRan asserts a tick at `at` read the database, and returns its result.
func (c *countingEnv) wantRan(t *testing.T, at time.Time) services.TickResult {
	t.Helper()
	result, queries := c.tick(t, at)
	if result.Skipped || queries == 0 {
		t.Errorf("tick at %v: skipped = %v after %d SQL statements, want a full tick", at, result.Skipped, queries)
	}
	return result
}

// nextDue is the due time the service remembers; it fails the test when
// none is known.
func (c *countingEnv) nextDue(t *testing.T) *time.Time {
	t.Helper()
	next, known := c.notifications.ScheduledNextDue()
	if !known {
		t.Fatal("no next due time is known")
	}
	return next
}

// The heart of it: once a tick has worked out the next due time, every tick
// before it runs no SQL at all, so Neon can suspend; the tick at it sends the
// notification once, and the ones after it are silent again.
func TestTickIfDue_Integration_NoQueryUntilDue(t *testing.T) {
	c := newCountingEnv(t)
	_, endpoint := c.member(t, "Reader", true)
	now := time.Now().Truncate(time.Microsecond) // what Postgres keeps
	opensAt := now.Add(2 * time.Hour)
	matchID := c.scheduledMatch(t, now.Add(72*time.Hour), opensAt, 10)

	c.wantRan(t, now) // first tick of the process: loads once
	next := c.nextDue(t)
	if next == nil || next.After(opensAt) {
		t.Fatalf("next due = %v, want at the latest %v (sign-ups open)", next, opensAt)
	}
	if !next.Equal(opensAt) {
		t.Skipf("the database holds another notification due at %v, before this test's", next)
	}

	c.wantSkipped(t, now)
	c.wantSkipped(t, now.Add(time.Minute))
	c.wantSkipped(t, opensAt.Add(-time.Second))
	if len(c.sender.sent) != 0 {
		t.Fatalf("sent %+v before anything was due", c.sender.sent)
	}

	// now >= due: the tick runs and sends, once.
	result := c.wantRan(t, opensAt)
	if result.RegistrationOpen != 1 || len(c.sender.sent[endpoint]) != 1 || c.sender.sent[endpoint][0].URL != services.MatchDeepLink(matchID) {
		t.Fatalf("tick at the due time: %+v, sent %+v; want one registration_open", result, c.sender.sent)
	}
	c.wantSkipped(t, opensAt.Add(time.Minute))
	c.wantSkipped(t, opensAt.Add(2*time.Minute))
	if got := len(c.sender.sent[endpoint]); got != 1 {
		t.Errorf("registration_open sent %d times, want once", got)
	}
	if next := c.nextDue(t); next == nil || !next.Equal(now.Add(72*time.Hour).Add(-services.KickoffReminderLead)) {
		t.Errorf("next due after sign-ups = %v, want the kick-off reminder", next)
	}
}

// Many ticks at once (a slow tick overlapping the next minute's call, or a
// retrying scheduler): one of them loads, the others wait for it and skip,
// and the notification goes out once.
func TestTickIfDue_Integration_ConcurrentTicksLoadOnceAndSendOnce(t *testing.T) {
	c := newCountingEnv(t)
	_, endpoint := c.member(t, "Reader", true)
	now := time.Now().Truncate(time.Microsecond)                             // what Postgres keeps
	c.scheduledMatch(t, now.Add(72*time.Hour), now.Add(-10*time.Minute), 10) // open now

	const ticks = 8
	var wg sync.WaitGroup
	var ran atomic.Int64
	errs := make(chan error, ticks)
	for range ticks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := c.notifications.TickIfDue(now)
			if err != nil {
				errs <- err
				return
			}
			if !result.Skipped {
				ran.Add(1)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("TickIfDue: %v", err)
	}
	if got := ran.Load(); got != 1 {
		t.Errorf("%d ticks read the database, want exactly one", got)
	}
	if got := messagesOfType(c.sender.sent[endpoint], services.PushTypeRegistrationOpen); len(got) != 1 {
		t.Errorf("registration_open sent %d times, want once", len(got))
	}
}

// Writes through the app move the due time: each invalidates, the next tick
// reads the database again (once), and a notification the old schedule did
// not know about goes out on time.
func TestTickIfDue_Integration_WritesInvalidate(t *testing.T) {
	c := newCountingEnv(t)
	alice, aliceEndpoint := c.member(t, "Alice", true)
	bob, _ := c.member(t, "Bob", true)
	now := time.Now().Truncate(time.Microsecond) // what Postgres keeps
	kickoff := now.Add(9 * time.Hour)
	matchID := c.scheduledMatch(t, kickoff, now.Add(-72*time.Hour), 10) // opened long ago: nothing to announce

	c.wantRan(t, now) // the creation invalidated anyway
	c.wantSkipped(t, now.Add(time.Minute))

	t.Run("roster save", func(t *testing.T) {
		if err := c.matches.UpdateMatch(matchID, c.groupID, []models.TeamWithPlayers{
			{ID: c.teamA.ID, Players: []models.PlayerCustom{{ID: alice}}},
			{ID: c.teamB.ID, Players: []models.PlayerCustom{{ID: bob}}},
		}); err != nil {
			t.Fatalf("UpdateMatch: %v", err)
		}
		// The save claimed team_assigned_notified_at with the real clock.
		var match models.Match
		if err := c.tx.First(&match, "id = ?", matchID).Error; err != nil || match.TeamAssignedNotifiedAt == nil {
			t.Fatalf("team_assigned_notified_at not set (%v)", err)
		}
		opensAt := match.TeamAssignedNotifiedAt.Add(services.PredictionsOpenDelay)

		c.wantRan(t, now.Add(3*time.Minute)) // invalidated: one full tick
		if next := c.nextDue(t); next == nil || next.After(opensAt) {
			t.Fatalf("next due = %v, want predictions_open at %v", next, opensAt)
		}
		c.wantSkipped(t, opensAt.Add(-time.Second))
		c.sender.reset()
		if result := c.wantRan(t, opensAt); result.PredictionsOpen != 1 {
			t.Fatalf("PredictionsOpen = %d, want 1", result.PredictionsOpen)
		}
		c.wantSkipped(t, opensAt.Add(time.Minute))
		if got := messagesOfType(c.sender.sent[aliceEndpoint], services.PushTypePredictionsOpen); len(got) != 1 {
			t.Errorf("predictions_open sent %d times, want once", len(got))
		}
	})

	t.Run("new match", func(t *testing.T) {
		at := now.Add(20 * time.Minute)
		c.wantSkipped(t, at)
		c.sender.reset()
		newID := c.scheduledMatch(t, now.Add(48*time.Hour), at.Add(-time.Minute), 10) // already open
		if result := c.wantRan(t, at); result.RegistrationOpen != 1 {
			t.Errorf("RegistrationOpen = %d, want 1 for the match created since the last tick", result.RegistrationOpen)
		}
		if got := messagesOfType(c.sender.sent[aliceEndpoint], services.PushTypeRegistrationOpen); len(got) != 1 || got[0].URL != services.MatchDeepLink(newID) {
			t.Errorf("sent %+v, want one registration_open for the new match", got)
		}
		c.wantSkipped(t, at.Add(time.Minute))
	})

	t.Run("sign-ups closed and reopened", func(t *testing.T) {
		at := now.Add(30 * time.Minute)
		laterID := c.scheduledMatch(t, now.Add(96*time.Hour), now.Add(5*time.Hour), 10)
		c.wantRan(t, at)
		if next := c.nextDue(t); next == nil || next.After(now.Add(5*time.Hour)) {
			t.Fatalf("next due = %v, want sign-ups of the later match", next)
		}
		if err := c.registrations.CloseRegistrations(laterID, c.groupID); err != nil {
			t.Fatalf("CloseRegistrations: %v", err)
		}
		c.wantRan(t, at.Add(time.Minute))
		if next := c.nextDue(t); next != nil && next.Equal(now.Add(5*time.Hour)) {
			t.Errorf("closed sign-ups still due at %v", next)
		}
		if err := c.registrations.ReopenRegistrations(laterID, c.groupID); err != nil {
			t.Fatalf("ReopenRegistrations: %v", err)
		}
		c.wantRan(t, at.Add(2*time.Minute))
		if next := c.nextDue(t); next == nil || !next.Equal(now.Add(5*time.Hour)) {
			t.Errorf("next due = %v after reopening, want %v", next, now.Add(5*time.Hour))
		}
	})

	t.Run("match deleted", func(t *testing.T) {
		at := now.Add(40 * time.Minute)
		c.wantSkipped(t, at)
		if err := c.matches.DeleteMatch(matchID, c.groupID); err != nil {
			t.Fatalf("DeleteMatch: %v", err)
		}
		c.wantRan(t, at.Add(time.Minute))
	})
}

// A write the app never saw (a cmd/ tool, SQL by hand) is still picked up:
// the tick trusts its due time for TickScheduleMaxAge at most.
func TestTickIfDue_Integration_ReloadsAfterMaxAge(t *testing.T) {
	c := newCountingEnv(t)
	_, endpoint := c.member(t, "Reader", true)
	now := time.Now().Truncate(time.Microsecond) // what Postgres keeps
	c.wantRan(t, now)

	// Behind the app's back: a match whose sign-ups open in an hour.
	kickoff := now.Add(72 * time.Hour)
	opensAt := now.Add(time.Hour)
	maxPlayers := 10
	if err := c.tx.Create(&models.Match{GroupID: c.groupID, Date: models.DateOf(kickoff), ScheduledAt: &kickoff, RegistrationOpensAt: &opensAt, MaxPlayers: &maxPlayers}).Error; err != nil {
		t.Fatalf("create match: %v", err)
	}
	if next, _ := c.notifications.ScheduledNextDue(); next != nil && !next.After(now.Add(services.TickScheduleMaxAge)) {
		t.Skipf("the database holds another notification due at %v", next)
	}
	c.wantSkipped(t, now.Add(services.TickScheduleMaxAge-time.Second))
	// Still within RegistrationOpenWindow of opensAt, so it is announced.
	if result := c.wantRan(t, now.Add(services.TickScheduleMaxAge)); result.RegistrationOpen != 1 {
		t.Errorf("RegistrationOpen = %d, want the match written behind the app's back announced", result.RegistrationOpen)
	}
	if got := messagesOfType(c.sender.sent[endpoint], services.PushTypeRegistrationOpen); len(got) != 1 {
		t.Errorf("registration_open sent %d times, want once", len(got))
	}
}

// A tick that fails keeps no due time: the next one runs in full and retries,
// as every tick did before.
func TestTickIfDue_Integration_FailedTickRetries(t *testing.T) {
	env := newNotificationEnv(t)
	failing, err := gorm.Open(postgres.New(postgres.Config{Conn: env.tx.Statement.ConnPool}), &gorm.Config{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	injected := errors.New("injected query failure")
	var fail atomic.Bool
	fail.Store(true)
	var queries atomic.Int64
	if err := failing.Callback().Query().After("gorm:query").Register("test:fail_kickoff", func(db *gorm.DB) {
		queries.Add(1)
		if fail.Load() && strings.Contains(db.Statement.SQL.String(), "kickoff_reminder_notified_at IS NULL") {
			db.AddError(injected)
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}
	notifications := services.NewNotificationService(failing, env.sender, services.NewMatchService(failing))
	now := time.Now().Truncate(time.Microsecond) // what Postgres keeps

	if _, err := notifications.TickIfDue(now); !errors.Is(err, injected) {
		t.Fatalf("TickIfDue error = %v, want the injected failure", err)
	}
	if _, known := notifications.ScheduledNextDue(); known {
		t.Fatal("a failed tick must not keep a due time")
	}
	fail.Store(false)
	before := queries.Load()
	result, err := notifications.TickIfDue(now.Add(time.Minute))
	if err != nil || result.Skipped || queries.Load() == before {
		t.Fatalf("tick after a failure: %+v, %v, %d queries; want a full tick", result, err, queries.Load()-before)
	}
	if _, known := notifications.ScheduledNextDue(); !known {
		t.Error("a successful tick must keep a due time")
	}
}
