package services

import (
	"sort"
	"time"

	"app/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type StandingsService struct {
	MatchService      *MatchService
	MembershipService *GroupMembershipService
	PlayerService     *PlayerService
	VoteService       *MatchVoteService
	PredictionService *MatchPredictionService
}

func NewStandingsService(db *gorm.DB, membershipService *GroupMembershipService) *StandingsService {
	matchService := NewMatchService(db)
	return &StandingsService{
		MatchService:      matchService,
		MembershipService: membershipService,
		PlayerService:     NewPlayerService(db),
		VoteService:       NewMatchVoteService(db),
		PredictionService: NewMatchPredictionService(db, matchService),
	}
}

// The GetMatchesDetails calls below deliberately pass an empty season: these
// callers load every match of the group and do their own FilterMatchesBySeason
// pass (or, for GetSeasons, need every season there is). Pushing the season
// down would either double-filter or, in GetSeasons' case, collapse the list to
// the one season asked for.
func (s *StandingsService) GetPointsStandings(groupID uuid.UUID, season string) ([]models.PointsStandingRow, error) {
	matches, err := s.MatchService.GetMatchesDetails(groupID, "")
	if err != nil {
		return nil, err
	}
	matches = FilterCountedMatches(FilterMatchesBySeason(matches, season), time.Now())
	rows := ComputePointsStandings(matches)

	currentMembers, err := s.currentMemberIDs(groupID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].IsMember = currentMembers[rows[i].PlayerID]
	}
	return rows, nil
}

func (s *StandingsService) GetScorers(groupID uuid.UUID, season string) ([]models.ScorerRow, error) {
	matches, err := s.MatchService.GetMatchesDetails(groupID, "")
	if err != nil {
		return nil, err
	}
	matches = FilterCountedMatches(FilterMatchesBySeason(matches, season), time.Now())
	rows := ComputeScorers(matches)

	currentMembers, err := s.currentMemberIDs(groupID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].IsMember = currentMembers[rows[i].PlayerID]
	}
	return rows, nil
}

// GetMotmStandings ranks a group's players by how many matches' Man of the
// Match award they have won, following the exact same shape as
// GetPointsStandings/GetScorers: load the group's matches, season-filter in
// Go, run a pure Compute* function, then tag IsMember as a post-processing
// step. The one difference is the extra data source — a match's votes are
// not part of MatchWithDetails at all (the same reason RegistrationCount
// isn't: see CLAUDE.md's "flatten/reconstruct pattern"), so they are loaded
// separately, once, for every match in the (already season-filtered) result.
func (s *StandingsService) GetMotmStandings(groupID uuid.UUID, season string) ([]models.MotmStandingRow, error) {
	matches, err := s.MatchService.GetMatchesDetails(groupID, "")
	if err != nil {
		return nil, err
	}
	matches = FilterMotmCountedMatches(FilterMatchesBySeason(matches, season), time.Now())

	matchIDs := make([]uuid.UUID, len(matches))
	for i, match := range matches {
		matchIDs[i] = match.ID
	}
	votesByMatch, err := s.VoteService.TallyVotesForMatches(matchIDs)
	if err != nil {
		return nil, err
	}

	rows := ComputeMotmStandings(matches, votesByMatch)

	currentMembers, err := s.currentMemberIDs(groupID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].IsMember = currentMembers[rows[i].PlayerID]
	}
	return rows, nil
}

// GetPredictionStandings ranks a group's players by their net return on
// win/draw/loss predictions, following the exact same shape as
// GetPointsStandings/GetScorers/GetMotmStandings: load the group's matches,
// season-filter in Go, run a pure Compute* function,
// then tag IsMember as a post-processing step. Like GetMotmStandings, the
// extra data source (predictions) is not part of MatchWithDetails at all
// (see CLAUDE.md's "flatten/reconstruct pattern" — joining match_predictions
// would multiply rows and corrupt every goal total derived by summing them),
// so it is loaded separately for every match in the already-filtered result.
//
// Unlike the other three, two match slices are threaded through to
// ComputePredictionStandings: the season-filtered set whose result an admin
// has recorded (FilterResultRecorded) — the only matches whose predictions
// actually count toward this leaderboard — and the group's
// entire unfiltered history, needed to replay Elo correctly (see
// EloRatingsBeforeMatch) — Elo is explicitly continuous across a group's
// whole history and never reset per season (see cmd/elo's own doc comment),
// so settling a prediction against odds computed from only this season's
// matches would silently understate every player's true rating the moment a
// group has played more than one season.
func (s *StandingsService) GetPredictionStandings(groupID uuid.UUID, season string) ([]models.PredictionStandingRow, error) {
	allMatches, err := s.MatchService.GetMatchesDetails(groupID, "")
	if err != nil {
		return nil, err
	}
	counted := FilterResultRecorded(FilterMatchesBySeason(allMatches, season))

	matchIDs := make([]uuid.UUID, len(counted))
	for i, match := range counted {
		matchIDs[i] = match.ID
	}
	predictionsByMatch, err := s.PredictionService.TallyPredictionsForMatches(matchIDs)
	if err != nil {
		return nil, err
	}

	rows := ComputePredictionStandings(allMatches, counted, predictionsByMatch)

	currentMembers, err := s.currentMemberIDs(groupID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].IsMember = currentMembers[rows[i].PlayerID]
	}
	return rows, nil
}

// currentMemberIDs returns the set of player IDs currently belonging to
// groupID, as a post-processing step for GetPointsStandings/GetScorers: a
// player who has since been removed from the group still keeps their
// historical rows (standings are computed from match history, ComputePoints
// Standings/ComputeScorers know nothing about membership), so this is what
// lets those two callers tag each row IsMember: true/false without touching
// the pure aggregation functions themselves. GetPlayerProfile deliberately
// does not call this — every group it iterates is, by construction, one the
// caller currently belongs to, so tagging IsMember there would be trivially
// true for every row and isn't worth the extra query.
func (s *StandingsService) currentMemberIDs(groupID uuid.UUID) (map[uuid.UUID]bool, error) {
	members, err := s.MembershipService.GetPlayersByGroupID(groupID)
	if err != nil {
		return nil, err
	}
	ids := make(map[uuid.UUID]bool, len(members))
	for _, member := range members {
		ids[member.ID] = true
	}
	return ids, nil
}

// GetSeasons lists the seasons a group actually has matches in. Seasons have
// no table of their own — they're derived from the match dates already loaded
// for the group, so no extra query is needed.
func (s *StandingsService) GetSeasons(groupID uuid.UUID) ([]string, error) {
	matches, err := s.MatchService.GetMatchesDetails(groupID, "")
	if err != nil {
		return nil, err
	}
	return ComputeSeasons(matches), nil
}

// GetPlayerProfile returns one player's record across every group they belong
// to. Overall and PerGroup are computed from the same matches, so they always
// agree: each group's matches are loaded and season-filtered exactly like the
// group-scoped standings endpoints do, then ComputePointsStandings/
// ComputeMotmStandings each run once per group for PerGroup and once over the
// concatenation for Overall — the same "load once, compute at two scopes"
// shape GetMotmStandings itself uses, just repeated per group here instead of
// once for a single one.
//
// A group the player is a member of but has never played a match in still
// gets a PerGroup entry, zeroed — being in the group is what puts the row
// there, not having played. Same for Overall: a player with no matches at all
// gets a zero row, not an error.
func (s *StandingsService) GetPlayerProfile(playerID uuid.UUID, season string) (*models.PlayerProfileStats, error) {
	groups, err := s.MembershipService.GetGroupsByPlayerID(playerID)
	if err != nil {
		return nil, err
	}
	// GetGroupsByPlayerID has no ORDER BY, so sort here — otherwise the
	// profile's per-group table can reshuffle between two identical requests.
	sort.Slice(groups, func(i, j int) bool { return groups[i].Name < groups[j].Name })

	// The zero row still carries the player's identity, so a profile with no
	// matches anywhere is a complete row of zeroes rather than a blank.
	zeroRow := models.PointsStandingRow{PlayerID: playerID}
	if player, err := s.PlayerService.GetPlayerByID(playerID); err == nil {
		zeroRow.Name = player.Name
	}

	profile := &models.PlayerProfileStats{
		Overall:  models.PlayerOverallStanding{PointsStandingRow: zeroRow},
		PerGroup: make([]models.PlayerGroupStanding, 0, len(groups)),
	}

	var allMatches []models.MatchWithDetails
	var allMotmMatches []models.MatchWithDetails
	// Match ids are globally unique, so merging each group's votesByMatch
	// into one combined map for the Overall computation below can never
	// collide two different groups' entries under the same key.
	allVotesByMatch := make(map[uuid.UUID][]models.MatchVoteTally)
	// Seasons come from every group's unfiltered matches, so asking for one
	// season still returns the full list the profile select is built from.
	seasonSet := make(map[string]struct{})
	var predictionTotal float64
	for _, group := range groups {
		raw, err := s.MatchService.GetMatchesDetails(group.ID, "")
		if err != nil {
			return nil, err
		}
		for _, label := range ComputeSeasons(raw) {
			seasonSet[label] = struct{}{}
		}

		now := time.Now()
		matches := FilterCountedMatches(FilterMatchesBySeason(raw, season), now)
		allMatches = append(allMatches, matches...)
		// MOTM awards only once the vote is closed (FilterMotmCountedMatches).
		motmMatches := FilterMotmCountedMatches(FilterMatchesBySeason(raw, season), now)
		allMotmMatches = append(allMotmMatches, motmMatches...)

		row := zeroRow
		if found := findPointsRow(ComputePointsStandings(matches), playerID); found != nil {
			row = *found
		}

		matchIDs := make([]uuid.UUID, len(motmMatches))
		for i, match := range motmMatches {
			matchIDs[i] = match.ID
		}
		votesByMatch, err := s.VoteService.TallyVotesForMatches(matchIDs)
		if err != nil {
			return nil, err
		}
		for id, tally := range votesByMatch {
			allVotesByMatch[id] = tally
		}

		// Predictions settle only once an admin has recorded the result, and
		// the odds replay this group's whole history — the same two slices
		// GetPredictionStandings passes to ComputePredictionStandings.
		counted := FilterResultRecorded(FilterMatchesBySeason(raw, season))
		predictionMatchIDs := make([]uuid.UUID, len(counted))
		for i, match := range counted {
			predictionMatchIDs[i] = match.ID
		}
		predictionsByMatch, err := s.PredictionService.TallyPredictionsForMatches(predictionMatchIDs)
		if err != nil {
			return nil, err
		}
		predictionPoints := findPredictionPoints(ComputePredictionStandings(raw, counted, predictionsByMatch), playerID)
		predictionTotal += predictionPoints

		profile.PerGroup = append(profile.PerGroup, models.PlayerGroupStanding{
			PointsStandingRow: row,
			GroupID:           group.ID,
			GroupName:         group.Name,
			MotmAwards:        findMotmAwards(ComputeMotmStandings(motmMatches, votesByMatch), playerID),
			PredictionPoints:  predictionPoints,
		})
	}

	if found := findPointsRow(ComputePointsStandings(allMatches), playerID); found != nil {
		profile.Overall.PointsStandingRow = *found
	}
	profile.Overall.MotmAwards = findMotmAwards(ComputeMotmStandings(allMotmMatches, allVotesByMatch), playerID)
	// Sum of the per-group returns, not a cross-group resettle: mixing the
	// groups would price each bet against the wrong Elo pool.
	profile.Overall.PredictionPoints = predictionTotal
	profile.Seasons = make([]string, 0, len(seasonSet))
	for label := range seasonSet {
		profile.Seasons = append(profile.Seasons, label)
	}
	sort.Strings(profile.Seasons)
	return profile, nil
}

// findPointsRow picks one player out of a computed standings table.
func findPointsRow(rows []models.PointsStandingRow, playerID uuid.UUID) *models.PointsStandingRow {
	for i := range rows {
		if rows[i].PlayerID == playerID {
			return &rows[i]
		}
	}
	return nil
}

// findMotmAwards picks one player's award count out of a computed Man of the
// Match leaderboard, defaulting to 0 — a player with no awards is simply
// absent from the computed rows, not an error.
func findMotmAwards(rows []models.MotmStandingRow, playerID uuid.UUID) int {
	for _, row := range rows {
		if row.PlayerID == playerID {
			return row.Awards
		}
	}
	return 0
}

// findPredictionPoints picks one player's settled return out of a computed
// prediction leaderboard, defaulting to 0 — no settled prediction is an
// absence from the rows, not an error.
func findPredictionPoints(rows []models.PredictionStandingRow, playerID uuid.UUID) float64 {
	for _, row := range rows {
		if row.PlayerID == playerID {
			return row.Points
		}
	}
	return 0
}

// FilterMatchesBySeason keeps only the matches belonging to season (a label as
// produced by models.SeasonOf). An empty season means "no filtering", so
// callers that don't scope by season keep the previous behaviour.
func FilterMatchesBySeason(matches []models.MatchWithDetails, season string) []models.MatchWithDetails {
	if season == "" {
		return matches
	}
	filtered := make([]models.MatchWithDetails, 0, len(matches))
	for _, match := range matches {
		if models.SeasonOf(match.Date) == season {
			filtered = append(filtered, match)
		}
	}
	return filtered
}

// IsMatchCompleted mirrors the frontend's matchStatus (MatchesPanel.vue/
// MatchDetails.vue) exactly: a match is "Completed" starting midnight the
// day *after* it was played, and still "Upcoming" for every instant up to
// and including its own match day — independent of goals recorded, roster
// composition, or scheduling. Real feedback: an admin can compose a
// scheduled match's roster (via "Fill teams from sign-ups") before its own
// kick-off, and a Man of the Match vote can be cast the moment that roster
// exists too, so "both teams have players" (ComputePointsStandings'/
// ComputeScorers' own check) and "somebody voted" (ComputeMotmStandings')
// are both satisfiable well before the match has actually happened —
// without this, an upcoming match built ahead of time would count in the
// standings the instant its teams were set, not once it was actually played.
func IsMatchCompleted(match models.MatchWithDetails, now time.Time) bool {
	deadline := time.Time(match.Date).AddDate(0, 0, 1)
	return !now.Before(deadline)
}

// FilterResultRecorded keeps only the matches whose result an admin has
// recorded after kick-off (Match.ResultRecordedAt). It is what settles
// predictions, instead of FilterCompletedMatches' midnight-after rule: a
// match is only over once its score is in — settling on the 0-0 of a score
// nobody has entered yet would hand every "Draw" prediction a win — and,
// equally, nothing is gained by waiting for midnight once it is.
func FilterResultRecorded(matches []models.MatchWithDetails) []models.MatchWithDetails {
	filtered := make([]models.MatchWithDetails, 0, len(matches))
	for _, match := range matches {
		if match.ResultRecordedAt != nil {
			filtered = append(filtered, match)
		}
	}
	return filtered
}

// IsMatchCounted reports whether a match counts in the points, scorers,
// player profile and Elo standings at instant now: as soon as its result is
// recorded (ResultRecordedAt, set when an admin saves the score of a
// scheduled match after kick-off), so the standings move the moment the
// score is saved instead of at midnight. A match created without a
// schedule never gets a ResultRecordedAt, so it keeps IsMatchCompleted's
// midnight-after rule. A scheduled match whose score isn't recorded yet
// does not count, whatever the date: its roster can be composed, and its
// score still 0-0, before anyone has entered the result.
func IsMatchCounted(match models.MatchWithDetails, now time.Time) bool {
	if match.ResultRecordedAt != nil {
		return true
	}
	return !match.IsScheduled() && IsMatchCompleted(match, now)
}

// IsMotmVoteClosed reports whether a match's Man of the Match vote is over
// at instant now: the same deadline VotingWindowError enforces
// (MotmVotingDeadline).
func IsMotmVoteClosed(match models.MatchWithDetails, now time.Time) bool {
	return !now.Before(MotmVotingDeadline(match.Date, match.ScheduledAt))
}

// FilterCountedMatches keeps only the matches IsMatchCounted reports true for
// at instant now. Applied wherever points, goals or Elo are aggregated
// (GetPointsStandings, GetScorers, GetPlayerProfile, GetEloStandings).
func FilterCountedMatches(matches []models.MatchWithDetails, now time.Time) []models.MatchWithDetails {
	filtered := make([]models.MatchWithDetails, 0, len(matches))
	for _, match := range matches {
		if IsMatchCounted(match, now) {
			filtered = append(filtered, match)
		}
	}
	return filtered
}

// FilterMotmCountedMatches keeps only the matches whose Man of the Match
// award counts at instant now: counted (IsMatchCounted) and with the vote
// closed (IsMotmVoteClosed), so a leader can't be awarded while the vote
// can still change. Used by GetMotmStandings and GetPlayerProfile.
func FilterMotmCountedMatches(matches []models.MatchWithDetails, now time.Time) []models.MatchWithDetails {
	filtered := make([]models.MatchWithDetails, 0, len(matches))
	for _, match := range matches {
		if IsMatchCounted(match, now) && IsMotmVoteClosed(match, now) {
			filtered = append(filtered, match)
		}
	}
	return filtered
}

// FilterCompletedMatches keeps only the matches IsMatchCompleted reports true
// for at instant now: the plain midnight-after rule. The standings no longer
// use it directly — FilterCountedMatches and FilterMotmCountedMatches apply
// it only to matches created without a schedule. Like those, it is
// deliberately not used in GetSeasons/ComputeSeasons, whose
// season list is documented to include an unplayed scheduled match on
// purpose (see CLAUDE.md's "Seasons" section), a different, unrelated
// decision this one must not disturb.
func FilterCompletedMatches(matches []models.MatchWithDetails, now time.Time) []models.MatchWithDetails {
	filtered := make([]models.MatchWithDetails, 0, len(matches))
	for _, match := range matches {
		if IsMatchCompleted(match, now) {
			filtered = append(filtered, match)
		}
	}
	return filtered
}

// ComputeSeasons returns the sorted, deduplicated season labels covered by an
// already-loaded set of matches. Like the Compute* functions below, it is a
// pure function of its input: which matches to consider is the caller's call.
//
// It counts *every* match, including a scheduled one nobody has played yet — so
// scheduling a match into a future season makes that season appear in
// GET /standings/seasons before a ball has been kicked. That is a decision, not
// an oversight, and there is a test pinning it: GET /matches/details is filtered
// by whichever season the frontend has selected, so dropping a future season
// from this list would make the upcoming match unreachable in the UI, which is
// strictly worse than one extra dropdown entry. The known cost — the frontend
// preselects the most recent season, so scheduling into a new season shifts the
// default view — is accepted for now and tracked as a separate improvement.
func ComputeSeasons(matches []models.MatchWithDetails) []string {
	seen := make(map[string]bool, len(matches))
	seasons := make([]string, 0, len(matches))
	for _, match := range matches {
		season := models.SeasonOf(match.Date)
		if seen[season] {
			continue
		}
		seen[season] = true
		seasons = append(seasons, season)
	}
	sort.Strings(seasons)
	return seasons
}

// ComputePointsStandings aggregates win/draw/loss points (3/1/0) per player over
// an already-loaded set of matches. It is a pure function of its input — data
// selection (which matches to include, e.g. scoped to a group) is the caller's
// responsibility, so that scope can change later without touching this logic.
func ComputePointsStandings(matches []models.MatchWithDetails) []models.PointsStandingRow {
	type acc struct {
		name                                              string
		played, won, drawn, lost, goals, ownGoals, points int
	}
	stats := make(map[uuid.UUID]*acc)

	rowFor := func(id uuid.UUID, name string) *acc {
		row, ok := stats[id]
		if !ok {
			row = &acc{name: name}
			stats[id] = row
		}
		return row
	}

	applyResult := func(team models.TeamWithPlayers, result string) {
		for _, player := range team.Players {
			row := rowFor(player.ID, player.Name)
			row.played++
			row.goals += player.GoalsScored
			row.ownGoals += player.OwnGoals
			switch result {
			case "won":
				row.won++
				row.points += 3
			case "drawn":
				row.drawn++
				row.points++
			default:
				row.lost++
			}
		}
	}

	for _, match := range matches {
		// Only count matches where both sides have a full roster.
		if len(match.Teams) != 2 {
			continue
		}
		teamA, teamB := match.Teams[0], match.Teams[1]
		if len(teamA.Players) == 0 || len(teamB.Players) == 0 {
			continue
		}

		switch {
		case teamA.Score > teamB.Score:
			applyResult(teamA, "won")
			applyResult(teamB, "lost")
		case teamB.Score > teamA.Score:
			applyResult(teamB, "won")
			applyResult(teamA, "lost")
		default:
			applyResult(teamA, "drawn")
			applyResult(teamB, "drawn")
		}
	}

	rows := make([]models.PointsStandingRow, 0, len(stats))
	for id, row := range stats {
		rows = append(rows, models.PointsStandingRow{
			PlayerID: id,
			Name:     row.name,
			Played:   row.played,
			Won:      row.won,
			Drawn:    row.drawn,
			Lost:     row.lost,
			GoalsFor: row.goals,
			OwnGoals: row.ownGoals,
			Points:   row.points,
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Points != rows[j].Points {
			return rows[i].Points > rows[j].Points
		}
		if rows[i].GoalsFor != rows[j].GoalsFor {
			return rows[i].GoalsFor > rows[j].GoalsFor
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}

// ComputeScorers totals goals scored per player over an already-loaded set of
// matches. Like ComputePointsStandings, it takes the match slice as input so
// scoping (e.g. to a group) is the caller's concern, not this function's.
func ComputeScorers(matches []models.MatchWithDetails) []models.ScorerRow {
	type acc struct {
		name                    string
		played, goals, ownGoals int
	}
	stats := make(map[uuid.UUID]*acc)

	for _, match := range matches {
		for _, team := range match.Teams {
			for _, player := range team.Players {
				row, ok := stats[player.ID]
				if !ok {
					row = &acc{name: player.Name}
					stats[player.ID] = row
				}
				row.played++
				row.goals += player.GoalsScored
				row.ownGoals += player.OwnGoals
			}
		}
	}

	rows := make([]models.ScorerRow, 0, len(stats))
	for id, row := range stats {
		rows = append(rows, models.ScorerRow{
			PlayerID: id,
			Name:     row.name,
			Played:   row.played,
			Goals:    row.goals,
			OwnGoals: row.ownGoals,
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Goals != rows[j].Goals {
			return rows[i].Goals > rows[j].Goals
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}

// ComputeMotmStandings ranks players by how many matches' Man of the Match
// award they have won, over an already-loaded set of matches and their vote
// tallies keyed by match id (as produced by
// MatchVoteService.TallyVotesForMatches). Like ComputePointsStandings/
// ComputeScorers, it is a pure function of its inputs — which matches and
// which votes to consider is entirely the caller's concern, so scoping (by
// group, by season) never has to touch this logic.
//
// A tie for the most votes in a match is not resolved here either: every
// player ComputeMotmWinners returns for that match has their award count
// incremented, so a three-way tie in one match increments three rows rather
// than picking a winner.
func ComputeMotmStandings(matches []models.MatchWithDetails, votesByMatch map[uuid.UUID][]models.MatchVoteTally) []models.MotmStandingRow {
	type acc struct {
		name   string
		awards int
	}
	stats := make(map[uuid.UUID]*acc)

	for _, match := range matches {
		tally := votesByMatch[match.ID]
		if len(tally) == 0 {
			continue
		}

		// Names come from the tally itself (players.name, resolved at query
		// time) rather than from the match roster: a tally entry only exists
		// for a player who actually received a vote.
		nameByID := make(map[uuid.UUID]string, len(tally))
		for _, candidate := range tally {
			nameByID[candidate.PlayerID] = candidate.Name
		}

		for _, winner := range ComputeMotmWinners(tally) {
			row, ok := stats[winner]
			if !ok {
				row = &acc{name: nameByID[winner]}
				stats[winner] = row
			}
			row.awards++
		}
	}

	rows := make([]models.MotmStandingRow, 0, len(stats))
	for id, row := range stats {
		rows = append(rows, models.MotmStandingRow{PlayerID: id, Name: row.name, Awards: row.awards})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Awards != rows[j].Awards {
			return rows[i].Awards > rows[j].Awards
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}

// ComputePredictionStandings tallies the season-long prediction leaderboard:
// for every match in countedMatches that has at least one prediction and a
// derivable result, it works out what that match's odds *were* right before
// kick-off and whether each prediction matched the actual outcome,
// accumulating each player's net return at the one implicit token staked per
// prediction (see MatchPrediction's own comment for why there is no real
// stake to multiply against — a correct guess nets odds-1, a wrong one nets
// -1).
//
// Like ComputeMotmStandings, the vote-equivalent data (predictionsByMatch)
// is taken as an already-loaded input — the caller's concern, not this pure
// function's. Unlike it, the odds themselves are derived *internally* rather
// than taken precomputed too: Elo ratings are fully derivable from match
// data alone (the same chronological replay ComputeEloStandings/cmd/elo
// already does), so there is nothing a caller could usefully precompute
// instead.
//
// allMatches and countedMatches are deliberately two different slices: only
// countedMatches' predictions count toward this leaderboard (the caller's
// own season/completed filtering), but settling them correctly needs each
// match's *true* pre-match Elo rating, which requires replaying the group's
// entire history — Elo is explicitly continuous and never reset per season
// (see cmd/elo's own doc comment) — not just the already-filtered subset.
// Passing a season-filtered slice to EloRatingsBeforeMatch here would
// silently understate (or outright reset) every player's true rating the
// moment a group has played more than one season.
//
// This recomputes a full Elo replay once per counted match with at least one
// prediction (EloRatingsBeforeMatch's own cost) rather than a single
// combined pass — quadratic in the number of such matches, but for a
// calciotto group's realistic scale (at most a few hundred matches total,
// per CLAUDE.md's own Elo section) this stays well within "cheap enough to
// redo on every request", the same cost/simplicity trade-off
// ComputeEloStandings itself already makes over a single incremental update.
func ComputePredictionStandings(allMatches, countedMatches []models.MatchWithDetails, predictionsByMatch map[uuid.UUID][]models.MatchPredictionEntry) []models.PredictionStandingRow {
	type acc struct {
		name                 string
		predictions, correct int
		points               float64
		history              []models.PredictionHistoryEntry
	}
	stats := make(map[uuid.UUID]*acc)

	for _, match := range countedMatches {
		// Mirrors ComputePointsStandings' own "both sides have a full
		// roster" check — a scheduled match with an empty or partial roster
		// has no derivable result and must not settle anyone's prediction.
		if !hasSettledResult(match) {
			continue
		}
		entries := predictionsByMatch[match.ID]
		if len(entries) == 0 {
			continue
		}
		teamA, teamB := match.Teams[0], match.Teams[1]

		var actualWinner *uuid.UUID
		switch {
		case teamA.Score > teamB.Score:
			actualWinner = &teamA.ID
		case teamB.Score > teamA.Score:
			actualWinner = &teamB.ID
		}

		ratings := EloRatingsBeforeMatch(allMatches, match.ID)
		odds := ComputeMatchOdds(teamAverageRating(teamA, ratings), teamAverageRating(teamB, ratings))

		for _, entry := range entries {
			row, ok := stats[entry.PlayerID]
			if !ok {
				row = &acc{name: entry.Name}
				stats[entry.PlayerID] = row
			}
			row.predictions++

			pickedOdds := correctPredictionOdds(entry.PredictedTeamID, teamA.ID, odds)
			correct := predictionMatchesResult(entry.PredictedTeamID, actualWinner)
			points := -1.0
			if correct {
				row.correct++
				points = pickedOdds - 1
			}
			row.points += points
			row.history = append(row.history, models.PredictionHistoryEntry{
				MatchID:         match.ID,
				Date:            match.Date,
				TeamAID:         teamA.ID,
				TeamAName:       teamA.Name,
				TeamBID:         teamB.ID,
				TeamBName:       teamB.Name,
				ScoreA:          teamA.Score,
				ScoreB:          teamB.Score,
				PredictedTeamID: entry.PredictedTeamID,
				Odds:            pickedOdds,
				Correct:         correct,
				Points:          points,
			})
		}
	}

	recent := lastFiveSettledMatchIDs(countedMatches)

	rows := make([]models.PredictionStandingRow, 0, len(stats))
	for id, row := range stats {
		rows = append(rows, models.PredictionStandingRow{
			PlayerID:    id,
			Name:        row.name,
			Predictions: row.predictions,
			Correct:     row.correct,
			Points:      row.points,
			History:     chronologicalHistory(row.history),
			Last5:       predictionForm(recent, row.history),
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Points != rows[j].Points {
			return rows[i].Points > rows[j].Points
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}

// hasSettledResult reports whether a counted match has a derivable result:
// exactly two teams, both with players. The rule that decides which
// predictions settle also decides which matches the form column counts.
func hasSettledResult(match models.MatchWithDetails) bool {
	return len(match.Teams) == 2 && len(match.Teams[0].Players) > 0 && len(match.Teams[1].Players) > 0
}

// lastFiveSettledMatchIDs returns the ids of the group's last five settled
// matches among countedMatches (already season-filtered and result-recorded
// by the caller), oldest first, whether or not anyone predicted them. Order
// is chronologicalHistory's: date, then id.
func lastFiveSettledMatchIDs(countedMatches []models.MatchWithDetails) []uuid.UUID {
	settled := make([]models.MatchWithDetails, 0, len(countedMatches))
	for _, match := range countedMatches {
		if hasSettledResult(match) {
			settled = append(settled, match)
		}
	}
	sort.SliceStable(settled, func(i, j int) bool {
		di, dj := time.Time(settled[i].Date), time.Time(settled[j].Date)
		if !di.Equal(dj) {
			return di.Before(dj)
		}
		return settled[i].ID.String() < settled[j].ID.String()
	})
	if len(settled) > 5 {
		settled = settled[len(settled)-5:]
	}
	ids := make([]uuid.UUID, len(settled))
	for i, match := range settled {
		ids[i] = match.ID
	}
	return ids
}

// predictionForm maps the group's recent matches (oldest first) onto one
// player's settled predictions: won, lost, or none for a match they skipped.
func predictionForm(recent []uuid.UUID, history []models.PredictionHistoryEntry) []models.PredictionFormSlot {
	byMatch := make(map[uuid.UUID]models.PredictionHistoryEntry, len(history))
	for _, entry := range history {
		byMatch[entry.MatchID] = entry
	}
	form := make([]models.PredictionFormSlot, len(recent))
	for i, id := range recent {
		entry, bet := byMatch[id]
		slot := models.PredictionFormSlot{MatchID: id, Result: models.PredictionFormNone}
		switch {
		case !bet:
		case entry.Correct:
			slot.Result, slot.Points = models.PredictionFormWon, entry.Points
		default:
			slot.Result, slot.Points = models.PredictionFormLost, entry.Points
		}
		form[i] = slot
	}
	return form
}

// chronologicalHistory orders a player's settled predictions oldest first;
// countedMatches arrive newest first (GetMatchesDetails' own order), and the
// leaderboard reads the last five off the end.
func chronologicalHistory(history []models.PredictionHistoryEntry) []models.PredictionHistoryEntry {
	sort.SliceStable(history, func(i, j int) bool {
		di, dj := time.Time(history[i].Date), time.Time(history[j].Date)
		if !di.Equal(dj) {
			return di.Before(dj)
		}
		return history[i].MatchID.String() < history[j].MatchID.String()
	})
	return history
}

// predictionMatchesResult reports whether a prediction (nil = draw) matches
// a match's actual winner (nil = draw).
func predictionMatchesResult(predicted, actual *uuid.UUID) bool {
	if predicted == nil || actual == nil {
		return predicted == nil && actual == nil
	}
	return *predicted == *actual
}

// correctPredictionOdds picks the multiplier that applied to a *correct*
// prediction: the draw odds for a predicted draw, otherwise whichever side
// the predicted team id matches.
func correctPredictionOdds(predictedTeamID *uuid.UUID, teamAID uuid.UUID, odds models.MatchOdds) float64 {
	if predictedTeamID == nil {
		return odds.DrawOdds
	}
	if *predictedTeamID == teamAID {
		return odds.TeamAOdds
	}
	return odds.TeamBOdds
}
