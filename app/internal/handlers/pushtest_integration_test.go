package handlers_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"app/internal/handlers"
	"app/internal/models"
	"app/internal/services"
	"app/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// testPushSender answers every send with status and err, and records the
// payloads it was given.
type testPushSender struct {
	status   int
	err      error
	payloads []string
}

func (s *testPushSender) Send(_ models.PushSubscription, payload []byte) (int, error) {
	s.payloads = append(s.payloads, string(payload))
	return s.status, s.err
}

// The test notification (hidden feature push-test) goes to the caller's own
// device only, says which push service answered, and reports a device the
// server no longer holds, or one the push service says is gone (deleting it).
func TestPushTest_Integration(t *testing.T) {
	db := testutil.OpenDB(t)
	tx := testutil.BeginTx(t, db)

	playerService := services.NewPlayerService(tx)
	authService := services.NewAuthService(tx, testNotificationsJWTSecret)
	sender := &testPushSender{status: http.StatusCreated}
	notificationService := services.NewNotificationService(tx, sender, services.NewMatchService(tx))
	handler := handlers.NewNotificationHandler(notificationService, "public-key", "")

	gin.SetMode(gin.TestMode)
	router := gin.New()
	authRequired := handlers.AuthMiddleware(authService)
	router.POST("/players/me/push-subscription", authRequired, handler.Subscribe)
	router.POST("/players/me/push-test", authRequired, handler.SendTest)

	playerID, token := authenticatedRenamePlayer(t, playerService, authService, "Zzz Integration Push Tester", "push-tester@example.com")
	bearer := "Bearer " + token
	const endpoint = "https://web.push.apple.com/fixture/test-device"
	device := map[string]any{"endpoint": endpoint, "keys": map[string]string{"p256dh": "k", "auth": "a"}}
	if rec := sendJSON(router, http.MethodPost, "/players/me/push-subscription", bearer, device); rec.Code != http.StatusOK {
		t.Fatalf("subscribe = %d %s", rec.Code, rec.Body.String())
	}
	test := map[string]string{"endpoint": endpoint}

	if rec := sendJSON(router, http.MethodPost, "/players/me/push-test", bearer, test); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"push_test_not_enabled"`) {
		t.Errorf("without the feature = %d %s, want 403 push_test_not_enabled", rec.Code, rec.Body.String())
	}
	if len(sender.payloads) != 0 {
		t.Fatalf("sent %d pushes without the feature", len(sender.payloads))
	}
	if err := tx.Create(&models.PlayerFeature{PlayerID: uuid.MustParse(playerID), Feature: models.FeaturePushTest}).Error; err != nil {
		t.Fatal(err)
	}

	rec := sendJSON(router, http.MethodPost, "/players/me/push-test", bearer, test)
	var result services.PushTestResult
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	if rec.Code != http.StatusOK || result != (services.PushTestResult{Service: "apple", Status: http.StatusCreated}) {
		t.Errorf("test = %d %s, want 200 apple 201", rec.Code, rec.Body.String())
	}
	if len(sender.payloads) != 1 || !strings.Contains(sender.payloads[0], `"type":"test"`) {
		t.Errorf("payloads = %v, want one of type test", sender.payloads)
	}

	if rec := sendJSON(router, http.MethodPost, "/players/me/push-test", bearer, map[string]string{"endpoint": "https://fcm.googleapis.com/fixture/other"}); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"push_device_not_subscribed"`) {
		t.Errorf("unknown device = %d %s, want 404 push_device_not_subscribed", rec.Code, rec.Body.String())
	}

	sender.status, sender.err = http.StatusForbidden, errTestPushRefused
	if rec := sendJSON(router, http.MethodPost, "/players/me/push-test", bearer, test); rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), `"code":"push_test_failed"`) || !strings.Contains(rec.Body.String(), `"status":403`) {
		t.Errorf("refused = %d %s, want 502 push_test_failed with status 403", rec.Code, rec.Body.String())
	}

	sender.status, sender.err = http.StatusGone, services.ErrPushSubscriptionGone
	if rec := sendJSON(router, http.MethodPost, "/players/me/push-test", bearer, test); rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), `"code":"push_subscription_gone"`) {
		t.Errorf("gone = %d %s, want 410 push_subscription_gone", rec.Code, rec.Body.String())
	}
	var left int64
	tx.Model(&models.PushSubscription{}).Where("endpoint = ?", endpoint).Count(&left)
	if left != 0 {
		t.Errorf("a gone subscription was kept")
	}
}

var errTestPushRefused = &pushRefusedError{}

type pushRefusedError struct{}

func (*pushRefusedError) Error() string { return "push service returned HTTP 403" }
