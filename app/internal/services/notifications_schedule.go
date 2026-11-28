package services

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"app/internal/models"
)

// Keeping the database asleep between notifications.
//
// cron-job.org calls the tick every minute, and Neon suspends the database
// only after five minutes without a query. A tick that queried on every call
// kept it awake around the clock and used up the free plan's compute.
// TickIfDue, which the route calls, remembers when the next time-driven
// notification falls due and answers without a single query until then, so
// between notifications the HTTP call reaches the backend and nothing else.
//
// The remembered time is only a hint for skipping work: whatever runs is the
// full Tick, which reads the database as before, and every notification is
// still claimed with UPDATE ... WHERE ... IS NULL (claim), so nothing is sent
// twice and a tick that comes late still sends what is due. What a wrong hint
// could cost is a notification sent late or, past its window, not at all,
// which is why it is thrown away:
//   - when the process starts (Koyeb restart, deploy, wake-up): the first tick
//     runs in full and works the next due time out, once, under the mutex;
//   - on every write that can move a due time (InvalidateSchedule, called by
//     MatchService, MatchRegistrationService and rosterSaved): the next tick
//     runs in full;
//   - when a tick fails, or a match it had to send could not be read: the next
//     tick runs in full and retries, as every tick did before;
//   - and, whatever happens, TickScheduleMaxAge after the last full tick, which
//     bounds what a write that bypassed the app (a cmd/ tool, SQL by hand)
//     can delay.
//
// A full tick at now handles everything due at or before now, so the next due
// time it remembers is the first one strictly after now. A notification that
// was due but could not go out (a predictions notification on a one-sided
// roster) waits for the roster save that completes it, which invalidates.

// TickScheduleMaxAge is the longest the tick trusts its remembered due time
// before reading the database again anyway. Each such read wakes Neon for
// about five minutes (its suspend delay), so this costs at most six wake-ups
// a day, around 15 compute hours a month if nothing else woke it, against
// the ~400 hours of a database that never slept. It stays under
// RegistrationOpenWindow (6 h), the shortest window a time-driven
// notification has, so a match created by a write the app never saw still
// gets its sign-ups notification. The kick-off reminder and predictions_open
// are only owed until kick-off: those depend on the app's own writes
// invalidating, which they do.
const TickScheduleMaxAge = 4 * time.Hour

// tickSchedule is what TickIfDue remembers between calls. The zero value is
// "nothing known yet", so the first tick of a process always runs in full.
type tickSchedule struct {
	// mu serializes ticks: a second tick arriving while one runs waits, then
	// finds the fresh due time and skips, instead of running the same work.
	mu sync.Mutex
	// generation counts InvalidateSchedule calls. It is atomic, not under mu,
	// so a write never waits for a running tick (which may be sending pushes).
	generation atomic.Uint64

	known           bool
	knownAt         time.Time  // the tick that worked next out
	knownGeneration uint64     // generation when that tick started
	next            *time.Time // nil: nothing time-driven is owed at all
}

// fresh reports whether a tick at now can be skipped. Called with mu held.
func (c *tickSchedule) fresh(now time.Time) bool {
	if !c.known || c.knownGeneration != c.generation.Load() {
		return false
	}
	if now.Before(c.knownAt) || now.Sub(c.knownAt) >= TickScheduleMaxAge {
		return false
	}
	return c.next == nil || now.Before(*c.next)
}

// InvalidateSchedule tells the tick that a write may have moved a due time:
// the next tick runs in full and works it out again. It never touches the
// database and never blocks, so any write path can call it after committing.
func (s *NotificationService) InvalidateSchedule() {
	s.schedule.generation.Add(1)
}

// TickIfDue runs Tick when a time-driven notification may be due at now, and
// otherwise answers TickResult{Skipped: true} without querying the database
// (see the comment at the top of this file).
func (s *NotificationService) TickIfDue(now time.Time) (TickResult, error) {
	c := &s.schedule
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fresh(now) {
		return TickResult{Skipped: true}, nil
	}

	// Read before the work, so a write committed while this tick runs leaves
	// the schedule stale and the next tick runs in full.
	generation := c.generation.Load()
	c.known = false
	result, err := s.Tick(now)
	if err != nil || result.retry {
		return result, err
	}
	next, err := s.nextDueAfter(now)
	if err != nil {
		return result, fmt.Errorf("next notification due time: %w", err)
	}
	c.known, c.knownAt, c.knownGeneration, c.next = true, now, generation, next
	return result, nil
}

// nextDueAfter is the first time strictly after now at which a time-driven
// notification falls due, or nil when none is owed. Candidates are narrowed
// in one query, then each due time is worked out in Go from the same rules
// the tick applies (notificationDueTimes).
func (s *NotificationService) nextDueAfter(now time.Time) (*time.Time, error) {
	today := now.In(motmLocation)
	motmFrom := time.Date(today.Year(), today.Month(), today.Day()-4, 0, 0, 0, 0, time.UTC)
	var candidates []models.Match
	if err := s.DB.Where(
		"(scheduled_at IS NOT NULL AND registration_open_notified_at IS NULL AND registrations_closed_at IS NULL AND registration_opens_at > ?)"+
			" OR (scheduled_at > ? AND kickoff_reminder_notified_at IS NULL)"+
			" OR (scheduled_at > ? AND team_assigned_notified_at IS NOT NULL AND predictions_open_notified_at IS NULL)"+
			" OR (scheduled_at IS NOT NULL AND predictions_settled_notified_at IS NULL AND result_recorded_at > ?)"+
			" OR (motm_notified_at IS NULL AND date >= ?)",
		now, now, now, now.Add(-PredictionsSettledDelay), models.Date(motmFrom),
	).Find(&candidates).Error; err != nil {
		return nil, err
	}
	var next *time.Time
	for _, match := range candidates {
		for _, at := range notificationDueTimes(match) {
			if at.After(now) && (next == nil || at.Before(*next)) {
				at := at
				next = &at
			}
		}
	}
	return next, nil
}

// notificationDueTimes is when each time-driven notification match still
// owes falls due: the first instant the matching *Due rule (or tick query)
// would send it. Kept next to those rules, and tested against them.
func notificationDueTimes(match models.Match) []time.Time {
	var due []time.Time
	if match.ScheduledAt != nil {
		if match.RegistrationOpenNotifiedAt == nil && match.RegistrationsClosedAt == nil &&
			match.RegistrationOpensAt != nil && match.RegistrationOpensAt.Before(*match.ScheduledAt) {
			due = append(due, *match.RegistrationOpensAt)
		}
		if match.KickoffReminderNotifiedAt == nil {
			due = append(due, match.ScheduledAt.Add(-KickoffReminderLead))
		}
		if at, ok := predictionsOpenDueAt(match); ok {
			due = append(due, at)
		}
		if match.ResultRecordedAt != nil && match.PredictionsSettledNotifiedAt == nil {
			due = append(due, match.ResultRecordedAt.Add(PredictionsSettledDelay))
		}
	}
	if match.MotmNotifiedAt == nil {
		due = append(due, MotmAnnounceAt(match))
	}
	return due
}

// predictionsOpenDueAt is the first instant predictionsOpenDue holds for
// match: PredictionsOpenDelay after its first team_assigned, or that
// team_assigned itself when kick-off comes sooner. ok is false when it is
// not owed (already sent, no team yet, or due only at or after kick-off).
func predictionsOpenDueAt(match models.Match) (time.Time, bool) {
	if match.ScheduledAt == nil || match.TeamAssignedNotifiedAt == nil || match.PredictionsOpenNotifiedAt != nil {
		return time.Time{}, false
	}
	at := match.TeamAssignedNotifiedAt.Add(PredictionsOpenDelay)
	if match.ScheduledAt.Before(at) {
		at = *match.TeamAssignedNotifiedAt
	}
	if !at.Before(*match.ScheduledAt) {
		return time.Time{}, false
	}
	return at, true
}
