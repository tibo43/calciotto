package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// brevoSendEmailURL is Brevo's (formerly Sendinblue) transactional email
// endpoint — https://developers.brevo.com/reference/sendtransacemail.
const brevoSendEmailURL = "https://api.brevo.com/v3/smtp/email"

// brevoHTTPTimeout bounds how long a password-reset request waits on Brevo.
const brevoHTTPTimeout = 10 * time.Second

type brevoContact struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email"`
}

type brevoSendEmailRequest struct {
	Sender      brevoContact   `json:"sender"`
	To          []brevoContact `json:"to"`
	Subject     string         `json:"subject"`
	HTMLContent string         `json:"htmlContent"`
}

// EmailSender sends one email. newBrevoSender returns nil when Brevo is not
// configured, and every mailer built on it is then nil too.
type EmailSender func(to, subject, htmlContent string) error

func newBrevoSender() EmailSender {
	apiKey := strings.TrimSpace(os.Getenv("BREVO_API_KEY"))
	senderEmail := strings.TrimSpace(os.Getenv("BREVO_SENDER_EMAIL"))
	if apiKey == "" || senderEmail == "" {
		return nil
	}
	senderName := os.Getenv("BREVO_SENDER_NAME")
	if senderName == "" {
		senderName = "Agoran"
	}

	client := &http.Client{
		Timeout: brevoHTTPTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return func(to, subject, htmlContent string) error {
		return sendViaBrevo(client, apiKey, brevoSendEmailRequest{
			Sender:      brevoContact{Name: senderName, Email: senderEmail},
			To:          []brevoContact{{Email: to}},
			Subject:     subject,
			HTMLContent: htmlContent,
		})
	}
}

func passwordResetMailer(send EmailSender) func(email, link, locale string) error {
	if send == nil {
		return nil
	}
	return func(email, link, locale string) error {
		subject, htmlContent := PasswordResetEmail(locale, link)
		return send(email, subject, htmlContent)
	}
}

// SignupEmailKind is which of the two signup emails to send.
type SignupEmailKind int

const (
	// SignupEmailVerify carries the link that finishes creating the account.
	SignupEmailVerify SignupEmailKind = iota
	// SignupEmailAccountExists goes instead to an address that already has
	// an account, with a link to the login page: the signup form answers the
	// same way for both, so it cannot be used to find out who has an account.
	SignupEmailAccountExists
)

// SignupEmail is one signup email: its kind, its link and its language.
type SignupEmail struct {
	Kind   SignupEmailKind
	Link   string
	Locale string
}

func signupMailer(send EmailSender) func(email string, message SignupEmail) error {
	if send == nil {
		return nil
	}
	return func(email string, message SignupEmail) error {
		subject, htmlContent := SignupEmailContent(message)
		return send(email, subject, htmlContent)
	}
}

func sendViaBrevo(client *http.Client, apiKey string, payload brevoSendEmailRequest) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode brevo request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, brevoSendEmailURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build brevo request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("api-key", apiKey)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("brevo request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	return fmt.Errorf("brevo returned HTTP %d", resp.StatusCode)
}
