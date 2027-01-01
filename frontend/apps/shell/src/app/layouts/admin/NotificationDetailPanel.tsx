import { Button, InlineLoading, InlineNotification, Tag } from "@carbon/react";
import { ArrowLeft, ArrowRight, Checkmark, Renew } from "@carbon/react/icons";
import { useEffect, useRef, useState } from "react";
import {
  apiErrorMessage,
  NOTIFICATION_DELIVERIES_PAGE,
  useGetNotificationQuery,
  useGetNotificationDeliveriesQuery,
  useRetryNotificationDeliveryMutation,
  useMarkNotificationAsReadMutation,
} from "../../api";
import { PERMISSIONS, useAuthorization } from "@moh-sso/auth";
import type { Notification, NotificationDelivery } from "@moh-sso/types";
import { formatDateTime, getSeverityTagType, getSeverityLabel } from "@moh-sso/ui";
import { Link } from "react-router-dom";

import {
  deliveryEmail,
  deliveryOutcome,
  deliveryStatusTagType,
  isRetryable,
  notificationDeliveriesPath,
  outboxEmailPath,
} from "../../notifications/delivery-outcome";

/** In-app deliveries carry who has read the notification (not yet in @moh-sso/types). */
type InAppReads = { read_count?: number; first_read_at?: string };
const inAppReads = (delivery: NotificationDelivery): InAppReads => delivery as InAppReads;
const readByLabel = (count: number) =>
  count === 0 ? "Nobody yet" : count === 1 ? "1 person" : `${count} people`;

function label(value: string): string {
  return value
    .replaceAll("_", " ")
    .toLowerCase()
    .replace(/^./, (first) => first.toUpperCase());
}

export function NotificationDetailPanel({
  notification: initial,
  onBack,
  canRetryDelivery = false,
  showDeliveries = true,
}: {
  notification: Notification;
  onBack: () => void;
  canRetryDelivery?: boolean;
  /** Delivery history and technical details are for people who manage notifications. */
  showDeliveries?: boolean;
}) {
  const { data: notification = initial, isError: detailError } = useGetNotificationQuery(
    initial.id,
  );
  const {
    data: page,
    isLoading,
    isError,
    refetch,
  } = useGetNotificationDeliveriesQuery(
    { notificationId: initial.id, limit: NOTIFICATION_DELIVERIES_PAGE },
    { skip: !showDeliveries },
  );
  const deliveries = page?.items ?? [];
  const totalDeliveries = page?.total ?? 0;
  // The outbox is a separate page that needs email:read.
  const { can } = useAuthorization();
  const canReadEmail = can(PERMISSIONS.emailRead);
  const [retryDelivery] = useRetryNotificationDeliveryMutation();
  const [markRead, { isLoading: marking }] = useMarkNotificationAsReadMutation();
  const [retrying, setRetrying] = useState<string | null>(null);
  const [retryError, setRetryError] = useState<{ id: string; message: string } | null>(null);
  const [error, setError] = useState("");
  const back = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    back.current?.focus();
  }, []);

  return (
    <div className="notification-detail-panel">
      <Button ref={back} kind="ghost" size="sm" renderIcon={ArrowLeft} onClick={onBack}>
        Back to notifications
      </Button>
      {detailError && (
        <InlineNotification
          kind="warning"
          title="Unable to refresh this notification"
          subtitle="Showing the last available details."
          lowContrast
          hideCloseButton
        />
      )}
      {error && (
        <InlineNotification
          kind="error"
          title="Action failed"
          subtitle={error}
          lowContrast
          hideCloseButton
        />
      )}
      <section className="notification-detail-panel__summary" aria-label="Notification summary">
        <div className="notification-detail-panel__title-row">
          <h3>{notification.title}</h3>
          <Tag size="sm" type={getSeverityTagType(notification.severity)}>
            {getSeverityLabel(notification.severity)}
          </Tag>
        </div>
        <p>{notification.message}</p>
        <dl className="notification-detail-panel__meta">
          <div>
            <dt>Status</dt>
            <dd>{notification.read ? "Read" : "Unread"}</dd>
          </div>
          <div>
            <dt>Received</dt>
            <dd>{formatDateTime(notification.created_at)}</dd>
          </div>
        </dl>
        {!notification.read && (
          <Button
            kind="tertiary"
            size="sm"
            renderIcon={Checkmark}
            disabled={marking}
            onClick={async () => {
              setError("");
              try {
                await markRead(notification.id).unwrap();
                back.current?.focus();
              } catch {
                setError("Could not mark this notification as read. Please try again.");
              }
            }}
          >
            {marking ? "Marking read…" : "Mark as read"}
          </Button>
        )}
      </section>
      {showDeliveries && (
        <section aria-labelledby="notification-delivery-heading">
          <div className="notification-detail-panel__section-header">
            <h4 id="notification-delivery-heading">Delivery history</h4>
            <p>Status and attempts for each delivery channel.</p>
          </div>
          {isLoading && <InlineLoading description="Loading delivery history…" />}
          {isError ? (
            <div role="alert" className="notification-detail-panel__empty">
              <p>Unable to load delivery history.</p>
              <Button kind="tertiary" size="sm" onClick={() => void refetch()}>
                Try again
              </Button>
            </div>
          ) : !isLoading && deliveries.length === 0 ? (
            <p className="notification-detail-panel__empty">No delivery records yet.</p>
          ) : (
            <div className="notification-detail-panel__deliveries">
              {totalDeliveries > deliveries.length && (
                <p className="notification-detail-panel__more">
                  Showing the first {deliveries.length} of {totalDeliveries.toLocaleString()}{" "}
                  deliveries.{" "}
                  <Link to={notificationDeliveriesPath(notification.id)}>
                    See them all in Deliveries
                  </Link>
                </p>
              )}
              {deliveries.map((delivery) => (
                <article
                  key={delivery.id}
                  className="notification-detail-panel__delivery"
                  aria-label={`${label(delivery.channel)} delivery`}
                >
                  <div className="notification-detail-panel__delivery-top">
                    <div className="notification-detail-panel__channel">
                      <strong>{label(delivery.channel)}</strong>
                      <span>
                        {delivery.attempts} of {delivery.max_attempts} attempts
                      </span>
                    </div>
                    <Tag size="sm" type={deliveryStatusTagType(deliveryOutcome(delivery))}>
                      {label(deliveryOutcome(delivery))}
                    </Tag>
                  </div>
                  <dl className="notification-detail-panel__meta">
                    <div>
                      <dt>Scheduled</dt>
                      <dd>{formatDateTime(delivery.scheduled_at)}</dd>
                    </div>
                    <div>
                      <dt>Sent</dt>
                      <dd>{formatDateTime(delivery.sent_at)}</dd>
                    </div>
                    <div>
                      <dt>Updated</dt>
                      <dd>{formatDateTime(delivery.updated_at)}</dd>
                    </div>
                    {typeof inAppReads(delivery).read_count === "number" && (
                      <>
                        <div>
                          <dt>Read by</dt>
                          <dd>{readByLabel(inAppReads(delivery).read_count ?? 0)}</dd>
                        </div>
                        {inAppReads(delivery).first_read_at && (
                          <div>
                            <dt>First read</dt>
                            <dd>{formatDateTime(inAppReads(delivery).first_read_at)}</dd>
                          </div>
                        )}
                      </>
                    )}
                  </dl>
                  {(deliveryEmail(delivery)?.last_error || delivery.last_error) && (
                    <p className="notification-detail-panel__error">
                      {deliveryEmail(delivery)?.last_error || delivery.last_error}
                    </p>
                  )}
                  {canReadEmail && deliveryEmail(delivery) && (
                    <Link
                      className="notification-detail-panel__email-link"
                      to={outboxEmailPath(deliveryEmail(delivery)!.outbox_id)}
                    >
                      View email in the outbox <ArrowRight size={16} aria-hidden="true" />
                    </Link>
                  )}
                  {canRetryDelivery && isRetryable(delivery) && (
                    <Button
                      kind="tertiary"
                      size="sm"
                      renderIcon={Renew}
                      disabled={retrying !== null}
                      aria-label={`Retry ${label(delivery.channel)} delivery`}
                      onClick={async () => {
                        setRetrying(delivery.id);
                        setRetryError(null);
                        try {
                          await retryDelivery({
                            deliveryId: delivery.id,
                            notificationId: notification.id,
                          }).unwrap();
                        } catch (error) {
                          setRetryError({
                            id: delivery.id,
                            message: apiErrorMessage(
                              error,
                              "Could not retry the delivery. Please try again.",
                            ),
                          });
                        } finally {
                          setRetrying(null);
                        }
                      }}
                    >
                      {retrying === delivery.id ? "Retrying…" : "Retry delivery"}
                    </Button>
                  )}
                  {retryError?.id === delivery.id && (
                    <p role="alert" className="notification-detail-panel__error">
                      {retryError.message}
                    </p>
                  )}
                </article>
              ))}
            </div>
          )}
        </section>
      )}
      {showDeliveries &&
        (notification.type ||
          notification.target_role ||
          Object.keys(notification.metadata ?? {}).length > 0) && (
          <details className="notification-detail-panel__technical">
            <summary>Technical details</summary>
            <dl className="notification-detail-panel__meta">
              {notification.type && (
                <div>
                  <dt>Event type</dt>
                  <dd>{notification.type}</dd>
                </div>
              )}
              {notification.target_role && (
                <div>
                  <dt>Target role</dt>
                  <dd>{notification.target_role}</dd>
                </div>
              )}
            </dl>
            {Object.keys(notification.metadata ?? {}).length > 0 && (
              <pre className="notification-detail-panel__json">
                {JSON.stringify(notification.metadata, null, 2)}
              </pre>
            )}
          </details>
        )}
    </div>
  );
}
