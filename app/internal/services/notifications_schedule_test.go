package services

import (
	"testing"
	"time"

	"app/internal/models"
)

// Each due time notificationDueTimes reports must be the first instant the
// tick's own rule sends that notification: not due a nanosecond before, due
// at it. A due time too late would make the tick skip a notification it
// owes; too early only costs a tick that finds nothing.
func TestNotificationDueTimes_MatchTheTickRules(t *testing.T) {
	kickoff := time.Date(2026, 12, 3, 19, 45, 0, 0, time.UTC)
	assigned := kickoff.Add(-5 * time.Hour)
	recorded := kickoff.Add(2 * time.Hour)

	t.Run("predictions_open after the delay", func(t *testing.T) {
		match := models.Match{ScheduledAt: &kickoff, TeamAssignedNotifiedAt: &assigned}
		at, ok := predictionsOpenDueAt(match)
		if !ok || !at.Equal(assigned.Add(PredictionsOpenDelay)) {
			t.Fatalf("predictionsOpenDueAt = %v, %v; want %v", at, ok, assigned.Add(PredictionsOpenDelay))
		}
		if predictionsOpenDue(match, at.Add(-time.Nanosecond)) || !predictionsOpenDue(match, at) {
			t.Errorf("predictionsOpenDue does not start at %v", at)
		}
	})

	t.Run("predictions_open right away before an early kick-off", func(t *testing.T) {
		late := kickoff.Add(-3 * time.Minute)
		match := models.Match{ScheduledAt: &kickoff, TeamAssignedNotifiedAt: &late}
		at, ok := predictionsOpenDueAt(match)
		if !ok || !at.Equal(late) || !predictionsOpenDue(match, at) {
			t.Errorf("predictionsOpenDueAt = %v, %v; want %v, due at once", at, ok, late)
		}
	})

	t.Run("predictions_open not owed", func(t *testing.T) {
		for name, match := range map[string]models.Match{
			"no team yet":   {ScheduledAt: &kickoff},
			"already sent":  {ScheduledAt: &kickoff, TeamAssignedNotifiedAt: &assigned, PredictionsOpenNotifiedAt: &assigned},
			"after kickoff": {ScheduledAt: &kickoff, TeamAssignedNotifiedAt: &kickoff},
			"unscheduled":   {TeamAssignedNotifiedAt: &assigned},
		} {
			if at, ok := predictionsOpenDueAt(match); ok {
				t.Errorf("%s: predictionsOpenDueAt = %v, want not owed", name, at)
			}
		}
	})

	t.Run("predictions_settled", func(t *testing.T) {
		match := models.Match{ScheduledAt: &kickoff, ResultRecordedAt: &recorded, MotmNotifiedAt: &recorded, KickoffReminderNotifiedAt: &kickoff, RegistrationOpenNotifiedAt: &kickoff}
		due := notificationDueTimes(match)
		if len(due) != 1 || !due[0].Equal(recorded.Add(PredictionsSettledDelay)) {
			t.Fatalf("due = %v, want only %v", due, recorded.Add(PredictionsSettledDelay))
		}
		if predictionsSettledDue(match, due[0].Add(-time.Nanosecond)) || !predictionsSettledDue(match, due[0]) {
			t.Errorf("predictionsSettledDue does not start at %v", due[0])
		}
	})

	t.Run("motm_announced, scheduled and not", func(t *testing.T) {
		for name, match := range map[string]models.Match{
			"scheduled":   {Date: models.DateOf(kickoff), ScheduledAt: &kickoff, KickoffReminderNotifiedAt: &kickoff, RegistrationOpenNotifiedAt: &kickoff},
			"unscheduled": {Date: models.Date(time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC))},
		} {
			due := notificationDueTimes(match)
			if len(due) != 1 {
				t.Fatalf("%s: due = %v, want one time", name, due)
			}
			if motmAnnounceDue(match, due[0].Add(-time.Nanosecond)) || !motmAnnounceDue(match, due[0]) {
				t.Errorf("%s: motmAnnounceDue does not start at %v", name, due[0])
			}
		}
	})

	t.Run("registration_open and kickoff_reminder", func(t *testing.T) {
		opens := kickoff.Add(-72 * time.Hour)
		match := models.Match{ScheduledAt: &kickoff, RegistrationOpensAt: &opens, MotmNotifiedAt: &kickoff}
		due := notificationDueTimes(match)
		if len(due) != 2 || !due[0].Equal(opens) || !due[1].Equal(kickoff.Add(-KickoffReminderLead)) {
			t.Errorf("due = %v, want sign-ups at %v and the reminder at %v", due, opens, kickoff.Add(-KickoffReminderLead))
		}
		closed := match
		closed.RegistrationsClosedAt = &opens
		if due := notificationDueTimes(closed); len(due) != 1 {
			t.Errorf("closed sign-ups: due = %v, want only the reminder", due)
		}
	})

	t.Run("nothing owed", func(t *testing.T) {
		match := models.Match{ScheduledAt: &kickoff, ResultRecordedAt: &recorded, MotmNotifiedAt: &recorded,
			KickoffReminderNotifiedAt: &kickoff, RegistrationOpenNotifiedAt: &kickoff, PredictionsSettledNotifiedAt: &recorded}
		if due := notificationDueTimes(match); len(due) != 0 {
			t.Errorf("due = %v, want nothing", due)
		}
	})
}

func TestTickSchedule_Fresh(t *testing.T) {
	now := time.Date(2026, 11, 28, 20, 0, 0, 0, time.UTC)
	next := now.Add(time.Hour)

	var c tickSchedule
	if c.fresh(now) {
		t.Fatal("the zero value must not be fresh: the first tick of a process runs in full")
	}

	c.known, c.knownAt, c.next = true, now, &next
	cases := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"before the next due time", next.Add(-time.Nanosecond), true},
		{"at the next due time", next, false},
		{"after the next due time", next.Add(time.Minute), false},
		{"clock went back", now.Add(-time.Second), false},
	}
	for _, tc := range cases {
		if got := c.fresh(tc.at); got != tc.want {
			t.Errorf("%s: fresh = %v, want %v", tc.name, got, tc.want)
		}
	}

	c.next = nil
	if !c.fresh(now.Add(TickScheduleMaxAge - time.Nanosecond)) {
		t.Error("nothing owed: fresh until TickScheduleMaxAge")
	}
	if c.fresh(now.Add(TickScheduleMaxAge)) {
		t.Error("nothing owed: not fresh from TickScheduleMaxAge on")
	}

	c.generation.Add(1)
	if c.fresh(now.Add(time.Second)) {
		t.Error("an invalidation must make the next tick run in full")
	}
}

// The safety reload must leave Neon time to suspend between two of them
// (its suspend delay is five minutes) and come before the shortest window a
// notification has, so a missed write still gets its notification out.
func TestTickScheduleMaxAge_Bounds(t *testing.T) {
	if TickScheduleMaxAge < time.Hour || TickScheduleMaxAge >= RegistrationOpenWindow {
		t.Errorf("TickScheduleMaxAge = %v, want at least an hour and under RegistrationOpenWindow (%v)", TickScheduleMaxAge, RegistrationOpenWindow)
	}
}
