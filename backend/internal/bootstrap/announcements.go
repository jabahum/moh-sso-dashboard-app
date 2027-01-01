package bootstrap

// This composition root supplies shared capabilities to the published module.
// It contains no Announcements routes, DTOs, SQL or feature policy.
import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/config"
	emailutil "github.com/moh-sso-dashboard/internal/email"
	"github.com/moh-sso-dashboard/internal/keycloak"
	models "github.com/moh-sso-dashboard/internal/model"
	"github.com/moh-sso-dashboard/internal/modulehttp"
	a "github.com/mohuganda/moh-sso-dashboard/backend/modules/announcements"
)

func buildAnnouncementsModule(deps handlerDependencies) *a.Module {
	if deps.Config.CoreOnly() || !deps.Config.ModuleEnabled(a.ID) {
		return nil
	}
	mapUser := func(user models.User) a.AudienceUser {
		return a.AudienceUser{ID: user.ID, Username: user.Username, Email: user.Email, FirstName: user.FirstName,
			LastName: user.LastName, FullName: user.FullName, Enabled: user.Enabled}
	}
	mapUsers := func(users []models.User) []a.AudienceUser {
		if users == nil {
			return nil
		}
		out := make([]a.AudienceUser, len(users))
		for i, user := range users {
			out[i] = mapUser(user)
		}
		return out
	}
	mapAttachments := func(items []a.Attachment) []models.Attachment {
		if items == nil {
			return nil
		}
		out := make([]models.Attachment, len(items))
		for i, item := range items {
			out[i] = models.Attachment{FileName: item.FileName, ContentType: item.ContentType, Path: item.Path,
				Data: item.Data, DataBase64: item.DataBase64, Inline: item.Inline, ContentID: item.ContentID}
		}
		return out
	}
	users := deps.Repositories.Users
	audience := newAnnouncementAudience(
		func(context.Context) ([]models.User, error) { return users.ListUsers() },
		func(ctx context.Context) (map[string][]keycloak.ClientAccess, error) {
			return deps.AdminKeycloak.UsersWithClientAccess(ctx)
		},
	)
	groups := deps.Repositories.RBAC
	cfg := deps.Config
	settings := announcementSettings(cfg)

	platform := modulePlatform(deps)
	actorClients := newActorClientCache(func(ctx context.Context, id string) ([]keycloak.UserClientRoleAssignment, error) {
		return users.GetUserClientRoles(ctx, id)
	})
	module, err := a.NewModule(a.Dependencies{
		Database: deps.Databases.Primary, Settings: settings,
		Audit: moduleAudit{recorder: deps.Services.Audit}, RequireAdmin: platform.RequireAdmin, AuthorizeAny: platform.AuthorizeAny,
		Limit:     platform.Limit,
		RequestID: platform.RequestID, StreamError: platform.ReportError,
		Actor: func(r *http.Request) (a.Actor, error) {
			verified, valid := modulehttp.RequestAccess(r)
			if !valid {
				return a.Actor{}, a.ErrUnauthorized
			}
			id, err := uuid.Parse(verified.Subject)
			if err != nil || id == uuid.Nil {
				return a.Actor{}, a.ErrUnauthorized
			}
			actor := a.Actor{UserID: id, RealmRoles: verified.RealmRoles}
			for client, roles := range verified.ClientRoles {
				if len(roles) > 0 {
					actor.ClientIDs = append(actor.ClientIDs, client)
				}
			}
			actor.ClientIDs = append(actor.ClientIDs, verified.Systems...)
			// Both identifiers supplied by the shared identity directory remain
			// usable. The lookup is reused for a minute; if the directory is
			// down, the token's clients still apply and only announcements for
			// other client identifiers are left out.
			clientIDs, err := actorClients.clientIDs(r.Context(), verified.Subject)
			if err != nil {
				platform.ReportError(r, fmt.Errorf("announcement reader's client roles unavailable: %w", err))
			}
			actor.ClientIDs = append(actor.ClientIDs, clientIDs...)
			return actor, nil
		},
		Ports: a.ServicePorts{
			Storage: deps.FileStorage, HealthContexts: deps.Services.HealthContexts,
			Users: a.UserDirectoryFuncs{
				List: func(ctx context.Context) ([]a.AudienceUser, error) {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					items, err := audience.Users(ctx)
					return mapUsers(items), err
				},
				Get: func(ctx context.Context, id uuid.UUID) (*a.AudienceUser, error) {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					// A "specific users" audience asks for each person in turn;
					// a recent realm list answers without a Keycloak call each.
					if cached, ok, err := audience.User(ctx, id.String()); err == nil && ok {
						out := mapUser(cached)
						return &out, nil
					}
					item, err := users.GetUserByID(id)
					if errors.Is(err, keycloak.ErrUserNotFound) {
						// Someone deleted from Keycloak is simply no longer in the
						// audience; one stale member must not stop everyone
						// else's email and SMS.
						return nil, nil
					}
					if item == nil {
						return nil, err
					}
					out := mapUser(*item)
					return &out, err
				},
				ForRealmRole: func(ctx context.Context, role string) ([]a.AudienceUser, error) {
					items, err := users.GetUsersByRealmRole(ctx, role)
					return mapUsers(items), err
				},
				ClientRoles: func(ctx context.Context, id string) ([]a.ClientAccess, error) {
					if deps.AdminKeycloak != nil {
						// A "specific clients" audience asks this for every user
						// in the realm; one per-role lookup answers them all.
						held, err := audience.ClientAccess(ctx, id)
						if err != nil {
							return nil, err
						}
						out := make([]a.ClientAccess, len(held))
						for i, item := range held {
							out[i] = a.ClientAccess{ID: item.ID, ClientID: item.ClientID}
						}
						return out, nil
					}
					items, err := users.GetUserClientRoles(ctx, id)
					if items == nil {
						return nil, err
					}
					out := make([]a.ClientAccess, len(items))
					for i, item := range items {
						out[i] = a.ClientAccess{ID: item.Id, ClientID: item.ClientID}
					}
					return out, err
				},
			},
			Groups: a.GroupDirectoryFuncs{
				Validate: func(ctx context.Context, id string) error { _, err := groups.GetGroup(ctx, id); return err },
				Members: func(ctx context.Context, id string) ([]a.AudienceGroupMember, error) {
					items, err := groups.ListGroupMembers(ctx, id)
					if items == nil {
						return nil, err
					}
					out := make([]a.AudienceGroupMember, len(items))
					for i, item := range items {
						out[i] = a.AudienceGroupMember{UserID: item.UserID, Username: item.Username, Email: item.Email}
					}
					return out, err
				},
			},
			Notifications: a.NotificationPublisherFunc(func(ctx context.Context, item a.Notification) error {
				out := models.Notification{ID: item.ID, Type: item.Type, Title: item.Title, Message: item.Message, Severity: item.Severity,
					TargetRole: item.TargetRole, ClientID: item.ClientID, UserID: item.UserID, Metadata: item.Metadata, Read: item.Read, CreatedAt: item.CreatedAt}
				if item.Deliveries != nil {
					out.Deliveries = make([]models.NotificationDeliveryRequest, len(item.Deliveries))
					for i, d := range item.Deliveries {
						out.Deliveries[i] = models.NotificationDeliveryRequest{
							Channel: models.NotificationChannel(d.Channel), Recipient: d.Recipient, TemplateName: d.TemplateName, TemplateData: d.TemplateData,
							Payload: d.Payload, Attachments: mapAttachments(d.Attachments), ScheduledAt: d.ScheduledAt, MaxAttempts: d.MaxAttempts,
						}
					}
				}
				_, err := deps.Services.Notifications.Notify(ctx, out)
				return err
			}),
			// Deleting an announcement withdraws its email and SMS not yet sent.
			NotificationRecall: a.NotificationRecallFunc(func(ctx context.Context, id uuid.UUID) (int, error) {
				if deps.Services.Notifications == nil {
					return 0, nil
				}
				return deps.Services.Notifications.RecallAnnouncementNotifications(ctx, id)
			}),
			EmailAttachments: a.EmailAttachmentNormalizerFunc(func(items []a.Attachment) ([]a.Attachment, error) {
				normalized, err := emailutil.NormalizeAttachments(cfg, mapAttachments(items))
				if normalized == nil {
					return nil, err
				}
				out := make([]a.Attachment, len(normalized))
				for i, item := range normalized {
					out[i] = a.Attachment{FileName: item.FileName, ContentType: item.ContentType, Path: item.Path,
						Data: item.Data, DataBase64: item.DataBase64, Inline: item.Inline, ContentID: item.ContentID}
				}
				return out, err
			}),
		},
	})
	if err != nil {
		panic(err)
	}
	return module
}

// announcementSettings gives the announcements module the portal settings it
// reads.
func announcementSettings(cfg *config.Config) *a.Settings {
	settings := &a.Settings{}
	settings.SMS.Enabled, settings.SMS.MaxLength = cfg.SMS.Enabled, cfg.SMS.MaxLength
	settings.SMS.RequireVerifiedPhone = cfg.SMS.RequireVerifiedPhone
	settings.Announcement.MaxAttachments, settings.Announcement.MaxAttachmentBytes = cfg.Announcement.MaxAttachments, cfg.Announcement.MaxAttachmentBytes
	settings.Announcement.AllowedAttachmentTypes = cfg.Announcement.AllowedAttachmentTypes
	settings.Email.AllowedAttachmentTypes = cfg.Email.AllowedAttachmentTypes
	settings.Notification.PlatformName, settings.Notification.SystemAdminName = cfg.Notification.PlatformName, cfg.Notification.SystemAdminName
	settings.Notification.SystemAdminEmail, settings.Notification.AdminDashboardURL = cfg.Notification.SystemAdminEmail, cfg.Notification.AdminDashboardURL
	settings.StorageProvider, settings.AppBaseURL = cfg.StorageProvider, cfg.AppBaseURL
	settings.FrontendBaseURL, settings.FrontendRedirectURI = cfg.FrontendBaseURL, cfg.FrontendRedirectURI
	return settings
}
