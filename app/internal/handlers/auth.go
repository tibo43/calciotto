package handlers

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"app/internal/services"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

type AuthHandler struct {
	Service        *services.AuthService
	SessionOrigins []string
	SecureCookies  bool
	// RequireEmailVerification refuses a signup when no mailer is configured
	// (503) instead of creating the account straight away. main.go sets it in
	// release mode: production never opens accounts without confirming the
	// address, local development and the performance test can.
	RequireEmailVerification bool
	loginByAccount           *ipRateLimiter
	loginFailures            *ipRateLimiter
	resetByAccount           *ipRateLimiter
	signupByAccount          *ipRateLimiter
}

func NewAuthHandler(service *services.AuthService) *AuthHandler {
	return &AuthHandler{
		Service:         service,
		loginByAccount:  newIPRateLimiter(rate.Every(time.Minute), 12),
		loginFailures:   newIPRateLimiter(rate.Every(30*time.Second), 100),
		resetByAccount:  newIPRateLimiter(rate.Every(30*time.Minute), 3),
		signupByAccount: newIPRateLimiter(rate.Every(30*time.Minute), 3),
	}
}

// signupRequest is the body of POST /auth/signup: the account, and either
// the invite code of the group to join or the group to create.
type signupRequest struct {
	Name       string           `json:"name"`
	Email      string           `json:"email"`
	Password   string           `json:"password"`
	InviteCode string           `json:"invite_code"`
	Group      *newGroupRequest `json:"group"`
}

// newGroupRequest is a group to create (POST /groups, or signing up with a
// new group): its name and exactly two teams, in the order they are shown.
type newGroupRequest struct {
	Name  string `json:"name"`
	Teams []struct {
		Name string `json:"name"`
	} `json:"teams"`
	City *cityRequest `json:"city"`
}

// cityRequest is a city picked in GET /cities: its id and the name it was
// picked under.
type cityRequest struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func (r *cityRequest) choice() services.CityChoice {
	if r == nil {
		return services.CityChoice{}
	}
	return services.CityChoice{ID: r.ID, Name: r.Name}
}

var errTwoTeamsRequired = errors.New("exactly 2 teams are required")

func (r *newGroupRequest) spec() (*services.NewGroupSpec, error) {
	if r == nil {
		return nil, nil
	}
	if len(r.Teams) != 2 {
		return nil, errTwoTeamsRequired
	}
	// A group created through the app always has a city: its kick-off
	// times are typed and shown in that city's zone.
	city := r.City.choice()
	return &services.NewGroupSpec{
		Name:  r.Name,
		Teams: [2]services.TeamSpec{{Name: r.Teams[0].Name}, {Name: r.Teams[1].Name}},
		City:  &city,
	}, nil
}

// signupValidationErrors are the signup's 400s: the caller's own input.
var signupValidationErrors = []error{
	services.ErrEmptyPlayerName,
	services.ErrEmailRequired,
	services.ErrPasswordRequired,
	services.ErrPasswordTooShort,
	services.ErrPasswordTooLong,
	services.ErrPasswordTooManyBytes,
	services.ErrEmailAlreadyUsed,
	services.ErrInviteCodeRequired,
	services.ErrInviteCodeNotFound,
	services.ErrSignupGroupChoice,
	services.ErrGroupNameRequired,
	services.ErrGroupNameTooLong,
	services.ErrTeamNameRequired,
	services.ErrTeamNameTooLong,
	services.ErrTeamNamesIdentical,
	services.ErrGroupCityRequired,
	services.ErrGroupCityNotFound,
}

func isAnyOf(err error, targets []error) bool {
	for _, target := range targets {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

// trustedFrontendOrigin is the request's Origin when it is one of ours (the
// list the session routes accept), so an emailed link goes back to the
// frontend the request came from; "" otherwise (FRONTEND_BASE_URL).
func (h *AuthHandler) trustedFrontendOrigin(c *gin.Context) string {
	origin := c.GetHeader("Origin")
	if !slices.Contains(h.SessionOrigins, origin) {
		return ""
	}
	return origin
}

func accountRateKey(email string) string {
	hash := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return string(hash[:])
}

// signupVerificationSentMessage is the answer to an accepted signup request.
const signupVerificationSentMessage = "check your inbox to confirm your email address"

// Signup is POST /auth/signup: a new account that joins a group with its
// invite code, or creates one.
//
// With a mailer it creates no account: it emails a confirmation link and
// answers 202 with verification_sent. An address that already has an account
// is a 400 email_already_used, which the page turns into a link to the login
// page. The account is created when the link is opened
// (VerifySignup). A per-address limit (3 per 30 minutes, counted only once
// the form is valid) caps how many confirmation emails one address can be
// sent, so nobody can flood someone's inbox or Brevo's daily quota through
// this form; past it the answer is a 429 rate_limited.
//
// Without a mailer, outside production (RequireEmailVerification false), the
// account and its session are created straight away and the answer is the
// player id and an access token, like a login: local development and the
// performance test have no inbox. In production it is a 503.
func (h *AuthHandler) Signup(c *gin.Context) {
	if c.ContentType() != "application/json" {
		c.JSON(http.StatusUnsupportedMediaType, messageBody("expected application/json"))
		return
	}
	var req signupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}
	group, err := req.Group.spec()
	if err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}
	spec := services.SignupSpec{Name: req.Name, Email: req.Email, Password: req.Password, InviteCode: req.InviteCode, NewGroup: group}

	if h.Service.SignupMailer != nil {
		mayEmail := func(email string) bool { return h.signupByAccount.allow(accountRateKey(email)) }
		err := h.Service.RequestSignup(spec, h.trustedFrontendOrigin(c), c.GetHeader("Accept-Language"), mayEmail)
		if err != nil {
			h.signupError(c, err)
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"verification_sent": true, "message": signupVerificationSentMessage})
		return
	}
	if h.RequireEmailVerification {
		c.JSON(http.StatusServiceUnavailable, errorBody(services.ErrSignupUnavailable))
		return
	}

	result, err := h.Service.SignupSessionWith(spec)
	if err != nil {
		h.signupError(c, err)
		return
	}
	h.writeSessionCookie(c, result.Credentials)
	c.JSON(http.StatusOK, gin.H{"id": result.PlayerID, "token": result.Credentials.AccessToken})
}

func (h *AuthHandler) signupError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrSignupEmailLimit):
		c.JSON(http.StatusTooManyRequests, messageBody(err.Error()))
	case isAnyOf(err, signupValidationErrors):
		c.JSON(http.StatusBadRequest, errorBody(err))
	default:
		c.JSON(http.StatusServiceUnavailable, errorBody(services.ErrSignupUnavailable))
	}
}

// VerifySignup is POST /auth/signup/verify, called by the page the
// confirmation link opens (/verify-email): it creates the account and starts
// its session, like a login. It is a POST sent by the page rather than the
// link itself, so a mail scanner that follows links cannot use it up.
//
// invite_no_longer_valid is true when the invite code stopped working before
// the address was confirmed: the account exists, in no group, and the app
// asks the player to join or create one.
func (h *AuthHandler) VerifySignup(c *gin.Context) {
	var req struct {
		Token string `json:"token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}
	result, err := h.Service.CompleteSignup(req.Token)
	switch {
	case errors.Is(err, services.ErrInvalidSignupToken), errors.Is(err, services.ErrEmailAlreadyUsed):
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	case err != nil:
		c.JSON(http.StatusServiceUnavailable, errorBody(services.ErrSignupUnavailable))
		return
	}
	h.writeSessionCookie(c, result.Credentials)
	c.JSON(http.StatusOK, gin.H{
		"id":                     result.PlayerID,
		"token":                  result.Credentials.AccessToken,
		"invite_no_longer_valid": result.InviteNoLongerValid,
	})
}

func (h *AuthHandler) Login(c *gin.Context) {
	if c.ContentType() != "application/json" {
		c.JSON(http.StatusUnsupportedMediaType, messageBody("expected application/json"))
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}

	// Two limits per account. The tight one is per account *and* client, so
	// someone guessing at a player's password only ever locks themselves out,
	// not the player. The wide one is per account alone and only counts
	// failures, so guesses spread over many addresses still run out, while a
	// player who knows their password is never charged for logging in.
	account := accountRateKey(req.Email)
	if !h.loginFailures.hasTokens(account) || !h.loginByAccount.allow(account+ProxiedClientKey(c)) {
		c.JSON(http.StatusTooManyRequests, messageBody("too many requests, please try again later"))
		return
	}
	credentials, err := h.Service.LoginSession(req.Email, req.Password)
	if errors.Is(err, services.ErrInvalidCredentials) {
		h.loginFailures.allow(account)
		c.JSON(http.StatusUnauthorized, errorBody(services.ErrInvalidCredentials))
		return
	}
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, messageBody("unable to start the session"))
		return
	}

	h.writeSessionCookie(c, credentials)
	c.JSON(http.StatusOK, gin.H{"token": credentials.AccessToken})
}

// passwordResetRequestedMessage is the same for known and unknown accounts.
const passwordResetRequestedMessage = "if an account exists for this email, a reset link has been sent"

func (h *AuthHandler) ForgotPassword(c *gin.Context) {
	var req struct {
		Email string `json:"email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}
	if h.Service.PasswordResetMailer != nil && !h.resetByAccount.allow(accountRateKey(req.Email)) {
		c.JSON(http.StatusOK, gin.H{"message": passwordResetRequestedMessage})
		return
	}

	// The link goes back to the frontend the request came from when it is one
	// of ours, so each domain sends its own players to itself.
	if err := h.Service.ForgotPasswordFrom(req.Email, h.trustedFrontendOrigin(c), c.GetHeader("Accept-Language")); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, services.ErrPasswordResetUnavailable) {
			status = http.StatusServiceUnavailable
		}
		c.JSON(status, errorBody(services.ErrPasswordResetUnavailable))
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": passwordResetRequestedMessage})
}

func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var req struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}

	if err := h.Service.ResetPassword(req.Token, req.NewPassword); err != nil {
		switch {
		// ErrInvalidResetToken's own message is already generic (it covers
		// unknown/expired/used alike), so passing it through leaks nothing.
		case errors.Is(err, services.ErrInvalidResetToken),
			errors.Is(err, services.ErrPasswordRequired),
			errors.Is(err, services.ErrPasswordTooShort),
			errors.Is(err, services.ErrPasswordTooLong),
			errors.Is(err, services.ErrPasswordTooManyBytes):
			c.JSON(http.StatusBadRequest, errorBody(err))
		default:
			c.JSON(http.StatusInternalServerError, errorBody(err))
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "password updated"})
}

// DeleteAccount lets the authenticated player permanently delete their own
// account (DELETE /players/me). The current password is required in the body
// as a safety confirmation. See AuthService.DeleteAccount for what actually
// happens (the account is anonymized, not erased) and why.
//
// A wrong password answers 400, not 401 the way Login answers a rejected
// login attempt: the frontend's single axios instance treats *any* 401,
// system-wide, as "this session is no longer valid" and force-logs-out the
// caller (see api.js's response interceptor) — appropriate for a token the
// backend itself rejected, but a real bug here, since the caller is already
// authenticated and simply mistyped a confirmation password. 400 keeps that
// global interceptor from firing over what is a validation failure, not a
// session one.
func (h *AuthHandler) DeleteAccount(c *gin.Context) {
	playerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}

	if err := h.Service.DeleteAccount(playerID, req.Password); err != nil {
		switch {
		case errors.Is(err, services.ErrPasswordRequired), errors.Is(err, services.ErrInvalidCredentials):
			c.JSON(http.StatusBadRequest, errorBody(err))
		default:
			c.JSON(http.StatusInternalServerError, errorBody(err))
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"deleted": true})
}
