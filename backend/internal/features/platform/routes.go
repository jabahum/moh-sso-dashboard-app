package platform

import (
	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/middleware"
	"github.com/moh-sso-dashboard/internal/ratelimit"
)

func RegisterRoutes(api, protected *gin.RouterGroup, h *Handler, limiter *ratelimit.Limiter) {
	if h == nil {
		return
	}
	platform := api.Group("/platform")
	platform.Use(ratelimit.MiddlewareForPolicy(limiter, ratelimit.PerIPPolicy("platform-auth", 120)))
	platform.Use(h.AuthenticateToken())
	platform.GET("/applications/:clientId/access", h.GetUserAccess)
	platform.GET("/applications/:clientId/access/context", h.CheckUserContext)
	machine := platform.Group("")
	machine.Use(h.AuthenticateMachine())
	machine.GET("/identity", requireScope(IdentityRead), h.GetIdentity)
	machine.GET("/readiness", requireScope(IdentityRead), h.GetReadiness)
	machine.POST("/audit-events", requireScope(AuditWrite), h.RecordAuditEvents)
	machine.PUT("/tasks/:id", requireScope(TasksWrite), h.PutTask)
	machine.PUT("/access-requests/:id", requireScope(AccessRequestsWrite), h.PutAccessRequest)
	machine.GET("/access-requests/:id", requireScope(AccessRequestsWrite), h.GetAccessRequest)
	machine.GET("/users", requireScope(UsersRead), h.SearchPeople)
	machine.GET("/users/:id", requireScope(UsersRead), h.GetPerson)
	machine.PUT("/status", requireScope(StatusWrite), h.ReportStatus)
	machine.PUT("/events/subscription", requireScope(EventsSubscribe), h.PutSubscription)
	machine.GET("/events/subscription", requireScope(EventsSubscribe), h.GetSubscription)
	machine.DELETE("/events/subscription", requireScope(EventsSubscribe), h.DeleteSubscription)
	machine.GET("/events/deliveries", requireScope(EventsSubscribe), h.ListEventDeliveries)
	if h.DeliveryEnabled == nil || *h.DeliveryEnabled {
		machine.POST("/notifications/broadcast", requireScope(NotificationsBroadcast), h.Broadcast)
		machine.POST("/notifications", requireScope(NotificationsWrite), h.SubmitNotification)
		machine.GET("/notifications/:id", requireScope(NotificationsRead), h.GetNotification)
	}
	protected.GET("/tasks/me", h.ListMyTasks)
	protected.GET("/application-statuses", h.ListApplicationStatuses)
	admin := protected.Group("/admin/platform")
	admin.GET("/applications/:clientId/operations", middleware.RequirePermission(authz.PermissionRBACRead), h.GetOperations)
	admin.GET("/scopes", middleware.RequirePermission(authz.PermissionRBACRead), h.ListScopes)
	admin.Use(middleware.RequireAllPermissions(authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite))
	admin.GET("/applications/:clientId/identities", h.ListIdentities)
	admin.GET("/applications/:clientId/identities/:oauthClientId/service-account", h.GetServiceAccount)
	admin.PUT("/applications/:clientId/identities/:oauthClientId", ratelimit.MiddlewareForPolicy(limiter, ratelimit.RBACSensitiveWritePolicy()), h.SaveIdentity)
	admin.DELETE("/applications/:clientId/identities/:oauthClientId", ratelimit.MiddlewareForPolicy(limiter, ratelimit.RBACSensitiveWritePolicy()), h.RemoveIdentity)
	registerIdentitySyncRoutes(admin, h, limiter)
}
