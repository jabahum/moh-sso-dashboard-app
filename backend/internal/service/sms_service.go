package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/moh-sso-dashboard/internal/config"
	logger "github.com/moh-sso-dashboard/internal/log"
)

var nonPhoneCharacters = regexp.MustCompile(`[^\d+]`)

type SMSMessage struct {
	To       string            `json:"to"`
	Body     string            `json:"body"`
	From     string            `json:"from,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

type SMSResult struct {
	Provider  string `json:"provider"`
	MessageID string `json:"message_id,omitempty"`
	Status    string `json:"status"`
}

type SMSService interface {
	Send(ctx context.Context, message SMSMessage) (SMSResult, error)
	NormalizePhoneNumber(phone string) (string, error)
	Enabled() bool
}

type smsService struct {
	cfg      config.SMSConfig
	provider SMSProvider
	logger   *logger.Logger
}

type SMSProvider interface {
	Send(ctx context.Context, message SMSMessage) (SMSResult, error)
}

func NewSMSService(cfg *config.Config, log *logger.Logger) (SMSService, error) {
	if cfg == nil {
		return nil, errors.New("config is required")
	}
	if log == nil {
		return nil, errors.New("logger is required")
	}

	var provider SMSProvider
	switch cfg.SMS.Provider {
	case "mock":
		provider = &mockSMSProvider{logger: log}
	case "noop":
		provider = noopSMSProvider{}
	case "africastalking":
		provider = newAfricasTalkingSMSProvider(cfg.SMS)
	default:
		return nil, fmt.Errorf("unsupported SMS provider: %s", cfg.SMS.Provider)
	}

	return &smsService{
		cfg:      cfg.SMS,
		provider: provider,
		logger:   log,
	}, nil
}

func (s *smsService) Enabled() bool {
	return s != nil && s.cfg.Enabled
}

func (s *smsService) NormalizePhoneNumber(phone string) (string, error) {
	return NormalizePhoneNumber(phone, s.cfg.DefaultCountryCode)
}

func (s *smsService) Send(ctx context.Context, message SMSMessage) (SMSResult, error) {
	if s == nil {
		return SMSResult{}, errors.New("sms service is nil")
	}
	if !s.cfg.Enabled {
		return SMSResult{}, errors.New("sms delivery is disabled")
	}

	to, err := s.NormalizePhoneNumber(message.To)
	if err != nil {
		return SMSResult{}, err
	}

	body := strings.TrimSpace(message.Body)
	if body == "" {
		return SMSResult{}, errors.New("sms body is required")
	}
	if len([]rune(body)) > s.cfg.MaxLength {
		return SMSResult{}, fmt.Errorf("sms body exceeds max length of %d characters", s.cfg.MaxLength)
	}

	timeout := s.cfg.SendTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	sendCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	message.To = to
	if strings.TrimSpace(message.From) == "" {
		message.From = s.cfg.FromName
	}
	message.Body = body

	result, err := s.provider.Send(sendCtx, message)
	if err != nil {
		return SMSResult{}, err
	}

	return result, nil
}

// minNationalDigits: a number written without its country code has at least
// this many digits after any leading 0, as a Ugandan subscriber number does.
const minNationalDigits = 9

func NormalizePhoneNumber(phone string, defaultCountryCode string) (string, error) {
	value := strings.TrimSpace(phone)
	if value == "" {
		return "", errors.New("phone number is required")
	}

	value = nonPhoneCharacters.ReplaceAllString(value, "")
	defaultCountryCode = strings.TrimSpace(defaultCountryCode)
	if defaultCountryCode != "" && !strings.HasPrefix(defaultCountryCode, "+") {
		defaultCountryCode = "+" + defaultCountryCode
	}

	countryDigits := strings.TrimPrefix(defaultCountryCode, "+")
	switch {
	case strings.HasPrefix(value, "+"):
	case strings.HasPrefix(value, "00"):
		value = "+" + strings.TrimPrefix(value, "00")
	// The country code typed without "+" (256772123456): a national number is
	// never long enough to hold the code and a full subscriber number.
	case countryDigits != "" && strings.HasPrefix(value, countryDigits) && len(value) >= len(countryDigits)+9:
		value = "+" + value
	case strings.HasPrefix(value, "0") && defaultCountryCode != "":
		value = strings.TrimPrefix(value, "0")
		if len(value) < minNationalDigits {
			return "", fmt.Errorf("phone number must have at least %d digits after the leading 0", minNationalDigits)
		}
		value = defaultCountryCode + value
	case defaultCountryCode != "":
		if len(value) < minNationalDigits {
			return "", fmt.Errorf("phone number without a country code must have at least %d digits", minNationalDigits)
		}
		value = defaultCountryCode + value
	default:
		return "", errors.New("phone number must include country code")
	}

	digits := strings.TrimPrefix(value, "+")
	if len(digits) < 8 || len(digits) > 15 {
		return "", errors.New("phone number must be 8 to 15 digits")
	}

	return value, nil
}

type mockSMSProvider struct {
	logger *logger.Logger
}

func (p *mockSMSProvider) Send(_ context.Context, message SMSMessage) (SMSResult, error) {
	if p.logger != nil {
		p.logger.Info(
			"mock sms sent",
			"provider", "mock",
			"to", message.To,
			"body_length", len([]rune(message.Body)),
		)
	}

	return SMSResult{
		Provider:  "mock",
		MessageID: fmt.Sprintf("mock-%d", time.Now().UnixNano()),
		Status:    "SENT",
	}, nil
}

type noopSMSProvider struct{}

func (noopSMSProvider) Send(context.Context, SMSMessage) (SMSResult, error) {
	return SMSResult{}, errors.New("sms provider is disabled")
}

type africasTalkingSMSProvider struct {
	username string
	apiKey   string
	senderID string
	client   *http.Client
	endpoint string
}

func newAfricasTalkingSMSProvider(cfg config.SMSConfig) SMSProvider {
	timeout := cfg.SendTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	return &africasTalkingSMSProvider{
		username: strings.TrimSpace(cfg.AfricasTalkingUsername),
		apiKey:   strings.TrimSpace(cfg.AfricasTalkingAPIKey),
		senderID: strings.TrimSpace(cfg.AfricasTalkingSenderID),
		client: &http.Client{
			Timeout: timeout,
		},
		endpoint: "https://api.africastalking.com/version1/messaging",
	}
}

func (p *africasTalkingSMSProvider) Send(ctx context.Context, message SMSMessage) (SMSResult, error) {
	if p == nil {
		return SMSResult{}, errors.New("africas talking sms provider is nil")
	}
	if p.username == "" {
		return SMSResult{}, errors.New("africas talking username is required")
	}
	if p.apiKey == "" {
		return SMSResult{}, errors.New("africas talking api key is required")
	}

	form := url.Values{}
	form.Set("username", p.username)
	form.Set("to", message.To)
	form.Set("message", message.Body)
	if p.senderID != "" {
		form.Set("from", p.senderID)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		p.endpoint,
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return SMSResult{}, fmt.Errorf("create africas talking request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("apiKey", p.apiKey)

	resp, err := p.client.Do(req)
	if err != nil {
		return SMSResult{}, fmt.Errorf("send africas talking sms: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return SMSResult{}, fmt.Errorf("read africas talking response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return SMSResult{}, fmt.Errorf("africas talking sms failed with status %d", resp.StatusCode)
	}

	return africasTalkingResult(body)
}

// SMSRejectedError is a send the provider refused for good for this number,
// such as an invalid or blacklisted number: trying again cannot succeed, so
// the delivery fails at once instead of using up its retries.
type SMSRejectedError struct {
	Reason string
}

func (e *SMSRejectedError) Error() string { return "sms rejected: " + e.Reason }

// africasTalkingResult reads the per-recipient outcome. Africa's Talking
// answers a request it accepted with HTTP 201 even when it refused the
// message, and puts the real outcome in each recipient's statusCode: only
// 100 (processed), 101 (sent) and 102 (queued) mean the SMS is on its way.
func africasTalkingResult(body []byte) (SMSResult, error) {
	var parsed africasTalkingSMSResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		// The provider accepted the request, so the SMS may have gone out:
		// failing it without a retry avoids texting the person twice.
		return SMSResult{}, &SMSRejectedError{Reason: "the provider's answer could not be read, so the SMS is not retried automatically"}
	}
	if len(parsed.SMSMessageData.Recipients) == 0 {
		// No recipient at all means nothing was sent, for example with an
		// unknown sender ID; that is a setup problem worth retrying.
		return SMSResult{}, fmt.Errorf("africas talking sent nothing: %s", strings.TrimSpace(parsed.SMSMessageData.Message))
	}
	recipient := parsed.SMSMessageData.Recipients[0]
	switch recipient.StatusCode {
	case 100, 101, 102:
		return SMSResult{Provider: "africastalking", MessageID: recipient.MessageID, Status: firstNonEmpty(recipient.Status, "SENT")}, nil
	case 403, 404, 406, 409:
		// InvalidPhoneNumber, UnsupportedNumberType, UserInBlacklist,
		// DoNotDisturbRejection: the number will not take this SMS.
		return SMSResult{}, &SMSRejectedError{Reason: fmt.Sprintf("%s (%d)", recipient.Status, recipient.StatusCode)}
	default:
		// RiskHold, InvalidSenderId, InsufficientBalance, CouldNotRoute and
		// provider errors can clear up, so the delivery is retried.
		return SMSResult{}, fmt.Errorf("africas talking refused the sms: %s (%d)", recipient.Status, recipient.StatusCode)
	}
}

type africasTalkingSMSResponse struct {
	SMSMessageData struct {
		Message    string `json:"Message"`
		Recipients []struct {
			Number     string `json:"number"`
			Status     string `json:"status"`
			StatusCode int    `json:"statusCode"`
			MessageID  string `json:"messageId"`
			Cost       string `json:"cost"`
		} `json:"Recipients"`
	} `json:"SMSMessageData"`
}
