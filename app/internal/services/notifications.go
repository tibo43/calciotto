package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"app/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Push notifications: who gets told what, and when.
//
// Seven notifications about a match (scheduled ones only, except
// motm_announced, which follows the vote every match has):
//   - registration_open: the match's sign-up list has opened (every group
//     member not already signed up).
//   - team_assigned: an admin saved a roster that puts the player on a team,
//     or moves them, before kick-off (that player only).
//   - predictions_open: PredictionsOpenDelay after the first save that sent
//     team_assigned for the match, once both teams have a player, so the
//     teams notification is read before this one arrives (every group
//     member, once per match, sent by the tick).
//   - kickoff_reminder: kick-off is at most KickoffReminderLead away (the
//     roster once composed, otherwise the confirmed sign-ups).
//   - motm_announced: the Man of the Match vote has closed, announced at
//     MotmAnnounceAt (at the close for a scheduled match, else 09:00 in
//     Rome on the closing day): the winners, ties included, and every other
//     player who voted (once per match, sent by the tick; see
//     notifications_motm.go).
//   - result_recorded: an admin saved the score for the first time, so the
//     result is in and Man of the Match voting is open (the roster, who are
//     the only ones allowed to vote).
//   - predictions_settled: PredictionsSettledDelay after that first score
//     save (Match.ResultRecordedAt), so the result notification is read
//     before this one arrives. Only players who placed a prediction — "who
//     played" means who took part in the predictions, not who was on the
//     roster — each told the points that prediction earned (sent by the
//     tick, once per match).
//
// The two event-driven ones (team_assigned, result_recorded) go out from
// MatchService.UpdateMatch through RosterSaved. The four time-driven ones
// (registration_open, kickoff_reminder, and the two prediction ones, which
// wait a delay after an event) need a clock, and the backend's
// free Koyeb instance sleeps when idle, so an in-process timer would not
// fire: cron-job.org calls POST https://api.agoran.app/internal/notifications/tick
// every minute with Authorization: Bearer <NOTIFICATIONS_TICK_SECRET>,
// which runs Tick. Each match records when each of the time-driven ones went
// out, so however many ticks see it, it is sent once, and a tick that runs
// late still sends what is due. The route calls TickIfDue, which skips the
// database entirely until the next notification is due, so Neon can suspend
// between notifications (notifications_schedule.go).
//
// Every player can subscribe (models.FeaturePushNotifications is launched,
// see models.LaunchedFeatures), and each can turn any of them off
// (models.NotificationPreference). No row means on, so a player who has
// never chosen still receives all of them. send skips a player for a type they
// turned off; the match is still claimed, so turning it back on later does
// not replay a notification that already went out.
//
// The payload is data, not text: the service worker (frontend/public/sw.js)
// writes the title and body, so that a kick-off time is shown in the device's
// own time zone, the way the rest of the app shows it.

const (
	PushTypeRegistrationOpen   = "registration_open"
	PushTypeTeamAssigned       = "team_assigned"
	PushTypePredictionsOpen    = "predictions_open"
	PushTypeKickoffReminder    = "kickoff_reminder"
	PushTypeResultRecorded     = "result_recorded"
	PushTypePredictionsSettled = "predictions_settled"
	PushTypeMotmAnnounced      = "motm_announced"
	// PushTypeMemberJoined goes to a group's admins only, so an invite code
	// that reached the wrong person shows up the moment it is used.
	PushTypeMemberJoined = "member_joined"
	// The three chat types are in notifications_chat.go.
)

// AllPushTypes is every notification a player can turn off, in the order the
// Profile card lists them (Match, then Predictions, then Reminder).
var AllPushTypes = []string{
	PushTypeRegistrationOpen,
	PushTypeTeamAssigned,
	PushTypeResultRecorded,
	PushTypeMotmAnnounced,
	PushTypePredictionsOpen,
	PushTypePredictionsSettled,
	PushTypeKickoffReminder,
	PushTypeMemberJoined,
	PushTypeChatMessage,
	PushTypeChatMention,
	PushTypeChatReaction,
}

// KickoffReminderLead is how long before kick-off the reminder becomes due.
// The tick runs every minute from cron-job.org, so the reminder arrives at
// most this long before kick-off, usually a little less.
const KickoffReminderLead = 30 * time.Minute

// PredictionsOpenDelay is how long after the first team_assigned of a match
// (Match.TeamAssignedNotifiedAt) the tick announces predictions_open. Sent
// together, the two arrive in the same instant and a phone may only show the
// last one; ten minutes apart, the teams notification is seen first. When
// kick-off comes sooner than that, it is sent as soon as the roster allows,
// since predictions close at kick-off.
const PredictionsOpenDelay = 10 * time.Minute

// PredictionsSettledDelay is how long after the result was recorded
// (Match.ResultRecordedAt, the first score save after kick-off) the tick
// sends predictions_settled. Sent in the same save as result_recorded, the
// two arrived in the same instant and a phone could show only the last one.
// The tick runs every minute, so it arrives between this delay and about a
// minute more after the save.
const PredictionsSettledDelay = 3 * time.Minute

// PredictionsSettledWindow bounds how late predictions_settled may still go
// out: a result recorded longer ago than this before any tick sent it is
// left alone instead of announced as news. With the startup backfill
// (database.BackfillPredictionsSettledNotifiedAt) it is what keeps every
// match settled before this notification moved to the tick from being
// announced again.
const PredictionsSettledWindow = 24 * time.Hour

// RegistrationOpenWindow bounds how late a "sign-ups are open" notification
// may still go out. A list that opened longer ago than this before any tick
// saw it — including every list that was already open when this feature
// shipped — is left alone instead of announced as news.
const RegistrationOpenWindow = 6 * time.Hour

var (
	ErrUnknownNotificationType = errors.New("unknown notification type")
	ErrInvalidPushSubscription = errors.New("a push subscription needs a supported HTTPS endpoint and both keys")
	// ErrPushSubscriptionGone is what a PushSender returns when the push
	// service says the subscription no longer exists (the app was
	// uninstalled, permission was revoked): the row is then deleted.
	ErrPushSubscriptionGone = errors.New("push subscription is no longer valid")
)

// PushMessage is the JSON payload of one notification.
type PushMessage struct {
	Type      string     `json:"type"`
	URL       string     `json:"url"`
	Tag       string     `json:"tag"`
	GroupName string     `json:"groupName,omitempty"`
	KickoffAt *time.Time `json:"kickoffAt,omitempty"`
	// TimeZone is the group's zone (its city's), set by send on a message
	// with a kick-off: the service worker writes the time in it, the same
	// clock the app shows, whatever zone the phone is in.
	TimeZone string `json:"timeZone,omitempty"`
	TeamName string `json:"teamName,omitempty"`
	// PlayerName is who joined the group (member_joined), wrote the message
	// (chat_message, chat_mention) or reacted (chat_reaction).
	PlayerName string `json:"playerName,omitempty"`
	// Text is the start of the chat message concerned (chat types only).
	Text string `json:"text,omitempty"`
	// Reply is set on a chat_mention sent because the message replies to
	// one of the recipient's messages rather than mentioning them.
	Reply bool `json:"reply,omitempty"`
	// Gif is set when the chat message concerned is a GIF (Text is then
	// empty): the push says so instead of quoting it.
	Gif   bool        `json:"gif,omitempty"`
	Score []PushScore `json:"score,omitempty"`
	// Points is set only on predictions_settled: what this recipient earned
	// on their one prediction (the odds minus the implicit token, or −1).
	// A pointer so the field is absent on every other notification.
	Points *float64 `json:"points,omitempty"`
	// Winner and Winners are set only on motm_announced: whether this
	// recipient is (one of) the Man of the Match, and the winners' names,
	// several on a tie.
	Winner  bool     `json:"winner,omitempty"`
	Winners []string `json:"winners,omitempty"`
	// Locale is the language the recipient chose in the app (players.locale),
	// set by send, never by a trigger. Absent when they follow their phone:
	// the service worker then reads the phone's own languages.
	Locale string `json:"locale,omitempty"`
}

// PushScore is one team's line of a recorded result.
type PushScore struct {
	Team  string `json:"team"`
	Goals int    `json:"goals"`
}

// PushSubscriptionInput is the browser's PushSubscription.toJSON() shape.
type PushSubscriptionInput struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	// Reason says why the frontend is sending it (pushNotifications.js):
	// "enable" (the player turned them on), "restore" (Chrome had dropped
	// the subscription and the app put it back, permission still granted) or
	// "resync" (the daily re-send of a live one). Only logged, so a lost
	// subscription can be told apart from one the player turned back on.
	Reason string `json:"reason"`
}

// PushSender delivers one encrypted payload to one subscription. It returns
// the push service's HTTP status (0 when no response was received), so every
// send can be logged with what the push service answered.
type PushSender interface {
	Send(sub models.PushSubscription, payload []byte) (int, error)
}

type NotificationService struct {
	DB *gorm.DB
	// Sender is nil when VAPID keys aren't configured: subscriptions are
	// still recorded and every trigger still runs (and marks matches as
	// notified), only nothing is delivered.
	Sender  PushSender
	Matches *MatchService
	// Dispatch runs the work behind RosterSaved. In production it is a
	// goroutine, so an admin saving a roster never waits on push services;
	// tests replace it to run inline.
	Dispatch func(func())
	// schedule is what TickIfDue remembers about the next notification due
	// (notifications_schedule.go).
	schedule tickSchedule
}

func NewNotificationService(db *gorm.DB, sender PushSender, matches *MatchService) *NotificationService {
	return &NotificationService{
		DB:       db,
		Sender:   sender,
		Matches:  matches,
		Dispatch: func(work func()) { go work() },
	}
}

// Subscribe records a device for the player. The same endpoint subscribing
// again (a refreshed subscription, or another account on the same browser)
// replaces the existing row.
func (s *NotificationService) Subscribe(playerID uuid.UUID, input PushSubscriptionInput) error {
	if !isAllowedPushEndpoint(input.Endpoint) || input.Keys.P256dh == "" || input.Keys.Auth == "" {
		return ErrInvalidPushSubscription
	}
	row := models.PushSubscription{PlayerID: playerID, Endpoint: input.Endpoint, P256dh: input.Keys.P256dh, Auth: input.Keys.Auth}
	return s.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "endpoint"}},
		DoUpdates: clause.AssignmentColumns([]string{"player_id", "p256dh", "auth"}),
	}).Create(&row).Error
}

// Unsubscribe forgets one of the player's devices. Not subscribed is a no-op
// success, like withdrawing a Man of the Match vote that was never cast.
func (s *NotificationService) Unsubscribe(playerID uuid.UUID, endpoint string) error {
	return s.DB.Where("player_id = ? AND endpoint = ?", playerID, endpoint).Delete(&models.PushSubscription{}).Error
}

func knownPushType(kind string) bool {
	for _, candidate := range AllPushTypes {
		if candidate == kind {
			return true
		}
	}
	return false
}

func defaultPreferences() map[string]bool {
	prefs := make(map[string]bool, len(AllPushTypes))
	for _, kind := range AllPushTypes {
		prefs[kind] = true
	}
	return prefs
}

// preferences is the player's choice for every type. A type with no row is
// on, including one this player has never touched.
func (s *NotificationService) preferences(playerID uuid.UUID) (map[string]bool, error) {
	prefs := defaultPreferences()
	var rows []models.NotificationPreference
	if err := s.DB.Where("player_id = ?", playerID).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if knownPushType(row.Type) {
			prefs[row.Type] = row.Enabled
		}
	}
	return prefs, nil
}

// GetPreferences returns every type for the player.
func (s *NotificationService) GetPreferences(playerID uuid.UUID) (map[string]bool, error) {
	return s.preferences(playerID)
}

// UpdatePreferences stores the types in updates (a subset is enough) and
// returns the full map. An unknown type is ErrUnknownNotificationType and
// nothing is written. enabled is written with an explicit upsert because a
// struct update would skip false, and "off" is the whole point of the row.
func (s *NotificationService) UpdatePreferences(playerID uuid.UUID, updates map[string]bool) (map[string]bool, error) {
	for kind := range updates {
		if !knownPushType(kind) {
			return nil, fmt.Errorf("%w: %s", ErrUnknownNotificationType, kind)
		}
	}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		for kind, on := range updates {
			row := models.NotificationPreference{PlayerID: playerID, Type: kind, Enabled: on}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "player_id"}, {Name: "type"}},
				DoUpdates: clause.AssignmentColumns([]string{"enabled"}),
			}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.preferences(playerID)
}

// send delivers each player's message to every device they subscribed, if
// they have not turned that notification off.
// Failures are logged, never returned: one dead phone must not stop the
// others, nor fail the admin action that triggered it. A failure to read
// preferences sends nothing — the same as a failure to read subscriptions —
// so a player who turned a type off is never told because the lookup failed.
func (s *NotificationService) send(groupID uuid.UUID, messages map[uuid.UUID]PushMessage) {
	if s.Sender == nil || len(messages) == 0 {
		return
	}
	playerIDs := make([]uuid.UUID, 0, len(messages))
	for id := range messages {
		playerIDs = append(playerIDs, id)
	}
	optedOut, err := s.optedOut(playerIDs)
	if err != nil {
		log.Printf("[push] could not load notification preferences: %v", err)
		return
	}
	var subs []models.PushSubscription
	if err := s.DB.
		Joins("JOIN group_memberships ON group_memberships.player_id = push_subscriptions.player_id AND group_memberships.group_id = ?", groupID).
		Where("push_subscriptions.player_id IN ?", playerIDs).
		Find(&subs).Error; err != nil {
		log.Printf("[push] could not load subscriptions: %v", err)
		return
	}
	locales := s.chosenLocales(playerIDs)
	timeZone := ""
	for _, message := range messages {
		if message.KickoffAt != nil {
			timeZone = s.groupTimeZone(groupID)
			break
		}
	}
	for _, sub := range subs {
		message := messages[sub.PlayerID]
		message.Locale = locales[sub.PlayerID]
		if message.KickoffAt != nil {
			message.TimeZone = timeZone
		}
		if optedOut[sub.PlayerID][message.Type] {
			log.Printf("[push] %s skipped for player %s subscription %s: turned off", message.Type, sub.PlayerID, sub.ID)
			continue
		}
		payload, err := json.Marshal(message)
		if err != nil {
			log.Printf("[push] could not encode message: %v", err)
			continue
		}
		// Logged by ids and push service only: the endpoint and keys are
		// credentials.
		status, err := s.Sender.Send(sub, payload)
		if err != nil {
			// A subscription whose endpoint is no longer allowed would fail
			// on every dispatch, so it goes the same way as a gone one.
			if errors.Is(err, ErrPushSubscriptionGone) || errors.Is(err, ErrInvalidPushSubscription) {
				log.Printf("[push] %s to player %s subscription %s via %s: HTTP %d, subscription no longer valid, deleted", message.Type, sub.PlayerID, sub.ID, pushServiceName(sub.Endpoint), status)
				s.DB.Delete(&models.PushSubscription{}, "id = ?", sub.ID)
				continue
			}
			log.Printf("[push] %s to player %s subscription %s via %s failed: HTTP %d: %v", message.Type, sub.PlayerID, sub.ID, pushServiceName(sub.Endpoint), status, err)
			continue
		}
		log.Printf("[push] %s sent to player %s subscription %s via %s: HTTP %d", message.Type, sub.PlayerID, sub.ID, pushServiceName(sub.Endpoint), status)
	}
}

// chosenLocales is the language each player chose in the app. A player who
// follows their phone (no saved language) is absent. A failed lookup is not an
// error worth dropping the push for: the worker then uses the phone's language.
func (s *NotificationService) chosenLocales(playerIDs []uuid.UUID) map[uuid.UUID]string {
	out := make(map[uuid.UUID]string)
	var players []models.Player
	if err := s.DB.Select("id", "locale").Where("id IN ? AND locale IS NOT NULL", playerIDs).Find(&players).Error; err != nil {
		log.Printf("[push] could not load languages: %v", err)
		return out
	}
	for _, player := range players {
		if player.Locale != nil && slices.Contains(models.SupportedLocales, *player.Locale) {
			out[player.ID] = *player.Locale
		}
	}
	return out
}

// optedOut is the set of types each player has turned off. A player with no
// row is absent, which send treats as receiving everything.
func (s *NotificationService) optedOut(playerIDs []uuid.UUID) (map[uuid.UUID]map[string]bool, error) {
	out := make(map[uuid.UUID]map[string]bool)
	if len(playerIDs) == 0 {
		return out, nil
	}
	var rows []models.NotificationPreference
	if err := s.DB.Where("player_id IN ? AND enabled = ?", playerIDs, false).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if out[row.PlayerID] == nil {
			out[row.PlayerID] = map[string]bool{}
		}
		out[row.PlayerID][row.Type] = true
	}
	return out, nil
}

// sameMessageFor addresses one message to several players.
func sameMessageFor(playerIDs []uuid.UUID, message PushMessage) map[uuid.UUID]PushMessage {
	messages := make(map[uuid.UUID]PushMessage, len(playerIDs))
	for _, id := range playerIDs {
		messages[id] = message
	}
	return messages
}

func pushTag(matchID uuid.UUID, kind string) string {
	return "match-" + matchID.String() + "-" + kind
}

func pushScore(details *models.MatchWithDetails) []PushScore {
	score := make([]PushScore, 0, len(details.Teams))
	for _, team := range details.Teams {
		score = append(score, PushScore{Team: team.Name, Goals: team.Score})
	}
	return score
}

func (s *NotificationService) teamNames(groupID uuid.UUID) (map[uuid.UUID]string, error) {
	var teams []models.Team
	if err := s.DB.Where("group_id = ?", groupID).Find(&teams).Error; err != nil {
		return nil, err
	}
	names := make(map[uuid.UUID]string, len(teams))
	for _, team := range teams {
		names[team.ID] = team.Name
	}
	return names, nil
}

func (s *NotificationService) groupName(groupID uuid.UUID) string {
	var group models.Group
	if err := s.DB.Select("name").First(&group, "id = ?", groupID).Error; err != nil {
		return ""
	}
	return group.Name
}

// groupTimeZone is the zone the group's kick-off times are written in; ""
// when it cannot be read, and the phone's own zone is then used.
func (s *NotificationService) groupTimeZone(groupID uuid.UUID) string {
	var group models.Group
	if err := s.DB.Select("time_zone").First(&group, "id = ?", groupID).Error; err != nil {
		return ""
	}
	return group.TimeZone
}

// MemberJoined implements MemberJoinedNotifier.
func (s *NotificationService) MemberJoined(groupID, playerID uuid.UUID, playerName string) {
	s.Dispatch(func() {
		if err := s.memberJoined(groupID, playerID, playerName); err != nil {
			log.Printf("[push] new member notification for group %s failed: %v", groupID, err)
		}
	})
}

// memberJoined tells the group's admins who just joined, with a link to the
// group's member list, where they can remove someone and generate a new code.
func (s *NotificationService) memberJoined(groupID, playerID uuid.UUID, playerName string) error {
	var admins []uuid.UUID
	if err := s.DB.Model(&models.GroupMembership{}).
		Where("group_id = ? AND role = ? AND player_id <> ?", groupID, models.RoleAdmin, playerID).
		Pluck("player_id", &admins).Error; err != nil {
		return err
	}
	s.send(groupID, sameMessageFor(admins, PushMessage{
		Type:       PushTypeMemberJoined,
		URL:        "/profile/groups/" + groupID.String() + "/settings",
		Tag:        "group-" + groupID.String() + "-member-" + playerID.String(),
		GroupName:  s.groupName(groupID),
		PlayerName: playerName,
	}))
	return nil
}

// RosterSaved implements MatchEventNotifier.
func (s *NotificationService) RosterSaved(event RosterSavedEvent) {
	s.Dispatch(func() {
		if err := s.rosterSaved(event, time.Now()); err != nil {
			log.Printf("[push] roster notifications for match %s failed: %v", event.Match.ID, err)
		}
	})
}

func (s *NotificationService) rosterSaved(event RosterSavedEvent, now time.Time) error {
	match := event.Match
	if !match.IsScheduled() {
		return nil
	}
	if event.ResultRecorded {
		// Once-only, because ResultRecorded is true only for the save that
		// first set ResultRecordedAt — a later correction of the score does
		// not send it again. predictions_settled is not sent here: the tick
		// sends it PredictionsSettledDelay after ResultRecordedAt.
		return s.notifyResult(match)
	}
	if !now.Before(*match.ScheduledAt) {
		return nil
	}
	names, err := s.teamNames(match.GroupID)
	if err != nil {
		return err
	}
	group := s.groupName(match.GroupID)
	messages := map[uuid.UUID]PushMessage{}
	for playerID, teamID := range event.After {
		if previous, ok := event.Before[playerID]; ok && previous == teamID {
			continue
		}
		messages[playerID] = PushMessage{
			Type:      PushTypeTeamAssigned,
			URL:       MatchDeepLink(match.ID),
			Tag:       pushTag(match.ID, "team"),
			GroupName: group,
			KickoffAt: match.ScheduledAt,
			TeamName:  names[teamID],
		}
	}
	if len(messages) == 0 {
		return nil
	}
	// The first save that places anyone starts the predictions_open clock
	// (see PredictionsOpenDelay). Later saves only move players: they still
	// tell them, but the clock keeps its first value.
	if claimed, err := s.claim(match.ID, "team_assigned_notified_at", now); err != nil {
		log.Printf("[push] could not record the first team notification for match %s: %v", match.ID, err)
	} else if claimed {
		// predictions_open now falls due PredictionsOpenDelay from here.
		s.InvalidateSchedule()
	}
	s.send(match.GroupID, messages)
	return nil
}

// predictionsOpenDue reports whether the tick at now should announce
// predictions_open for match: PredictionsOpenDelay after its first
// team_assigned, or straight away when kick-off comes sooner than that.
func predictionsOpenDue(match models.Match, now time.Time) bool {
	if match.TeamAssignedNotifiedAt == nil || match.ScheduledAt == nil || !now.Before(*match.ScheduledAt) {
		return false
	}
	due := match.TeamAssignedNotifiedAt.Add(PredictionsOpenDelay)
	return !now.Before(due) || match.ScheduledAt.Before(due)
}

// notifyPredictionsOpen tells every current group member that predictions
// are open, once the match is due (predictionsOpenDue) and both teams have a
// player. A one-sided roster is not open yet (rosterFullyComposed): the
// match stays unclaimed and a later tick sends it once the roster is full.
// The claim means nothing ever sends it a second time. It reports whether
// this call sent it.
func (s *NotificationService) notifyPredictionsOpen(match models.Match, now time.Time) (bool, error) {
	details, err := s.Matches.GetMatchDetailsByID(match.ID, match.GroupID)
	if err != nil {
		return false, err
	}
	if !rosterFullyComposed(details.Teams) {
		return false, nil
	}
	var memberIDs []uuid.UUID
	if err := s.DB.Model(&models.GroupMembership{}).Where("group_id = ?", match.GroupID).Pluck("player_id", &memberIDs).Error; err != nil {
		return false, err
	}
	// Claimed after the reads, so a failure to load the roster or the
	// members leaves the match unclaimed and the next tick can retry.
	// Two ticks racing still send once: only one UPDATE matches IS NULL.
	claimed, err := s.claim(match.ID, "predictions_open_notified_at", now)
	if err != nil || !claimed {
		return false, err
	}
	s.send(match.GroupID, sameMessageFor(memberIDs, PushMessage{
		Type:      PushTypePredictionsOpen,
		URL:       MatchDeepLink(match.ID),
		Tag:       pushTag(match.ID, "predictions"),
		GroupName: s.groupName(match.GroupID),
		KickoffAt: match.ScheduledAt,
	}))
	return true, nil
}

func (s *NotificationService) notifyResult(match models.Match) error {
	details, err := s.Matches.GetMatchDetailsByID(match.ID, match.GroupID)
	if err != nil {
		return err
	}
	score := pushScore(details)
	group := s.groupName(match.GroupID)
	messages := map[uuid.UUID]PushMessage{}
	for _, team := range details.Teams {
		for _, player := range team.Players {
			messages[player.ID] = PushMessage{
				Type:      PushTypeResultRecorded,
				URL:       MatchDeepLink(match.ID),
				Tag:       pushTag(match.ID, "result"),
				GroupName: group,
				TeamName:  team.Name,
				Score:     score,
			}
		}
	}
	s.send(match.GroupID, messages)
	return nil
}

// predictionsSettledDue reports whether the tick at now should send
// predictions_settled for match: from PredictionsSettledDelay after the
// result was recorded, and no later than PredictionsSettledWindow after it.
func predictionsSettledDue(match models.Match, now time.Time) bool {
	if match.ResultRecordedAt == nil {
		return false
	}
	recorded := *match.ResultRecordedAt
	return !now.Before(recorded.Add(PredictionsSettledDelay)) && now.Before(recorded.Add(PredictionsSettledWindow))
}

// notifyPredictionsSettled tells each player who placed a prediction what it
// earned, from the match as it stands at this tick, so a score corrected
// within PredictionsSettledDelay is settled on its final value. The points
// are ComputePredictionStandings' own result for this one match — odds − 1
// on a hit, −1 on a miss — so the notification and the leaderboard cannot
// disagree. A roster that is not fully composed has nothing to settle (the
// same skip that function makes): the match stays unclaimed and a later tick
// within PredictionsSettledWindow sends it once the roster is full again. A
// match nobody predicted is claimed and sends nothing. The claim comes after
// the reads, so a failed read leaves the match for the next tick, and two
// racing ticks still send once. It reports whether this call sent it.
func (s *NotificationService) notifyPredictionsSettled(match models.Match, now time.Time) (bool, error) {
	details, err := s.Matches.GetMatchDetailsByID(match.ID, match.GroupID)
	if err != nil {
		return false, err
	}
	if !rosterFullyComposed(details.Teams) {
		return false, nil
	}
	byMatch, err := NewMatchPredictionService(s.DB, s.Matches).TallyPredictionsForMatches([]uuid.UUID{match.ID})
	if err != nil {
		return false, err
	}
	entries := byMatch[match.ID]
	if len(entries) == 0 {
		_, err := s.claim(match.ID, "predictions_settled_notified_at", now)
		return false, err
	}
	allMatches, err := s.Matches.GetMatchesDetails(match.GroupID, "")
	if err != nil {
		return false, err
	}
	rows := ComputePredictionStandings(allMatches, []models.MatchWithDetails{*details}, map[uuid.UUID][]models.MatchPredictionEntry{
		match.ID: entries,
	})
	score := pushScore(details)
	messages := make(map[uuid.UUID]PushMessage, len(rows))
	for _, row := range rows {
		for _, history := range row.History {
			if history.MatchID != match.ID {
				continue
			}
			earned := history.Points
			messages[row.PlayerID] = PushMessage{
				Type:   PushTypePredictionsSettled,
				URL:    MatchDeepLink(match.ID),
				Tag:    pushTag(match.ID, "predictions-settled"),
				Score:  score,
				Points: &earned,
			}
		}
	}
	claimed, err := s.claim(match.ID, "predictions_settled_notified_at", now)
	if err != nil || !claimed {
		return false, err
	}
	s.send(match.GroupID, messages)
	return true, nil
}

// TickResult counts what one Tick sent, for the scheduler's log.
type TickResult struct {
	RegistrationOpen   int `json:"registration_open"`
	PredictionsOpen    int `json:"predictions_open"`
	KickoffReminders   int `json:"kickoff_reminders"`
	PredictionsSettled int `json:"predictions_settled"`
	MotmAnnounced      int `json:"motm_announced"`
	// Skipped is set by TickIfDue when nothing could be due, so the tick
	// answered without querying the database.
	Skipped bool `json:"skipped,omitempty"`
	// retry is set when a match that was due could not be read, so it was
	// left unclaimed for the next tick: TickIfDue then keeps no due time and
	// the next tick runs in full, as every tick did before it.
	retry bool
}

// Tick sends every time-driven notification that is due at now. Each type is
// its own step: one that fails (a query error) is logged and reported, and
// the others still run, so one broken query can't silence every
// notification. The error joins every failed step, so the scheduler still
// sees a 500 and the counts of what did go out are kept.
func (s *NotificationService) Tick(now time.Time) (TickResult, error) {
	var result TickResult
	steps := []struct {
		name string
		run  func() error
	}{
		{PushTypeRegistrationOpen, func() error { return s.tickRegistrationOpen(now, &result) }},
		{PushTypePredictionsOpen, func() error { return s.tickPredictionsOpen(now, &result) }},
		{PushTypePredictionsSettled, func() error { return s.tickPredictionsSettled(now, &result) }},
		{PushTypeKickoffReminder, func() error { return s.tickKickoffReminders(now, &result) }},
		{PushTypeMotmAnnounced, func() error { return s.tickMotm(now, &result) }},
	}
	var errs []error
	for _, step := range steps {
		if err := step.run(); err != nil {
			log.Printf("[push] tick: %s failed: %v", step.name, err)
			errs = append(errs, fmt.Errorf("%s: %w", step.name, err))
		}
	}
	return result, errors.Join(errs...)
}

func (s *NotificationService) tickRegistrationOpen(now time.Time, result *TickResult) error {
	var opening []models.Match
	if err := s.DB.
		Where("scheduled_at IS NOT NULL AND scheduled_at > ?", now).
		Where("registration_opens_at <= ? AND registration_opens_at > ?", now, now.Add(-RegistrationOpenWindow)).
		Where("registrations_closed_at IS NULL AND registration_open_notified_at IS NULL").
		Find(&opening).Error; err != nil {
		return err
	}
	for _, match := range opening {
		claimed, err := s.claim(match.ID, "registration_open_notified_at", now)
		if err != nil {
			return err
		}
		if !claimed {
			continue
		}
		if err := s.notifyRegistrationOpen(match); err != nil {
			log.Printf("[push] sign-ups-open notification for match %s failed: %v", match.ID, err)
		}
		result.RegistrationOpen++
	}
	return nil
}

func (s *NotificationService) tickPredictionsOpen(now time.Time, result *TickResult) error {
	var composed []models.Match
	if err := s.DB.
		Where("scheduled_at IS NOT NULL AND scheduled_at > ?", now).
		Where("team_assigned_notified_at IS NOT NULL AND predictions_open_notified_at IS NULL").
		Find(&composed).Error; err != nil {
		return err
	}
	for _, match := range composed {
		if !predictionsOpenDue(match, now) {
			continue
		}
		sent, err := s.notifyPredictionsOpen(match, now)
		if err != nil {
			log.Printf("[push] predictions-open notification for match %s failed: %v", match.ID, err)
			result.retry = true
			continue
		}
		if sent {
			result.PredictionsOpen++
		}
	}
	return nil
}

func (s *NotificationService) tickPredictionsSettled(now time.Time, result *TickResult) error {
	var settled []models.Match
	if err := s.DB.
		Where("scheduled_at IS NOT NULL AND result_recorded_at IS NOT NULL AND predictions_settled_notified_at IS NULL").
		Where("result_recorded_at <= ? AND result_recorded_at > ?", now.Add(-PredictionsSettledDelay), now.Add(-PredictionsSettledWindow)).
		Find(&settled).Error; err != nil {
		return err
	}
	for _, match := range settled {
		if !predictionsSettledDue(match, now) {
			continue
		}
		sent, err := s.notifyPredictionsSettled(match, now)
		if err != nil {
			log.Printf("[push] predictions-settled notification for match %s failed: %v", match.ID, err)
			result.retry = true
			continue
		}
		if sent {
			result.PredictionsSettled++
		}
	}
	return nil
}

func (s *NotificationService) tickKickoffReminders(now time.Time, result *TickResult) error {
	var starting []models.Match
	if err := s.DB.
		Where("scheduled_at > ? AND scheduled_at <= ?", now, now.Add(KickoffReminderLead)).
		Where("kickoff_reminder_notified_at IS NULL").
		Find(&starting).Error; err != nil {
		return err
	}
	for _, match := range starting {
		claimed, err := s.claim(match.ID, "kickoff_reminder_notified_at", now)
		if err != nil {
			return err
		}
		if !claimed {
			continue
		}
		if err := s.notifyKickoffSoon(match); err != nil {
			log.Printf("[push] kick-off reminder for match %s failed: %v", match.ID, err)
		}
		result.KickoffReminders++
	}
	return nil
}

// claim marks a match's notification as sent, and reports whether this call
// is the one that did: two overlapping ticks can both find the match, but
// only one update matches the IS NULL guard, so only one of them sends.
func (s *NotificationService) claim(matchID uuid.UUID, column string, now time.Time) (bool, error) {
	update := s.DB.Model(&models.Match{}).
		Where("id = ? AND "+column+" IS NULL", matchID).
		UpdateColumn(column, now)
	return update.RowsAffected == 1, update.Error
}

func (s *NotificationService) notifyRegistrationOpen(match models.Match) error {
	var memberIDs []uuid.UUID
	if err := s.DB.Model(&models.GroupMembership{}).Where("group_id = ?", match.GroupID).Pluck("player_id", &memberIDs).Error; err != nil {
		return err
	}
	// The match creator may already be on the list ("Sign me up for this
	// match"); there is nothing to announce to them.
	var registeredIDs []uuid.UUID
	if err := s.DB.Model(&models.MatchRegistration{}).Where("match_id = ?", match.ID).Pluck("player_id", &registeredIDs).Error; err != nil {
		return err
	}
	registered := make(map[uuid.UUID]bool, len(registeredIDs))
	for _, id := range registeredIDs {
		registered[id] = true
	}
	recipients := make([]uuid.UUID, 0, len(memberIDs))
	for _, id := range memberIDs {
		if !registered[id] {
			recipients = append(recipients, id)
		}
	}
	s.send(match.GroupID, sameMessageFor(recipients, PushMessage{
		Type:      PushTypeRegistrationOpen,
		URL:       MatchDeepLink(match.ID),
		Tag:       pushTag(match.ID, "registration"),
		GroupName: s.groupName(match.GroupID),
		KickoffAt: match.ScheduledAt,
	}))
	return nil
}

func (s *NotificationService) notifyKickoffSoon(match models.Match) error {
	message := PushMessage{
		Type:      PushTypeKickoffReminder,
		URL:       MatchDeepLink(match.ID),
		Tag:       pushTag(match.ID, "kickoff"),
		GroupName: s.groupName(match.GroupID),
		KickoffAt: match.ScheduledAt,
	}

	var roster []models.MatchPlayer
	if err := s.DB.Where("match_id = ?", match.ID).Find(&roster).Error; err != nil {
		return err
	}
	if len(roster) > 0 {
		names, err := s.teamNames(match.GroupID)
		if err != nil {
			return err
		}
		messages := make(map[uuid.UUID]PushMessage, len(roster))
		for _, row := range roster {
			personal := message
			personal.TeamName = names[row.TeamID]
			messages[row.PlayerID] = personal
		}
		s.send(match.GroupID, messages)
		return nil
	}

	// Teams not composed yet: remind whoever has a confirmed place.
	entries, err := NewMatchRegistrationService(s.DB).ListRegistrations(match.ID)
	if err != nil {
		return err
	}
	var confirmed []uuid.UUID
	for _, entry := range entries {
		if !entry.IsWaiting {
			confirmed = append(confirmed, entry.PlayerID)
		}
	}
	s.send(match.GroupID, sameMessageFor(confirmed, message))
	return nil
}
