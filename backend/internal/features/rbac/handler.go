package rbac

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/http/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) ListSystems(c *gin.Context) {
	systems, err := h.service.ListSystems(c.Request.Context())
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "LIST_SYSTEMS_FAILED", "failed to list systems")
		return
	}
	response.OK(c, http.StatusOK, systems)
}

func (h *Handler) GetSystem(c *gin.Context) {
	system, err := h.service.GetSystem(c.Request.Context(), c.Param("clientId"))
	if err != nil {
		writeError(c, err, "GET_SYSTEM_FAILED")
		return
	}
	response.OK(c, http.StatusOK, system)
}

func (h *Handler) RegisterSystem(c *gin.Context) {
	var input UpsertSystemInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	input.ActorUserID = c.GetString("user_id")
	input.RegisterOnly = true
	actor, _ := authz.FromGin(c)
	system, err := h.service.UpdateSystemAs(c.Request.Context(), input, actor)
	if err != nil {
		writeError(c, err, "REGISTER_SYSTEM_FAILED")
		return
	}
	response.OK(c, http.StatusCreated, system)
}

func (h *Handler) UpdateSystem(c *gin.Context) {
	var input UpsertSystemInput
	var sent map[string]json.RawMessage
	body, err := io.ReadAll(c.Request.Body)
	if err != nil || json.Unmarshal(body, &input) != nil || json.Unmarshal(body, &sent) != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	// A setting the editor sent empty is cleared; one it left out is kept.
	input.ClearableMetadata = []string{}
	for _, key := range []string{"navigation", "authenticatedLaunchUrl"} {
		if _, ok := sent[key]; ok {
			input.ClearableMetadata = append(input.ClearableMetadata, key)
		}
	}
	input.ClientID = c.Param("clientId")
	input.ActorUserID = c.GetString("user_id")
	actor, _ := authz.FromGin(c)

	system, err := h.service.UpdateSystemAs(c.Request.Context(), input, actor)
	if err != nil {
		writeError(c, err, "UPDATE_SYSTEM_FAILED")
		return
	}
	response.OK(c, http.StatusOK, system)
}

func (h *Handler) TransitionSystem(c *gin.Context) {
	var input LifecycleTransitionInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "status and reason are required")
		return
	}
	actor, _ := authz.FromGin(c)
	system, err := h.service.TransitionSystem(c.Request.Context(), c.Param("clientId"), input, actor)
	if err != nil {
		writeError(c, err, "LIFECYCLE_TRANSITION_FAILED")
		return
	}
	response.OK(c, http.StatusOK, system)
}

// GetKeycloakAccessRoles reports which of the application's access roles are
// missing from its Keycloak client.
func (h *Handler) GetKeycloakAccessRoles(c *gin.Context) {
	status, err := h.service.GetKeycloakAccessRoles(c.Request.Context(), c.Param("clientId"))
	if err != nil {
		writeError(c, err, "KEYCLOAK_ROLES_FAILED")
		return
	}
	response.OK(c, http.StatusOK, status)
}

// CreateKeycloakAccessRoles creates the missing access roles in the
// application's Keycloak client.
func (h *Handler) CreateKeycloakAccessRoles(c *gin.Context) {
	status, err := h.service.CreateKeycloakAccessRoles(c.Request.Context(), c.Param("clientId"), c.GetString("user_id"))
	if err != nil {
		writeError(c, err, "KEYCLOAK_ROLES_FAILED")
		return
	}
	response.OK(c, http.StatusOK, status)
}

func (h *Handler) DeleteSystem(c *gin.Context) {
	var input DeleteSystemInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "confirmClientId and reason are required")
		return
	}
	actor, _ := authz.FromGin(c)
	result, err := h.service.DeleteSystem(c.Request.Context(), c.Param("clientId"), input, actor)
	if err != nil {
		writeError(c, err, "DELETE_SYSTEM_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) ListPermissions(c *gin.Context) {
	permissions, err := h.service.ListPermissions(c.Request.Context())
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "LIST_PERMISSIONS_FAILED", "failed to list permissions")
		return
	}
	response.OK(c, http.StatusOK, permissions)
}

func (h *Handler) ListSystemRoles(c *gin.Context) {
	roles, err := h.service.ListSystemRoles(c.Request.Context(), c.Param("clientId"))
	if err != nil {
		writeError(c, err, "LIST_SYSTEM_ROLES_FAILED")
		return
	}
	response.OK(c, http.StatusOK, roles)
}

func (h *Handler) CreateSystemRole(c *gin.Context) {
	var input RoleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	role, err := h.service.CreateSystemRole(c.Request.Context(), c.Param("clientId"), input)
	if err != nil {
		writeError(c, err, "CREATE_SYSTEM_ROLE_FAILED")
		return
	}
	response.OK(c, http.StatusCreated, role)
}

func (h *Handler) UpdateSystemRole(c *gin.Context) {
	var input RoleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	role, err := h.service.UpdateSystemRole(c.Request.Context(), c.Param("roleId"), input)
	if err != nil {
		writeError(c, err, "UPDATE_SYSTEM_ROLE_FAILED")
		return
	}
	response.OK(c, http.StatusOK, role)
}

func (h *Handler) DeleteSystemRole(c *gin.Context) {
	if err := h.service.DeleteSystemRole(c.Request.Context(), c.Param("roleId")); err != nil {
		writeError(c, err, "DELETE_SYSTEM_ROLE_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Deleted: true})
}

func (h *Handler) AssignSystemRolePermission(c *gin.Context) {
	var input PermissionInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	if err := h.service.AssignSystemRolePermission(c.Request.Context(), c.Param("roleId"), input.PermissionKey); err != nil {
		writeError(c, err, "ASSIGN_PERMISSION_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Assigned: true})
}

func (h *Handler) ChangeSystemRolePermissions(c *gin.Context) {
	var input RolePermissionChanges
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	role, err := h.service.ChangeSystemRolePermissions(c.Request.Context(), c.Param("roleId"), input)
	if err != nil {
		writeError(c, err, "CHANGE_PERMISSIONS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, role)
}

func (h *Handler) RemoveSystemRolePermission(c *gin.Context) {
	if err := h.service.RemoveSystemRolePermission(c.Request.Context(), c.Param("roleId"), c.Param("permissionKey")); err != nil {
		writeError(c, err, "REMOVE_PERMISSION_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Removed: true})
}

func (h *Handler) ListRealmRolePermissions(c *gin.Context) {
	groups, err := h.service.ListRealmRolePermissions(c.Request.Context())
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "LIST_REALM_ROLES_FAILED", "failed to list realm role permissions")
		return
	}
	response.OK(c, http.StatusOK, groups)
}

func (h *Handler) ListGroups(c *gin.Context) {
	groups, err := h.service.ListGroups(c.Request.Context())
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "LIST_GROUPS_FAILED", "failed to list groups")
		return
	}
	response.OK(c, http.StatusOK, groups)
}

func (h *Handler) GetGroup(c *gin.Context) {
	group, err := h.service.GetGroup(c.Request.Context(), c.Param("groupId"))
	if err != nil {
		writeError(c, err, "GET_GROUP_FAILED")
		return
	}
	response.OK(c, http.StatusOK, group)
}

func (h *Handler) UpsertGroup(c *gin.Context) {
	var input GroupInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	group, err := h.service.UpsertGroup(c.Request.Context(), input)
	if err != nil {
		writeError(c, err, "UPSERT_GROUP_FAILED")
		return
	}
	response.OK(c, http.StatusOK, group)
}

func (h *Handler) ListGroupMembers(c *gin.Context) {
	members, err := h.service.ListGroupMembers(c.Request.Context(), c.Param("groupId"))
	if err != nil {
		writeError(c, err, "LIST_GROUP_MEMBERS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, members)
}

func (h *Handler) ReplaceGroupMembers(c *gin.Context) {
	var input GroupMembersInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	if err := h.service.ReplaceGroupMembers(c.Request.Context(), c.Param("groupId"), input.Members); err != nil {
		writeError(c, err, "REPLACE_GROUP_MEMBERS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Added: true})
}

func (h *Handler) AddGroupMember(c *gin.Context) {
	var input GroupMemberInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	actorID, _ := uuid.Parse(c.GetString("user_id"))
	result, err := h.service.AddGroupMember(c.Request.Context(), c.Param("groupId"), input.UserID, actorID)
	if err != nil {
		writeError(c, err, "ADD_GROUP_MEMBER_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) RemoveGroupMember(c *gin.Context) {
	actorID, _ := uuid.Parse(c.GetString("user_id"))
	result, err := h.service.RemoveGroupMember(c.Request.Context(), c.Param("groupId"), c.Param("userId"), actorID)
	if err != nil {
		writeError(c, err, "REMOVE_GROUP_MEMBER_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) SyncGroupMembers(c *gin.Context) {
	result, err := h.service.SyncGroupMembers(c.Request.Context(), c.Param("groupId"))
	if err != nil {
		writeError(c, err, "SYNC_GROUP_MEMBERS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) AssignGroupPermission(c *gin.Context) {
	var input PermissionInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	if err := h.service.AssignGroupPermission(c.Request.Context(), c.Param("groupId"), input.PermissionKey); err != nil {
		writeError(c, err, "ASSIGN_GROUP_PERMISSION_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Assigned: true})
}

func (h *Handler) RemoveGroupPermission(c *gin.Context) {
	if err := h.service.RemoveGroupPermission(c.Request.Context(), c.Param("groupId"), c.Param("permissionKey")); err != nil {
		writeError(c, err, "REMOVE_GROUP_PERMISSION_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Removed: true})
}

func (h *Handler) AssignGroupRealmRole(c *gin.Context) {
	var input GroupRealmRoleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	if err := h.service.AssignGroupRealmRole(c.Request.Context(), c.Param("groupId"), input.RealmRole); err != nil {
		writeError(c, err, "ASSIGN_GROUP_REALM_ROLE_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Assigned: true})
}

func (h *Handler) RemoveGroupRealmRole(c *gin.Context) {
	if err := h.service.RemoveGroupRealmRole(c.Request.Context(), c.Param("groupId"), c.Param("realmRole")); err != nil {
		writeError(c, err, "REMOVE_GROUP_REALM_ROLE_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Removed: true})
}

func (h *Handler) AssignGroupSystemRole(c *gin.Context) {
	var input GroupSystemRoleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	if err := h.service.AssignGroupSystemRole(c.Request.Context(), c.Param("groupId"), input); err != nil {
		writeError(c, err, "ASSIGN_GROUP_SYSTEM_ROLE_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Assigned: true})
}

func (h *Handler) RemoveGroupSystemRole(c *gin.Context) {
	if err := h.service.RemoveGroupSystemRole(c.Request.Context(), c.Param("groupId"), c.Param("clientId"), c.Param("roleName")); err != nil {
		writeError(c, err, "REMOVE_GROUP_SYSTEM_ROLE_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Removed: true})
}

func (h *Handler) AssignRealmRolePermission(c *gin.Context) {
	var input PermissionInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	if err := h.service.AssignRealmRolePermission(c.Request.Context(), c.Param("realmRole"), input.PermissionKey); err != nil {
		writeError(c, err, "ASSIGN_REALM_PERMISSION_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Assigned: true})
}

func (h *Handler) RemoveRealmRolePermission(c *gin.Context) {
	if err := h.service.RemoveRealmRolePermission(c.Request.Context(), c.Param("realmRole"), c.Param("permissionKey")); err != nil {
		writeError(c, err, "REMOVE_REALM_PERMISSION_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Removed: true})
}

func (h *Handler) AddSystemAccessRole(c *gin.Context) {
	var input AccessRoleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	if err := h.service.AddSystemAccessRole(c.Request.Context(), c.Param("clientId"), input.RoleName); err != nil {
		writeError(c, err, "ADD_ACCESS_ROLE_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Added: true})
}

func (h *Handler) RemoveSystemAccessRole(c *gin.Context) {
	force := c.Query("force") == "true"
	if err := h.service.RemoveSystemAccessRole(c.Request.Context(), c.Param("clientId"), c.Param("roleName"), force); err != nil {
		writeError(c, err, "REMOVE_ACCESS_ROLE_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Removed: true})
}

func (h *Handler) GetDrift(c *gin.Context) {
	report, err := h.service.DriftFromDefaultRealmExport(c.Request.Context())
	if err != nil {
		writeError(c, err, "DRIFT_FAILED")
		return
	}
	response.OK(c, http.StatusOK, report)
}

func (h *Handler) DriftFromRealmExport(c *gin.Context) {
	payload, ok := bindRealmExportPayload(c)
	if !ok {
		return
	}
	report, err := h.service.DriftFromRealmExport(c.Request.Context(), payload)
	if err != nil {
		writeError(c, err, "DRIFT_REALM_EXPORT_FAILED")
		return
	}
	response.OK(c, http.StatusOK, report)
}

func (h *Handler) PreviewSync(c *gin.Context) {
	payload, ok := bindRealmExportPayload(c)
	if !ok {
		return
	}
	preview, _, err := h.service.PreviewRealmExportSync(c.Request.Context(), payload)
	if err != nil {
		writeError(c, err, "SYNC_PREVIEW_FAILED")
		return
	}
	response.OK(c, http.StatusOK, preview)
}

func (h *Handler) ApplySync(c *gin.Context) {
	payload, ok := bindRealmExportPayload(c)
	if !ok {
		return
	}
	result, err := h.service.ApplyRealmExportSync(c.Request.Context(), payload)
	if err != nil {
		writeError(c, err, "SYNC_APPLY_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) GetEffectiveAccess(c *gin.Context) {
	result, err := h.service.GetEffectiveAccess(
		c.Request.Context(),
		c.Param("userId"),
		c.Query("username"),
		c.Query("email"),
	)
	if err != nil {
		writeError(c, err, "EFFECTIVE_ACCESS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) ListAssignableUserAccess(c *gin.Context) {
	result, err := h.service.ListAssignableUserAccess(c.Request.Context())
	if err != nil {
		writeError(c, err, "ASSIGNABLE_USER_ACCESS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) ListUserApplications(c *gin.Context) {
	result, err := h.service.ListUserApplications(c.Request.Context())
	if errors.Is(err, ErrApplicationsUnavailable) {
		response.Fail(c, http.StatusServiceUnavailable, "APPLICATIONS_UNAVAILABLE", err.Error())
		return
	}
	if err != nil {
		writeError(c, err, "USER_APPLICATIONS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) GetUserAccessProfile(c *gin.Context) {
	result, err := h.service.GetUserAccessProfile(c.Request.Context(), c.Param("userId"))
	if err != nil {
		writeError(c, err, "USER_ACCESS_PROFILE_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) UpdateUserAccess(c *gin.Context) {
	var input UpdateUserAccessRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}

	actorID, _ := uuid.Parse(c.GetString("user_id"))
	result, err := h.service.UpdateUserAccess(c.Request.Context(), c.Param("userId"), input, actorID)
	if err != nil {
		writeError(c, err, "UPDATE_USER_ACCESS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) UpdatePermissionMetadata(c *gin.Context) {
	var input PermissionMetadataInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	permission, err := h.service.UpdatePermissionMetadata(c.Request.Context(), c.Param("permissionKey"), input)
	if err != nil {
		writeError(c, err, "UPDATE_PERMISSION_FAILED")
		return
	}
	response.OK(c, http.StatusOK, permission)
}

func (h *Handler) GetRoleUsage(c *gin.Context) {
	usage, err := h.service.GetRoleUsage(c.Request.Context(), c.Param("roleId"))
	if err != nil {
		writeError(c, err, "ROLE_USAGE_FAILED")
		return
	}
	response.OK(c, http.StatusOK, usage)
}

func (h *Handler) GetRealmRoleUsage(c *gin.Context) {
	usage, err := h.service.GetRealmRoleUsage(c.Request.Context(), c.Param("realmRole"))
	if err != nil {
		writeError(c, err, "REALM_ROLE_USAGE_FAILED")
		return
	}
	response.OK(c, http.StatusOK, usage)
}

func (h *Handler) PreviewChange(c *gin.Context) {
	var input ChangePreviewRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	preview, err := h.service.PreviewChange(c.Request.Context(), input)
	if err != nil {
		writeError(c, err, "CHANGE_PREVIEW_FAILED")
		return
	}
	response.OK(c, http.StatusOK, preview)
}

func (h *Handler) ExportSeed(c *gin.Context) {
	seed, err := h.service.ExportSeed(c.Request.Context())
	if err != nil {
		writeError(c, err, "EXPORT_RBAC_FAILED")
		return
	}
	response.OK(c, http.StatusOK, seed)
}

func (h *Handler) PreviewImport(c *gin.Context) {
	var input ImportPreviewRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	preview, _, err := h.service.PreviewImport(c.Request.Context(), input)
	if err != nil {
		writeError(c, err, "IMPORT_PREVIEW_FAILED")
		return
	}
	response.OK(c, http.StatusOK, preview)
}

func (h *Handler) ApplyImport(c *gin.Context) {
	var input ImportPreviewRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	result, err := h.service.ApplyImport(c.Request.Context(), input)
	if err != nil {
		writeError(c, err, "IMPORT_APPLY_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) ListAuditEvents(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	events, err := h.service.ListAuditEvents(c.Request.Context(), AuditFilter{
		ActorUserID:    c.Query("actor"),
		SystemClientID: c.Query("systemClientId"),
		RoleName:       c.Query("roleName"),
		PermissionKey:  c.Query("permissionKey"),
		Action:         c.Query("action"),
		From:           c.Query("from"),
		To:             c.Query("to"),
		Limit:          limit,
	})
	if err != nil {
		writeError(c, err, "LIST_RBAC_AUDIT_FAILED")
		return
	}
	response.OK(c, http.StatusOK, events)
}

func (h *Handler) ListRoleTemplates(c *gin.Context) {
	response.OK(c, http.StatusOK, h.service.RoleTemplates())
}

func (h *Handler) CreateRoleFromTemplate(c *gin.Context) {
	var input RoleFromTemplateInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	role, err := h.service.CreateRoleFromTemplate(c.Request.Context(), c.Param("clientId"), input)
	if err != nil {
		writeError(c, err, "ROLE_TEMPLATE_FAILED")
		return
	}
	response.OK(c, http.StatusCreated, role)
}

func (h *Handler) CopyPermissions(c *gin.Context) {
	var input CopyPermissionsInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	role, err := h.service.CopyPermissions(c.Request.Context(), c.Param("roleId"), input)
	if err != nil {
		writeError(c, err, "COPY_PERMISSIONS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, role)
}

func (h *Handler) BulkAssignPermission(c *gin.Context) {
	var input BulkPermissionInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	if err := h.service.BulkAssignPermission(c.Request.Context(), input); err != nil {
		writeError(c, err, "BULK_ASSIGN_PERMISSION_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Assigned: true})
}

func (h *Handler) BulkRemovePermission(c *gin.Context) {
	var input BulkPermissionInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	if err := h.service.BulkRemovePermission(c.Request.Context(), input); err != nil {
		writeError(c, err, "BULK_REMOVE_PERMISSION_FAILED")
		return
	}
	response.OK(c, http.StatusOK, OperationResultResponse{Removed: true})
}

// requester is the signed-in person; a request body cannot name someone else.
func requester(c *gin.Context) AccessRequester {
	who := AccessRequester{UserID: c.GetString("user_id")}
	if user, ok := c.Get("user"); ok {
		if authUser, ok := user.(*keycloak.AuthUser); ok && authUser != nil {
			who.Username, who.Email = authUser.Username, authUser.Email
			if who.UserID == "" {
				who.UserID = authUser.ID
			}
		}
	}
	return who
}

func (h *Handler) CreateAccessRequest(c *gin.Context) {
	var input AccessRequestInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	request, err := h.service.RequestAccess(c.Request.Context(), requester(c), input)
	if err != nil {
		writeError(c, err, "CREATE_ACCESS_REQUEST_FAILED")
		return
	}
	response.OK(c, http.StatusCreated, request)
}

func (h *Handler) ListMyAccessRequests(c *gin.Context) {
	requests, err := h.service.ListMyAccessRequests(c.Request.Context(), requester(c).UserID)
	if err != nil {
		writeError(c, err, "LIST_ACCESS_REQUESTS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, requests)
}

func (h *Handler) AccessRequestOptions(c *gin.Context) {
	options, err := h.service.AccessRequestOptions(c.Request.Context(), requester(c).UserID)
	if err != nil {
		writeError(c, err, "ACCESS_REQUEST_OPTIONS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, options)
}

func (h *Handler) CancelMyAccessRequest(c *gin.Context) {
	request, err := h.service.CancelMyAccessRequest(c.Request.Context(), requester(c).UserID, c.Param("id"))
	if err != nil {
		writeError(c, err, "CANCEL_ACCESS_REQUEST_FAILED")
		return
	}
	response.OK(c, http.StatusOK, request)
}

func (h *Handler) ListAccessRequests(c *gin.Context) {
	requests, err := h.service.ListAccessRequests(c.Request.Context())
	if err != nil {
		writeError(c, err, "LIST_ACCESS_REQUESTS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, requests)
}

func (h *Handler) DecideAccessRequest(c *gin.Context) {
	var input AccessRequestDecisionInput
	_ = c.ShouldBindJSON(&input)
	actorID, _ := uuid.Parse(c.GetString("user_id"))
	request, err := h.service.DecideAccessRequest(c.Request.Context(), c.Param("id"), normalizeDecision(c.Param("decision")), input, actorID)
	if err != nil {
		writeError(c, err, "DECIDE_ACCESS_REQUEST_FAILED")
		return
	}
	response.OK(c, http.StatusOK, request)
}

func (h *Handler) CreateChangeRequest(c *gin.Context) {
	var input ChangeRequestInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	request, err := h.service.CreateChangeRequest(c.Request.Context(), input)
	if err != nil {
		writeError(c, err, "CREATE_CHANGE_REQUEST_FAILED")
		return
	}
	response.OK(c, http.StatusCreated, request)
}

func (h *Handler) ListChangeRequests(c *gin.Context) {
	requests, err := h.service.ListChangeRequests(c.Request.Context())
	if err != nil {
		writeError(c, err, "LIST_CHANGE_REQUESTS_FAILED")
		return
	}
	response.OK(c, http.StatusOK, requests)
}

func (h *Handler) DecideChangeRequest(c *gin.Context) {
	var input AccessRequestDecisionInput
	_ = c.ShouldBindJSON(&input)
	request, err := h.service.DecideChangeRequest(c.Request.Context(), c.Param("id"), normalizeDecision(c.Param("decision")), input)
	if err != nil {
		writeError(c, err, "DECIDE_CHANGE_REQUEST_FAILED")
		return
	}
	response.OK(c, http.StatusOK, request)
}

func (h *Handler) Simulate(c *gin.Context) {
	var input SimulationRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return
	}
	result, err := h.service.Simulate(c.Request.Context(), input)
	if err != nil {
		writeError(c, err, "SIMULATE_RBAC_FAILED")
		return
	}
	response.OK(c, http.StatusOK, result)
}

func normalizeDecision(decision string) string {
	switch decision {
	case "approve":
		return "approved"
	case "reject":
		return "rejected"
	case "cancel":
		return "cancelled"
	case "apply":
		return "applied"
	default:
		return decision
	}
}

func bindRealmExportPayload(c *gin.Context) ([]byte, bool) {
	var input SyncPreviewRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid payload")
		return nil, false
	}
	if len(input.RealmExport) == 0 {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "realmExport is required")
		return nil, false
	}

	payload := input.RealmExport
	if !json.Valid(payload) {
		response.Fail(c, http.StatusBadRequest, "INVALID_PAYLOAD", "realmExport must be a JSON object")
		return nil, false
	}
	return payload, true
}

func writeError(c *gin.Context, err error, code string) {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Constraint == "ihp_service_only_system_role" {
		err = ErrServiceOnlyRole
	}
	switch {
	case errors.Is(err, ErrApplicationExists):
		response.Fail(c, http.StatusConflict, "APPLICATION_EXISTS", "application is already registered")
	case errors.Is(err, ErrProtectedApplication):
		response.Fail(c, http.StatusForbidden, "PROTECTED_APPLICATION", "this application is used by the portal itself or by Keycloak and cannot be retired, suspended, switched off or deleted")
	case errors.Is(err, ErrApprovalRequired):
		response.Fail(c, http.StatusForbidden, "APPROVAL_REQUIRED", "changing where a live application opens requires rbac:roles:write")
	case errors.Is(err, ErrKeycloakClientForbidden):
		response.Fail(c, http.StatusForbidden, "KEYCLOAK_CLIENT_FORBIDDEN", "deleting the Keycloak client requires clients:write; delete the system without it")
	case isDuplicateRole(err):
		response.Fail(c, http.StatusConflict, "ROLE_EXISTS", "a role with this name already exists for the application")
	case errors.Is(err, ErrLifecycleForbidden):
		response.Fail(c, http.StatusForbidden, "LIFECYCLE_FORBIDDEN", "application lifecycle permission required")
	case errors.Is(err, ErrSystemNotRetired):
		response.Fail(c, http.StatusConflict, "SYSTEM_NOT_RETIRED", "retire the system before deleting it")
	case errors.Is(err, ErrSystemHasIdentitySync):
		response.Fail(c, http.StatusConflict, "SYSTEM_HAS_IDENTITY_SYNC", "remove the system's identity sync before deleting it")
	case errors.Is(err, ErrKeycloakUnavailable):
		response.Fail(c, http.StatusBadGateway, "KEYCLOAK_UNAVAILABLE", "Keycloak could not be reached to check or create the application's client roles; try again")
	case errors.Is(err, ErrLifecycleConflict):
		response.Fail(c, http.StatusConflict, "LIFECYCLE_CONFLICT", "invalid application lifecycle transition; reload the application")
	case errors.Is(err, ErrAccessRequestDecided):
		response.Fail(c, http.StatusConflict, "ACCESS_REQUEST_DECIDED", "this access request has already been decided; reload to see its status")
	case errors.Is(err, ErrAccessRequestPending):
		response.Fail(c, http.StatusConflict, "ACCESS_REQUEST_PENDING", "you already asked for this role; the request is waiting for review")
	case errors.Is(err, ErrInvalidInput):
		response.Fail(c, http.StatusBadRequest, "INVALID_INPUT", safeInvalidInputMessage(err))
	case errors.Is(err, ErrPermissionMissing):
		response.Fail(c, http.StatusBadRequest, "UNKNOWN_PERMISSION", "unknown permission")
	case errors.Is(err, ErrLastAccessRole):
		response.Fail(c, http.StatusConflict, "LAST_ACCESS_ROLE", "the application needs at least one working access role: add another before removing, switching off or deleting this one")
	case errors.Is(err, sql.ErrNoRows):
		response.Fail(c, http.StatusNotFound, "NOT_FOUND", "not found")
	default:
		_ = c.Error(err)
		response.Fail(c, http.StatusInternalServerError, code, "request failed")
	}
}

func safeInvalidInputMessage(err error) string {
	message := strings.TrimSpace(err.Error())
	message = strings.TrimPrefix(message, ErrInvalidInput.Error()+":")
	message = strings.TrimSpace(message)
	if message == "" {
		return "invalid input"
	}
	return "invalid input: " + message
}

// isDuplicateRole: a role name already used by the application.
func isDuplicateRole(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Table == "ihp_system_roles"
}
