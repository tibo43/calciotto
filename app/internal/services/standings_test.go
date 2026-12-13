package services

import (
	"testing"
	"time"

	"app/internal/models"

	"github.com/google/uuid"
)

func newPlayer(id uuid.UUID, name string, goals int) models.PlayerCustom {
	return models.PlayerCustom{ID: id, Name: name, GoalsScored: goals}
}

func newTeam(id uuid.UUID, score int, players ...models.PlayerCustom) models.TeamWithPlayers {
	return models.TeamWithPlayers{ID: id, Score: score, Players: players}
}

func newMatch(teams ...models.TeamWithPlayers) models.MatchWithDetails {
	return models.MatchWithDetails{ID: uuid.New(), Teams: teams}
}

func pointsRowsByID(rows []models.PointsStandingRow) map[uuid.UUID]models.PointsStandingRow {
	m := make(map[uuid.UUID]models.PointsStandingRow, len(rows))
	for _, r := range rows {
		m[r.PlayerID] = r
	}
	return m
}

func TestComputePointsStandings_WinLoss(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()

	match := newMatch(
		newTeam(uuid.New(), 2, newPlayer(alice, "alice", 2)),
		newTeam(uuid.New(), 1, newPlayer(bob, "bob", 1)),
	)

	got := pointsRowsByID(ComputePointsStandings([]models.MatchWithDetails{match}))

	if r := got[alice]; r.Points != 3 || r.Won != 1 || r.Drawn != 0 || r.Lost != 0 || r.GoalsFor != 2 {
		t.Errorf("alice (winner) = %+v, want 3 points / 1 win / 2 goals", r)
	}
	if r := got[bob]; r.Points != 0 || r.Won != 0 || r.Drawn != 0 || r.Lost != 1 || r.GoalsFor != 1 {
		t.Errorf("bob (loser) = %+v, want 0 points / 1 loss / 1 goal", r)
	}
}

func TestComputePointsStandings_Draw(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()

	match := newMatch(
		newTeam(uuid.New(), 1, newPlayer(alice, "alice", 1)),
		newTeam(uuid.New(), 1, newPlayer(bob, "bob", 1)),
	)

	got := pointsRowsByID(ComputePointsStandings([]models.MatchWithDetails{match}))

	for _, id := range []uuid.UUID{alice, bob} {
		if r := got[id]; r.Points != 1 || r.Drawn != 1 || r.Won != 0 || r.Lost != 0 {
			t.Errorf("player %s = %+v, want 1 point / 1 draw", id, r)
		}
	}
}

func TestComputePointsStandings_SkipsMatchWithAnEmptyTeam(t *testing.T) {
	alice := uuid.New()

	// White has no players yet: the match isn't "played" — it shouldn't count
	// as a win for black, nor a 0-0 draw for anyone.
	match := newMatch(
		newTeam(uuid.New(), 0, newPlayer(alice, "alice", 0)),
		newTeam(uuid.New(), 0),
	)

	rows := ComputePointsStandings([]models.MatchWithDetails{match})
	if len(rows) != 0 {
		t.Fatalf("expected no rows for a not-fully-rostered match, got %+v", rows)
	}
}

func TestComputePointsStandings_SkipsMatchWithoutExactlyTwoTeams(t *testing.T) {
	alice := uuid.New()

	match := newMatch(newTeam(uuid.New(), 1, newPlayer(alice, "alice", 1)))

	rows := ComputePointsStandings([]models.MatchWithDetails{match})
	if len(rows) != 0 {
		t.Fatalf("expected no rows for a match with a single team, got %+v", rows)
	}
}

func TestComputePointsStandings_AccumulatesAcrossMatches(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()

	match1 := newMatch(
		newTeam(uuid.New(), 2, newPlayer(alice, "alice", 2)),
		newTeam(uuid.New(), 0, newPlayer(bob, "bob", 0)),
	)
	match2 := newMatch(
		newTeam(uuid.New(), 1, newPlayer(alice, "alice", 1)),
		newTeam(uuid.New(), 1, newPlayer(bob, "bob", 1)),
	)

	got := pointsRowsByID(ComputePointsStandings([]models.MatchWithDetails{match1, match2}))

	if r := got[alice]; r.Played != 2 || r.Points != 4 || r.GoalsFor != 3 {
		t.Errorf("alice = %+v, want 2 played / 4 points (3 win + 1 draw) / 3 goals", r)
	}
	if r := got[bob]; r.Played != 2 || r.Points != 1 || r.GoalsFor != 1 {
		t.Errorf("bob = %+v, want 2 played / 1 point (1 draw) / 1 goal", r)
	}
}

func TestComputePointsStandings_SortOrder(t *testing.T) {
	// Alice and Bob both end up with 3 points, but Alice scored more goals so
	// she ranks first. Carol has 0 points and ranks last.
	alice, bob, carol := uuid.New(), uuid.New(), uuid.New()

	match1 := newMatch(
		newTeam(uuid.New(), 3, newPlayer(alice, "alice", 3)),
		newTeam(uuid.New(), 0, newPlayer(carol, "carol", 0)),
	)
	match2 := newMatch(
		newTeam(uuid.New(), 1, newPlayer(bob, "bob", 1)),
		newTeam(uuid.New(), 0, newPlayer(carol, "carol", 0)),
	)

	rows := ComputePointsStandings([]models.MatchWithDetails{match1, match2})
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d: %+v", len(rows), rows)
	}
	if rows[0].PlayerID != alice || rows[1].PlayerID != bob || rows[2].PlayerID != carol {
		t.Errorf("unexpected order: %+v", rows)
	}
}

func TestComputeScorers_SumsGoalsAcrossMatches(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()

	match1 := newMatch(
		newTeam(uuid.New(), 2, newPlayer(alice, "alice", 2)),
		newTeam(uuid.New(), 1, newPlayer(bob, "bob", 1)),
	)
	match2 := newMatch(
		newTeam(uuid.New(), 1, newPlayer(alice, "alice", 1)),
		newTeam(uuid.New(), 3, newPlayer(bob, "bob", 3)),
	)

	rows := ComputeScorers([]models.MatchWithDetails{match1, match2})
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d: %+v", len(rows), rows)
	}
	if rows[0].PlayerID != bob || rows[0].Goals != 4 || rows[0].Played != 2 {
		t.Errorf("rows[0] = %+v, want bob with 4 goals over 2 matches", rows[0])
	}
	if rows[1].PlayerID != alice || rows[1].Goals != 3 {
		t.Errorf("rows[1] = %+v, want alice with 3 goals", rows[1])
	}
}

func TestComputeScorers_TieBrokenByName(t *testing.T) {
	alice, zack := uuid.New(), uuid.New()

	match := newMatch(
		newTeam(uuid.New(), 1, newPlayer(zack, "zack", 1)),
		newTeam(uuid.New(), 1, newPlayer(alice, "alice", 1)),
	)

	rows := ComputeScorers([]models.MatchWithDetails{match})
	if len(rows) != 2 || rows[0].Name != "alice" || rows[1].Name != "zack" {
		t.Errorf("expected alphabetical tie-break (alice, zack), got %+v", rows)
	}
}

// Own goals: ComputePointsStandings/ComputeScorers are pure functions of
// already-loaded match data, so Team.Score here is what MatchService would
// have already computed upstream (crediting the own goal to the OTHER
// team — see matches.go) — these tests exist to pin that these two
// functions never read PlayerCustom.OwnGoals themselves, so an own goal
// never inflates the scoring player's own GoalsFor/Goals tally.

func TestComputePointsStandings_OwnGoalsDoNotCountAsPersonalGoals(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()

	// Alice concedes an own goal (credited to white's Score, hence white
	// shows 1-0 here) but scores nothing herself.
	match := newMatch(
		newTeam(uuid.New(), 0, models.PlayerCustom{ID: alice, Name: "alice", GoalsScored: 0, OwnGoals: 1}),
		newTeam(uuid.New(), 1, newPlayer(bob, "bob", 0)),
	)

	got := pointsRowsByID(ComputePointsStandings([]models.MatchWithDetails{match}))

	if r := got[alice]; r.GoalsFor != 0 || r.Won != 0 || r.Lost != 1 || r.OwnGoals != 1 {
		t.Errorf("alice = %+v, want 0 goals for, a loss, and OwnGoals 1 (an own goal is not a personal goal, but is still reported)", r)
	}
	if r := got[bob]; r.GoalsFor != 0 || r.Won != 1 || r.OwnGoals != 0 {
		t.Errorf("bob = %+v, want 0 personal goals, a win (credited from alice's own goal), and no own goals of his own", r)
	}
}

func TestComputePointsStandings_OwnGoalsAccumulateAcrossMatches(t *testing.T) {
	alice := uuid.New()

	match1 := newMatch(
		newTeam(uuid.New(), 0, models.PlayerCustom{ID: alice, Name: "alice", GoalsScored: 1, OwnGoals: 1}),
		newTeam(uuid.New(), 1, newPlayer(uuid.New(), "bob", 0)),
	)
	match2 := newMatch(
		newTeam(uuid.New(), 2, models.PlayerCustom{ID: alice, Name: "alice", GoalsScored: 2, OwnGoals: 2}),
		newTeam(uuid.New(), 0, newPlayer(uuid.New(), "carol", 0)),
	)

	got := pointsRowsByID(ComputePointsStandings([]models.MatchWithDetails{match1, match2}))

	if r := got[alice]; r.OwnGoals != 3 || r.GoalsFor != 3 {
		t.Errorf("alice = %+v, want OwnGoals 3 (1+2) and GoalsFor 3 (1+2), tracked independently", r)
	}
}

func TestComputeScorers_OwnGoalsExcludedFromPersonalTally(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()

	match := newMatch(
		newTeam(uuid.New(), 0, models.PlayerCustom{ID: alice, Name: "alice", GoalsScored: 0, OwnGoals: 1}),
		newTeam(uuid.New(), 1, newPlayer(bob, "bob", 0)),
	)

	rows := ComputeScorers([]models.MatchWithDetails{match})
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows (one per rostered player), got %d: %+v", len(rows), rows)
	}
	byID := make(map[uuid.UUID]models.ScorerRow, len(rows))
	for _, r := range rows {
		byID[r.PlayerID] = r
	}
	if byID[alice].Goals != 0 {
		t.Errorf("alice's Goals = %d, want 0 (own goal must not count toward the scorers table)", byID[alice].Goals)
	}
	if byID[alice].OwnGoals != 1 {
		t.Errorf("alice's OwnGoals = %d, want 1 (still reported, just not folded into Goals)", byID[alice].OwnGoals)
	}
	if byID[bob].OwnGoals != 0 {
		t.Errorf("bob's OwnGoals = %d, want 0", byID[bob].OwnGoals)
	}
}

// motmRowsByID mirrors pointsRowsByID above, for ComputeMotmStandings' rows.
func motmRowsByID(rows []models.MotmStandingRow) map[uuid.UUID]models.MotmStandingRow {
	m := make(map[uuid.UUID]models.MotmStandingRow, len(rows))
	for _, r := range rows {
		m[r.PlayerID] = r
	}
	return m
}

// TestComputeMotmStandings_CountsOneAwardPerMatch: a match with a clear
// winner increments that player's award count by exactly one, and a player
// who was in the tally but not the eventual winner earns nothing that match.
func TestComputeMotmStandings_CountsOneAwardPerMatch(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()
	match := newMatch(newTeam(uuid.New(), 0, newPlayer(alice, "alice", 0), newPlayer(bob, "bob", 0)))

	votes := map[uuid.UUID][]models.MatchVoteTally{
		match.ID: {candidate(alice, "alice", 3), candidate(bob, "bob", 1)},
	}

	rows := motmRowsByID(ComputeMotmStandings([]models.MatchWithDetails{match}, votes))
	if r, ok := rows[alice]; !ok || r.Awards != 1 {
		t.Errorf("alice = %+v (present=%v), want 1 award", r, ok)
	}
	if _, ok := rows[bob]; ok {
		t.Errorf("bob has a standings row despite never winning the award: %+v", rows)
	}
}

// TestComputeMotmStandings_TieAwardsEveryone: a tie in one match's tally
// increments every tied player's count, matching ComputeMotmWinners' own
// tie-inclusive rule.
func TestComputeMotmStandings_TieAwardsEveryone(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()
	match := newMatch(newTeam(uuid.New(), 0, newPlayer(alice, "alice", 0), newPlayer(bob, "bob", 0)))

	votes := map[uuid.UUID][]models.MatchVoteTally{
		match.ID: {candidate(alice, "alice", 2), candidate(bob, "bob", 2)},
	}

	rows := motmRowsByID(ComputeMotmStandings([]models.MatchWithDetails{match}, votes))
	if r := rows[alice]; r.Awards != 1 {
		t.Errorf("alice = %+v, want 1 award", r)
	}
	if r := rows[bob]; r.Awards != 1 {
		t.Errorf("bob = %+v, want 1 award", r)
	}
}

// TestComputeMotmStandings_AccumulatesAcrossMatches: winning two matches'
// award counts as 2, not a new row each time.
func TestComputeMotmStandings_AccumulatesAcrossMatches(t *testing.T) {
	alice := uuid.New()
	match1 := newMatch(newTeam(uuid.New(), 0, newPlayer(alice, "alice", 0)))
	match2 := newMatch(newTeam(uuid.New(), 0, newPlayer(alice, "alice", 0)))

	votes := map[uuid.UUID][]models.MatchVoteTally{
		match1.ID: {candidate(alice, "alice", 1)},
		match2.ID: {candidate(alice, "alice", 5)},
	}

	rows := motmRowsByID(ComputeMotmStandings([]models.MatchWithDetails{match1, match2}, votes))
	if r := rows[alice]; r.Awards != 2 {
		t.Errorf("alice = %+v, want 2 awards (won both matches)", r)
	}
}

// TestComputeMotmStandings_MatchWithNoVotesContributesNothing: a match absent
// from the votesByMatch map (nobody voted) must not blow up or fabricate a
// row.
func TestComputeMotmStandings_MatchWithNoVotesContributesNothing(t *testing.T) {
	match := newMatch(newTeam(uuid.New(), 0, newPlayer(uuid.New(), "alice", 0)))

	rows := ComputeMotmStandings([]models.MatchWithDetails{match}, map[uuid.UUID][]models.MatchVoteTally{})
	if len(rows) != 0 {
		t.Errorf("rows = %+v, want none for a match with no votes at all", rows)
	}
}

// TestComputeMotmStandings_SortOrder: most awards first, alphabetical name as
// the tie-break, mirroring ComputePointsStandings/ComputeScorers' own
// convention.
func TestComputeMotmStandings_SortOrder(t *testing.T) {
	alice, bob, carol := uuid.New(), uuid.New(), uuid.New()
	match1 := newMatch(newTeam(uuid.New(), 0, newPlayer(alice, "alice", 0)))
	match2 := newMatch(newTeam(uuid.New(), 0, newPlayer(bob, "bob", 0)))
	match3 := newMatch(newTeam(uuid.New(), 0, newPlayer(carol, "carol", 0)))

	votes := map[uuid.UUID][]models.MatchVoteTally{
		match1.ID: {candidate(alice, "alice", 1)},
		match2.ID: {candidate(bob, "bob", 1)},
		match3.ID: {candidate(carol, "carol", 1)},
	}

	rows := ComputeMotmStandings([]models.MatchWithDetails{match1, match2, match3}, votes)
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d: %+v", len(rows), rows)
	}
	// All three are tied at 1 award each, so alphabetical order decides.
	if rows[0].Name != "alice" || rows[1].Name != "bob" || rows[2].Name != "carol" {
		t.Errorf("expected alphabetical tie-break (alice, bob, carol), got %+v", rows)
	}
}

// TestIsMatchCompleted mirrors the frontend's own matchStatus tests
// (MatchesPanel.spec.js/MatchDetails.spec.js): "Completed" starts at
// midnight the day after the match, "Upcoming" covers every instant up to
// and including the match's own day — independent of anything else about
// the match.
func TestIsMatchCompleted(t *testing.T) {
	playedOn := models.Date(time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC))

	tests := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"on match day itself", time.Date(2026, 9, 3, 23, 0, 0, 0, time.UTC), false},
		{"one second before the day after", time.Date(2026, 9, 3, 23, 59, 59, 0, time.UTC), false},
		{"at the stroke of the day after", time.Date(2026, 9, 4, 0, 0, 0, 0, time.UTC), true},
		{"well after", time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			match := models.MatchWithDetails{Date: playedOn}
			if got := IsMatchCompleted(match, tt.now); got != tt.want {
				t.Errorf("IsMatchCompleted() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestFilterCompletedMatches_ExcludesAComposedButUpcomingMatch is the exact
// scenario real feedback flagged: an admin can compose a scheduled match's
// roster (via "Fill teams from sign-ups") before its own kick-off, so
// ComputePointsStandings'/ComputeScorers' own "both teams have players"
// check alone can't tell an upcoming match from a played one. The filter
// applied upstream of those functions (see GetPointsStandings/GetScorers/
// GetMotmStandings in standings.go) is what actually excludes it.
func TestFilterCompletedMatches_ExcludesAComposedButUpcomingMatch(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)

	upcoming := models.MatchWithDetails{
		ID:   uuid.New(),
		Date: models.Date(now), // today — not completed until tomorrow
		Teams: []models.TeamWithPlayers{
			newTeam(uuid.New(), 2, newPlayer(alice, "alice", 2)),
			newTeam(uuid.New(), 1, newPlayer(bob, "bob", 1)),
		},
	}
	played := models.MatchWithDetails{
		ID:   uuid.New(),
		Date: models.Date(now.AddDate(0, 0, -2)),
		Teams: []models.TeamWithPlayers{
			newTeam(uuid.New(), 2, newPlayer(alice, "alice", 2)),
			newTeam(uuid.New(), 1, newPlayer(bob, "bob", 1)),
		},
	}

	filtered := FilterCompletedMatches([]models.MatchWithDetails{upcoming, played}, now)
	if len(filtered) != 1 || filtered[0].ID != played.ID {
		t.Fatalf("FilterCompletedMatches = %+v, want only the played match", filtered)
	}

	// Threaded all the way through: an upcoming composed match must not
	// inflate a player's points/goals until it's actually completed.
	rows := pointsRowsByID(ComputePointsStandings(filtered))
	if r := rows[alice]; r.Played != 1 {
		t.Errorf("alice.Played = %d after filtering, want 1 (only the played match should count)", r.Played)
	}
}

// predictionRowsByID mirrors pointsRowsByID for PredictionStandingRow.
func predictionRowsByID(rows []models.PredictionStandingRow) map[uuid.UUID]models.PredictionStandingRow {
	m := make(map[uuid.UUID]models.PredictionStandingRow, len(rows))
	for _, r := range rows {
		m[r.PlayerID] = r
	}
	return m
}

// With no prior match history, EloRatingsBeforeMatch returns every player
// at EloStartingRating on both sides, so ComputeMatchOdds(1500, 1500)'s own
// fixed values apply — 3.333.. for either team, 2.5 for a draw (see
// matchOdds_test.go's own TestComputeMatchOdds_EvenMatch for the same
// figures pinned directly).
const (
	testEvenOdds     = 1.0 / 0.30
	testEvenDrawOdds = 1.0 / 0.40
)

func TestComputePredictionStandings_CorrectPredictionNetsOddsMinusOne(t *testing.T) {
	alice := uuid.New()
	teamAID, teamBID := uuid.New(), uuid.New()
	match := models.MatchWithDetails{
		ID:   uuid.New(),
		Date: models.Date(time.Now()),
		Teams: []models.TeamWithPlayers{
			{ID: teamAID, Score: 2, Players: []models.PlayerCustom{{ID: uuid.New(), Name: "scorer"}}},
			{ID: teamBID, Score: 0, Players: []models.PlayerCustom{{ID: uuid.New(), Name: "other"}}},
		},
	}
	predictions := map[uuid.UUID][]models.MatchPredictionEntry{
		match.ID: {{PlayerID: alice, Name: "alice", PredictedTeamID: &teamAID}},
	}

	rows := predictionRowsByID(ComputePredictionStandings([]models.MatchWithDetails{match}, []models.MatchWithDetails{match}, predictions))

	r, ok := rows[alice]
	if !ok {
		t.Fatalf("alice has no row at all, want one")
	}
	if r.Predictions != 1 || r.Correct != 1 {
		t.Errorf("alice = %+v, want 1 prediction, 1 correct", r)
	}
	wantPoints := testEvenOdds - 1
	if !almostEqual(r.Points, wantPoints) {
		t.Errorf("alice.Points = %.3f, want ~%.3f (even-match team odds minus the one token staked)", r.Points, wantPoints)
	}
}

func TestComputePredictionStandings_WrongPredictionNetsMinusOne(t *testing.T) {
	alice := uuid.New()
	teamAID, teamBID := uuid.New(), uuid.New()
	match := models.MatchWithDetails{
		ID:   uuid.New(),
		Date: models.Date(time.Now()),
		Teams: []models.TeamWithPlayers{
			{ID: teamAID, Score: 2, Players: []models.PlayerCustom{{ID: uuid.New(), Name: "scorer"}}},
			{ID: teamBID, Score: 0, Players: []models.PlayerCustom{{ID: uuid.New(), Name: "other"}}},
		},
	}
	// alice backs team B, but team A wins.
	predictions := map[uuid.UUID][]models.MatchPredictionEntry{
		match.ID: {{PlayerID: alice, Name: "alice", PredictedTeamID: &teamBID}},
	}

	rows := predictionRowsByID(ComputePredictionStandings([]models.MatchWithDetails{match}, []models.MatchWithDetails{match}, predictions))

	r := rows[alice]
	if r.Predictions != 1 || r.Correct != 0 {
		t.Errorf("alice = %+v, want 1 prediction, 0 correct", r)
	}
	if !almostEqual(r.Points, -1) {
		t.Errorf("alice.Points = %.3f, want -1 (the one token staked, lost)", r.Points)
	}
}

func TestComputePredictionStandings_CorrectDrawPrediction(t *testing.T) {
	alice := uuid.New()
	teamAID, teamBID := uuid.New(), uuid.New()
	match := models.MatchWithDetails{
		ID:   uuid.New(),
		Date: models.Date(time.Now()),
		Teams: []models.TeamWithPlayers{
			{ID: teamAID, Score: 1, Players: []models.PlayerCustom{{ID: uuid.New(), Name: "a"}}},
			{ID: teamBID, Score: 1, Players: []models.PlayerCustom{{ID: uuid.New(), Name: "b"}}},
		},
	}
	predictions := map[uuid.UUID][]models.MatchPredictionEntry{
		match.ID: {{PlayerID: alice, Name: "alice", PredictedTeamID: nil}},
	}

	rows := predictionRowsByID(ComputePredictionStandings([]models.MatchWithDetails{match}, []models.MatchWithDetails{match}, predictions))

	r := rows[alice]
	wantPoints := testEvenDrawOdds - 1
	if r.Correct != 1 || !almostEqual(r.Points, wantPoints) {
		t.Errorf("alice = %+v, want 1 correct and ~%.3f points (even-match draw odds minus stake)", r, wantPoints)
	}
}

func TestComputePredictionStandings_SkipsMatchesWithNoPredictions(t *testing.T) {
	teamAID, teamBID := uuid.New(), uuid.New()
	match := models.MatchWithDetails{
		ID:   uuid.New(),
		Date: models.Date(time.Now()),
		Teams: []models.TeamWithPlayers{
			{ID: teamAID, Players: []models.PlayerCustom{{ID: uuid.New(), Name: "a"}}},
			{ID: teamBID, Players: []models.PlayerCustom{{ID: uuid.New(), Name: "b"}}},
		},
	}

	rows := ComputePredictionStandings([]models.MatchWithDetails{match}, []models.MatchWithDetails{match}, map[uuid.UUID][]models.MatchPredictionEntry{})
	if len(rows) != 0 {
		t.Fatalf("expected no rows for a match nobody predicted, got %+v", rows)
	}
}

func TestComputePredictionStandings_SkipsAnUncomposedMatch(t *testing.T) {
	alice := uuid.New()
	teamAID, teamBID := uuid.New(), uuid.New()
	// Scheduled, but white's side has no roster yet — no derivable result.
	match := models.MatchWithDetails{
		ID:   uuid.New(),
		Date: models.Date(time.Now()),
		Teams: []models.TeamWithPlayers{
			{ID: teamAID, Players: []models.PlayerCustom{{ID: uuid.New(), Name: "a"}}},
			{ID: teamBID, Players: []models.PlayerCustom{}},
		},
	}
	predictions := map[uuid.UUID][]models.MatchPredictionEntry{
		match.ID: {{PlayerID: alice, Name: "alice", PredictedTeamID: &teamAID}},
	}

	rows := ComputePredictionStandings([]models.MatchWithDetails{match}, []models.MatchWithDetails{match}, predictions)
	if len(rows) != 0 {
		t.Fatalf("expected no rows for an uncomposed match, got %+v", rows)
	}
}

// TestComputePredictionStandings_UsesFullHistoryForOddsNotJustCountedMatches
// pins the exact bug this function's own doc comment warns about: settling
// a counted (season-filtered) match's prediction must replay Elo against the
// group's *entire* history, not just the matches passed in as "counted" —
// otherwise a group with more than one season would understate (or reset)
// every player's true rating the moment a season filter narrows the input.
func TestComputePredictionStandings_UsesFullHistoryForOddsNotJustCountedMatches(t *testing.T) {
	alice := []models.PlayerCustom{{ID: uuid.New(), Name: "alice"}}
	bob := []models.PlayerCustom{{ID: uuid.New(), Name: "bob"}}
	alicePredicts := alice[0].ID

	// A prior "season" of matches, all won by alice's side, pushing her Elo
	// rating well above the starting value before the counted match below.
	day1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC)
	day3 := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	priorSeason := []models.MatchWithDetails{
		eloMatch(day1, day1, alice, 3, bob, 0),
		eloMatch(day2, day2, alice, 3, bob, 0),
		eloMatch(day3, day3, alice, 3, bob, 0),
	}

	// This season's only match: alice's team (now the clear favourite) wins
	// again, and alice correctly predicted it.
	counted := eloMatch(time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Time{}, alice, 2, bob, 0)
	teamAID := counted.Teams[0].ID
	predictions := map[uuid.UUID][]models.MatchPredictionEntry{
		counted.ID: {{PlayerID: alicePredicts, Name: "alice", PredictedTeamID: &teamAID}},
	}

	allMatches := append(append([]models.MatchWithDetails{}, priorSeason...), counted)

	withFullHistory := predictionRowsByID(ComputePredictionStandings(allMatches, []models.MatchWithDetails{counted}, predictions))
	// The bug this guards against: passing only the counted match as if it
	// were also the full history, so EloRatingsBeforeMatch sees no prior
	// season at all and treats both sides as freshly started.
	withOnlyCountedAsHistory := predictionRowsByID(ComputePredictionStandings([]models.MatchWithDetails{counted}, []models.MatchWithDetails{counted}, predictions))

	if withFullHistory[alicePredicts].Points == withOnlyCountedAsHistory[alicePredicts].Points {
		t.Fatalf("points were identical (%.3f) whether or not the prior season was included — the odds must differ once alice's side is a known favourite rather than an even match", withFullHistory[alicePredicts].Points)
	}
	// Alice's side is now the proven favourite, so backing them correctly
	// nets *less* than the even-match baseline (2.857-1), not the same.
	if withFullHistory[alicePredicts].Points >= testEvenOdds-1 {
		t.Errorf("points with full history = %.3f, want below the even-match baseline (%.3f) now that alice's side is a real favourite", withFullHistory[alicePredicts].Points, testEvenOdds-1)
	}
}

// TestFilterResultRecorded: predictions are settled once the admin has
// saved the score, not on a calendar rule — a match that kicked off days
// ago but has no recorded result still doesn't count, while one recorded
// an hour after kick-off counts straight away.
func TestFilterResultRecorded(t *testing.T) {
	now := time.Now()
	recordedAt := now.Add(-time.Hour)
	recorded := models.MatchWithDetails{ID: uuid.New(), Date: models.Date(now), ResultRecordedAt: &recordedAt}
	notYet := models.MatchWithDetails{ID: uuid.New(), Date: models.Date(now.AddDate(0, 0, -5))}

	filtered := FilterResultRecorded([]models.MatchWithDetails{recorded, notYet})
	if len(filtered) != 1 || filtered[0].ID != recorded.ID {
		t.Fatalf("FilterResultRecorded = %+v, want only the recorded match", filtered)
	}
}

// TestComputePredictionStandings_HistoryOldestFirst: each row carries every
// settled prediction, oldest first whatever order the matches arrive in,
// with the pick's odds and what it earned.
func TestComputePredictionStandings_HistoryOldestFirst(t *testing.T) {
	alice := uuid.New()
	newer := eloMatch(time.Date(2026, 10, 8, 0, 0, 0, 0, time.UTC), time.Time{},
		[]models.PlayerCustom{{ID: uuid.New(), Name: "x"}}, 0, []models.PlayerCustom{{ID: uuid.New(), Name: "y"}}, 2)
	older := eloMatch(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Time{},
		[]models.PlayerCustom{{ID: uuid.New(), Name: "x"}}, 1, []models.PlayerCustom{{ID: uuid.New(), Name: "y"}}, 0)
	predictions := map[uuid.UUID][]models.MatchPredictionEntry{
		newer.ID: {{PlayerID: alice, Name: "alice", PredictedTeamID: &newer.Teams[0].ID}},
		older.ID: {{PlayerID: alice, Name: "alice", PredictedTeamID: &older.Teams[0].ID}},
	}
	matches := []models.MatchWithDetails{newer, older} // newest first, as loaded

	row := predictionRowsByID(ComputePredictionStandings(matches, matches, predictions))[alice]

	if len(row.History) != 2 || row.History[0].MatchID != older.ID || row.History[1].MatchID != newer.ID {
		t.Fatalf("History = %+v, want the older match first", row.History)
	}
	hit, miss := row.History[0], row.History[1]
	if !hit.Correct || hit.Points != hit.Odds-1 || hit.ScoreA != 1 || hit.ScoreB != 0 {
		t.Errorf("first entry = %+v, want a hit worth odds-1 on a 1-0", hit)
	}
	if miss.Correct || miss.Points != -1 {
		t.Errorf("second entry = %+v, want a miss worth -1", miss)
	}
	if row.Points != hit.Points+miss.Points {
		t.Errorf("row points %.3f != sum of history %.3f", row.Points, hit.Points+miss.Points)
	}
}

// TestIsMatchCounted pins when a match starts counting in the points,
// scorers, profile and Elo standings: the moment its result is recorded,
// or — for a match created without a schedule, which never gets a
// ResultRecordedAt — at midnight after its day.
func TestIsMatchCounted(t *testing.T) {
	day := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	kickoff := day.Add(20 * time.Hour)
	recordedAt := kickoff.Add(2 * time.Hour)

	tests := []struct {
		name  string
		match models.MatchWithDetails
		now   time.Time
		want  bool
	}{
		{"scheduled, score recorded, same evening", models.MatchWithDetails{Date: models.Date(day), ScheduledAt: &kickoff, ResultRecordedAt: &recordedAt}, recordedAt.Add(time.Minute), true},
		{"scheduled, score recorded, days later", models.MatchWithDetails{Date: models.Date(day), ScheduledAt: &kickoff, ResultRecordedAt: &recordedAt}, day.AddDate(0, 0, 10), true},
		{"scheduled, score not recorded, after kick-off", models.MatchWithDetails{Date: models.Date(day), ScheduledAt: &kickoff}, kickoff.Add(time.Hour), false},
		{"scheduled, score not recorded, days later", models.MatchWithDetails{Date: models.Date(day), ScheduledAt: &kickoff}, day.AddDate(0, 0, 10), false},
		{"unscheduled, on its day", models.MatchWithDetails{Date: models.Date(day)}, day.Add(23 * time.Hour), false},
		{"unscheduled, at midnight after", models.MatchWithDetails{Date: models.Date(day)}, day.AddDate(0, 0, 1), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsMatchCounted(tt.match, tt.now); got != tt.want {
				t.Errorf("IsMatchCounted() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestIsMotmVoteClosed uses VotingWindowError's own deadline
// (MotmVotingDeadline): midnight two days after the match day without a
// kick-off, kick-off + 24h with one.
func TestIsMotmVoteClosed(t *testing.T) {
	day := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	kickoff := day.Add(19*time.Hour + 45*time.Minute)
	for _, tt := range []struct {
		name        string
		scheduledAt *time.Time
		now         time.Time
		want        bool
	}{
		{"the day after", nil, day.AddDate(0, 0, 1).Add(12 * time.Hour), false},
		{"one second before the deadline", nil, day.AddDate(0, 0, 2).Add(-time.Second), false},
		{"at the deadline", nil, day.AddDate(0, 0, 2), true},
		{"scheduled, one second before kick-off + 24h", &kickoff, kickoff.Add(24*time.Hour - time.Second), false},
		{"scheduled, at kick-off + 24h", &kickoff, kickoff.Add(24 * time.Hour), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			match := models.MatchWithDetails{Date: models.Date(day), ScheduledAt: tt.scheduledAt}
			if got := IsMotmVoteClosed(match, tt.now); got != tt.want {
				t.Errorf("IsMotmVoteClosed() = %v, want %v", got, tt.want)
			}
			if gotErr := VotingWindowError(models.Match{Date: models.Date(day), ScheduledAt: tt.scheduledAt}, tt.now) != nil; gotErr != tt.want {
				t.Errorf("VotingWindowError closed = %v, IsMotmVoteClosed = %v: the two deadlines disagree", gotErr, tt.want)
			}
		})
	}
}

// TestFilterCountedMatches_CountsARecordedScoreAtOnce: points and goals of a
// scheduled match count the moment its score is recorded, on its own day,
// and not at all while it isn't.
func TestFilterCountedMatches_CountsARecordedScoreAtOnce(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()
	now := time.Date(2026, 9, 3, 22, 30, 0, 0, time.UTC)
	kickoff := time.Date(2026, 9, 3, 20, 0, 0, 0, time.UTC)
	recordedAt := now.Add(-10 * time.Minute)
	teams := func() []models.TeamWithPlayers {
		return []models.TeamWithPlayers{
			newTeam(uuid.New(), 2, newPlayer(alice, "alice", 2)),
			newTeam(uuid.New(), 1, newPlayer(bob, "bob", 1)),
		}
	}
	recorded := models.MatchWithDetails{ID: uuid.New(), Date: models.Date(kickoff), ScheduledAt: &kickoff, ResultRecordedAt: &recordedAt, Teams: teams()}
	pending := models.MatchWithDetails{ID: uuid.New(), Date: models.Date(kickoff.AddDate(0, 0, -7)), ScheduledAt: &kickoff, Teams: teams()}

	filtered := FilterCountedMatches([]models.MatchWithDetails{recorded, pending}, now)
	if len(filtered) != 1 || filtered[0].ID != recorded.ID {
		t.Fatalf("FilterCountedMatches = %+v, want only the recorded match", filtered)
	}
	rows := pointsRowsByID(ComputePointsStandings(filtered))
	if r := rows[alice]; r.Played != 1 || r.Points == 0 {
		t.Errorf("alice = %+v, want the recorded win counted at once", r)
	}
	scorers := ComputeScorers(filtered)
	if len(scorers) == 0 {
		t.Errorf("ComputeScorers = %+v, want the recorded goals counted at once", scorers)
	}
}

// TestFilterMotmCountedMatches: a MOTM award counts only once the vote is
// closed, and only for a recorded result or an unscheduled match.
func TestFilterMotmCountedMatches(t *testing.T) {
	day := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	kickoff := day.Add(20 * time.Hour)
	recordedAt := kickoff.Add(2 * time.Hour)
	recorded := models.MatchWithDetails{ID: uuid.New(), Date: models.Date(day), ScheduledAt: &kickoff, ResultRecordedAt: &recordedAt}
	pending := models.MatchWithDetails{ID: uuid.New(), Date: models.Date(day), ScheduledAt: &kickoff}
	unscheduled := models.MatchWithDetails{ID: uuid.New(), Date: models.Date(day)}
	all := []models.MatchWithDetails{recorded, pending, unscheduled}

	ids := func(matches []models.MatchWithDetails) map[uuid.UUID]bool {
		set := map[uuid.UUID]bool{}
		for _, match := range matches {
			set[match.ID] = true
		}
		return set
	}
	if got := FilterMotmCountedMatches(all, recordedAt.Add(time.Hour)); len(got) != 0 {
		t.Errorf("vote open on match night: got %d matches, want none", len(got))
	}
	if got := FilterMotmCountedMatches(all, kickoff.Add(24*time.Hour-time.Second)); len(got) != 0 {
		t.Errorf("vote still open the next evening: got %d matches, want none", len(got))
	}
	got := ids(FilterMotmCountedMatches(all, day.AddDate(0, 0, 2)))
	if !got[recorded.ID] || !got[unscheduled.ID] || got[pending.ID] || len(got) != 2 {
		t.Errorf("vote closed: got %v, want the recorded and the unscheduled match, not the unrecorded one", got)
	}
	// Threaded through: the leader of a still-open vote wins nothing yet.
	votes := map[uuid.UUID][]models.MatchVoteTally{recorded.ID: {{PlayerID: uuid.New(), Name: "alice", Votes: 3}}}
	if rows := ComputeMotmStandings(FilterMotmCountedMatches(all, day.AddDate(0, 0, 1)), votes); len(rows) != 0 {
		t.Errorf("ComputeMotmStandings with the vote open = %+v, want no award", rows)
	}
	if rows := ComputeMotmStandings(FilterMotmCountedMatches(all, day.AddDate(0, 0, 2)), votes); len(rows) != 1 || rows[0].Awards != 1 {
		t.Errorf("ComputeMotmStandings with the vote closed = %+v, want alice's award", rows)
	}
}

// formMatches builds n settled matches, one per day, oldest first, where
// team A always wins 1-0 (so a pick of team A is right, a draw is wrong).
// The returned slice is newest first, like GetMatchesDetails.
func formMatches(n int) (newestFirst []models.MatchWithDetails, teamA []uuid.UUID) {
	base := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		a, b := uuid.New(), uuid.New()
		teamA = append(teamA, a)
		newestFirst = append([]models.MatchWithDetails{{
			ID:   uuid.New(),
			Date: models.Date(base.AddDate(0, 0, i)),
			Teams: []models.TeamWithPlayers{
				newTeam(a, 1, newPlayer(uuid.New(), "a", 1)),
				newTeam(b, 0, newPlayer(uuid.New(), "b", 0)),
			},
		}}, newestFirst...)
	}
	return newestFirst, teamA
}

// formOf runs the standings over matches (newest first) and returns player's
// Last5; bets maps the oldest-first index of a match to the pick (nil = draw).
func formOf(t *testing.T, matches []models.MatchWithDetails, teamA []uuid.UUID, player uuid.UUID, bets map[int]*uuid.UUID, others map[int]bool) []models.PredictionFormSlot {
	t.Helper()
	predictions := map[uuid.UUID][]models.MatchPredictionEntry{}
	n := len(matches)
	for idx, pick := range bets {
		id := matches[n-1-idx].ID
		predictions[id] = append(predictions[id], models.MatchPredictionEntry{PlayerID: player, Name: "claudio", PredictedTeamID: pick})
	}
	for idx := range others {
		id := matches[n-1-idx].ID
		predictions[id] = append(predictions[id], models.MatchPredictionEntry{PlayerID: uuid.New(), Name: "other", PredictedTeamID: nil})
	}
	rows := predictionRowsByID(ComputePredictionStandings(matches, matches, predictions))
	row, ok := rows[player]
	if !ok {
		t.Fatalf("player has no row")
	}
	return row.Last5
}

func wantForm(t *testing.T, got []models.PredictionFormSlot, want ...string) {
	t.Helper()
	results := make([]string, len(got))
	for i, slot := range got {
		results[i] = slot.Result
	}
	if len(results) != len(want) {
		t.Fatalf("Last5 = %v, want %v", results, want)
	}
	for i := range want {
		if results[i] != want[i] {
			t.Fatalf("Last5 = %v, want %v", results, want)
		}
		// A slot's points follow its result: the bet's own figure, 0 for none.
		switch want[i] {
		case won:
			if got[i].Points <= 0 {
				t.Errorf("slot %d won with %.2f points, want > 0", i, got[i].Points)
			}
		case lost:
			if got[i].Points != -1 {
				t.Errorf("slot %d lost with %.2f points, want -1", i, got[i].Points)
			}
		default:
			if got[i].Points != 0 {
				t.Errorf("slot %d (no bet) has %.2f points, want 0", i, got[i].Points)
			}
		}
	}
}

const (
	won  = models.PredictionFormWon
	lost = models.PredictionFormLost
	none = models.PredictionFormNone
)

// Claudio's case: five matches played, he bet only on the first (and won).
// The old form took his last five bets, so that lone win showed in the
// newest slot ("– – – – V"); it must sit on the oldest match instead.
func TestComputePredictionStandings_Last5_OneEarlyBetStaysOnItsMatch(t *testing.T) {
	matches, teamA := formMatches(5)
	claudio := uuid.New()
	got := formOf(t, matches, teamA, claudio, map[int]*uuid.UUID{0: &teamA[0]}, nil)
	wantForm(t, got, won, none, none, none, none)
}

// Each new match pushes that win one slot towards the old end, then off.
func TestComputePredictionStandings_Last5_SlidesOutAsMatchesArePlayed(t *testing.T) {
	claudio := uuid.New()
	for played, want := range map[int][]string{
		1: {won},
		2: {won, none},
		4: {won, none, none, none},
		5: {won, none, none, none, none},
		6: {none, none, none, none, none},
		7: {none, none, none, none, none},
	} {
		matches, teamA := formMatches(played)
		got := formOf(t, matches, teamA, claudio, map[int]*uuid.UUID{0: &teamA[0]}, map[int]bool{played - 1: true})
		wantForm(t, got, want...)
	}
}

// An irregular bettor: wins and losses mixed with skipped matches, over more
// than five matches — only the group's last five count, in date order.
func TestComputePredictionStandings_Last5_IrregularBettorOverMoreThanFiveMatches(t *testing.T) {
	matches, teamA := formMatches(8)
	player := uuid.New()
	bets := map[int]*uuid.UUID{
		0: &teamA[0], // outside the window
		3: &teamA[3], // won
		4: nil,       // draw picked, team A won: lost
		6: &teamA[6], // won
		// 5 and 7 skipped
	}
	got := formOf(t, matches, teamA, player, bets, nil)
	wantForm(t, got, won, lost, none, won, none)
}

// A match nobody predicted still takes a slot: the window is the group's
// matches, not the matches somebody bet on.
func TestComputePredictionStandings_Last5_MatchWithoutAnyPredictionTakesASlot(t *testing.T) {
	matches, teamA := formMatches(3)
	player := uuid.New()
	got := formOf(t, matches, teamA, player, map[int]*uuid.UUID{0: &teamA[0], 1: &teamA[1]}, nil)
	wantForm(t, got, won, won, none)
}

// A match without a derivable result (an empty roster) is not one of the
// group's settled matches, same rule as the points: it takes no slot.
func TestComputePredictionStandings_Last5_IgnoresMatchWithoutRoster(t *testing.T) {
	matches, teamA := formMatches(2)
	matches[0].Teams[1].Players = nil // the newest one
	player := uuid.New()
	got := formOf(t, matches, teamA, player, map[int]*uuid.UUID{0: &teamA[0]}, nil)
	wantForm(t, got, won)
}

// The window is built from the season-filtered counted matches, not from all
// of the group's history (which only feeds Elo).
func TestComputePredictionStandings_Last5_UsesCountedMatchesOnly(t *testing.T) {
	matches, teamA := formMatches(4)
	counted := matches[:2] // the two newest: "this season"
	player := uuid.New()
	predictions := map[uuid.UUID][]models.MatchPredictionEntry{
		matches[3].ID: {{PlayerID: player, Name: "p", PredictedTeamID: &teamA[0]}},
		matches[1].ID: {{PlayerID: player, Name: "p", PredictedTeamID: &teamA[2]}},
	}
	rows := predictionRowsByID(ComputePredictionStandings(matches, counted, predictions))
	wantForm(t, rows[player].Last5, won, none)
}

// Each slot names its match, oldest first, whichever order the matches came in.
func TestComputePredictionStandings_Last5_SlotsCarryTheirMatchIDOldestFirst(t *testing.T) {
	matches, teamA := formMatches(3) // newest first
	player := uuid.New()
	got := formOf(t, matches, teamA, player, map[int]*uuid.UUID{0: &teamA[0]}, nil)
	for i := range got {
		if want := matches[len(matches)-1-i].ID; got[i].MatchID != want {
			t.Errorf("slot %d MatchID = %v, want %v", i, got[i].MatchID, want)
		}
	}
}
