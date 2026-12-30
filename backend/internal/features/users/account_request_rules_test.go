package users

import (
	"context"
	"strings"
	"testing"
)

// Whatever the sign-up form accepts, approval accepts as sent: the stored
// phone is already in international form and the work details pass the
// profile rules unchanged.
func TestAcceptedRequestsPassTheApprovalRules(t *testing.T) {
	for _, phone := range []string{"0772 123456", "772123456", "256772123456", "+256 (772) 123-456", "00256772123456"} {
		t.Run(phone, func(t *testing.T) {
			f := newAccountRequestFixture()
			input := validAccountRequest()
			input.PhoneNumber = phone
			input.JobTitle = strings.Repeat("j", maxProfileText)
			input.Organisation = strings.Repeat("o", maxProfileText)
			if err := f.service.SubmitAccountRequest(context.Background(), input); err != nil {
				t.Fatal(err)
			}
			stored := f.store.requests[0]
			if stored.PhoneNumber != "+256772123456" {
				t.Fatalf("stored phone %q", stored.PhoneNumber)
			}
			var gotPhone, gotTitle, gotOrg string
			err := f.service.applyProfile(
				profileTarget{&gotPhone, &gotTitle, &gotOrg},
				profileInput{&stored.PhoneNumber, &stored.JobTitle, &stored.Organisation},
			)
			if err != nil || gotPhone != stored.PhoneNumber || gotTitle != stored.JobTitle || gotOrg != stored.Organisation {
				t.Fatalf("approval rules changed or refused the request: %v %q %q %q", err, gotPhone, gotTitle, gotOrg)
			}
		})
	}
}

// Letters are refused rather than dropped, wherever a phone is entered.
func TestPhoneNumbersWithLettersAreRefused(t *testing.T) {
	if _, err := NewService(nil, nil).normalizePhone("0772 abc 456"); err == nil {
		t.Fatal("a phone number with letters was accepted")
	}
}
