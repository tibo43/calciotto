package services

import (
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"app/internal/models"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrSignupGroupChoice is a signup that sends both an invite code and a
	// group to create: it is one or the other.
	ErrSignupGroupChoice = errors.New("join a group with an invite code or create one, not both")
	// ErrInvalidSignupToken covers every way a confirmation link fails —
	// unknown, expired, already used — like ErrInvalidResetToken.
	ErrInvalidSignupToken = errors.New("invalid or expired confirmation link")
	// ErrSignupUnavailable is a signup that needs an email and cannot send
	// one (no mailer, or the mailer failed).
	ErrSignupUnavailable = errors.New("signup is temporarily unavailable")
)

// SignupVerificationTTL is how long the link in a confirmation email works.
const SignupVerificationTTL = 24 * time.Hour

// SignupSpec is what the signup form sends: the account, and either the
// invite code of a group to join or a group to create.
type SignupSpec struct {
	Name       string
	Email      string
	Password   string
	InviteCode string
	NewGroup   *NewGroupSpec
}

// normalize trims and checks the form, in the order the fields are shown,
// and returns the first problem.
func (spec SignupSpec) normalize() (SignupSpec, error) {
	spec.Name = strings.TrimSpace(spec.Name)
	if spec.Name == "" {
		return spec, ErrEmptyPlayerName
	}
	spec.Email = normalizeEmail(spec.Email)
	if spec.Email == "" {
		return spec, ErrEmailRequired
	}
	if err := validateNewPassword(spec.Password); err != nil {
		return spec, err
	}
	spec.InviteCode = normalizeInviteCode(spec.InviteCode)
	switch {
	case spec.InviteCode != "" && spec.NewGroup != nil:
		return spec, ErrSignupGroupChoice
	case spec.InviteCode == "" && spec.NewGroup == nil:
		return spec, ErrInviteCodeRequired
	case spec.NewGroup != nil:
		group, err := spec.NewGroup.normalize()
		if err != nil {
			return spec, err
		}
		spec.NewGroup = &group
	}
	return spec, nil
}

// SignupResult is the account a signup created.
type SignupResult struct {
	PlayerID uuid.UUID
	// GroupID is the group the player joined or created; uuid.Nil when the
	// invitation stopped working before the email was confirmed.
	GroupID     uuid.UUID
	Credentials SessionCredentials
	// InviteNoLongerValid: the invite code was revoked or replaced between
	// the signup and its confirmation. The account is created anyway, in no
	// group, and the app asks the player to join or create one.
	InviteNoLongerValid bool
}

// signup validates spec and creates the account straight away (no email
// confirmation). startSession, when set, runs in the same transaction.
func (s *AuthService) signup(spec SignupSpec, startSession func(*gorm.DB, models.Player) (SessionCredentials, error)) (SignupResult, error) {
	spec, err := spec.normalize()
	if err != nil {
		return SignupResult{}, err
	}
	if spec.InviteCode != "" {
		if _, err := groupForActiveInvite(s.DB, spec.InviteCode); err != nil {
			return SignupResult{}, err
		}
	}
	taken, err := emailTaken(s.DB, spec.Email)
	if err != nil {
		return SignupResult{}, err
	}
	if taken {
		return SignupResult{}, ErrEmailAlreadyUsed
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(spec.Password), bcrypt.DefaultCost)
	if err != nil {
		return SignupResult{}, err
	}

	var result SignupResult
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		result, err = createAccount(tx, spec, string(hash), true)
		if err != nil || startSession == nil {
			return err
		}
		result.Credentials, err = startSession(tx, models.Player{BaseModel: models.BaseModel{ID: result.PlayerID}})
		return err
	})
	if err != nil {
		return SignupResult{}, err
	}
	s.notifyJoined(spec, result)
	return result, nil
}

// createAccount writes the player and their group membership on tx: the
// group of the invite code (as a member), or the new group (as its admin).
// strictInvite refuses an invite code that no longer works; otherwise the
// account is created in no group and InviteNoLongerValid says so.
func createAccount(tx *gorm.DB, spec SignupSpec, passwordHash string, strictInvite bool) (SignupResult, error) {
	email := spec.Email
	player := models.Player{Name: spec.Name, Email: &email, PasswordHash: passwordHash}
	if err := tx.Create(&player).Error; err != nil {
		return SignupResult{}, err
	}
	result := SignupResult{PlayerID: player.ID}

	if spec.NewGroup != nil {
		group, err := createGroup(tx, *spec.NewGroup, &player.ID)
		if err != nil {
			return SignupResult{}, err
		}
		result.GroupID = group.ID
		return result, addGroupMembership(tx, group.ID, player.ID, models.RoleAdmin)
	}

	group, err := groupForActiveInvite(tx.Clauses(clause.Locking{Strength: "UPDATE"}), spec.InviteCode)
	if errors.Is(err, ErrInviteCodeNotFound) && !strictInvite {
		result.InviteNoLongerValid = true
		return result, nil
	}
	if err != nil {
		return SignupResult{}, err
	}
	result.GroupID = group.ID
	return result, addGroupMembership(tx, group.ID, player.ID, models.RoleMember)
}

// notifyJoined tells a group's admins about a player who joined it by
// signing up with its code (not about a group the player just created).
func (s *AuthService) notifyJoined(spec SignupSpec, result SignupResult) {
	if s.Notifier != nil && spec.InviteCode != "" && result.GroupID != uuid.Nil {
		s.Notifier.MemberJoined(result.GroupID, result.PlayerID, spec.Name)
	}
}

func emailTaken(db *gorm.DB, email string) (bool, error) {
	var count int64
	err := db.Model(&models.Player{}).Where("email = ?", email).Count(&count).Error
	return count > 0, err
}

// RequestSignup is POST /auth/signup when a mailer is configured: it checks
// the form, keeps it as a PendingSignup and emails the link that finishes the
// account (CompleteSignup). No account exists until then, so an address
// nobody confirmed is never taken.
//
// An address that already has an account gets an email saying so, with a
// link to the login page, and the caller gets the same answer as for a new
// address: the form cannot be used to find out who has an account. The
// password is hashed in both cases so the two take about as long.
//
// The links point at frontendOrigin when the caller vouched for it (an
// allowed frontend origin), else FRONTEND_BASE_URL, like the reset link. The
// emails are in the language of acceptLanguage (the signed-out screens follow
// the browser too), or the saved language of the existing account.
//
// mayEmail, when set, is asked once the form is valid, with the normalized
// address: false sends nothing and still returns nil (the caller's
// per-address limit). It is not asked for a refused form, so fixing a typo
// never uses it up.
func (s *AuthService) RequestSignup(spec SignupSpec, frontendOrigin, acceptLanguage string, mayEmail func(email string) bool) error {
	if s.SignupMailer == nil {
		return ErrSignupUnavailable
	}
	spec, err := spec.normalize()
	if err != nil {
		return err
	}
	if spec.InviteCode != "" {
		if _, err := groupForActiveInvite(s.DB, spec.InviteCode); err != nil {
			return err
		}
	}
	if mayEmail != nil && !mayEmail(spec.Email) {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(spec.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	base := ResetLinkBase(frontendOrigin)

	var existing models.Player
	err = s.DB.Select("id", "locale").Where("email = ?", spec.Email).Take(&existing).Error
	if err == nil {
		return s.sendSignupEmail(spec.Email, SignupEmail{
			Kind:   SignupEmailAccountExists,
			Link:   base + "/login",
			Locale: EmailLocale(existing.Locale, acceptLanguage),
		})
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	rawToken, tokenHash, err := generateResetToken()
	if err != nil {
		return err
	}
	pending := models.PendingSignup{
		Email: spec.Email, Name: spec.Name, PasswordHash: string(hash),
		InviteCode: spec.InviteCode, TokenHash: tokenHash,
		ExpiresAt: time.Now().Add(SignupVerificationTTL),
	}
	if spec.NewGroup != nil {
		pending.GroupName = spec.NewGroup.Name
		pending.FirstTeam = spec.NewGroup.Teams[0].Name
		pending.SecondTeam = spec.NewGroup.Teams[1].Name
	}
	if err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("expires_at <= ?", time.Now()).Delete(&models.PendingSignup{}).Error; err != nil {
			return err
		}
		return tx.Create(&pending).Error
	}); err != nil {
		return err
	}

	return s.sendSignupEmail(spec.Email, SignupEmail{
		Kind:   SignupEmailVerify,
		Link:   fmt.Sprintf("%s/verify-email?token=%s", base, url.QueryEscape(rawToken)),
		Locale: EmailLocale(nil, acceptLanguage),
	})
}

func (s *AuthService) sendSignupEmail(email string, message SignupEmail) error {
	// Mail transport errors may contain the recipient or the link.
	if err := s.SignupMailer(email, message); err != nil {
		log.Print("[signup] email delivery failed")
		return ErrSignupUnavailable
	}
	return nil
}

// CompleteSignup is POST /auth/signup/verify: it consumes the link's token,
// creates the account with its group membership and starts its session, in
// one transaction, and deletes every other pending signup for the address.
//
// The form was checked when it was sent; what can have changed since is
// checked again here: the address may have been taken by then
// (ErrEmailAlreadyUsed, a second link opened after the first, or an account
// created another way), and the invite code may have been revoked or
// replaced, in which case the account is created in no group
// (InviteNoLongerValid) rather than throwing away a confirmed signup.
func (s *AuthService) CompleteSignup(token string) (SignupResult, error) {
	var pending models.PendingSignup
	err := s.DB.Where("token_hash = ?", hashResetToken(token)).Take(&pending).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return SignupResult{}, ErrInvalidSignupToken
	}
	if err != nil {
		return SignupResult{}, err
	}
	if !pending.ExpiresAt.After(time.Now()) {
		return SignupResult{}, ErrInvalidSignupToken
	}

	spec := SignupSpec{Name: pending.Name, Email: pending.Email, InviteCode: pending.InviteCode}
	if pending.GroupName != "" {
		spec.NewGroup = &NewGroupSpec{Name: pending.GroupName, Teams: [2]TeamSpec{{Name: pending.FirstTeam}, {Name: pending.SecondTeam}}}
	}

	var result SignupResult
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		// Two links for the same address opened at once: one waits for the
		// other, then finds the address taken.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "signup:"+pending.Email).Error; err != nil {
			return err
		}
		consumed := tx.Where("id = ? AND expires_at > ?", pending.ID, time.Now()).Delete(&models.PendingSignup{})
		if consumed.Error != nil {
			return consumed.Error
		}
		if consumed.RowsAffected != 1 {
			return ErrInvalidSignupToken
		}
		taken, err := emailTaken(tx, pending.Email)
		if err != nil {
			return err
		}
		if taken {
			return ErrEmailAlreadyUsed
		}
		result, err = createAccount(tx, spec, pending.PasswordHash, false)
		if err != nil {
			return err
		}
		result.Credentials, err = s.createSession(tx, models.Player{BaseModel: models.BaseModel{ID: result.PlayerID}})
		if err != nil {
			return err
		}
		return tx.Where("email = ?", pending.Email).Delete(&models.PendingSignup{}).Error
	})
	if err != nil {
		return SignupResult{}, err
	}
	s.notifyJoined(spec, result)
	return result, nil
}
