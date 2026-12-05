package services_test

import (
	"strings"
	"testing"
	"time"

	"app/internal/models"
	"app/internal/services"
	"app/internal/testutil"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func loadSession(t *testing.T, tx *gorm.DB, refreshToken string) models.AuthSession {
	t.Helper()
	rawID, _, _ := strings.Cut(refreshToken, ".")
	var session models.AuthSession
	if err := tx.Take(&session, "id = ?", uuid.MustParse(rawID)).Error; err != nil {
		t.Fatal(err)
	}
	return session
}

func near(got, want time.Time) bool {
	diff := got.Sub(want)
	return diff > -time.Minute && diff < time.Minute
}

// A player who keeps using the app is not signed out: each renewal moves the
// expiry to 30 days out, but never past 90 days after the login.
func TestSession_Integration_SlidingExpiry(t *testing.T) {
	tx := testutil.BeginTx(t, testutil.OpenDB(t))
	auth := services.NewAuthService(tx, testJWTSecret)
	const email = "session-sliding@example.test"
	password := uuid.NewString()
	newClaimedPlayer(t, tx, "Sliding session", email, password)

	login, err := auth.LoginSession(email, password)
	if err != nil {
		t.Fatal(err)
	}
	session := loadSession(t, tx, login.RefreshToken)
	now := time.Now()
	if !near(session.ExpiresAt, now.Add(services.SessionIdleTTL)) || session.MaxExpiresAt == nil ||
		!near(*session.MaxExpiresAt, now.Add(services.SessionMaxTTL)) {
		t.Fatalf("a new session expires at %v (max %v), want 30 days and 90 days out", session.ExpiresAt, session.MaxExpiresAt)
	}

	// Ten days later the session would have had 20 days left: a renewal gives it 30 again.
	if err := tx.Model(&session).Update("expires_at", now.Add(20*24*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	renewed, err := auth.RefreshSession(login.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if !near(renewed.ExpiresAt, now.Add(services.SessionIdleTTL)) {
		t.Fatalf("a renewal set the expiry to %v, want 30 days out", renewed.ExpiresAt)
	}
	if stored := loadSession(t, tx, renewed.RefreshToken); !near(stored.ExpiresAt, renewed.ExpiresAt) {
		t.Fatalf("stored expiry %v, cookie expiry %v", stored.ExpiresAt, renewed.ExpiresAt)
	}

	// Near the cap, a renewal stops at it.
	capAt := now.Add(2 * time.Hour).Truncate(time.Second)
	if err := tx.Model(&models.AuthSession{}).Where("id = ?", session.ID).
		Updates(map[string]interface{}{"expires_at": now.Add(time.Hour), "max_expires_at": capAt}).Error; err != nil {
		t.Fatal(err)
	}
	capped, err := auth.RefreshSession(renewed.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if !capped.ExpiresAt.Equal(capAt) {
		t.Fatalf("a renewal near the cap expires at %v, want the cap %v", capped.ExpiresAt, capAt)
	}
}

// A session from before the cap (no max stored) gets 90 days from its login,
// which was 7 days before its old fixed expiry.
func TestSession_Integration_LegacySessionGetsACap(t *testing.T) {
	tx := testutil.BeginTx(t, testutil.OpenDB(t))
	auth := services.NewAuthService(tx, testJWTSecret)
	const email = "session-legacy@example.test"
	password := uuid.NewString()
	newClaimedPlayer(t, tx, "Legacy session", email, password)

	login, err := auth.LoginSession(email, password)
	if err != nil {
		t.Fatal(err)
	}
	session := loadSession(t, tx, login.RefreshToken)
	now := time.Now()
	oldExpiry := now.Add(24 * time.Hour) // logged in 6 days ago under the 7-day rule
	if err := tx.Model(&models.AuthSession{}).Where("id = ?", session.ID).
		Updates(map[string]interface{}{"expires_at": oldExpiry, "max_expires_at": nil}).Error; err != nil {
		t.Fatal(err)
	}
	renewed, err := auth.RefreshSession(login.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	stored := loadSession(t, tx, renewed.RefreshToken)
	wantMax := oldExpiry.Add(-7 * 24 * time.Hour).Add(services.SessionMaxTTL)
	if stored.MaxExpiresAt == nil || !near(*stored.MaxExpiresAt, wantMax) {
		t.Fatalf("legacy session cap %v, want %v", stored.MaxExpiresAt, wantMax)
	}
	if !near(stored.ExpiresAt, now.Add(services.SessionIdleTTL)) {
		t.Fatalf("legacy session renewed to %v, want 30 days out", stored.ExpiresAt)
	}
}
