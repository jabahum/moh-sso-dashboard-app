package notifications

import "testing"

// deliveryOutcome must agree with the notification_delivery_outcome database
// function, which the Status filter and the summary counts use.
func TestDeliveryOutcomeFollowsTheOutboxEmail(t *testing.T) {
	email := func(status string) *DeliveryEmailResponse { return &DeliveryEmailResponse{Status: status} }
	cases := []struct {
		name, channel, status string
		email                 *DeliveryEmailResponse
		want                  string
	}{
		{"email sent", "email", "SENT", email("SENT"), "SENT"},
		{"email failed to send", "email", "SENT", email("FAILED"), "FAILED"},
		{"email retrying", "email", "SENT", email("RETRYING"), "RETRY"},
		{"email queued", "email", "SENT", email("PENDING"), "PROCESSING"},
		{"email sending", "email", "SENT", email("PROCESSING"), "PROCESSING"},
		{"outbox email deleted", "email", "SENT", nil, "SENT"},
		{"not handed off", "email", "FAILED", email("SENT"), "FAILED"},
		{"other channel", "sms", "SENT", email("FAILED"), "SENT"},
	}
	for _, tc := range cases {
		if got := deliveryOutcome(tc.channel, tc.status, tc.email); got != tc.want {
			t.Errorf("%s: outcome %q, want %q", tc.name, got, tc.want)
		}
	}
}
