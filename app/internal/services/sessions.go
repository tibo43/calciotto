package services

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"app/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	accessTokenTTL = 15 * time.Minute
	// A session ends after SessionIdleTTL without a renewal, and in any case
	// SessionMaxTTL after the login: a player who uses the app is not signed
	// out, a stolen cookie does not live forever.
	SessionIdleTTL = 30 * 24 * time.Hour
	SessionMaxTTL  = 90 * 24 * time.Hour
	// Sessions created before the sliding lifetime lasted this long from the
	// login, so their login time is ExpiresAt minus it.
	legacySessionTTL = 7 * 24 * time.Hour
	refreshOverlap   = time.Minute
)

// ErrRefreshRotated lets a second browser tab retry with the updated cookie.
var ErrRefreshRotated = errors.New("this session was just renewed")

type SessionCredentials struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
}

func (s *AuthService) LoginSession(email, password string) (SessionCredentials, error) {
	authenticated, err := s.authenticate(email, password)
	if err != nil {
		return SessionCredentials{}, err
	}
	var credentials SessionCredentials
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		player, err := lockPlayer(tx, authenticated.ID)
		if err != nil {
			return err
		}
		if player.Email == nil || player.TokenVersion != authenticated.TokenVersion {
			return ErrInvalidCredentials
		}
		credentials, err = s.createLoginSession(tx, player)
		return err
	})
	if err != nil {
		return SessionCredentials{}, err
	}
	return credentials, nil
}

func (s *AuthService) createLoginSession(tx *gorm.DB, player models.Player) (SessionCredentials, error) {
	if err := tx.Where("player_id = ? AND (expires_at <= ? OR token_version <> ?)", player.ID, time.Now(), player.TokenVersion).
		Delete(&models.AuthSession{}).Error; err != nil {
		return SessionCredentials{}, err
	}
	return s.createSession(tx, player)
}

// SignupSession commits the player, membership and session together, with no
// email confirmation. See SignupSessionWith.
func (s *AuthService) SignupSession(name, email, password, inviteCode string) (uuid.UUID, SessionCredentials, error) {
	result, err := s.SignupSessionWith(SignupSpec{Name: name, Email: email, Password: password, InviteCode: inviteCode})
	return result.PlayerID, result.Credentials, err
}

// SignupSessionWith creates the account, joins or creates its group and
// starts its session in one transaction, with no email confirmation: the
// signup the API falls back to outside production when no mailer is
// configured (local development, the performance test).
func (s *AuthService) SignupSessionWith(spec SignupSpec) (SignupResult, error) {
	return s.signup(spec, func(tx *gorm.DB, player models.Player) (SessionCredentials, error) {
		return s.createSession(tx, player)
	})
}

func (s *AuthService) createSession(tx *gorm.DB, player models.Player) (SessionCredentials, error) {
	proof, hash, err := generateResetToken()
	if err != nil {
		return SessionCredentials{}, err
	}
	now := time.Now()
	maxExpiresAt := now.Add(SessionMaxTTL)
	session := models.AuthSession{
		PlayerID: player.ID, TokenVersion: player.TokenVersion, RefreshHash: hash,
		ExpiresAt: now.Add(SessionIdleTTL), MaxExpiresAt: &maxExpiresAt,
	}
	if err := tx.Create(&session).Error; err != nil {
		return SessionCredentials{}, err
	}
	return s.sessionCredentials(session, proof, now)
}

func (s *AuthService) RefreshSession(cookie string) (SessionCredentials, error) {
	var credentials SessionCredentials
	err := s.withRefreshSession(cookie, func(tx *gorm.DB, session models.AuthSession, hash string) error {
		now := time.Now()
		if !session.ExpiresAt.After(now) {
			return ErrInvalidToken
		}
		if !refreshHashMatches(session.RefreshHash, hash) {
			if isRecentRefresh(session, hash, now) {
				return ErrRefreshRotated
			}
			return ErrInvalidToken
		}
		var player models.Player
		err := tx.Select("token_version").Take(&player, "id = ?", session.PlayerID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && player.TokenVersion != session.TokenVersion) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		proof, nextHash, err := generateResetToken()
		if err != nil {
			return err
		}
		maxExpiresAt := sessionMaxExpiresAt(session)
		expiresAt := slidingExpiry(now, maxExpiresAt)
		if err := tx.Model(&session).Updates(map[string]interface{}{
			"previous_hash": session.RefreshHash, "refresh_hash": nextHash, "rotated_at": now,
			"expires_at": expiresAt, "max_expires_at": maxExpiresAt,
		}).Error; err != nil {
			return err
		}
		session.ExpiresAt = expiresAt
		credentials, err = s.sessionCredentials(session, proof, now)
		return err
	})
	if err != nil {
		return SessionCredentials{}, err
	}
	return credentials, nil
}

func (s *AuthService) EndSession(cookie string) error {
	return s.withRefreshSession(cookie, func(tx *gorm.DB, session models.AuthSession, hash string) error {
		if !refreshHashMatches(session.RefreshHash, hash) && !isRecentRefresh(session, hash, time.Now()) {
			return ErrInvalidToken
		}
		return tx.Delete(&session).Error
	})
}

func (s *AuthService) withRefreshSession(cookie string, use func(*gorm.DB, models.AuthSession, string) error) error {
	rawID, proof, found := strings.Cut(cookie, ".")
	id, err := uuid.Parse(rawID)
	if !found || err != nil || len(proof) != base64.RawURLEncoding.EncodedLen(resetTokenBytes) {
		return ErrInvalidToken
	}
	hash := hashResetToken(proof)
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var session models.AuthSession
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&session, "id = ?", id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		return use(tx, session, hash)
	})
}

// sessionMaxExpiresAt is the cap on a session's lifetime. A session from
// before the cap has none stored: its login was legacySessionTTL before its
// (never moved) expiry, so it gets SessionMaxTTL from that login like any other.
func sessionMaxExpiresAt(session models.AuthSession) time.Time {
	if session.MaxExpiresAt != nil {
		return *session.MaxExpiresAt
	}
	return session.ExpiresAt.Add(-legacySessionTTL).Add(SessionMaxTTL)
}

// slidingExpiry is SessionIdleTTL from now, never past the cap.
func slidingExpiry(now, maxExpiresAt time.Time) time.Time {
	next := now.Add(SessionIdleTTL)
	if next.After(maxExpiresAt) {
		return maxExpiresAt
	}
	return next
}

func refreshHashMatches(stored, presented string) bool {
	return subtle.ConstantTimeCompare([]byte(stored), []byte(presented)) == 1
}

func isRecentRefresh(session models.AuthSession, hash string, now time.Time) bool {
	return session.RotatedAt.Add(refreshOverlap).After(now) && refreshHashMatches(session.PreviousHash, hash)
}

func (s *AuthService) sessionCredentials(session models.AuthSession, proof string, now time.Time) (SessionCredentials, error) {
	expires := now.Add(accessTokenTTL)
	if session.ExpiresAt.Before(expires) {
		expires = session.ExpiresAt
	}
	token, err := s.signAccessToken(session.PlayerID, session.TokenVersion, &session.ID, now, expires)
	if err != nil {
		return SessionCredentials{}, err
	}
	return SessionCredentials{
		AccessToken: token, RefreshToken: session.ID.String() + "." + proof, ExpiresAt: session.ExpiresAt,
	}, nil
}
