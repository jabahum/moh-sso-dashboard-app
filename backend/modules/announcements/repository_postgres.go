package announcements

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	db "github.com/mohuganda/moh-sso-dashboard/backend/modules/announcements/internal/postgres"
)

type announcementsRepository struct {
	db db.Store
}

type rawDBStore interface {
	DB() *sql.DB
}

// NewRepository uses a caller-owned PostgreSQL pool. It does not open or close
// infrastructure or apply migrations; callers must provide the Announcements schema.
func NewRepository(pool *sql.DB) (Repository, error) {
	if pool == nil {
		return nil, fmt.Errorf("announcements database is required")
	}
	return &persistenceAdapter{queries: &announcementsRepository{db: db.NewStore(pool)}}, nil
}

type txStore interface {
	ExecTx(ctx context.Context, fn func(db.Querier) error) error
}

func (r *announcementsRepository) execTx(
	ctx context.Context,
	fn func(db.Querier) error,
) error {
	tx, ok := r.db.(txStore)
	if !ok {
		return fmt.Errorf("store does not support transactions")
	}
	return tx.ExecTx(ctx, fn)
}

// ---------------------------------
// Core CRUD
// ---------------------------------

func (r *announcementsRepository) rawDB() (*sql.DB, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("announcement repository database is nil")
	}
	store, ok := r.db.(rawDBStore)
	if !ok || store.DB() == nil {
		return nil, fmt.Errorf("announcement repository store does not expose raw database")
	}
	return store.DB(), nil
}

func (r *announcementsRepository) ListSMSRecipientsForUsers(
	ctx context.Context,
	userIDs []uuid.UUID,
) ([]AnnouncementSMSRecipient, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}

	rawDB, err := r.rawDB()
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(userIDs))
	for _, userID := range userIDs {
		if userID != uuid.Nil {
			ids = append(ids, userID.String())
		}
	}

	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := rawDB.QueryContext(ctx, `
		SELECT user_id, phone_number, phone_verified
		FROM notification_preferences
		WHERE sms_enabled = TRUE
		  AND phone_number IS NOT NULL
		  AND trim(phone_number) <> ''
		  AND user_id = ANY($1)
		ORDER BY updated_at DESC
	`, pq.Array(ids))
	if err != nil {
		return nil, fmt.Errorf("list announcement sms recipients: %w", err)
	}
	defer rows.Close()

	recipients := make([]AnnouncementSMSRecipient, 0)
	for rows.Next() {
		var userIDRaw string
		var phoneNumber string
		var phoneVerified bool
		if err := rows.Scan(&userIDRaw, &phoneNumber, &phoneVerified); err != nil {
			return nil, err
		}

		userID, err := uuid.Parse(userIDRaw)
		if err != nil {
			continue
		}

		recipients = append(recipients, AnnouncementSMSRecipient{
			ID:            userID,
			PhoneNumber:   phoneNumber,
			PhoneVerified: phoneVerified,
		})
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return recipients, nil
}

func (r *announcementsRepository) SoftDelete(
	ctx context.Context,
	id uuid.UUID,
	deletedBy uuid.UUID,
) error {
	err := r.db.SoftDeleteAnnouncement(ctx, db.SoftDeleteAnnouncementParams{
		ID:        id,
		DeletedBy: uuid.NullUUID{UUID: deletedBy, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("soft delete announcement: %w", err)
	}

	return nil
}

func (r *announcementsRepository) Restore(
	ctx context.Context,
	id uuid.UUID,
	updatedBy uuid.UUID,
) (db.Announcement, error) {
	item, err := r.db.RestoreAnnouncement(ctx, db.RestoreAnnouncementParams{
		ID:        id,
		UpdatedBy: uuid.NullUUID{UUID: updatedBy, Valid: true},
	})
	if err != nil {
		return db.Announcement{}, fmt.Errorf("restore announcement: %w", err)
	}

	return item, nil
}

// ---------------------------------
// Listing / search
// ---------------------------------

func (r *announcementsRepository) CountByStatus(
	ctx context.Context,
	status AnnouncementStatus,
) (int64, error) {
	count, err := r.db.CountAnnouncementsByStatus(ctx, db.AnnouncementStatus(status))
	if err != nil {
		return 0, fmt.Errorf("count announcements by status: %w", err)
	}

	return count, nil
}

func (r *announcementsRepository) CountSearchAdmin(
	ctx context.Context,
	search string,
) (int64, error) {

	searchText := sql.NullString{
		String: search,
		Valid:  true,
	}

	count, err := r.db.CountSearchAnnouncementsAdmin(ctx, searchText)
	if err != nil {
		return 0, fmt.Errorf("count search announcements admin: %w", err)
	}

	return count, nil
}

func (r *announcementsRepository) ClaimDueNotifications(
	ctx context.Context,
	limit int32,
	lease time.Duration,
) ([]db.DueAnnouncementNotification, error) {
	items, err := r.db.ClaimDueAnnouncementNotifications(ctx, limit, lease.Seconds())
	if err != nil {
		return nil, fmt.Errorf("claim due announcement notifications: %w", err)
	}
	return items, nil
}

func (r *announcementsRepository) PublishNow(
	ctx context.Context,
	id uuid.UUID,
	publishedBy uuid.UUID,
) (db.Announcement, error) {
	item, err := r.db.PublishAnnouncementNow(ctx, db.PublishAnnouncementNowParams{
		ID:          id,
		PublishedBy: uuid.NullUUID{UUID: publishedBy, Valid: true},
	})
	if err != nil {
		return db.Announcement{}, fmt.Errorf("publish announcement: %w", err)
	}

	return item, nil
}

func (r *announcementsRepository) Archive(
	ctx context.Context,
	id uuid.UUID,
	archivedBy uuid.UUID,
) (db.Announcement, error) {
	item, err := r.db.ArchiveAnnouncement(ctx, db.ArchiveAnnouncementParams{
		ID:         id,
		ArchivedBy: uuid.NullUUID{UUID: archivedBy, Valid: true},
	})
	if err != nil {
		return db.Announcement{}, fmt.Errorf("archive announcement: %w", err)
	}

	return item, nil
}

func (r *announcementsRepository) UnarchiveToDraft(
	ctx context.Context,
	id uuid.UUID,
	updatedBy uuid.UUID,
) (db.Announcement, error) {
	item, err := r.db.UnarchiveAnnouncementToDraft(ctx, db.UnarchiveAnnouncementToDraftParams{
		ID:        id,
		UpdatedBy: uuid.NullUUID{UUID: updatedBy, Valid: true},
	})
	if err != nil {
		return db.Announcement{}, fmt.Errorf("unarchive announcement to draft: %w", err)
	}

	return item, nil
}

func (r *announcementsRepository) SetPinned(
	ctx context.Context,
	id uuid.UUID,
	isPinned bool,
	updatedBy uuid.UUID,
) (db.Announcement, error) {
	item, err := r.db.SetAnnouncementPinned(ctx, db.SetAnnouncementPinnedParams{
		ID:        id,
		IsPinned:  isPinned,
		UpdatedBy: uuid.NullUUID{UUID: updatedBy, Valid: true},
	})
	if err != nil {
		return db.Announcement{}, fmt.Errorf("set announcement pinned state: %w", err)
	}

	return item, nil
}

func (r *announcementsRepository) SetPriority(
	ctx context.Context,
	id uuid.UUID,
	priority int32,
	updatedBy uuid.UUID,
) (db.Announcement, error) {
	item, err := r.db.SetAnnouncementPriority(ctx, db.SetAnnouncementPriorityParams{
		ID:        id,
		Priority:  priority,
		UpdatedBy: uuid.NullUUID{UUID: updatedBy, Valid: true},
	})
	if err != nil {
		return db.Announcement{}, fmt.Errorf("set announcement priority: %w", err)
	}

	return item, nil
}

// ---------------------------------
// Audience mappings
// ---------------------------------

func (r *announcementsRepository) AddClientAudience(
	ctx context.Context,
	announcementID uuid.UUID,
	clientID uuid.UUID,
) error {
	err := r.db.InsertAnnouncementClient(ctx, db.InsertAnnouncementClientParams{
		AnnouncementID: announcementID,
		ClientID:       clientID,
	})
	if err != nil {
		return fmt.Errorf("add client audience: %w", err)
	}

	return nil
}

func (r *announcementsRepository) ReplaceClientAudience(
	ctx context.Context,
	announcementID uuid.UUID,
	clientIDs []uuid.UUID,
) error {
	err := r.execTx(ctx, func(q db.Querier) error {
		if err := q.DeleteAnnouncementClients(ctx, announcementID); err != nil {
			return fmt.Errorf("delete existing client audience: %w", err)
		}

		for _, clientID := range clientIDs {
			if err := q.InsertAnnouncementClient(ctx, db.InsertAnnouncementClientParams{
				AnnouncementID: announcementID,
				ClientID:       clientID,
			}); err != nil {
				return fmt.Errorf("insert client audience [%s]: %w", clientID, err)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("replace client audience: %w", err)
	}

	return nil
}

func (r *announcementsRepository) AddRoleAudience(
	ctx context.Context,
	announcementID uuid.UUID,
	roleName string,
) error {
	err := r.db.InsertAnnouncementRole(ctx, db.InsertAnnouncementRoleParams{
		AnnouncementID: announcementID,
		RoleName:       roleName,
	})
	if err != nil {
		return fmt.Errorf("add role audience: %w", err)
	}

	return nil
}

func (r *announcementsRepository) ReplaceRoleAudience(
	ctx context.Context,
	announcementID uuid.UUID,
	roleNames []string,
) error {
	err := r.execTx(ctx, func(q db.Querier) error {
		if err := q.DeleteAnnouncementRoles(ctx, announcementID); err != nil {
			return fmt.Errorf("delete existing role audience: %w", err)
		}

		for _, roleName := range roleNames {
			if err := q.InsertAnnouncementRole(ctx, db.InsertAnnouncementRoleParams{
				AnnouncementID: announcementID,
				RoleName:       roleName,
			}); err != nil {
				return fmt.Errorf("insert role audience [%s]: %w", roleName, err)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("replace role audience: %w", err)
	}

	return nil
}

func (r *announcementsRepository) AddUserAudience(
	ctx context.Context,
	announcementID uuid.UUID,
	userID uuid.UUID,
) error {
	err := r.db.InsertAnnouncementUser(ctx, db.InsertAnnouncementUserParams{
		AnnouncementID: announcementID,
		UserID:         userID,
	})
	if err != nil {
		return fmt.Errorf("add user audience: %w", err)
	}

	return nil
}

func (r *announcementsRepository) ReplaceUserAudience(
	ctx context.Context,
	announcementID uuid.UUID,
	userIDs []uuid.UUID,
) error {
	err := r.execTx(ctx, func(q db.Querier) error {
		if err := q.DeleteAnnouncementUsers(ctx, announcementID); err != nil {
			return fmt.Errorf("delete existing user audience: %w", err)
		}

		for _, userID := range userIDs {
			if err := q.InsertAnnouncementUser(ctx, db.InsertAnnouncementUserParams{
				AnnouncementID: announcementID,
				UserID:         userID,
			}); err != nil {
				return fmt.Errorf("insert user audience [%s]: %w", userID, err)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("replace user audience: %w", err)
	}

	return nil
}

func (r *announcementsRepository) AddGroupAudience(
	ctx context.Context,
	announcementID uuid.UUID,
	groupID uuid.UUID,
) error {
	rawDB, err := r.rawDB()
	if err != nil {
		return err
	}

	_, err = rawDB.ExecContext(
		ctx,
		`INSERT INTO announcement_groups (announcement_id, group_id)
		 VALUES ($1, $2)
		 ON CONFLICT DO NOTHING`,
		announcementID,
		groupID,
	)
	if err != nil {
		return fmt.Errorf("add group audience: %w", err)
	}

	return nil
}

func (r *announcementsRepository) ReplaceGroupAudience(
	ctx context.Context,
	announcementID uuid.UUID,
	groupIDs []uuid.UUID,
) error {
	rawDB, err := r.rawDB()
	if err != nil {
		return err
	}

	tx, err := rawDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin group audience transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM announcement_groups WHERE announcement_id = $1`,
		announcementID,
	); err != nil {
		return fmt.Errorf("delete existing group audience: %w", err)
	}

	for _, groupID := range groupIDs {
		if groupID == uuid.Nil {
			continue
		}

		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO announcement_groups (announcement_id, group_id)
			 VALUES ($1, $2)
			 ON CONFLICT DO NOTHING`,
			announcementID,
			groupID,
		); err != nil {
			return fmt.Errorf("insert group audience [%s]: %w", groupID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit group audience transaction: %w", err)
	}

	return nil
}

func (r *announcementsRepository) ListGroupAudience(
	ctx context.Context,
	announcementID uuid.UUID,
) ([]uuid.UUID, error) {
	rawDB, err := r.rawDB()
	if err != nil {
		return nil, err
	}

	rows, err := rawDB.QueryContext(
		ctx,
		`SELECT group_id
		 FROM announcement_groups
		 WHERE announcement_id = $1
		 ORDER BY created_at ASC`,
		announcementID,
	)
	if err != nil {
		return nil, fmt.Errorf("list group audience: %w", err)
	}
	defer rows.Close()

	items := make([]uuid.UUID, 0)
	for rows.Next() {
		var groupID uuid.UUID
		if err := rows.Scan(&groupID); err != nil {
			return nil, fmt.Errorf("scan group audience: %w", err)
		}
		items = append(items, groupID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate group audience: %w", err)
	}

	return items, nil
}

func (r *announcementsRepository) ReplaceHealthContextAudience(
	ctx context.Context,
	announcementID uuid.UUID,
	contextIDs []uuid.UUID,
	includeDescendants bool,
) error {
	rawStore, ok := r.db.(rawDBStore)
	if !ok || rawStore.DB() == nil {
		return fmt.Errorf("store does not expose a database connection")
	}
	tx, err := rawStore.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM announcement_health_contexts WHERE announcement_id = $1`,
		announcementID,
	); err != nil {
		return err
	}
	for _, contextID := range contextIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO announcement_health_contexts (
				announcement_id, context_node_id, include_descendants
			) VALUES ($1, $2, $3)
			ON CONFLICT (announcement_id, context_node_id)
			DO UPDATE SET include_descendants = EXCLUDED.include_descendants
		`, announcementID, contextID, includeDescendants); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *announcementsRepository) ListHealthContextAudience(
	ctx context.Context,
	announcementID uuid.UUID,
) ([]AnnouncementHealthContextAudience, error) {
	rawStore, ok := r.db.(rawDBStore)
	if !ok || rawStore.DB() == nil {
		return nil, fmt.Errorf("store does not expose a database connection")
	}
	rows, err := rawStore.DB().QueryContext(ctx, `
		SELECT context_node_id, include_descendants
		FROM announcement_health_contexts
		WHERE announcement_id = $1
		ORDER BY created_at, context_node_id
	`, announcementID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]AnnouncementHealthContextAudience, 0)
	for rows.Next() {
		var item AnnouncementHealthContextAudience
		if err := rows.Scan(&item.ContextNodeID, &item.IncludeDescendants); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r *announcementsRepository) SaveAudienceSnapshot(
	ctx context.Context,
	announcementID uuid.UUID,
	channel string,
	recipientUserIDs []string,
) error {
	rawStore, ok := r.db.(rawDBStore)
	if !ok || rawStore.DB() == nil {
		return fmt.Errorf("store does not expose a database connection")
	}
	payload, err := json.Marshal(recipientUserIDs)
	if err != nil {
		return err
	}
	_, err = rawStore.DB().ExecContext(ctx, `
		INSERT INTO announcement_audience_snapshots (
			announcement_id, channel, recipient_count, recipient_user_ids
		) VALUES ($1, $2, $3, $4)
	`, announcementID, strings.ToUpper(strings.TrimSpace(channel)), len(recipientUserIDs), payload)
	return err
}

// ---------------------------------
// End-user targeting queries
// ---------------------------------

func (r *announcementsRepository) ListPublicAnnouncements(
	ctx context.Context,
	limit int32,
	offset int32,
) ([]db.Announcement, error) {
	return r.db.ListPublicAnnouncements(ctx, db.ListPublicAnnouncementsParams{
		Limit:  limit,
		Offset: offset,
	})
}
