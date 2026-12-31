package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/moh-sso-dashboard/internal/config"
	systemrbac "github.com/moh-sso-dashboard/internal/features/system_rbac"
	kcClientPkg "github.com/moh-sso-dashboard/internal/keycloak"
	logger "github.com/moh-sso-dashboard/internal/log"
)

func runStartupRBACSync(
	ctx context.Context,
	cfg *config.Config,
	db *sql.DB,
	services services,
	adminKC *kcClientPkg.KeyAdminClient,
	appLogger *logger.Logger,
) error {
	if cfg == nil || !cfg.RBACStartupSyncEnabled {
		if appLogger != nil {
			appLogger.Info("RBAC startup sync disabled")
		}
		return nil
	}

	if services.RBAC == nil {
		return nil
	}

	if db == nil {
		return errors.New("primary database is nil; cannot run RBAC startup sync")
	}

	if appLogger != nil {
		appLogger.Info(
			"starting RBAC startup sync",
			"seed", cfg.RBACStartupSeedEnabled,
			"seed_path", cfg.RBACStartupSeedPath,
			"realm_export", cfg.RBACStartupSyncRealmExport,
			"live_keycloak", cfg.RBACStartupSyncLiveKeycloak,
			"push_to_keycloak", cfg.RBACStartupSyncPushToKeycloak,
			"sync_users", cfg.RBACStartupSyncUsers,
		)
	}

	// One replica does the work; the others wait for it rather than repeating
	// thousands of Keycloak calls, and nobody waits longer than the limit.
	ctx, cancel := context.WithTimeout(ctx, startupSyncTimeout)
	defer cancel()
	release, ranElsewhere, err := takeStartupSyncLock(ctx, db)
	if err != nil {
		return fmt.Errorf("RBAC startup sync lock: %w", err)
	}
	defer release()
	if ranElsewhere {
		if appLogger != nil {
			appLogger.Info("RBAC startup sync skipped: another replica has just run it")
		}
		return nil
	}

	ctx = systemrbac.WithStartupDiscovery(ctx)

	// Establish canonical defaults before discovering previously unknown clients.
	var seed systemrbac.SeedFile
	seedLoaded := false
	if cfg.RBACStartupSeedEnabled && db != nil {
		loaded, source, err := loadStartupRBACSeed(cfg.RBACStartupSeedPath)
		if err != nil {
			return err
		}
		seed, seedLoaded = loaded, true
		if err := systemrbac.ApplySeed(ctx, db, seed); err != nil {
			return err
		}
		if appLogger != nil {
			appLogger.Info("RBAC startup seed applied", "source", source)
		}
	}

	if cfg.RBACStartupSyncRealmExport {
		response, err := services.RBAC.ApplyRealmExportFileSync(ctx, cfg.RBACStartupSyncRealmExportPath)
		if err != nil {
			return err
		}
		if appLogger != nil {
			appLogger.Info(
				"RBAC realm export startup sync complete",
				"source", response.Preview.Report.Source,
				"systems_synced", response.SystemsSynced,
				"roles_synced", response.RolesSynced,
				"access_roles_synced", response.AccessRoles,
				"warnings", response.Preview.Report.Warnings,
			)
		}
	}

	if cfg.RBACStartupSyncLiveKeycloak && adminKC != nil {
		response, err := services.RBAC.ApplyLiveKeycloakSync(ctx, adminKC)
		if err != nil {
			return err
		}
		if appLogger != nil {
			appLogger.Info(
				"RBAC live Keycloak startup sync complete",
				"systems_synced", response.SystemsSynced,
				"roles_synced", response.RolesSynced,
				"access_roles_synced", response.AccessRoles,
				"warnings", response.Preview.Report.Warnings,
			)
		}
	}

	if !cfg.CoreOnly() && cfg.RBACStartupSyncUsers && services.Users != nil {
		count, err := services.Users.SyncUsersFromKeycloak(ctx)
		if err != nil {
			return err
		}
		if appLogger != nil {
			appLogger.Info("Keycloak users startup sync complete", "users_synced", count)
		}
	}

	if cfg.RBACStartupSyncPushToKeycloak && adminKC != nil {
		result, err := services.RBAC.PushMissingRBACRolesToKeycloak(ctx, adminKC)
		if err != nil {
			return err
		}
		if appLogger != nil {
			appLogger.Info(
				"RBAC Keycloak push startup sync complete",
				"clients_created", result.ClientsCreated,
				"realm_roles_created", result.RealmRolesCreated,
				"client_roles_created", result.ClientRolesCreated,
				"warnings", result.Warnings,
			)
		}

		// Service clients (for example the identity-sync clients) come from the
		// seed and need the roles the push above created.
		if seedLoaded && len(seed.ServiceClients) > 0 {
			// A failed client doesn't stop the others; log what was done
			// before reporting the failures.
			clients, err := services.RBAC.PushServiceClientsToKeycloak(ctx, adminKC, seed.ServiceClients)
			if appLogger != nil {
				changed := make([]string, 0, len(clients.Changed))
				for _, client := range clients.Changed {
					changed = append(changed, client.ClientID)
				}
				appLogger.Info(
					"RBAC Keycloak service clients startup sync complete",
					"changed", changed,
					"unchanged", clients.Unchanged,
					"warnings", clients.Warnings,
					"failed", clients.Failed,
				)
			}
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func loadStartupRBACSeed(path string) (systemrbac.SeedFile, string, error) {
	path = strings.TrimSpace(path)
	if path != "" {
		seed, err := systemrbac.LoadSeedFile(path)
		if err != nil {
			return systemrbac.SeedFile{}, path, fmt.Errorf("load RBAC startup seed %q: %w", path, err)
		}
		return seed, path, nil
	}

	return systemrbac.DefaultSeed(), "compiled-default", nil
}

// startupSyncTimeout bounds the startup seed and sync, so a slow or
// unreachable Keycloak cannot hold a deploy indefinitely. With
// RBAC_STARTUP_SYNC_FAIL_ON_ERROR=false the server starts anyway.
const startupSyncTimeout = 5 * time.Minute

// startupSyncLockKey is the PostgreSQL advisory lock that lets one replica at a
// time run the startup sync.
const startupSyncLockKey int64 = 0x6d6f6873736f01 // "mohsso" + 1

// takeStartupSyncLock takes the startup-sync lock on its own connection. If
// another replica holds it, it waits until that one finishes and reports
// ranElsewhere, since the sync it just ran covers this replica too. release
// must always be called.
func takeStartupSyncLock(ctx context.Context, db *sql.DB) (release func(), ranElsewhere bool, err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return func() {}, false, err
	}
	release = func() {
		_, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, startupSyncLockKey)
		_ = conn.Close()
	}
	var got bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, startupSyncLockKey).Scan(&got); err != nil {
		_ = conn.Close()
		return func() {}, false, err
	}
	if got {
		return release, false, nil
	}
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, startupSyncLockKey); err != nil {
		_ = conn.Close()
		return func() {}, false, err
	}
	return release, true, nil
}
