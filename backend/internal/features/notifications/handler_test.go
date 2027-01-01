package notifications

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	notificationPreferences "github.com/moh-sso-dashboard/internal/repository/notification_preferences"
	"github.com/moh-sso-dashboard/internal/service"
)

type noPreferences struct{}

func (noPreferences) GetByUserID(context.Context, string) (notificationPreferences.NotificationPreference, error) {
	return notificationPreferences.NotificationPreference{}, sql.ErrNoRows
}

func (noPreferences) Upsert(_ context.Context, arg notificationPreferences.UpsertNotificationPreferencesParams) (notificationPreferences.NotificationPreference, error) {
	return notificationPreferences.NotificationPreference{UserID: arg.UserID}, nil
}

func (noPreferences) EmailSettingsFor(context.Context, []string) (map[string]notificationPreferences.EmailSettings, error) {
	return nil, nil
}

func TestUpdatePreferencesRejectsBadInputWith400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := service.NewNotificationsService(nil, nil, nil, noPreferences{}, nil)
	h := NewHandler(svc)

	for body, want := range map[string]string{
		`{"phone_number":"07712"}`:                         "at least",
		`{"phone_number":"12"}`:                            "at least",
		`{"sms_enabled":true}`:                             "phone number is required",
		`{"quiet_hours_start":"25:99"}`:                    "HH:MM",
		`{"quiet_hours_end":"later","email_enabled":true}`: "HH:MM",
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("user_id", "u-1")
		h.UpdateNotificationPreferences(c)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("%s: got %d %s", body, w.Code, w.Body.String())
		}
	}
}

// pagedDeliveries answers ListNotificationDeliveries with a fixed total and
// records the page asked for.
type pagedDeliveries struct {
	service.NotificationsService
	limit, offset int32
}

func (p *pagedDeliveries) ListNotificationDeliveries(_ context.Context, _ uuid.UUID, limit, offset int32) ([]db.NotificationDelivery, int64, error) {
	p.limit, p.offset = limit, offset
	return []db.NotificationDelivery{{ID: uuid.New(), Channel: "sms", Status: "SENT"}}, 1200, nil
}

func TestNotificationDeliveriesArePaged(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for query, want := range map[string][2]int32{
		"":                      {service.DefaultNotificationDeliveriesPage, 0},
		"?limit=20&offset=40":   {20, 40},
		"?limit=5000":           {service.MaxNotificationDeliveriesPage, 0},
		"?limit=-1&offset=-5":   {service.DefaultNotificationDeliveriesPage, 0},
		"?limit=abc&offset=abc": {service.DefaultNotificationDeliveriesPage, 0},
	} {
		svc := &pagedDeliveries{}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/"+query, nil)
		c.Params = gin.Params{{Key: "id", Value: uuid.NewString()}}
		NewHandler(svc).ListNotificationDeliveries(c)
		if w.Code != http.StatusOK || svc.limit != want[0] || svc.offset != want[1] {
			t.Fatalf("%q: got %d, page %d/%d", query, w.Code, svc.limit, svc.offset)
		}
		var body struct {
			Data NotificationDeliveryListResponse `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Data.Total != 1200 || len(body.Data.Items) != 1 || body.Data.Limit != want[0] || body.Data.Offset != want[1] {
			t.Fatalf("%q: body %+v", query, body.Data)
		}
	}
}
