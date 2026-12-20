package handlers_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"app/internal/handlers"
	"app/internal/models"
	"app/internal/services"
	"app/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// signupMailbox captures the signup emails instead of sending them.
type signupMailbox struct {
	to       []string
	messages []services.SignupEmail
	fail     bool
}

func (m *signupMailbox) send(email string, message services.SignupEmail) error {
	if m.fail {
		return errors.New("smtp down for recipient " + email)
	}
	m.to = append(m.to, email)
	m.messages = append(m.messages, message)
	return nil
}

func (m *signupMailbox) lastToken(t *testing.T) string {
	t.Helper()
	if len(m.messages) == 0 {
		t.Fatal("no signup email was sent")
	}
	link, err := url.Parse(m.messages[len(m.messages)-1].Link)
	if err != nil {
		t.Fatal("invalid link in the signup email")
	}
	return link.Query().Get("token")
}

type signupJoinRecorder struct{ groups []uuid.UUID }

func (r *signupJoinRecorder) MemberJoined(groupID, _ uuid.UUID, _ string) {
	r.groups = append(r.groups, groupID)
}

type signupEnv struct {
	tx      *gorm.DB
	auth    *services.AuthService
	handler *handlers.AuthHandler
	router  *gin.Engine
	mailbox *signupMailbox
	joined  *signupJoinRecorder
}

func newSignupEnv(t *testing.T) *signupEnv {
	t.Helper()
	tx := testutil.BeginTx(t, testutil.OpenDB(t))
	authService := services.NewAuthService(tx, testAuthJWTSecret)
	mailbox := &signupMailbox{}
	authService.SignupMailer = mailbox.send
	joined := &signupJoinRecorder{}
	authService.Notifier = joined
	authHandler := handlers.NewAuthHandler(authService)
	authHandler.SessionOrigins = []string{"https://club.example.test"}
	authHandler.RequireEmailVerification = true

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/auth/signup", authHandler.Signup)
	router.POST("/auth/signup/verify", authHandler.VerifySignup)
	router.GET("/groups/me", handlers.AuthMiddleware(authService), handlers.NewGroupHandler(services.NewGroupService(tx), services.NewGroupMembershipService(tx)).GetMyGroups)
	return &signupEnv{tx: tx, auth: authService, handler: authHandler, router: router, mailbox: mailbox, joined: joined}
}

func (e *signupEnv) post(path string, body any, headers ...string) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func (e *signupEnv) myGroups(t *testing.T, token string) []models.GroupWithRole {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/groups/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	var groups []models.GroupWithRole
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &groups) != nil {
		t.Fatalf("GET /groups/me = %d %s", rec.Code, rec.Body.String())
	}
	return groups
}

type verifyAnswer struct {
	ID                  uuid.UUID `json:"id"`
	Token               string    `json:"token"`
	InviteNoLongerValid bool      `json:"invite_no_longer_valid"`
	Code                string    `json:"code"`
}

func (e *signupEnv) verify(t *testing.T, token string) (*httptest.ResponseRecorder, verifyAnswer) {
	t.Helper()
	rec := e.post("/auth/signup/verify", map[string]string{"token": token})
	var answer verifyAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &answer)
	return rec, answer
}

func countPlayers(tx *gorm.DB, email string) int64 {
	var count int64
	tx.Model(&models.Player{}).Where("email = ?", email).Count(&count)
	return count
}

func newGroupBody(name, first, second string) map[string]any {
	return map[string]any{"name": name, "teams": []map[string]string{{"name": first}, {"name": second}}, "city": romeCity}
}

// TestSignupVerification_Integration_CreateGroup: signing up with a new group
// creates nothing until the link is opened; the link creates the account,
// the group (with the player as its admin) and a session.
func TestSignupVerification_Integration_CreateGroup(t *testing.T) {
	env := newSignupEnv(t)

	rec := env.post("/auth/signup", map[string]any{
		"name": "Zzz Verify Founder", "email": " Founder@Example.com ", "password": "long-enough",
		"group": newGroupBody("Zzz Tuesday Club", "Reds", "Blues"),
	}, "Origin", "https://club.example.test", "Accept-Language", "fr-FR,fr;q=0.9")
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"verification_sent":true`) {
		t.Fatalf("signup = %d %s, want 202 verification_sent", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "token") {
		t.Fatalf("the signup answer must not carry a session: %s", rec.Body.String())
	}
	if countPlayers(env.tx, "founder@example.com") != 0 {
		t.Fatal("no account may exist before the address is confirmed")
	}
	message := env.mailbox.messages[0]
	if env.mailbox.to[0] != "founder@example.com" || message.Locale != "fr" ||
		!strings.HasPrefix(message.Link, "https://club.example.test/verify-email?token=") {
		t.Fatalf("email = %v %+v", env.mailbox.to, message)
	}
	var pending models.PendingSignup
	env.tx.First(&pending, "email = ?", "founder@example.com")
	if pending.PasswordHash == "" || pending.PasswordHash == "long-enough" || strings.Contains(message.Link, pending.TokenHash) {
		t.Fatalf("the password must be hashed and only the token's digest stored")
	}

	verifyRec, answer := env.verify(t, env.mailbox.lastToken(t))
	if verifyRec.Code != http.StatusOK || answer.Token == "" || answer.InviteNoLongerValid {
		t.Fatalf("verify = %d %s", verifyRec.Code, verifyRec.Body.String())
	}
	if !strings.Contains(verifyRec.Header().Get("Set-Cookie"), "calciotto-refresh=") {
		t.Fatal("verify must start a session cookie, like a login")
	}
	groups := env.myGroups(t, answer.Token)
	if len(groups) != 1 || groups[0].Name != "Zzz Tuesday Club" || groups[0].Role != models.RoleAdmin || !groups[0].IsFavorite {
		t.Fatalf("groups = %+v, want admin of the new group", groups)
	}
	if groups[0].City != "Roma" || groups[0].TimeZone != "Europe/Rome" {
		t.Fatalf("location = %+v, want the city picked in the form", groups[0].GroupLocation)
	}
	if len(env.joined.groups) != 0 {
		t.Fatal("creating a group must not send member_joined")
	}
	if _, err := env.auth.LoginSession("founder@example.com", "long-enough"); err != nil {
		t.Fatalf("login with the chosen password: %v", err)
	}

	// The link works once.
	if again, answer := env.verify(t, env.mailbox.lastToken(t)); again.Code != http.StatusBadRequest || answer.Code != "invalid_signup_token" {
		t.Fatalf("second use = %d %s", again.Code, again.Body.String())
	}
}

// TestSignupVerification_Integration_InviteCode: the invite flow, with the
// admins told once the account exists.
func TestSignupVerification_Integration_InviteCode(t *testing.T) {
	env := newSignupEnv(t)
	group, err := services.NewGroupService(env.tx).CreateGroup("Zzz Verify Invite Group", services.DefaultTeamSpecs)
	if err != nil {
		t.Fatal(err)
	}

	rec := env.post("/auth/signup", map[string]any{
		"name": "Zzz Verify Joiner", "email": "joiner@example.com", "password": "long-enough",
		"invite_code": strings.ToLower(group.InviteCode),
	})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("signup = %d %s", rec.Code, rec.Body.String())
	}
	if len(env.joined.groups) != 0 {
		t.Fatal("nobody may be told before the account exists")
	}
	// Without an allowed Origin the link uses FRONTEND_BASE_URL (the dev
	// default in tests).
	if link := env.mailbox.messages[0].Link; !strings.HasPrefix(link, services.ResetLinkBase("")+"/verify-email?token=") {
		t.Fatalf("link = %s", link)
	}

	verifyRec, answer := env.verify(t, env.mailbox.lastToken(t))
	if verifyRec.Code != http.StatusOK {
		t.Fatalf("verify = %d %s", verifyRec.Code, verifyRec.Body.String())
	}
	groups := env.myGroups(t, answer.Token)
	if len(groups) != 1 || groups[0].ID != group.ID || groups[0].Role != models.RoleMember {
		t.Fatalf("groups = %+v", groups)
	}
	if len(env.joined.groups) != 1 || env.joined.groups[0] != group.ID {
		t.Fatalf("member_joined = %v", env.joined.groups)
	}
}

// TestSignupVerification_Integration_InviteRevokedBeforeConfirmation: the
// account is created anyway, in no group, and the answer says why.
func TestSignupVerification_Integration_InviteRevokedBeforeConfirmation(t *testing.T) {
	env := newSignupEnv(t)
	groupService := services.NewGroupService(env.tx)
	group, _ := groupService.CreateGroup("Zzz Verify Revoked Group", services.DefaultTeamSpecs)
	admin, _ := services.NewPlayerService(env.tx).CreatePlayer("Zzz Verify Revoked Admin")
	if err := services.NewGroupMembershipService(env.tx).AddPlayerToGroupWithRole(group.ID, admin, models.RoleAdmin); err != nil {
		t.Fatal(err)
	}

	env.post("/auth/signup", map[string]any{"name": "Zzz Late", "email": "late@example.com", "password": "long-enough", "invite_code": group.InviteCode})
	if _, err := groupService.ChangeInvitation(group.ID, admin, true); err != nil {
		t.Fatal(err)
	}
	verifyRec, answer := env.verify(t, env.mailbox.lastToken(t))
	if verifyRec.Code != http.StatusOK || !answer.InviteNoLongerValid || answer.Token == "" {
		t.Fatalf("verify = %d %s, want 200 invite_no_longer_valid", verifyRec.Code, verifyRec.Body.String())
	}
	if groups := env.myGroups(t, answer.Token); len(groups) != 0 {
		t.Fatalf("groups = %+v, want none", groups)
	}
	if len(env.joined.groups) != 0 {
		t.Fatal("nobody joined")
	}
}

// TestSignupVerification_Integration_ExistingAddress: an address that already
// has an account is refused, whatever its case, with nothing stored or sent
// and without using up the per-address limit.
func TestSignupVerification_Integration_ExistingAddress(t *testing.T) {
	env := newSignupEnv(t)
	if _, err := env.auth.SignupNewPlayer("Zzz Already Here", "here@example.com", "long-enough", newSignupInviteCode(t, env.tx)); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 4; i++ {
		rec := env.post("/auth/signup", map[string]any{"name": "Zzz Twice", "email": " HERE@example.com", "password": "other-pass", "group": newGroupBody("G", "A", "B")})
		var body struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusBadRequest || body.Code != "email_already_used" {
			t.Fatalf("attempt %d: %d %s, want 400 email_already_used", i+1, rec.Code, rec.Body.String())
		}
	}
	if len(env.mailbox.messages) != 0 {
		t.Fatal("no email for an address that has an account")
	}
	var pending int64
	env.tx.Model(&models.PendingSignup{}).Where("email = ?", "here@example.com").Count(&pending)
	if pending != 0 {
		t.Fatal("no pending signup for an address that has an account")
	}
	// The refusals did not use up the limit of a new address either.
	if rec := env.post("/auth/signup", map[string]any{"name": "Zzz New", "email": "new@example.com", "password": "long-enough", "group": newGroupBody("G", "A", "B")}); rec.Code != http.StatusAccepted {
		t.Fatalf("new address = %d", rec.Code)
	}
}

// TestSignupVerification_Integration_TwoLinks: of two requests for the same
// address, the first link opened wins; the other is then refused, and so is
// a link for an address taken in the meantime.
func TestSignupVerification_Integration_TwoLinks(t *testing.T) {
	env := newSignupEnv(t)
	body := map[string]any{"name": "Zzz Twice", "email": "twice@example.com", "password": "long-enough", "group": newGroupBody("Zzz Twice Group", "A", "B")}
	env.post("/auth/signup", body)
	first := env.mailbox.lastToken(t)
	env.post("/auth/signup", body)
	second := env.mailbox.lastToken(t)

	if rec, _ := env.verify(t, second); rec.Code != http.StatusOK {
		t.Fatalf("second link = %d %s", rec.Code, rec.Body.String())
	}
	if rec, answer := env.verify(t, first); rec.Code != http.StatusBadRequest || answer.Code != "invalid_signup_token" {
		t.Fatalf("first link after the second = %d %s", rec.Code, rec.Body.String())
	}
	if countPlayers(env.tx, "twice@example.com") != 1 {
		t.Fatal("exactly one account")
	}

	env.post("/auth/signup", map[string]any{"name": "Zzz Raced", "email": "raced@example.com", "password": "long-enough", "group": newGroupBody("G", "A", "B")})
	token := env.mailbox.lastToken(t)
	if _, err := env.auth.SignupNewPlayer("Zzz Raced Elsewhere", "raced@example.com", "long-enough", newSignupInviteCode(t, env.tx)); err != nil {
		t.Fatal(err)
	}
	if rec, answer := env.verify(t, token); rec.Code != http.StatusBadRequest || answer.Code != "email_already_used" {
		t.Fatalf("link for a taken address = %d %s", rec.Code, rec.Body.String())
	}
}

func TestSignupVerification_Integration_ExpiredLink(t *testing.T) {
	env := newSignupEnv(t)
	env.post("/auth/signup", map[string]any{"name": "Zzz Slow", "email": "slow@example.com", "password": "long-enough", "group": newGroupBody("G", "A", "B")})
	env.tx.Model(&models.PendingSignup{}).Where("email = ?", "slow@example.com").Update("expires_at", time.Now().Add(-time.Minute))
	if rec, answer := env.verify(t, env.mailbox.lastToken(t)); rec.Code != http.StatusBadRequest || answer.Code != "invalid_signup_token" {
		t.Fatalf("expired link = %d %s", rec.Code, rec.Body.String())
	}
	if rec, _ := env.verify(t, "not-a-token"); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown link = %d", rec.Code)
	}
	// The next request sweeps the expired row.
	env.post("/auth/signup", map[string]any{"name": "Zzz Other", "email": "other@example.com", "password": "long-enough", "group": newGroupBody("G", "A", "B")})
	var left int64
	env.tx.Model(&models.PendingSignup{}).Where("email = ?", "slow@example.com").Count(&left)
	if left != 0 {
		t.Fatal("expired pending signups are swept")
	}
}

// TestSignupVerification_Integration_Validation: the form is checked before
// any email goes out.
func TestSignupVerification_Integration_Validation(t *testing.T) {
	env := newSignupEnv(t)
	code := newSignupInviteCode(t, env.tx)
	cases := []struct {
		name string
		body map[string]any
		code string
	}{
		{"no group choice", map[string]any{"name": "N", "email": "a@example.com", "password": "long-enough"}, "invite_code_required"},
		{"both choices", map[string]any{"name": "N", "email": "a@example.com", "password": "long-enough", "invite_code": code, "group": newGroupBody("G", "A", "B")}, ""},
		{"unknown code", map[string]any{"name": "N", "email": "a@example.com", "password": "long-enough", "invite_code": "ZZZZZZZZ"}, "invite_code_not_found"},
		{"no group name", map[string]any{"name": "N", "email": "a@example.com", "password": "long-enough", "group": newGroupBody(" ", "A", "B")}, "group_name_required"},
		{"same teams", map[string]any{"name": "N", "email": "a@example.com", "password": "long-enough", "group": newGroupBody("G", "A", "a")}, "team_names_identical"},
		{"one team", map[string]any{"name": "N", "email": "a@example.com", "password": "long-enough", "group": map[string]any{"name": "G", "teams": []map[string]string{{"name": "A"}}}}, ""},
		{"short password", map[string]any{"name": "N", "email": "a@example.com", "password": "short", "group": newGroupBody("G", "A", "B")}, "password_too_short"},
		{"long password", map[string]any{"name": "N", "email": "a@example.com", "password": strings.Repeat("p", 37), "group": newGroupBody("G", "A", "B")}, "password_too_long"},
		{"emoji password", map[string]any{"name": "N", "email": "a@example.com", "password": strings.Repeat("😀", 19), "group": newGroupBody("G", "A", "B")}, "password_too_many_special_characters"},
		{"no name", map[string]any{"name": " ", "email": "a@example.com", "password": "long-enough", "group": newGroupBody("G", "A", "B")}, "player_name_required"},
	}
	for _, tc := range cases {
		rec := env.post("/auth/signup", tc.body)
		var body struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusBadRequest || body.Code != tc.code {
			t.Errorf("%s: %d %s, want 400 %q", tc.name, rec.Code, rec.Body.String(), tc.code)
		}
	}
	if len(env.mailbox.messages) != 0 {
		t.Fatal("no email for a refused form")
	}
}

// TestSignupVerification_Integration_PerAddressLimit: past three emails in 30
// minutes to one address, the request is refused (429) and nothing is sent.
func TestSignupVerification_Integration_PerAddressLimit(t *testing.T) {
	env := newSignupEnv(t)
	body := map[string]any{"name": "Zzz Spam", "email": "spam@example.com", "password": "long-enough", "group": newGroupBody("G", "A", "B")}
	for i := 0; i < 3; i++ {
		if rec := env.post("/auth/signup", body); rec.Code != http.StatusAccepted {
			t.Fatalf("request %d = %d", i+1, rec.Code)
		}
	}
	rec := env.post("/auth/signup", body)
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"code":"rate_limited"`) {
		t.Fatalf("fourth request = %d %s, want 429 rate_limited", rec.Code, rec.Body.String())
	}
	if len(env.mailbox.messages) != 3 {
		t.Fatalf("emails sent = %d, want 3", len(env.mailbox.messages))
	}
}

// TestSignupVerification_Integration_Unavailable: production with no mailer,
// or a mailer that fails, answers 503 and creates nothing.
func TestSignupVerification_Integration_Unavailable(t *testing.T) {
	env := newSignupEnv(t)
	env.mailbox.fail = true
	body := map[string]any{"name": "Zzz Down", "email": "down@example.com", "password": "long-enough", "group": newGroupBody("G", "A", "B")}
	if rec := env.post("/auth/signup", body); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "signup_unavailable") || strings.Contains(rec.Body.String(), "down@example.com") {
		t.Fatalf("failing mailer = %d %s", rec.Code, rec.Body.String())
	}

	env.auth.SignupMailer = nil
	if rec := env.post("/auth/signup", body); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no mailer in production = %d %s", rec.Code, rec.Body.String())
	}
	if countPlayers(env.tx, "down@example.com") != 0 {
		t.Fatal("nothing created")
	}

	// Outside production, the account is created straight away.
	env.handler.RequireEmailVerification = false
	rec := env.post("/auth/signup", body)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"token"`) {
		t.Fatalf("development signup = %d %s", rec.Code, rec.Body.String())
	}
	var answer verifyAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &answer)
	if groups := env.myGroups(t, answer.Token); len(groups) != 1 || groups[0].Role != models.RoleAdmin {
		t.Fatalf("development signup groups = %+v", groups)
	}
}
