package users

import (
	"github.com/gin-gonic/gin"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/middleware"
	"github.com/moh-sso-dashboard/internal/ratelimit"
)

func RegisterProtectedRoutes(protected *gin.RouterGroup, handler *Handler) {
	users := protected.Group("/users")
	{
		users.GET("", middleware.RequirePermission(authz.PermissionUsersRead), handler.ListUsers)
		users.GET("/:id", middleware.RequirePermission(authz.PermissionUsersRead), handler.GetUser)
	}
}

// RegisterPublicRoutes: the account request form, for people who have no
// account yet. Requests are limited per address.
func RegisterPublicRoutes(api *gin.RouterGroup, handler *Handler, limiter *ratelimit.Limiter) {
	requests := api.Group("/account-requests")
	requests.GET("/form", ratelimit.MiddlewareForPolicy(limiter, ratelimit.PerIPPolicy("account-request-form", 60)), handler.GetAccountRequestForm)
	requests.POST("",
		ratelimit.MiddlewareForPolicy(limiter, ratelimit.PerIPPolicy("account-request-submit", 5)),
		ratelimit.MiddlewareForPolicy(limiter, ratelimit.AccountRequestDailyPolicy()),
		handler.SubmitAccountRequest)
	requests.POST("/confirm",
		ratelimit.MiddlewareForPolicy(limiter, ratelimit.PerIPPolicy("account-request-confirm", 10)),
		handler.ConfirmAccountRequest)
}

func RegisterAdminRoutes(admin *gin.RouterGroup, handler *Handler, limiter *ratelimit.Limiter) {
	accountRequests := admin.Group("/account-requests")
	{
		accountRequests.GET("", middleware.RequirePermission(authz.PermissionUsersWrite), handler.ListAccountRequests)
		accountRequests.POST("/:id/approve", middleware.RequireAllPermissions(authz.PermissionUsersWrite, authz.PermissionUsersRolesWrite), handler.ApproveAccountRequest)
		accountRequests.POST("/:id/reject", middleware.RequirePermission(authz.PermissionUsersWrite), handler.RejectAccountRequest)
	}

	users := admin.Group("/users")
	emailActionLimit := ratelimit.MiddlewareForPolicy(limiter, ratelimit.UsersEmailActionPolicy())
	passwordActionLimit := ratelimit.MiddlewareForPolicy(limiter, ratelimit.UsersPasswordActionPolicy())
	{
		users.GET("", middleware.RequirePermission(authz.PermissionUsersRead), handler.ListUsers)
		users.GET("/:id", middleware.RequirePermission(authz.PermissionUsersRead), handler.GetUser)
		users.GET("/import/jobs", middleware.RequirePermission(authz.PermissionUsersWrite), handler.ListUserImportJobs)
		users.GET("/import/:jobId", middleware.RequirePermission(authz.PermissionUsersWrite), handler.GetUserImportJob)
		users.GET("/import/:jobId/results.csv", middleware.RequirePermission(authz.PermissionUsersWrite), handler.DownloadUserImportResults)
		users.POST("/import/:jobId/retry", middleware.RequirePermission(authz.PermissionUsersWrite), ratelimit.MiddlewareForPolicy(limiter, ratelimit.PerUserPolicy("users-import-queue", 10)), handler.RetryUserImportJob)
		users.POST("/import/preview", middleware.RequirePermission(authz.PermissionUsersWrite), handler.PreviewUserImport)
		users.POST("/import/jobs", middleware.RequirePermission(authz.PermissionUsersWrite), ratelimit.MiddlewareForPolicy(limiter, ratelimit.PerUserPolicy("users-import-queue", 10)), handler.QueueUserImport)
		users.POST("/import/execute", middleware.RequirePermission(authz.PermissionUsersWrite), ratelimit.MiddlewareForPolicy(limiter, ratelimit.PerUserPolicy("users-import", 120)), handler.ImportUsers)
		users.POST("", middleware.RequirePermission(authz.PermissionUsersWrite), handler.CreateUser)
		users.PUT("/:id", middleware.RequirePermission(authz.PermissionUsersWrite), handler.UpdateUser)
		users.DELETE("/:id", middleware.RequirePermission(authz.PermissionUsersWrite), handler.DeleteUser)
		users.PATCH("/:id/enabled", middleware.RequirePermission(authz.PermissionUsersWrite), handler.SetUserEnabled)
		users.PATCH("/:id/toggle", middleware.RequirePermission(authz.PermissionUsersWrite), handler.SetUserEnabled)
		users.POST("/:id/onboarding-email", middleware.RequirePermission(authz.PermissionUsersWrite), emailActionLimit, handler.SendUserOnboardingEmail)
		users.POST("/:id/verification-email", middleware.RequirePermission(authz.PermissionUsersWrite), emailActionLimit, handler.SendUserVerificationEmail)
		users.POST("/:id/password-reset", middleware.RequirePermission(authz.PermissionUsersWrite), passwordActionLimit, handler.SendUserPasswordResetEmail)
		users.POST("/:id/reset-password", middleware.RequirePermission(authz.PermissionUsersWrite), passwordActionLimit, handler.ResetUserPassword)
		users.GET("/:id/client-roles", middleware.RequirePermission(authz.PermissionUsersRead), handler.GetUserClientRoles)
		users.GET("/:id/clients/:clientID/roles", middleware.RequirePermission(authz.PermissionUsersRead), handler.GetUserClientRolesForClient)
		users.POST("/:id/clients/:clientID/roles", middleware.RequirePermission(authz.PermissionUsersRolesWrite), handler.AddUserClientRoles)
		users.DELETE("/:id/clients/:clientID/roles", middleware.RequirePermission(authz.PermissionUsersRolesWrite), handler.RemoveUserClientRoles)
		users.PUT("/:id/client-roles", middleware.RequirePermission(authz.PermissionUsersRolesWrite), handler.UpdateUserClientRoles)
	}
}
