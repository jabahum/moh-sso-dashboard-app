package notifications

import (
	"github.com/gin-gonic/gin"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/middleware"
	"github.com/moh-sso-dashboard/internal/ratelimit"
)

func RegisterAdminRoutes(admin *gin.RouterGroup, handler *Handler, limiter *ratelimit.Limiter) {
	notifications := admin.Group("/notifications")
	writeLimit := ratelimit.MiddlewareForPolicy(limiter, ratelimit.NotificationsWritePolicy())
	// Each person's own notifications are under /me/notifications. Delivery
	// records show who was sent what, so reading them needs
	// notifications:write like acting on them; notifications:read covers the
	// counts, channels and rules.
	{
		notifications.GET("/deliveries", middleware.RequirePermission(authz.PermissionNotificationsWrite), handler.ListAllNotificationDeliveries)
		notifications.GET("/deliveries/metrics", middleware.RequirePermission(authz.PermissionNotificationsRead), handler.ListNotificationDeliveryMetrics)
		notifications.GET("/deliveries/:deliveryID", middleware.RequirePermission(authz.PermissionNotificationsWrite), handler.GetNotificationDelivery)
		notifications.POST("/deliveries/:deliveryID/retry", middleware.RequirePermission(authz.PermissionNotificationsWrite), writeLimit, handler.RetryNotificationDelivery)
		notifications.POST("/deliveries/:deliveryID/cancel", middleware.RequirePermission(authz.PermissionNotificationsWrite), writeLimit, handler.CancelNotificationDelivery)
		notifications.POST("/test-sms", middleware.RequirePermission(authz.PermissionNotificationsWrite), writeLimit, handler.TestSMS)
		notifications.POST("/test-email", middleware.RequirePermission(authz.PermissionNotificationsWrite), writeLimit, handler.TestEmail)
		notifications.GET("/activity", middleware.RequirePermission(authz.PermissionNotificationsWrite), handler.ListNotificationActivity)
		notifications.GET("/channels", middleware.RequirePermission(authz.PermissionNotificationsRead), handler.ListNotificationChannels)
		notifications.GET("/rules", middleware.RequirePermission(authz.PermissionNotificationsRead), handler.ListNotificationRules)
		notifications.POST("/rules/reset", middleware.RequirePermission(authz.PermissionNotificationsWrite), writeLimit, handler.ResetNotificationRules)
		notifications.PUT("/rules/:type", middleware.RequirePermission(authz.PermissionNotificationsWrite), writeLimit, handler.UpdateNotificationRule)
		notifications.GET("/:id/deliveries", middleware.RequirePermission(authz.PermissionNotificationsWrite), handler.ListNotificationDeliveries)
	}
}

func RegisterProtectedRoutes(protected *gin.RouterGroup, handler *Handler, limiter *ratelimit.Limiter) {
	notifications := protected.Group("/notifications")
	phoneLimit := ratelimit.MiddlewareForPolicy(limiter, ratelimit.PhoneVerificationPolicy())
	{
		notifications.GET("/preferences", handler.GetNotificationPreferences)
		notifications.PUT("/preferences", handler.UpdateNotificationPreferences)
		notifications.POST("/preferences/phone/verification", phoneLimit, handler.SendPhoneVerificationCode)
		notifications.POST("/preferences/phone/verify", phoneLimit, handler.ConfirmPhoneVerificationCode)
	}

	// The signed-in person's own notifications. Anyone signed in can read
	// their feed; read and dismissed state is theirs alone.
	mine := protected.Group("/me/notifications")
	{
		mine.GET("", handler.ListMyNotifications)
		mine.GET("/count", handler.CountMyNotifications)
		mine.GET("/count/unread", handler.CountMyUnreadNotifications)
		mine.POST("/read-all", handler.MarkAllMyNotificationsRead)
		mine.GET("/:id", handler.GetMyNotification)
		mine.PATCH("/:id/read", handler.MarkMyNotificationRead)
		mine.DELETE("/:id", handler.DismissMyNotification)
	}
}
