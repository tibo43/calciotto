package handlers_test

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"app/internal/handlers"
	"app/internal/models"
	"app/internal/services"
	"app/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// TestEloCurve_Integration covers the first group feature: GET /groups/me
// lists a group's features, and GET /groups/:id/elo/me answers only when the
// group has elo-curve, with the caller's own curve and nobody else's.
func TestEloCurve_Integration(t *testing.T) {
	db := testutil.OpenDB(t)
	tx := testutil.BeginTx(t, db)

	groupService := services.NewGroupService(tx)
	teamService := services.NewTeamService(tx)
	playerService := services.NewPlayerService(tx)
	matchService := services.NewMatchService(tx)
	membershipService := services.NewGroupMembershipService(tx)
	authService := services.NewAuthService(tx, testStandingsJWTSecret)

	group, err := groupService.CreateGroup("Zzz Elo Curve Group", services.DefaultTeamSpecs)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	teams, err := teamService.GetTeamsByGroupID(group.ID)
	if err != nil || len(teams) != 2 {
		t.Fatalf("teams: err=%v teams=%+v", err, teams)
	}
	login := func(name, email string, member bool) (uuid.UUID, string) {
		t.Helper()
		id, err := playerService.CreatePlayer(name)
		if err != nil {
			t.Fatalf("CreatePlayer: %v", err)
		}
		if member {
			if err := membershipService.AddPlayerToGroup(group.ID, id); err != nil {
				t.Fatalf("AddPlayerToGroup: %v", err)
			}
		}
		if err := authService.Signup(id, email, "s3cret-pass"); err != nil {
			t.Fatalf("Signup: %v", err)
		}
		token, err := authService.Login(email, "s3cret-pass")
		if err != nil {
			t.Fatalf("Login: %v", err)
		}
		return id, token
	}
	aliceID, aliceToken := login("Zzz Elo Curve Alice", "elo-curve-alice@example.com", true)
	bobID, bobToken := login("Zzz Elo Curve Bob", "elo-curve-bob@example.com", true)
	_, outsiderToken := login("Zzz Elo Curve Outsider", "elo-curve-outsider@example.com", false)

	// Alice beats Bob, then they draw.
	for i, goals := range [][2]int{{2, 0}, {1, 1}} {
		date := models.Date(time.Date(2025, time.October, 5+7*i, 0, 0, 0, 0, time.UTC))
		matchID, err := matchService.CreateMatch(services.MatchSpec{Date: date}, group.ID)
		if err != nil {
			t.Fatalf("CreateMatch: %v", err)
		}
		if err := matchService.UpdateMatch(matchID, group.ID, []models.TeamWithPlayers{
			{ID: teams[0].ID, Players: []models.PlayerCustom{{ID: aliceID, GoalsScored: goals[0]}}},
			{ID: teams[1].ID, Players: []models.PlayerCustom{{ID: bobID, GoalsScored: goals[1]}}},
		}); err != nil {
			t.Fatalf("UpdateMatch: %v", err)
		}
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	standingsHandler := handlers.NewStandingsHandler(services.NewStandingsService(tx, membershipService), membershipService)
	groupHandler := handlers.NewGroupHandler(groupService, membershipService)
	authRequired := handlers.AuthMiddleware(authService)
	router.GET("/groups/me", authRequired, groupHandler.GetMyGroups)
	router.GET("/groups/:id/elo/me", authRequired, handlers.RequireGroupMembershipByPathParam(membershipService, "id"),
		handlers.RequireGroupFeatureByPathParam(tx, "id", models.GroupFeatureEloCurve), standingsHandler.GetMyEloHistory)

	get := func(path, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	features := func() []string {
		t.Helper()
		rec := get("/groups/me", aliceToken)
		var groups []struct {
			ID       uuid.UUID `json:"id"`
			Features []string  `json:"features"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &groups); err != nil || len(groups) != 1 {
			t.Fatalf("GET /groups/me: %v, body %s", err, rec.Body.String())
		}
		if groups[0].Features == nil {
			t.Fatalf("features is null, want a list: %s", rec.Body.String())
		}
		return groups[0].Features
	}
	curvePath := "/groups/" + group.ID.String() + "/elo/me"

	if got := features(); len(got) != 0 {
		t.Errorf("features before = %v, want none", got)
	}
	rec := get(curvePath, aliceToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("without the feature: status %d, want 403, body %s", rec.Code, rec.Body.String())
	}
	var refusal struct{ Code string }
	_ = json.Unmarshal(rec.Body.Bytes(), &refusal)
	if refusal.Code != "group_feature_not_enabled" {
		t.Errorf("refusal code %q, body %s", refusal.Code, rec.Body.String())
	}

	if err := tx.Create(&models.GroupFeature{GroupID: group.ID, Feature: models.GroupFeatureEloCurve}).Error; err != nil {
		t.Fatalf("enable feature: %v", err)
	}
	if got := features(); len(got) != 1 || got[0] != models.GroupFeatureEloCurve {
		t.Errorf("features after = %v, want [elo-curve]", got)
	}

	if rec := get(curvePath, outsiderToken); rec.Code != http.StatusForbidden {
		t.Errorf("non-member: status %d, want 403", rec.Code)
	}

	decode := func(token string) models.EloHistory {
		t.Helper()
		rec := get(curvePath, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
		}
		var history models.EloHistory
		if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return history
	}
	alice := decode(aliceToken)
	bob := decode(bobToken)
	if alice.GamesPlayed != 2 || len(alice.Points) != 2 {
		t.Fatalf("alice = %+v, want two points", alice)
	}
	// Level ratings, provisional K 60: the win is worth +30, the loss -30.
	if math.Abs(alice.Points[0].Delta-30) > 1e-9 || math.Abs(bob.Points[0].Delta+30) > 1e-9 {
		t.Errorf("first match deltas: alice %v, bob %v, want +30 and -30", alice.Points[0].Delta, bob.Points[0].Delta)
	}
	if alice.Points[1].Rating != alice.Rating || !alice.Points[0].Date.Before(alice.Points[1].Date) {
		t.Errorf("alice's curve out of order or not ending on her rating: %+v", alice)
	}
	// A draw against a lower-rated player costs the favourite points.
	if alice.Points[1].Delta >= 0 || bob.Points[1].Delta <= 0 {
		t.Errorf("draw deltas: alice %v, bob %v", alice.Points[1].Delta, bob.Points[1].Delta)
	}
	// Each sees their own rating, never the other's.
	if alice.Rating == bob.Rating {
		t.Errorf("alice and bob got the same rating %v", alice.Rating)
	}
}
