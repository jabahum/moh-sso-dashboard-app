package notifications

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/service"
)

func phoneVerificationResponse(t *testing.T, err error) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	(&Handler{}).failPhoneVerification(c, err)
	return w
}

func TestPhoneVerificationErrorsMapToStatuses(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		text   string
	}{
		{&service.PhoneVerificationRateLimited{RetryAfter: 42 * time.Second}, http.StatusTooManyRequests, "42 seconds"},
		{service.ErrPhoneVerificationNoSMS, http.StatusServiceUnavailable, "SMS is not available"},
		{service.ErrPhoneAlreadyVerified, http.StatusConflict, "already verified"},
		{service.ErrPhoneVerificationWrong, http.StatusBadRequest, "not correct"},
		{service.ErrPhoneNumberMissing, http.StatusBadRequest, "add a phone number"},
		{errors.New("provider timeout with secret detail"), http.StatusBadGateway, "try again shortly"},
	} {
		w := phoneVerificationResponse(t, tc.err)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.text) {
			t.Fatalf("%v: got %d %s", tc.err, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "secret detail") {
			t.Fatal("internal error leaked")
		}
	}
	if got := phoneVerificationResponse(t, &service.PhoneVerificationRateLimited{RetryAfter: 42 * time.Second}).Header().Get("Retry-After"); got != "43" {
		t.Fatalf("Retry-After = %q", got)
	}
}

func TestPhoneVerificationNeedsSignInAndService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, signedIn := range []bool{false, true} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
		if signedIn {
			c.Set("user_id", "u-1")
		}
		(&Handler{}).SendPhoneVerificationCode(c)
		want := http.StatusUnauthorized
		if signedIn {
			want = http.StatusServiceUnavailable
		}
		if w.Code != want {
			t.Fatalf("signedIn=%v: got %d", signedIn, w.Code)
		}
	}
}
