package system_rbac

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/moh-sso-dashboard/internal/authz"
)

func ApplySeed(ctx context.Context, db *sql.DB, seed SeedFile) error {
	if db == nil {
		return fmt.Errorf("database is required")
	}
	if err := ValidateSeed(seed); err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	permissionIDs := map[string]string{}
	for _, permission := range collectPermissions(seed) {
		if permission == "*" {
			continue
		}

		permissionID, err := upsertPermission(ctx, tx, permission)
		if err != nil {
			return err
		}
		permissionIDs[permission] = permissionID
	}

	for _, system := range seed.Systems {
		if IsStartupDiscovery(ctx) {
			var manifestManaged bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ihp_systems WHERE client_id=$1 AND metadata ? 'applicationManifest')`, system.ClientID).Scan(&manifestManaged); err != nil {
				return err
			}
			if manifestManaged {
				// The application's manifest owns the system, its roles and
				// access, so startup leaves them alone. Service-only roles are
				// the exception: a manifest cannot declare them, and the seed's
				// service clients (for example clims-identity-sync) need them.
				if err := addMissingServiceOnlyRoles(ctx, tx, system); err != nil {
					return err
				}
				continue
			}
		}
		existed, err := startupFinds(ctx, tx, `SELECT EXISTS(SELECT 1 FROM ihp_systems WHERE client_id=$1)`, system.ClientID)
		if err != nil {
			return err
		}
		systemID, err := upsertSystem(ctx, tx, system)
		if err != nil {
			return err
		}

		// At startup the seed sets up what is new and leaves what exists as
		// administrators left it: an existing system keeps its access roles,
		// and an existing role its enabled flag and permissions.
		if !existed {
			for _, accessRole := range system.AccessRoles {
				if err := assignSystemAccessRole(ctx, tx, systemID, accessRole); err != nil {
					return err
				}
			}
		}

		for _, role := range system.Roles {
			roleID, created, err := upsertSystemRole(ctx, tx, systemID, role)
			if err != nil {
				return err
			}
			if !created {
				continue
			}

			for _, permission := range role.Permissions {
				if permission == "*" {
					for _, permissionID := range permissionIDs {
						if err := assignSystemRolePermission(ctx, tx, roleID, permissionID); err != nil {
							return err
						}
					}
					continue
				}
				if err := assignSystemRolePermission(ctx, tx, roleID, permissionIDs[permission]); err != nil {
					return err
				}
			}
		}
	}

	for _, role := range seed.RealmRoles {
		realmRole := strings.ToLower(strings.TrimSpace(role.Name))
		firstTime, err := markRealmRoleSeeded(ctx, tx, realmRole)
		if err != nil {
			return err
		}
		if !firstTime && IsStartupDiscovery(ctx) {
			continue // set up before: its grants are the administrators' now
		}
		for _, permission := range role.Permissions {
			if permission == "*" {
				for _, permissionID := range permissionIDs {
					if err := assignRealmRolePermission(ctx, tx, realmRole, permissionID); err != nil {
						return err
					}
				}
				continue
			}
			if err := assignRealmRolePermission(ctx, tx, realmRole, permissionIDs[permission]); err != nil {
				return err
			}
		}
		for clientID, systemRoles := range role.SystemRoles {
			for _, systemRole := range systemRoles {
				if err := assignRealmRoleSystemRole(ctx, tx, realmRole, clientID, systemRole); err != nil {
					return err
				}
			}
		}
	}

	if err := applySeedGroups(ctx, tx, seed, permissionIDs); err != nil {
		return err
	}
	if err := applySeedHealthContexts(ctx, tx, seed); err != nil {
		return err
	}

	return tx.Commit()
}

func applySeedHealthContexts(ctx context.Context, tx *sql.Tx, seed SeedFile) error {
	pending := append([]SeedHealthContext(nil), seed.HealthContexts...)
	contextIDs := make(map[string]string, len(pending))

	for len(pending) > 0 {
		next := make([]SeedHealthContext, 0)
		progressed := false
		for _, item := range pending {
			code := strings.ToUpper(strings.TrimSpace(item.Code))
			parentCode := strings.ToUpper(strings.TrimSpace(item.ParentCode))
			var parentID any
			if parentCode != "" {
				value, ok := contextIDs[parentCode]
				if !ok {
					next = append(next, item)
					continue
				}
				parentID = value
			}
			enabled := true
			if item.Enabled != nil {
				enabled = *item.Enabled
			}
			metadataValue := item.Metadata
			if metadataValue == nil {
				metadataValue = map[string]any{}
			}
			metadata, err := json.Marshal(metadataValue)
			if err != nil {
				return fmt.Errorf("marshal health context %q metadata: %w", code, err)
			}
			var id string
			existed, err := startupFinds(ctx, tx, `SELECT EXISTS(SELECT 1 FROM health_context_nodes WHERE code=$1)`, code)
			if err != nil {
				return err
			}
			if existed {
				// At startup an existing context keeps its name and enabled flag.
				if err := tx.QueryRowContext(ctx, `SELECT id::text FROM health_context_nodes WHERE code=$1`, code).Scan(&id); err != nil {
					return err
				}
				contextIDs[code] = id
				progressed = true
				continue
			}
			err = tx.QueryRowContext(ctx, `
				INSERT INTO health_context_nodes (
					code, name, context_type, parent_id, source, metadata, enabled
				) VALUES ($1, $2, $3, $4::uuid, $5, $6, $7)
				ON CONFLICT (code) DO UPDATE SET
					name = EXCLUDED.name,
					context_type = EXCLUDED.context_type,
					source = EXCLUDED.source,
					metadata = EXCLUDED.metadata,
					enabled = EXCLUDED.enabled,
					version = CASE
						WHEN (
							health_context_nodes.name,
							health_context_nodes.context_type,
							health_context_nodes.source,
							health_context_nodes.metadata,
							health_context_nodes.enabled
						) IS DISTINCT FROM (
							EXCLUDED.name,
							EXCLUDED.context_type,
							EXCLUDED.source,
							EXCLUDED.metadata,
							EXCLUDED.enabled
						)
						THEN health_context_nodes.version + 1
						ELSE health_context_nodes.version
					END,
					updated_at = CASE
						WHEN (
							health_context_nodes.name,
							health_context_nodes.context_type,
							health_context_nodes.source,
							health_context_nodes.metadata,
							health_context_nodes.enabled
						) IS DISTINCT FROM (
							EXCLUDED.name,
							EXCLUDED.context_type,
							EXCLUDED.source,
							EXCLUDED.metadata,
							EXCLUDED.enabled
						)
						THEN now()
						ELSE health_context_nodes.updated_at
					END
				RETURNING id::text
			`, code, strings.TrimSpace(item.Name), strings.ToUpper(strings.TrimSpace(item.Type)),
				parentID, defaultSeedValue(item.Source, "SEED"), metadata, enabled).Scan(&id)
			if err != nil {
				return fmt.Errorf("seed health context %q: %w", code, err)
			}
			contextIDs[code] = id
			progressed = true
		}
		if !progressed {
			return fmt.Errorf("health context seed contains unresolved parent references")
		}
		pending = next
	}

	for _, mapping := range seed.GroupContextMappings {
		contextID := contextIDs[strings.ToUpper(strings.TrimSpace(mapping.ContextCode))]
		mapped, err := startupFinds(ctx, tx, `
			SELECT EXISTS(
				SELECT 1 FROM group_health_context_assignments a
				JOIN ihp_rbac_groups g ON g.id = a.group_id
				WHERE g.path = $1 AND a.context_node_id = $2::uuid)`,
			strings.TrimSpace(mapping.GroupPath), contextID)
		if err != nil {
			return err
		}
		if mapped {
			continue // at startup an existing mapping keeps its scope
		}
		result, err := tx.ExecContext(ctx, `
			INSERT INTO group_health_context_assignments (
				group_id, context_node_id, scope_mode, source
			)
			SELECT id, $2::uuid, $3, 'SEED'
			FROM ihp_rbac_groups
			WHERE path = $1
			ON CONFLICT (group_id, context_node_id) DO UPDATE SET
				scope_mode = EXCLUDED.scope_mode,
				source = EXCLUDED.source,
				updated_at = now()
		`, strings.TrimSpace(mapping.GroupPath), contextID,
			strings.ToUpper(strings.TrimSpace(mapping.ScopeMode)))
		if err != nil {
			return fmt.Errorf("seed group context mapping %q: %w", mapping.GroupPath, err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return fmt.Errorf("seed group context mapping references unknown group %q", mapping.GroupPath)
		}
	}
	return nil
}

func defaultSeedValue(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func collectPermissions(seed SeedFile) []string {
	seen := map[string]bool{}
	values := make([]string, 0)

	add := func(permission string) {
		permission = strings.TrimSpace(permission)
		if permission == "" || seen[permission] {
			return
		}
		seen[permission] = true
		values = append(values, permission)
	}
	addAll := func() {
		for _, permission := range authz.AllPermissions {
			add(string(permission))
		}
	}

	for _, system := range seed.Systems {
		for _, role := range system.Roles {
			for _, permission := range role.Permissions {
				if permission == "*" {
					addAll()
					continue
				}
				add(permission)
			}
		}
	}
	for _, role := range seed.RealmRoles {
		for _, permission := range role.Permissions {
			if permission == "*" {
				addAll()
				continue
			}
			add(permission)
		}
	}
	for _, group := range FlattenGroups(seed.Groups) {
		for _, permission := range group.Permissions {
			if permission == "*" {
				addAll()
				continue
			}
			add(permission)
		}
	}

	return values
}

func upsertPermission(ctx context.Context, tx *sql.Tx, permission string) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `
		INSERT INTO ihp_permissions (permission_key)
		VALUES ($1)
		ON CONFLICT (permission_key) DO UPDATE SET updated_at = now()
		RETURNING id::text
	`, permission).Scan(&id)

	return id, err
}

func upsertSystem(ctx context.Context, tx *sql.Tx, system SeedSystem) (string, error) {
	system = NormalizeSystemBehavior(system)
	enabled := true
	if system.Enabled != nil {
		enabled = *system.Enabled
	}

	metadata, err := SystemMetadata(system.Navigation, system.AuthenticatedLaunchURL, system.RailPlacement)
	if err != nil {
		return "", err
	}

	var id string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO ihp_systems (
			client_id, display_name, description, icon, launch_url, category, owner_team, owner_name,
			owner_email, support_url, documentation_url, environment, criticality,
			system_type, display_in_launcher, display_in_sidenav, launch_mode, lifecycle_status, enabled, sort_order, metadata, integration_type
		) VALUES (
			$1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''),
			NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''), NULLIF($11, ''), NULLIF($12, ''),
			NULLIF($13, ''), $14, $15, $16, $17, CASE WHEN $18 THEN 'active' ELSE 'registered' END, $18, $19, $20, CASE WHEN $14 = 'platform' THEN 'hosted_module' ELSE 'external' END
		)
		ON CONFLICT (client_id) DO UPDATE SET
			display_name = EXCLUDED.display_name,
			description = EXCLUDED.description,
			icon = EXCLUDED.icon,
			launch_url = EXCLUDED.launch_url,
			category = EXCLUDED.category,
			owner_team = EXCLUDED.owner_team,
			owner_name = EXCLUDED.owner_name,
			owner_email = EXCLUDED.owner_email,
			support_url = EXCLUDED.support_url,
			documentation_url = EXCLUDED.documentation_url,
			environment = EXCLUDED.environment,
			criticality = EXCLUDED.criticality,
			system_type = EXCLUDED.system_type,
			display_in_launcher = EXCLUDED.display_in_launcher,
			display_in_sidenav = EXCLUDED.display_in_sidenav,
			launch_mode = EXCLUDED.launch_mode,
			enabled = $18,
			sort_order = EXCLUDED.sort_order,
			metadata = `+MetadataMergeSQL+`,
			updated_at = now()
        WHERE NOT $21::boolean
		RETURNING id::text
	`, system.ClientID, system.DisplayName, system.Description, system.Icon, system.LaunchURL, system.Category, system.OwnerTeam, system.OwnerName, system.OwnerEmail, system.SupportURL, system.DocumentationURL, system.Environment, system.Criticality, system.SystemType, *system.DisplayInLauncher, *system.DisplayInSideNav, system.LaunchMode, enabled, system.SortOrder, metadata, IsStartupDiscovery(ctx)).Scan(&id)

	if errors.Is(err, sql.ErrNoRows) && IsStartupDiscovery(ctx) {
		err = tx.QueryRowContext(ctx, `SELECT id::text FROM ihp_systems WHERE client_id=$1`, system.ClientID).Scan(&id)
	}
	return id, err
}

// addMissingServiceOnlyRoles adds the seed's service-only roles that a
// manifest-managed system does not have yet. Existing roles, including one of
// the same name that is not service-only, are left unchanged.
func addMissingServiceOnlyRoles(ctx context.Context, tx *sql.Tx, system SeedSystem) error {
	for _, role := range system.Roles {
		if !role.ServiceOnly {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ihp_system_roles (system_id, role_name, display_name, description, enabled, metadata, service_only)
			SELECT id, $2, NULLIF($3, ''), NULLIF($4, ''), TRUE, '{}'::jsonb, TRUE
			FROM ihp_systems WHERE client_id = $1
			ON CONFLICT (system_id, role_name) DO NOTHING
		`, system.ClientID, strings.ToLower(strings.TrimSpace(role.Name)), role.DisplayName, role.Description); err != nil {
			return fmt.Errorf("add service-only role %q to %q: %w", role.Name, system.ClientID, err)
		}
	}
	return nil
}

// upsertSystemRole adds the role, or updates it from the seed. At startup an
// existing role is left as it is, except that the seed can still mark it
// service-only. created reports whether the role was added (always true
// outside startup, where the seed's permissions are applied every time).
func upsertSystemRole(ctx context.Context, tx *sql.Tx, systemID string, role SeedRole) (id string, created bool, err error) {
	metadata, err := json.Marshal(map[string]any{})
	if err != nil {
		return "", false, err
	}
	onConflict := `
			display_name = EXCLUDED.display_name,
			description = EXCLUDED.description,
			enabled = EXCLUDED.enabled,
			metadata = EXCLUDED.metadata,
			-- A seed can mark a role service-only but never silently re-expose one to people.
			service_only = ihp_system_roles.service_only OR EXCLUDED.service_only,
			updated_at = now()`
	if IsStartupDiscovery(ctx) {
		onConflict = `
			service_only = ihp_system_roles.service_only OR EXCLUDED.service_only`
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO ihp_system_roles (
			system_id, role_name, display_name, description, enabled, metadata, service_only
		) VALUES ($1::uuid, $2, NULLIF($3, ''), NULLIF($4, ''), TRUE, $5, $6)
		ON CONFLICT (system_id, role_name) DO UPDATE SET`+onConflict+`
		RETURNING id::text, (xmax = 0)
	`, systemID, strings.ToLower(strings.TrimSpace(role.Name)), role.DisplayName, role.Description, metadata, role.ServiceOnly).Scan(&id, &created)
	return id, created || !IsStartupDiscovery(ctx), err
}

// startupFinds runs an EXISTS query at startup; outside startup it reports
// false, so explicit seeding applies everything as before.
func startupFinds(ctx context.Context, tx *sql.Tx, query string, args ...any) (bool, error) {
	if !IsStartupDiscovery(ctx) {
		return false, nil
	}
	var found bool
	err := tx.QueryRowContext(ctx, query, args...).Scan(&found)
	return found, err
}

// markRealmRoleSeeded records that the seed has set up a realm role's grants,
// and reports whether this is the first time.
func markRealmRoleSeeded(ctx context.Context, tx *sql.Tx, realmRole string) (bool, error) {
	result, err := tx.ExecContext(ctx, `
		INSERT INTO ihp_rbac_seeded_realm_roles (realm_role) VALUES ($1)
		ON CONFLICT DO NOTHING
	`, realmRole)
	if err != nil {
		return false, err
	}
	added, err := result.RowsAffected()
	return added > 0, err
}

func assignSystemAccessRole(ctx context.Context, tx *sql.Tx, systemID string, roleName string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO ihp_system_access_roles (system_id, role_name)
		VALUES ($1::uuid, $2)
		ON CONFLICT DO NOTHING
	`, systemID, strings.ToLower(strings.TrimSpace(roleName)))

	return err
}

func assignSystemRolePermission(ctx context.Context, tx *sql.Tx, roleID string, permissionID string) error {
	if permissionID == "" {
		return nil
	}

	_, err := tx.ExecContext(ctx, `
		INSERT INTO ihp_system_role_permissions (system_role_id, permission_id)
		VALUES ($1::uuid, $2::uuid)
		ON CONFLICT DO NOTHING
	`, roleID, permissionID)

	return err
}

func assignRealmRolePermission(ctx context.Context, tx *sql.Tx, realmRole string, permissionID string) error {
	if permissionID == "" {
		return nil
	}

	_, err := tx.ExecContext(ctx, `
		INSERT INTO ihp_realm_role_permissions (realm_role, permission_id)
		VALUES ($1, $2::uuid)
		ON CONFLICT DO NOTHING
	`, realmRole, permissionID)

	return err
}

func assignRealmRoleSystemRole(
	ctx context.Context,
	tx *sql.Tx,
	realmRole string,
	clientID string,
	roleName string,
) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO ihp_realm_role_system_roles (realm_role, system_role_id)
		SELECT $1, sr.id
		FROM ihp_system_roles sr
		JOIN ihp_systems s ON s.id = sr.system_id
		WHERE s.client_id = $2 AND sr.role_name = $3
		ON CONFLICT DO NOTHING
	`, strings.ToLower(strings.TrimSpace(realmRole)), strings.TrimSpace(clientID), strings.ToLower(strings.TrimSpace(roleName)))
	return err
}

func applySeedGroups(ctx context.Context, tx *sql.Tx, seed SeedFile, permissionIDs map[string]string) error {
	groupsByPath := map[string]string{}
	for _, group := range FlattenGroups(seed.Groups) {
		// At startup an existing group keeps its name, grants and members.
		existed, err := startupFinds(ctx, tx, `SELECT EXISTS(SELECT 1 FROM ihp_rbac_groups WHERE path=$1)`,
			NormalizeGroupPath(firstNonEmpty(group.Path, group.Name)))
		if err != nil {
			return err
		}
		if existed {
			continue
		}
		groupID, err := upsertGroup(ctx, tx, group)
		if err != nil {
			return err
		}
		groupPath := NormalizeGroupPath(group.Path)
		groupsByPath[groupPath] = groupID

		if err := replaceGroupAssignments(ctx, tx, groupID); err != nil {
			return err
		}
		for _, roleName := range group.RealmRoles {
			if err := assignGroupRealmRole(ctx, tx, groupID, roleName); err != nil {
				return err
			}
		}
		for clientID, roles := range group.SystemRoles {
			for _, roleName := range roles {
				if err := assignGroupSystemRole(ctx, tx, groupID, clientID, roleName); err != nil {
					return err
				}
			}
		}
		for _, permission := range group.Permissions {
			if permission == "*" {
				for _, permissionID := range permissionIDs {
					if err := assignGroupPermission(ctx, tx, groupID, permissionID); err != nil {
						return err
					}
				}
				continue
			}
			if err := assignGroupPermission(ctx, tx, groupID, permissionIDs[permission]); err != nil {
				return err
			}
		}
	}

	if IsStartupDiscovery(ctx) {
		return nil // Keycloak owns membership; the live sync copies it
	}
	return replaceSeedGroupMembers(ctx, tx, groupsByPath, seed.GroupMemberships)
}

func upsertGroup(ctx context.Context, tx *sql.Tx, group SeedGroup) (string, error) {
	group.Name = strings.TrimSpace(group.Name)
	group.Path = NormalizeGroupPath(firstNonEmpty(group.Path, group.Name))
	metadata, err := json.Marshal(map[string]any{
		"type":       strings.TrimSpace(group.Type),
		"protected":  group.Protected,
		"attributes": group.Attributes,
	})
	if err != nil {
		return "", err
	}

	var id string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO ihp_rbac_groups (
			path, name, display_name, description, enabled, metadata
		) VALUES (
			$1, $2, NULLIF($3, ''), NULLIF($4, ''), TRUE, $5
		)
		ON CONFLICT (path) DO UPDATE SET
			name = EXCLUDED.name,
			display_name = EXCLUDED.display_name,
			description = EXCLUDED.description,
			enabled = EXCLUDED.enabled,
			metadata = EXCLUDED.metadata,
			updated_at = now()
		RETURNING id::text
	`, group.Path, group.Name, group.DisplayName, group.Description, metadata).Scan(&id)

	return id, err
}

func replaceGroupAssignments(ctx context.Context, tx *sql.Tx, groupID string) error {
	for _, statement := range []string{
		`DELETE FROM ihp_rbac_group_realm_roles WHERE group_id = $1::uuid`,
		`DELETE FROM ihp_rbac_group_system_roles WHERE group_id = $1::uuid`,
		`DELETE FROM ihp_rbac_group_permissions WHERE group_id = $1::uuid`,
	} {
		if _, err := tx.ExecContext(ctx, statement, groupID); err != nil {
			return err
		}
	}
	return nil
}

func replaceSeedGroupMembers(ctx context.Context, tx *sql.Tx, groupsByPath map[string]string, memberships []SeedGroupMembership) error {
	for _, groupID := range groupsByPath {
		if _, err := tx.ExecContext(ctx, `DELETE FROM ihp_rbac_group_members WHERE group_id = $1::uuid`, groupID); err != nil {
			return err
		}
	}
	for _, membership := range memberships {
		memberID := firstNonEmpty(membership.UserID, membership.Username, membership.Email)
		if memberID == "" {
			continue
		}
		for _, path := range membership.Groups {
			groupID := groupsByPath[NormalizeGroupPath(path)]
			if groupID == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO ihp_rbac_group_members (group_id, user_id, username, email)
				VALUES ($1::uuid, $2, NULLIF($3, ''), NULLIF($4, ''))
				ON CONFLICT (group_id, user_id) DO UPDATE SET
					username = EXCLUDED.username,
					email = EXCLUDED.email
			`, groupID, memberID, membership.Username, membership.Email); err != nil {
				return err
			}
		}
	}
	return nil
}

func assignGroupPermission(ctx context.Context, tx *sql.Tx, groupID string, permissionID string) error {
	if permissionID == "" {
		return nil
	}

	_, err := tx.ExecContext(ctx, `
		INSERT INTO ihp_rbac_group_permissions (group_id, permission_id)
		VALUES ($1::uuid, $2::uuid)
		ON CONFLICT DO NOTHING
	`, groupID, permissionID)

	return err
}

func assignGroupRealmRole(ctx context.Context, tx *sql.Tx, groupID string, realmRole string) error {
	realmRole = strings.ToLower(strings.TrimSpace(realmRole))
	if realmRole == "" {
		return nil
	}

	_, err := tx.ExecContext(ctx, `
		INSERT INTO ihp_rbac_group_realm_roles (group_id, realm_role)
		VALUES ($1::uuid, $2)
		ON CONFLICT DO NOTHING
	`, groupID, realmRole)

	return err
}

func assignGroupSystemRole(ctx context.Context, tx *sql.Tx, groupID string, clientID string, roleName string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO ihp_rbac_group_system_roles (group_id, system_role_id)
		SELECT $1::uuid, sr.id
		FROM ihp_system_roles sr
		JOIN ihp_systems s ON s.id = sr.system_id
		WHERE s.client_id = $2 AND sr.role_name = $3
		ON CONFLICT DO NOTHING
	`, groupID, strings.TrimSpace(clientID), strings.ToLower(strings.TrimSpace(roleName)))
	return err
}
