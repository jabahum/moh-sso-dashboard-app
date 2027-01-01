package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// Africa's Talking answers HTTP 201 even when it refused the SMS, so only a
// recipient statusCode of 100, 101 or 102 counts as sent. A refusal for the
// number itself is permanent; the others are retried.
func TestAfricasTalkingResultReadsEachRecipientsOutcome(t *testing.T) {
	recipient := func(status string, code int) string {
		return `{"SMSMessageData":{"Message":"Sent to 1/1","Recipients":[{"number":"+256700000000","status":"` + status + `","statusCode":` + strconv.Itoa(code) + `,"messageId":"ATXid_1"}]}}`
	}
	for name, tc := range map[string]struct {
		body      string
		sent      bool
		permanent bool
	}{
		"sent":                 {recipient("Success", 101), true, false},
		"queued":               {recipient("Queued", 102), true, false},
		"invalid number":       {recipient("InvalidPhoneNumber", 403), false, true},
		"blacklisted":          {recipient("UserInBlacklist", 406), false, true},
		"insufficient balance": {recipient("InsufficientBalance", 405), false, false},
		"risk hold":            {recipient("RiskHold", 401), false, false},
		"gateway error":        {recipient("GatewayError", 501), false, false},
		"nothing sent":         {`{"SMSMessageData":{"Message":"InvalidSenderId","Recipients":[]}}`, false, false},
		"unreadable":           {`<html>oops</html>`, false, true},
	} {
		result, err := africasTalkingResult([]byte(tc.body))
		var rejected *SMSRejectedError
		if tc.sent != (err == nil) || tc.permanent != errors.As(err, &rejected) {
			t.Errorf("%s: result=%+v err=%v", name, result, err)
		}
		if tc.sent && (result.MessageID != "ATXid_1" || result.Provider != "africastalking") {
			t.Errorf("%s: result=%+v", name, result)
		}
	}
}

func TestAfricasTalkingSendReportsARefusalInAnAcceptedRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"SMSMessageData":{"Message":"Sent to 0/1","Recipients":[{"number":"+256700000000","status":"InsufficientBalance","statusCode":405}]}}`))
	}))
	defer server.Close()
	provider := &africasTalkingSMSProvider{username: "u", apiKey: "k", client: &http.Client{Timeout: time.Second}, endpoint: server.URL}
	if _, err := provider.Send(context.Background(), SMSMessage{To: "+256700000000", Body: "hi"}); err == nil {
		t.Fatal("an SMS the provider refused was reported as sent")
	}
}
