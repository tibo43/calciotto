package handlers_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/internal/handlers"
	"app/internal/models"
	"app/internal/services"
	"app/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const testGroupBootstrapJWTSecret = "zzz-integration-test-group-bootstrap-secret"

// bootstrapEnv bundles the services a group-bootstrapping test needs, all
// bound to the same rolled-back transaction.
type bootstrapEnv struct {
	groups      *services.GroupService
	memberships *services.GroupMembershipService
	players     *services.PlayerService
	auth        *services.AuthService
	router      *gin.Engine
	joined      *joinRecorder
}

// joinRecorder records the member_joined notifications the handler sends.
type joinRecorder struct{ events []uuid.UUID }

func (r *joinRecorder) MemberJoined(groupID, playerID uuid.UUID, _ string) {
	r.events = append(r.events, groupID, playerID)
}

// newBootstrapEnv mirrors main.go's wiring for the routes involved in group
// creation and joining, so the middleware chain under test is the real one:
// POST /groups and POST /groups/join take authRequired alone, while
// invitation routes require administration of the group in the path.
func newBootstrapEnv(t *testing.T, tx *gorm.DB) *bootstrapEnv {
	t.Helper()

	groupService := services.NewGroupService(tx)
	membershipService := services.NewGroupMembershipService(tx)
	authService := services.NewAuthService(tx, testGroupBootstrapJWTSecret)
	groupHandler := handlers.NewGroupHandler(groupService, membershipService)
	joined := &joinRecorder{}
	groupHandler.Notifier = joined
	matchHandler := handlers.NewMatchHandler(services.NewMatchService(tx), membershipService)

	authRequired := handlers.AuthMiddleware(authService)
	requireGroupMember := handlers.RequireGroupMembership(membershipService)
	requireGroupMemberByPathID := handlers.RequireGroupMembershipByPathParam(membershipService, "id")
	requireGroupAdminByPathID := handlers.RequireGroupAdminByPathParam(membershipService, "id")

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/groups", authRequired, groupHandler.CreateGroup)
	router.POST("/groups/join", authRequired, groupHandler.JoinGroup)
	router.GET("/groups", authRequired, groupHandler.GetGroups)
	router.GET("/groups/me", authRequired, groupHandler.GetMyGroups)
	router.GET("/groups/:id", authRequired, requireGroupMemberByPathID, groupHandler.GetGroupByID)
	router.PUT("/groups/:id/details", authRequired, requireGroupAdminByPathID, groupHandler.UpdateGroupDetails)
	router.PUT("/groups/:id/location", authRequired, requireGroupAdminByPathID, groupHandler.UpdateGroupLocation)
	router.GET("/cities", handlers.SearchCities)
	router.GET("/groups/:id/invite-code", authRequired, requireGroupAdminByPathID, groupHandler.GetInviteCode)
	router.POST("/groups/:id/invite-code", authRequired, requireGroupAdminByPathID, groupHandler.ChangeInvitation)
	router.DELETE("/groups/:id/invite-code", authRequired, requireGroupAdminByPathID, groupHandler.ChangeInvitation)
	router.GET("/matches/details", authRequired, requireGroupMember, matchHandler.GetMatchesDetails)

	return &bootstrapEnv{
		groups:      groupService,
		memberships: membershipService,
		players:     services.NewPlayerService(tx),
		auth:        authService,
		router:      router,
		joined:      joined,
	}
}

// newAuthenticatedPlayer creates a player, claims it with credentials and logs
// in, returning the player id and a usable bearer token.
func (e *bootstrapEnv) newAuthenticatedPlayer(t *testing.T, name, email string) (uuid.UUID, string) {
	t.Helper()

	id, err := e.players.CreatePlayer(name)
	if err != nil {
		t.Fatalf("failed to create player %q: %v", name, err)
	}
	if err := e.auth.Signup(id, email, "s3cret-pass"); err != nil {
		t.Fatalf("failed to sign up %q: %v", name, err)
	}
	token, err := e.auth.Login(email, "s3cret-pass")
	if err != nil {
		t.Fatalf("failed to log in %q: %v", name, err)
	}
	return id, token
}

// createGroupDirect creates a group and makes creatorID its first admin,
// mirroring exactly what the now-disabled GroupHandler.CreateGroup used to do
// (see CLAUDE.md — POST /groups is a deliberate, reversible 403 today). Tests
// that only need *a* group to exist as setup — rather than testing the
// disabled route itself — use this instead of the old env.do(POST /groups).
func (e *bootstrapEnv) createGroupDirect(t *testing.T, name string, creatorID uuid.UUID) *models.Group {
	t.Helper()
	group, err := e.groups.CreateGroup(name, services.DefaultTeamSpecs)
	if err != nil {
		t.Fatalf("failed to create group %q: %v", name, err)
	}
	if err := e.memberships.AddPlayerToGroupWithRole(group.ID, creatorID, models.RoleAdmin); err != nil {
		t.Fatalf("failed to add creator as admin of group %q: %v", name, err)
	}
	return group
}

// do issues a request against the test router. An empty token means "send no
// Authorization header at all", which is how the 401 cases are exercised.
func (e *bootstrapEnv) do(method, path, token string, body any) *httptest.ResponseRecorder {
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

// createGroupBody builds a POST /groups request body with the given group
// name and two throwaway team specs (names don't matter to any of
// these tests, only that exactly 2 are present) — CreateGroup now requires
// both on every group, mirroring services.DefaultTeamSpecs.
// romeCity is Rome as GET /cities answers it under the name "Roma".
var romeCity = map[string]any{"id": 3169070, "name": "Roma"}

func createGroupBody(name string) map[string]any {
	return map[string]any{
		"name": name,
		"city": romeCity,
		"teams": []map[string]string{
			{"name": "Black"},
			{"name": "White"},
		},
	}
}

func decodeInviteCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var payload struct {
		InviteCode string `json:"invite_code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("failed to decode invite code from response %s: %v", rec.Body.String(), err)
	}
	return payload.InviteCode
}

func TestGroupDetails_Integration_AdminEditsAndMembersRead(t *testing.T) {
	env := newBootstrapEnv(t, testutil.BeginTx(t, testutil.OpenDB(t)))
	admin, adminToken := env.newAuthenticatedPlayer(t, "Details admin", "details-admin@example.test")
	member, memberToken := env.newAuthenticatedPlayer(t, "Details member", "details-member@example.test")
	otherAdmin, otherToken := env.newAuthenticatedPlayer(t, "Other admin", "details-other@example.test")
	group := env.createGroupDirect(t, "Details group", admin)
	env.createGroupDirect(t, "Other group", otherAdmin)
	if err := env.memberships.AddPlayerToGroup(group.ID, member); err != nil {
		t.Fatal(err)
	}
	path := "/groups/" + group.ID.String()
	details := models.GroupDetails{
		Description:  "We play Thursday evenings.",
		WebsiteURL:   "https://example.test/request-to-join",
		WebsiteLabel: "Join our group chat",
	}

	for _, actor := range []struct {
		token  string
		status int
	}{
		{"", http.StatusUnauthorized},
		{memberToken, http.StatusForbidden},
		{otherToken, http.StatusForbidden},
		{adminToken, http.StatusOK},
	} {
		if rec := env.do(http.MethodPut, path+"/details", actor.token, details); rec.Code != actor.status {
			t.Fatalf("update status = %d, want %d", rec.Code, actor.status)
		}
	}

	for _, websiteURL := range []string{"mailto:group@example.test", "//example.test", "https://"} {
		if rec := env.do(http.MethodPut, path+"/details", adminToken, models.GroupDetails{
			WebsiteURL: websiteURL,
		}); rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid URL update status = %d, want 400", rec.Code)
		}
	}

	memberGroups := env.do(http.MethodGet, "/groups/me", memberToken, nil)
	var groups []models.GroupWithRole
	if err := json.Unmarshal(memberGroups.Body.Bytes(), &groups); err != nil ||
		memberGroups.Code != http.StatusOK || len(groups) != 1 ||
		groups[0].GroupDetails != details || groups[0].Role != models.RoleMember {
		t.Fatalf("member did not receive group details: %v (status %d)", err, memberGroups.Code)
	}
	if rec := env.do(http.MethodGet, path, otherToken, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("external group read status = %d, want 403", rec.Code)
	}

	cleared := env.do(http.MethodPut, path+"/details", adminToken, models.GroupDetails{
		Description: details.Description,
	})
	var updated models.Group
	if err := json.Unmarshal(cleared.Body.Bytes(), &updated); err != nil || cleared.Code != http.StatusOK ||
		updated.Description != details.Description || updated.WebsiteURL != "" || updated.WebsiteLabel != "" {
		t.Fatalf("clearing website did not preserve the description: %v (status %d)", err, cleared.Code)
	}
}

// TestGroupLocation_Integration: a group with no city has the default zone;
// only its admins set its city, picked by id, and every member reads it.
func TestGroupLocation_Integration(t *testing.T) {
	env := newBootstrapEnv(t, testutil.BeginTx(t, testutil.OpenDB(t)))
	admin, adminToken := env.newAuthenticatedPlayer(t, "Location admin", "location-admin@example.test")
	member, memberToken := env.newAuthenticatedPlayer(t, "Location member", "location-member@example.test")
	group := env.createGroupDirect(t, "Location group", admin)
	if err := env.memberships.AddPlayerToGroup(group.ID, member); err != nil {
		t.Fatal(err)
	}
	if group.TimeZone != models.DefaultGroupTimeZone || group.City != "" {
		t.Fatalf("new group location = %+v, want no city and the default zone", group.GroupLocation)
	}
	path := "/groups/" + group.ID.String() + "/location"
	rio := map[string]any{"city": map[string]any{"id": 3451190, "name": "rio de janeiro"}}

	if rec := env.do(http.MethodPut, path, memberToken, rio); rec.Code != http.StatusForbidden {
		t.Fatalf("member update status = %d, want 403", rec.Code)
	}
	for _, body := range []map[string]any{{}, {"city": map[string]any{"id": 1}}} {
		if rec := env.do(http.MethodPut, path, adminToken, body); rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid city %v: status = %d, want 400", body, rec.Code)
		}
	}
	if rec := env.do(http.MethodPut, path, adminToken, rio); rec.Code != http.StatusOK {
		t.Fatalf("admin update status = %d: %s", rec.Code, rec.Body.String())
	}

	rec := env.do(http.MethodGet, "/groups/me", memberToken, nil)
	var groups []models.GroupWithRole
	if err := json.Unmarshal(rec.Body.Bytes(), &groups); err != nil || len(groups) != 1 {
		t.Fatalf("GET /groups/me: %v %s", err, rec.Body.String())
	}
	want := models.GroupLocation{CityID: 3451190, City: "Rio de Janeiro", CountryCode: "BR", TimeZone: "America/Sao_Paulo"}
	if groups[0].GroupLocation != want {
		t.Fatalf("member reads %+v, want %+v", groups[0].GroupLocation, want)
	}
}

func TestSearchCities_Integration(t *testing.T) {
	env := newBootstrapEnv(t, testutil.BeginTx(t, testutil.OpenDB(t)))
	rec := env.do(http.MethodGet, "/cities?q=Napoli", "", nil)
	var body struct {
		Cities []struct {
			ID          int    `json:"id"`
			Name        string `json:"name"`
			CountryCode string `json:"country_code"`
			TimeZone    string `json:"time_zone"`
		} `json:"cities"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK || len(body.Cities) == 0 {
		t.Fatalf("GET /cities?q=Napoli = %d %s", rec.Code, rec.Body.String())
	}
	if first := body.Cities[0]; first.Name != "Napoli" || first.CountryCode != "IT" || first.TimeZone != "Europe/Rome" {
		t.Fatalf("first city = %+v", first)
	}
	if rec := env.do(http.MethodGet, "/cities?q=a", "", nil); rec.Code != http.StatusOK || rec.Body.String() != `{"cities":[]}` {
		t.Fatalf("a one-letter search = %d %s, want an empty list", rec.Code, rec.Body.String())
	}
}

// TestCreateGroup_Integration_RequiresAuth: an anonymous caller gets 401.
func TestCreateGroup_Integration_RequiresAuth(t *testing.T) {
	db := testutil.OpenDB(t)
	tx := testutil.BeginTx(t, db)
	env := newBootstrapEnv(t, tx)

	rec := env.do(http.MethodPost, "/groups", "", createGroupBody("Zzz Bootstrap Anonymous Group"))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous POST /groups returned status %d, want 401, body: %s", rec.Code, rec.Body.String())
	}
}

// TestCreateGroup_Integration_CreatorBecomesAdmin: the caller of POST /groups
// is the new group's admin, it is their favorite (their first group), and
// the group counts as theirs.
func TestCreateGroup_Integration_CreatorBecomesAdmin(t *testing.T) {
	tx := testutil.BeginTx(t, testutil.OpenDB(t))
	env := newBootstrapEnv(t, tx)
	creatorID, token := env.newAuthenticatedPlayer(t, "Zzz Bootstrap Creator", "bootstrap-creator@example.com")

	rec := env.do(http.MethodPost, "/groups", token, map[string]any{
		"name":  "  Zzz Thursday Five  ",
		"teams": []map[string]string{{"name": " Bianco "}, {"name": "Nero"}},
		"city":  map[string]any{"id": 3451190, "name": "Rio de Janeiro"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /groups = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Group struct {
			ID   uuid.UUID `json:"id"`
			Name string    `json:"name"`
		} `json:"group"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Group.Name != "Zzz Thursday Five" {
		t.Fatalf("created group = %+v (%v)", created, err)
	}
	if strings.Contains(rec.Body.String(), "invite_code") {
		t.Fatalf("the answer must not carry the invite code: %s", rec.Body.String())
	}

	groups, err := env.memberships.GetGroupsWithRoleByPlayerID(creatorID)
	if err != nil || len(groups) != 1 || groups[0].ID != created.Group.ID || groups[0].Role != models.RoleAdmin || !groups[0].IsFavorite {
		t.Fatalf("creator memberships = %+v (%v), want admin and favorite of the new group", groups, err)
	}
	var group models.Group
	if err := tx.First(&group, "id = ?", created.Group.ID).Error; err != nil || group.CreatedByID == nil || *group.CreatedByID != creatorID {
		t.Fatalf("created_by_id = %v (%v), want %s", group.CreatedByID, err, creatorID)
	}
	var teams []models.Team
	tx.Where("group_id = ?", created.Group.ID).Order("position").Find(&teams)
	if len(teams) != 2 || teams[0].Name != "Bianco" || teams[1].Name != "Nero" {
		t.Fatalf("teams = %+v, want Bianco then Nero", teams)
	}
	if group.CityID != 3451190 || group.City != "Rio de Janeiro" || group.CountryCode != "BR" || group.TimeZone != "America/Sao_Paulo" {
		t.Fatalf("location = %+v, want Rio de Janeiro and its zone", group.GroupLocation)
	}
	if !strings.Contains(rec.Body.String(), `"time_zone":"America/Sao_Paulo"`) {
		t.Fatalf("the answer must carry the zone: %s", rec.Body.String())
	}
	if len(env.joined.events) != 0 {
		t.Fatalf("creating a group must not send member_joined")
	}
}

func TestCreateGroup_Integration_Validation(t *testing.T) {
	tx := testutil.BeginTx(t, testutil.OpenDB(t))
	env := newBootstrapEnv(t, tx)
	_, token := env.newAuthenticatedPlayer(t, "Zzz Bootstrap Validation", "bootstrap-validation@example.com")

	cases := []struct {
		name string
		body map[string]any
		code string
	}{
		{"no group name", map[string]any{"name": " ", "teams": []map[string]string{{"name": "A"}, {"name": "B"}}}, "group_name_required"},
		{"long group name", map[string]any{"name": strings.Repeat("g", services.MaxGroupNameLength+1), "teams": []map[string]string{{"name": "A"}, {"name": "B"}}}, "group_name_too_long"},
		{"empty team", map[string]any{"name": "G", "teams": []map[string]string{{"name": "A"}, {"name": " "}}}, "team_name_required"},
		{"long team", map[string]any{"name": "G", "teams": []map[string]string{{"name": strings.Repeat("t", services.MaxTeamNameLength+1)}, {"name": "B"}}}, "team_name_too_long"},
		{"same teams", map[string]any{"name": "G", "teams": []map[string]string{{"name": "Blu"}, {"name": "blu"}}}, "team_names_identical"},
		{"one team", map[string]any{"name": "G", "teams": []map[string]string{{"name": "A"}}}, ""},
		{"no city", map[string]any{"name": "G", "teams": []map[string]string{{"name": "A"}, {"name": "B"}}}, "group_city_required"},
		{"unknown city", map[string]any{"name": "G", "teams": []map[string]string{{"name": "A"}, {"name": "B"}}, "city": map[string]any{"id": 1, "name": "Atlantis"}}, "group_city_not_found"},
	}
	for _, tc := range cases {
		rec := env.do(http.MethodPost, "/groups", token, tc.body)
		var body struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusBadRequest || body.Code != tc.code {
			t.Errorf("%s: status %d code %q, want 400 %q (%s)", tc.name, rec.Code, body.Code, tc.code, rec.Body.String())
		}
	}
	var count int64
	tx.Model(&models.Group{}).Where("name = ?", "G").Count(&count)
	if count != 0 {
		t.Fatalf("a refused group was written")
	}
}

// TestCreateGroup_Integration_LimitPerPlayer: the sixth group is refused, and
// leaving a group one created does not give the slot back.
func TestCreateGroup_Integration_LimitPerPlayer(t *testing.T) {
	tx := testutil.BeginTx(t, testutil.OpenDB(t))
	env := newBootstrapEnv(t, tx)
	creatorID, token := env.newAuthenticatedPlayer(t, "Zzz Bootstrap Limit", "bootstrap-limit@example.com")
	_, otherToken := env.newAuthenticatedPlayer(t, "Zzz Bootstrap Limit Other", "bootstrap-limit-other@example.com")

	var first uuid.UUID
	for i := 0; i < services.MaxGroupsCreatedPerPlayer; i++ {
		group, err := env.groups.CreateGroupBy(creatorID, services.NewGroupSpec{Name: "Zzz Limit", Teams: services.DefaultTeamSpecs})
		if err != nil {
			t.Fatalf("group %d: %v", i+1, err)
		}
		if i == 0 {
			first = group.ID
		}
	}
	// Someone else joins the first one so the creator can leave it.
	other := env.do(http.MethodPost, "/groups/join", otherToken, map[string]string{"invite_code": mustInviteCode(t, tx, first)})
	if other.Code != http.StatusOK {
		t.Fatalf("join = %d: %s", other.Code, other.Body.String())
	}
	if err := env.memberships.LeaveGroup(first, creatorID); err != nil {
		t.Fatalf("leave: %v", err)
	}

	rec := env.do(http.MethodPost, "/groups", token, createGroupBody("Zzz Limit Six"))
	var body struct {
		Code   string         `json:"code"`
		Params map[string]int `json:"params"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusConflict || body.Code != "group_limit_reached" || body.Params["max"] != services.MaxGroupsCreatedPerPlayer {
		t.Fatalf("sixth group: status %d body %s, want 409 group_limit_reached", rec.Code, rec.Body.String())
	}
	// The limit is per player: someone else still can.
	if rec := env.do(http.MethodPost, "/groups", otherToken, createGroupBody("Zzz Limit Other")); rec.Code != http.StatusCreated {
		t.Fatalf("another player's group = %d, want 201", rec.Code)
	}
}

func mustInviteCode(t *testing.T, tx *gorm.DB, groupID uuid.UUID) string {
	t.Helper()
	var group models.Group
	if err := tx.First(&group, "id = ?", groupID).Error; err != nil {
		t.Fatal(err)
	}
	return group.InviteCode
}

// TestJoinGroup_Integration_Joins: a signed-in player joins with the code (any
// case), as a plain member, and the admins are told. Joining again is not an
// error and tells nobody; an unknown or revoked code is a 404.
func TestJoinGroup_Integration_Joins(t *testing.T) {
	tx := testutil.BeginTx(t, testutil.OpenDB(t))
	env := newBootstrapEnv(t, tx)
	creatorID, creatorToken := env.newAuthenticatedPlayer(t, "Zzz Bootstrap Join Creator", "bootstrap-join-creator@example.com")
	joinerID, joinerToken := env.newAuthenticatedPlayer(t, "Zzz Bootstrap Joiner", "bootstrap-joiner@example.com")
	group := env.createGroupDirect(t, "Zzz Bootstrap Join Group", creatorID)

	rec := env.do(http.MethodPost, "/groups/join", joinerToken, map[string]string{"invite_code": " " + strings.ToLower(group.InviteCode) + " "})
	var body struct {
		Group struct {
			ID uuid.UUID `json:"id"`
		} `json:"group"`
		AlreadyMember bool `json:"already_member"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK || body.Group.ID != group.ID || body.AlreadyMember {
		t.Fatalf("join = %d %s", rec.Code, rec.Body.String())
	}
	role, err := env.memberships.GetRole(group.ID, joinerID)
	if err != nil || role != models.RoleMember {
		t.Fatalf("joiner role = %q (%v), want member", role, err)
	}
	if len(env.joined.events) != 2 || env.joined.events[0] != group.ID || env.joined.events[1] != joinerID {
		t.Fatalf("member_joined events = %v", env.joined.events)
	}

	again := env.do(http.MethodPost, "/groups/join", creatorToken, map[string]string{"invite_code": group.InviteCode})
	if err := json.Unmarshal(again.Body.Bytes(), &body); err != nil || again.Code != http.StatusOK || !body.AlreadyMember || body.Group.ID != group.ID {
		t.Fatalf("join as a member = %d %s, want 200 already_member", again.Code, again.Body.String())
	}
	if len(env.joined.events) != 2 {
		t.Fatalf("joining again must not notify")
	}

	_, outsiderToken := env.newAuthenticatedPlayer(t, "Zzz Bootstrap Join Outsider", "bootstrap-join-outsider@example.com")
	if rec := env.do(http.MethodPost, "/groups/join", outsiderToken, map[string]string{"invite_code": "ZZZZZZZZ"}); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "invite_code_not_found") {
		t.Fatalf("unknown code = %d %s, want 404 invite_code_not_found", rec.Code, rec.Body.String())
	}
	if _, err := env.groups.ChangeInvitation(group.ID, creatorID, false); err != nil {
		t.Fatal(err)
	}
	if rec := env.do(http.MethodPost, "/groups/join", outsiderToken, map[string]string{"invite_code": group.InviteCode}); rec.Code != http.StatusNotFound {
		t.Fatalf("revoked code = %d, want 404", rec.Code)
	}
}

// TestJoinGroup_Integration_RequiresAuth mirrors
// TestCreateGroup_Integration_RequiresAuth for the join route.
func TestJoinGroup_Integration_RequiresAuth(t *testing.T) {
	db := testutil.OpenDB(t)
	tx := testutil.BeginTx(t, db)
	env := newBootstrapEnv(t, tx)

	rec := env.do(http.MethodPost, "/groups/join", "", map[string]string{"invite_code": "ZZZZZZZZ"})
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous POST /groups/join returned status %d, want 401, body: %s", rec.Code, rec.Body.String())
	}
}

func TestGroupInvitation_Integration_AdminLifecycle(t *testing.T) {
	tx := testutil.BeginTx(t, testutil.OpenDB(t))
	env := newBootstrapEnv(t, tx)
	adminID, adminToken := env.newAuthenticatedPlayer(t, "Zzz Invite Lifecycle Admin", "invite-admin@example.test")
	memberID, memberToken := env.newAuthenticatedPlayer(t, "Zzz Invite Lifecycle Member", "invite-member@example.test")
	_, outsiderToken := env.newAuthenticatedPlayer(t, "Zzz Invite Lifecycle Outsider", "invite-outsider@example.test")
	group := env.createGroupDirect(t, "Zzz Invite Lifecycle", adminID)
	if err := env.memberships.AddPlayerToGroup(group.ID, memberID); err != nil {
		t.Fatal(err)
	}
	path := "/groups/" + group.ID.String() + "/invite-code"

	for _, token := range []string{memberToken, outsiderToken} {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
			if rec := env.do(method, path, token, nil); rec.Code != http.StatusForbidden {
				t.Fatalf("%s invitation without admin role: got %d, want 403", method, rec.Code)
			}
		}
	}
	if rec := env.do(http.MethodGet, path, "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous invitation read: got %d, want 401", rec.Code)
	}
	active := env.do(http.MethodGet, path, adminToken, nil)
	if active.Code != http.StatusOK || decodeInviteCode(t, active) != group.InviteCode {
		t.Fatal("admin could not read the active invitation")
	}
	rotated := env.do(http.MethodPost, path, adminToken, nil)
	if rotated.Code != http.StatusOK {
		t.Fatalf("rotate invitation: got %d", rotated.Code)
	}
	replacement := decodeInviteCode(t, rotated)
	if replacement == "" || replacement == group.InviteCode {
		t.Fatal("rotation did not issue a fresh code")
	}
	if _, err := env.auth.SignupNewPlayer("Zzz Rotation Fixture", "invite-rotation@example.test", "fixture-password", group.InviteCode); !errors.Is(err, services.ErrInviteCodeNotFound) {
		t.Fatalf("old invitation is still accepted: %v", err)
	}
	if rec := env.do(http.MethodDelete, path, adminToken, nil); rec.Code != http.StatusOK || decodeInviteCode(t, rec) != "" {
		t.Fatal("admin could not revoke the invitation")
	}
	if _, err := env.auth.SignupNewPlayer("Zzz Revoked Fixture", "invite-revoked@example.test", "fixture-password", replacement); !errors.Is(err, services.ErrInviteCodeNotFound) {
		t.Fatalf("revoked invitation is still accepted: %v", err)
	}
}

func TestGroupReads_Integration_RequireMembership(t *testing.T) {
	tx := testutil.BeginTx(t, testutil.OpenDB(t))
	env := newBootstrapEnv(t, tx)
	aID, aToken := env.newAuthenticatedPlayer(t, "Zzz Group Read A", "group-read-a@example.test")
	bID, _ := env.newAuthenticatedPlayer(t, "Zzz Group Read B", "group-read-b@example.test")
	a := env.createGroupDirect(t, "Zzz Visible Group", aID)
	b := env.createGroupDirect(t, "Zzz Other Group", bID)

	all := env.do(http.MethodGet, "/groups", aToken, nil)
	var groups []models.Group
	if all.Code != http.StatusOK || json.Unmarshal(all.Body.Bytes(), &groups) != nil ||
		len(groups) != 1 || groups[0].ID != a.ID {
		t.Fatalf("list should return only the caller's group, got %d groups and status %d", len(groups), all.Code)
	}
	if rec := env.do(http.MethodGet, "/groups/"+b.ID.String(), aToken, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("other group read: got %d, want 403", rec.Code)
	}
}

func TestGroupJSON_Integration_NeverExposesInviteCode(t *testing.T) {
	db := testutil.OpenDB(t)
	tx := testutil.BeginTx(t, db)
	env := newBootstrapEnv(t, tx)

	memberID, memberToken := env.newAuthenticatedPlayer(t,
		"Zzz Bootstrap Leak Member", "bootstrap-leak-member@example.com")

	stored := env.createGroupDirect(t, "Zzz Bootstrap Leak Group", memberID)
	groupID := stored.ID
	if stored.InviteCode == "" {
		t.Fatal("stored invite code is empty — nothing to check for leaks")
	}

	cases := []struct {
		name  string
		path  string
		token string
	}{
		{"GET /groups as member", "/groups", memberToken},
		{"GET /groups/:id as member", "/groups/" + groupID.String(), memberToken},
	}
	for _, tc := range cases {
		rec := env.do(http.MethodGet, tc.path, tc.token, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s returned status %d, body: %s", tc.name, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if strings.Contains(body, "invite_code") {
			t.Errorf("%s exposes an invite_code field: %s", tc.name, body)
		}
		if strings.Contains(body, stored.InviteCode) {
			t.Errorf("%s leaks the invite code %q: %s", tc.name, stored.InviteCode, body)
		}
	}
}

// TestGetGroups_Integration_RequiresAuthentication and its :id sibling pin the
// fix for the enumeration gap these two routes used to have: unauthenticated,
// anyone on the internet could list the name of every group in the system in
// one request. They still return every group regardless of the caller's own
// membership (see TestGetMyGroups_Integration_ReturnsOnlyTheCallersGroups for
// the route that actually scopes to the caller) — authRequired only raises
// the bar from "anonymous, at scale" to "any registered player," the same
// trust boundary every other read in this app already assumes.
func TestGetGroups_Integration_RequiresAuthentication(t *testing.T) {
	db := testutil.OpenDB(t)
	tx := testutil.BeginTx(t, db)
	env := newBootstrapEnv(t, tx)

	rec := env.do(http.MethodGet, "/groups", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /groups anonymous returned status %d, want 401, body: %s", rec.Code, rec.Body.String())
	}
}

func TestGetGroupByID_Integration_RequiresAuthentication(t *testing.T) {
	db := testutil.OpenDB(t)
	tx := testutil.BeginTx(t, db)
	env := newBootstrapEnv(t, tx)

	memberID, _ := env.newAuthenticatedPlayer(t,
		"Zzz Bootstrap Auth Gate Member", "bootstrap-auth-gate-member@example.com")
	stored := env.createGroupDirect(t, "Zzz Bootstrap Auth Gate Group", memberID)

	rec := env.do(http.MethodGet, "/groups/"+stored.ID.String(), "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /groups/:id anonymous returned status %d, want 401, body: %s", rec.Code, rec.Body.String())
	}
}

// decodeGroups reads a group list response into just the public fields, so a
// leaked invite_code would show up as a body assertion failure rather than
// being silently deserialized.
func decodeGroups(t *testing.T, rec *httptest.ResponseRecorder) []struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
} {
	t.Helper()
	var groups []struct {
		ID   uuid.UUID `json:"id"`
		Name string    `json:"name"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &groups); err != nil {
		t.Fatalf("failed to decode groups from response %s: %v", rec.Body.String(), err)
	}
	return groups
}

// TestGetMyGroups_Integration_ReturnsOnlyTheCallersGroups covers what GET
// /groups can't do: it lists every group in the system, so a client has no way
// to ask "which ones are mine". The caller here belongs to two of the three
// groups that exist, and must get exactly those two.
func TestGetMyGroups_Integration_ReturnsOnlyTheCallersGroups(t *testing.T) {
	db := testutil.OpenDB(t)
	tx := testutil.BeginTx(t, db)
	env := newBootstrapEnv(t, tx)

	playerID, token := env.newAuthenticatedPlayer(t,
		"Zzz My Groups Member", "my-groups-member@example.com")
	otherID, _ := env.newAuthenticatedPlayer(t,
		"Zzz My Groups Outsider", "my-groups-outsider@example.com")

	firstID := env.createGroupDirect(t, "Zzz My Groups First", playerID).ID
	secondID := env.createGroupDirect(t, "Zzz My Groups Second", playerID).ID

	// A third group the caller has nothing to do with — it must not show up.
	foreignID := env.createGroupDirect(t, "Zzz My Groups Foreign", otherID).ID

	rec := env.do(http.MethodGet, "/groups/me", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /groups/me returned status %d, want 200, body: %s", rec.Code, rec.Body.String())
	}

	groups := decodeGroups(t, rec)
	if len(groups) != 2 {
		t.Fatalf("GET /groups/me returned %d groups, want 2: %s", len(groups), rec.Body.String())
	}
	seen := map[uuid.UUID]string{}
	for _, group := range groups {
		seen[group.ID] = group.Name
	}
	for _, want := range []uuid.UUID{firstID, secondID} {
		if _, ok := seen[want]; !ok {
			t.Errorf("group %s missing from GET /groups/me: %s", want, rec.Body.String())
		}
	}
	if _, ok := seen[foreignID]; ok {
		t.Errorf("GET /groups/me leaked a group the caller doesn't belong to: %s", rec.Body.String())
	}
	if name := seen[firstID]; name != "Zzz My Groups First" {
		t.Errorf("group %s came back named %q, want %q", firstID, name, "Zzz My Groups First")
	}

	// Same json:"-" guarantee as everywhere else: the code stays exclusive to
	// GET /groups/:id/invite-code.
	if strings.Contains(rec.Body.String(), "invite_code") {
		t.Errorf("GET /groups/me exposes an invite_code field: %s", rec.Body.String())
	}
}

// TestGetMyGroups_Integration_RequiresAuth — the route derives its answer from
// the JWT's player, so there is nothing to return without one.
func TestGetMyGroups_Integration_RequiresAuth(t *testing.T) {
	db := testutil.OpenDB(t)
	tx := testutil.BeginTx(t, db)
	env := newBootstrapEnv(t, tx)

	rec := env.do(http.MethodGet, "/groups/me", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous GET /groups/me returned status %d, want 401, body: %s", rec.Code, rec.Body.String())
	}
}

// TestGetMyGroups_Integration_NoGroupsIsEmptyList pins the state a freshly
// signed-up player is in: belonging to no group is normal, so the answer is an
// empty JSON array — not a 404, and not `null`, which would force the frontend
// to special-case a list it should just be able to render.
func TestGetMyGroups_Integration_NoGroupsIsEmptyList(t *testing.T) {
	db := testutil.OpenDB(t)
	tx := testutil.BeginTx(t, db)
	env := newBootstrapEnv(t, tx)

	_, token := env.newAuthenticatedPlayer(t,
		"Zzz My Groups Loner", "my-groups-loner@example.com")

	rec := env.do(http.MethodGet, "/groups/me", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /groups/me returned status %d, want 200, body: %s", rec.Code, rec.Body.String())
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Errorf("GET /groups/me for a groupless player returned %s, want []", body)
	}
	if groups := decodeGroups(t, rec); len(groups) != 0 {
		t.Errorf("GET /groups/me returned %d groups for a groupless player", len(groups))
	}
}
