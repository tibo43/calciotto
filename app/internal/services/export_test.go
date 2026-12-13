package services

import "time"

// ScheduledNextDue exposes what TickIfDue remembers, for the black-box tests:
// the next due time (nil when nothing is owed) and whether one is known.
func (s *NotificationService) ScheduledNextDue() (*time.Time, bool) {
	s.schedule.mu.Lock()
	defer s.schedule.mu.Unlock()
	return s.schedule.next, s.schedule.known
}
