package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"slices"
	"strings"

	"app/internal/models"

	"github.com/google/uuid"
)

// PushTypeTest is the notification a player sends to their own device from
// the Notifications page (models.FeaturePushTest, a hidden feature). It is
// not in AllPushTypes: nobody receives it without asking, so there is
// nothing to turn off.
const PushTypeTest = "test"

var (
	ErrPushTestNotEnabled = errors.New("test notifications are not enabled")
	// ErrPushNotConfigured is a server without VAPID keys: nothing can be
	// delivered, test or not.
	ErrPushNotConfigured = errors.New("push notifications are not configured")
	// ErrPushDeviceNotSubscribed is a device whose subscription the server
	// does not hold for this player (deleted after a 410, or never saved).
	ErrPushDeviceNotSubscribed = errors.New("this device is not subscribed")
)

// PushTestResult is what the push service answered to a test: which service
// the device is on and its HTTP status (201 = accepted for delivery).
type PushTestResult struct {
	Service string `json:"service"`
	Status  int    `json:"status"`
}

// SendTest pushes a test notification to one of the player's own devices,
// named by its endpoint, so a player can check that this device receives.
// It goes through the same PushSender as every other notification and is
// logged the same way. A subscription the push service reports gone is
// deleted, as send does, and reported as ErrPushSubscriptionGone.
func (s *NotificationService) SendTest(playerID uuid.UUID, endpoint string) (PushTestResult, error) {
	enabled := slices.Contains(models.LaunchedFeatures, models.FeaturePushTest)
	if !enabled {
		var count int64
		if err := s.DB.Model(&models.PlayerFeature{}).
			Where("player_id = ? AND feature = ?", playerID, models.FeaturePushTest).
			Count(&count).Error; err != nil {
			return PushTestResult{}, err
		}
		enabled = count > 0
	}
	if !enabled {
		return PushTestResult{}, ErrPushTestNotEnabled
	}
	if s.Sender == nil {
		return PushTestResult{}, ErrPushNotConfigured
	}
	var subs []models.PushSubscription
	if err := s.DB.Where("player_id = ? AND endpoint = ?", playerID, endpoint).Limit(1).Find(&subs).Error; err != nil {
		return PushTestResult{}, err
	}
	if len(subs) == 0 {
		return PushTestResult{}, ErrPushDeviceNotSubscribed
	}
	sub := subs[0]
	message := PushMessage{Type: PushTypeTest, URL: "/profile/notifications", Tag: "test"}
	message.Locale = s.chosenLocales([]uuid.UUID{playerID})[playerID]
	payload, err := json.Marshal(message)
	if err != nil {
		return PushTestResult{}, err
	}
	result := PushTestResult{Service: pushServiceName(sub.Endpoint)}
	status, err := s.Sender.Send(sub, payload)
	result.Status = status
	if err != nil {
		if errors.Is(err, ErrPushSubscriptionGone) || errors.Is(err, ErrInvalidPushSubscription) {
			log.Printf("[push] test to player %s subscription %s via %s: HTTP %d, subscription no longer valid, deleted", playerID, sub.ID, result.Service, status)
			s.DB.Delete(&models.PushSubscription{}, "id = ?", sub.ID)
			return result, ErrPushSubscriptionGone
		}
		log.Printf("[push] test to player %s subscription %s via %s failed: HTTP %d: %v", playerID, sub.ID, result.Service, status, err)
		return result, fmt.Errorf("push service: %w", err)
	}
	log.Printf("[push] test sent to player %s subscription %s via %s: HTTP %d", playerID, sub.ID, result.Service, status)
	return result, nil
}

// pushServiceName names the push service behind an endpoint, for the logs
// and the test result: which company relays to the device, never the
// endpoint itself (it is a credential).
func pushServiceName(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "unknown"
	}
	host := strings.ToLower(parsed.Hostname())
	switch {
	case host == "fcm.googleapis.com":
		return "google"
	case host == "web.push.apple.com":
		return "apple"
	case host == "updates.push.services.mozilla.com":
		return "mozilla"
	case host == "web.push.windows.com" || strings.HasSuffix(host, ".notify.windows.com"):
		return "windows"
	}
	return "unknown"
}
