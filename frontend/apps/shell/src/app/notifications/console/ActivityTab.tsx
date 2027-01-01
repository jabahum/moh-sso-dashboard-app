import {
  Button,
  Checkbox,
  InlineLoading,
  Pagination,
  Search,
  Select,
  SelectItem,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableHeader,
  TableRow,
  Tag,
} from "@carbon/react";
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";

import { EmptyState, ErrorState, useHeaderPanel, useToast } from "@moh-sso/ui";

import {
  apiErrorMessage,
  useCancelNotificationDeliveryMutation,
  useRetryNotificationDeliveryMutation,
} from "../../api";
import { useGetNotificationActivityQuery } from "./console.api";
import {
  CHANNEL_ORDER,
  channelLabel,
  formatShortDateTime,
  recipientLabel,
  repeatLabel,
  severityLabel,
  severityTagType,
  statusLabel,
  statusTone,
} from "./console.format";
import type {
  NotificationActivityDelivery,
  NotificationActivityItem,
  NotificationActivityParams,
} from "./console.types";
import { isCancellable, isRetryable, notificationDeliveriesPath } from "../delivery-outcome";

export interface ActivityFilters {
  search: string;
  channel: string;
  status: string;
  group: boolean;
}

export const DEFAULT_ACTIVITY_FILTERS: ActivityFilters = {
  search: "",
  channel: "",
  status: "",
  group: true,
};

// Statuses are the outcome a delivery reached: an email handed to the outbox
// reads as its outbox email's status.
const STATUSES = ["PENDING", "PROCESSING", "RETRY", "SENT", "FAILED", "CANCELLED"];

const PAGE_SIZES = [20, 50, 100];

function sortedDeliveries(deliveries: NotificationActivityDelivery[]) {
  return [...deliveries].sort((a, b) => {
    // Failures first, then the usual channel order.
    const failed = Number(b.outcome === "FAILED") - Number(a.outcome === "FAILED");
    return failed || CHANNEL_ORDER.indexOf(a.channel) - CHANNEL_ORDER.indexOf(b.channel);
  });
}

/** The channel's one delivery, when it has just one: retry and cancel act on it. */
function singleDelivery(delivery: NotificationActivityDelivery) {
  return delivery.count === 1 && delivery.id
    ? { id: delivery.id, status: delivery.status ?? delivery.outcome }
    : null;
}

/** "1,200 deliveries: 1,100 sent · 3 failed · 97 waiting" */
function channelCounts(delivery: NotificationActivityDelivery) {
  const parts = [
    delivery.sent ? `${delivery.sent.toLocaleString()} sent` : "",
    delivery.failed ? `${delivery.failed.toLocaleString()} failed` : "",
    delivery.waiting ? `${delivery.waiting.toLocaleString()} waiting` : "",
    delivery.cancelled ? `${delivery.cancelled.toLocaleString()} cancelled` : "",
  ].filter(Boolean);
  return `${delivery.count.toLocaleString()} deliveries: ${parts.join(" · ")}`;
}

export function DeliveryChip({ delivery }: { delivery: NotificationActivityDelivery }) {
  const several = delivery.count > 1;
  return (
    <span
      className={`notifications-console__chip notifications-console__chip--${statusTone(delivery.outcome)}`}
      title={several ? channelCounts(delivery) : undefined}
    >
      {channelLabel(delivery.channel)}
      {several ? ` ×${delivery.count.toLocaleString()}` : ""} ·{" "}
      {several && delivery.failed > 0
        ? `${delivery.failed.toLocaleString()} failed`
        : statusLabel(delivery.outcome)}
    </span>
  );
}

function ActivityDetailPanel({
  initial,
  query,
  canWrite,
}: {
  initial: NotificationActivityItem;
  /** The page the row came from: the panel reads the row from the same cache. */
  query: NotificationActivityParams;
  canWrite: boolean;
}) {
  const toast = useToast();
  // A retry or cancel refetches the activity; reading the row from the cache
  // keeps the panel showing its current state.
  const { item = initial } = useGetNotificationActivityQuery(query, {
    selectFromResult: ({ data }) => ({
      item: data?.items.find((entry) => entry.notification_id === initial.notification_id),
    }),
  });
  const [retry, { isLoading: retrying }] = useRetryNotificationDeliveryMutation();
  const [cancel, { isLoading: cancelling }] = useCancelNotificationDeliveryMutation();
  const busy = retrying || cancelling;

  const run = async (action: "retry" | "cancel", deliveryId: string) => {
    const args = { deliveryId, notificationId: item.notification_id };
    try {
      await (action === "retry" ? retry(args) : cancel(args)).unwrap();
      toast.success({
        title: action === "retry" ? "Queued to send again" : "Delivery cancelled",
      });
    } catch (error) {
      toast.error({
        title: action === "retry" ? "Couldn't retry it" : "Couldn't cancel it",
        subtitle: apiErrorMessage(error, "Try again in a moment."),
      });
    }
  };

  return (
    <Stack gap={5} className="notifications-console__detail">
      <section>
        <p className="notifications-console__detail-message">{item.message}</p>
        <dl className="notifications-console__facts">
          <dt>Recipient</dt>
          <dd>{recipientLabel(item)}</dd>
          <dt>Type</dt>
          <dd>
            <code>{item.type}</code>
          </dd>
          <dt>Category</dt>
          <dd>{item.category}</dd>
          <dt>{item.count > 1 ? "Last sent" : "Sent"}</dt>
          <dd>{formatShortDateTime(item.last_at)}</dd>
          {item.count > 1 ? (
            <>
              <dt>Repeats</dt>
              <dd>
                {item.count} times since {formatShortDateTime(item.first_at)}
              </dd>
            </>
          ) : null}
        </dl>
      </section>

      <section>
        <h5>{item.count > 1 ? "Deliveries of the latest one" : "Deliveries"}</h5>
        <ul className="notifications-console__delivery-list">
          {sortedDeliveries(item.deliveries).map((delivery) => {
            const single = singleDelivery(delivery);
            return (
              <li key={delivery.channel}>
                <div className="notifications-console__delivery-head">
                  <DeliveryChip delivery={delivery} />
                  <span className="notifications-console__muted">
                    {single
                      ? `${delivery.attempts ?? 0}/${delivery.max_attempts ?? 0} attempts · `
                      : ""}
                    {formatShortDateTime(delivery.updated_at)}
                  </span>
                </div>
                {delivery.last_error ? (
                  <p className="notifications-console__error">{delivery.last_error}</p>
                ) : null}
                {!single ? (
                  <p className="notifications-console__muted">
                    {channelCounts(delivery)}.{" "}
                    <Link to={notificationDeliveriesPath(item.notification_id)}>
                      Open in Deliveries
                    </Link>
                  </p>
                ) : null}
                {canWrite && single && (isRetryable(single) || isCancellable(single)) ? (
                  <div className="notifications-console__delivery-actions">
                    {isRetryable(single) ? (
                      <Button
                        size="sm"
                        kind="tertiary"
                        disabled={busy}
                        onClick={() => run("retry", single.id)}
                      >
                        Retry {channelLabel(delivery.channel)}
                      </Button>
                    ) : null}
                    {isCancellable(single) ? (
                      <Button
                        size="sm"
                        kind="ghost"
                        disabled={busy}
                        onClick={() => run("cancel", single.id)}
                      >
                        Cancel
                      </Button>
                    ) : null}
                  </div>
                ) : null}
              </li>
            );
          })}
        </ul>
      </section>
    </Stack>
  );
}

export function ActivityTab({
  filters,
  onFiltersChange,
  canWrite,
}: {
  filters: ActivityFilters;
  onFiltersChange: (filters: ActivityFilters) => void;
  canWrite: boolean;
}) {
  const toast = useToast();
  const { openPanel } = useHeaderPanel();
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);
  const [search, setSearch] = useState(filters.search);
  const [retry] = useRetryNotificationDeliveryMutation();
  const [retryingId, setRetryingId] = useState<string | null>(null);

  // Typing waits a moment before searching.
  useEffect(() => {
    const id = window.setTimeout(() => {
      if (search !== filters.search) {
        onFiltersChange({ ...filters, search });
        setPage(1);
      }
    }, 300);
    return () => window.clearTimeout(id);
  }, [search, filters, onFiltersChange]);

  useEffect(() => {
    setSearch(filters.search);
  }, [filters.search]);

  useEffect(() => {
    setPage(1);
  }, [filters.channel, filters.status, filters.group]);

  const query: NotificationActivityParams = {
    ...filters,
    limit: pageSize,
    offset: (page - 1) * pageSize,
  };
  const { data, isLoading, isFetching, isError, refetch } = useGetNotificationActivityQuery(query);

  const items = data?.items ?? [];
  const hasMore = Boolean(data?.has_more);
  const first = items.length === 0 ? 0 : (page - 1) * pageSize + 1;
  const last = (page - 1) * pageSize + items.length;

  const openItem = (item: NotificationActivityItem) => {
    openPanel({
      title: item.title,
      content: <ActivityDetailPanel initial={item} query={query} canWrite={canWrite} />,
    });
  };

  // A retry refetches the activity itself (see the mutation's tags).
  const retryFailed = async (
    item: NotificationActivityItem,
    delivery: NotificationActivityDelivery,
    deliveryId: string,
  ) => {
    setRetryingId(deliveryId);
    try {
      await retry({ deliveryId, notificationId: item.notification_id }).unwrap();
      toast.success({ title: `${channelLabel(delivery.channel)} queued to send again` });
    } catch (error) {
      toast.error({
        title: `Couldn't retry the ${channelLabel(delivery.channel)}`,
        subtitle: apiErrorMessage(error, "Try again in a moment."),
      });
    } finally {
      setRetryingId(null);
    }
  };

  return (
    <div className="notifications-console__activity">
      <div className="notifications-console__filters">
        <Search
          id="notifications-activity-search"
          labelText="Search"
          placeholder="Notification or recipient"
          size="md"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
        <Select
          id="notifications-activity-channel"
          labelText="Channel"
          value={filters.channel}
          onChange={(event) => onFiltersChange({ ...filters, channel: event.target.value })}
        >
          <SelectItem value="" text="All channels" />
          {CHANNEL_ORDER.map((channel) => (
            <SelectItem key={channel} value={channel} text={channelLabel(channel)} />
          ))}
        </Select>
        <Select
          id="notifications-activity-status"
          labelText="Status"
          value={filters.status}
          onChange={(event) => onFiltersChange({ ...filters, status: event.target.value })}
        >
          <SelectItem value="" text="All statuses" />
          {STATUSES.map((status) => (
            <SelectItem key={status} value={status} text={statusLabel(status)} />
          ))}
        </Select>
        <Checkbox
          id="notifications-activity-group"
          labelText="Group repeats"
          checked={filters.group}
          onChange={(_, { checked }) => onFiltersChange({ ...filters, group: checked })}
        />
      </div>

      {isError ? (
        <ErrorState
          title="Couldn't load notifications"
          description="Try again in a moment."
          primaryAction={{ label: "Retry", onClick: refetch }}
        />
      ) : !isLoading && items.length === 0 && page > 1 ? (
        <EmptyState
          title="No more notifications"
          description="The earlier pages hold everything that matches."
        />
      ) : isLoading ? (
        <InlineLoading description="Loading notifications…" />
      ) : items.length === 0 ? (
        <EmptyState
          title="No notifications match"
          description="Nothing in the last 90 days matches these filters."
        />
      ) : (
        <TableContainer className="notifications-console__table moh-table">
          <Table size="lg" aria-label="Notification activity">
            <TableHead>
              <TableRow>
                <TableHeader>Notification</TableHeader>
                <TableHeader>Recipient</TableHeader>
                <TableHeader>Channels</TableHeader>
                <TableHeader>Last sent</TableHeader>
                <TableHeader>
                  <span className="cds--visually-hidden">Actions</span>
                </TableHeader>
              </TableRow>
            </TableHead>
            <TableBody>
              {items.map((item) => {
                // A row offers a retry for a channel whose one delivery failed.
                const failed = item.deliveries.find((delivery) => {
                  const single = singleDelivery(delivery);
                  return delivery.outcome === "FAILED" && single && isRetryable(single);
                });
                const failedId = failed ? singleDelivery(failed)?.id : undefined;
                const repeats = repeatLabel(item);
                return (
                  <TableRow key={item.notification_id}>
                    <TableCell>
                      <button
                        type="button"
                        className="notifications-console__title"
                        onClick={() => openItem(item)}
                      >
                        {item.title}
                      </button>
                      <div className="notifications-console__meta">
                        {item.action_needed ? (
                          <Tag type="red" size="sm">
                            Action needed
                          </Tag>
                        ) : (
                          <Tag type={severityTagType(item.severity)} size="sm">
                            {severityLabel(item.severity)}
                          </Tag>
                        )}
                        <span>{item.category}</span>
                        {repeats ? <strong>{repeats}</strong> : null}
                      </div>
                    </TableCell>
                    <TableCell className="notifications-console__recipient">
                      {recipientLabel(item)}
                    </TableCell>
                    <TableCell>
                      <div className="notifications-console__chips">
                        {sortedDeliveries(item.deliveries).map((delivery) => (
                          <DeliveryChip key={delivery.channel} delivery={delivery} />
                        ))}
                      </div>
                    </TableCell>
                    <TableCell className="notifications-console__nowrap">
                      {formatShortDateTime(item.last_at)}
                    </TableCell>
                    <TableCell className="notifications-console__row-action">
                      {canWrite && failed && failedId ? (
                        <Button
                          size="sm"
                          kind="tertiary"
                          disabled={retryingId === failedId}
                          onClick={() => retryFailed(item, failed, failedId)}
                        >
                          Retry {channelLabel(failed.channel)}
                        </Button>
                      ) : null}
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
          <div className="notifications-console__table-footer">
            <span>
              Showing {first}–{last} · newest first
              {isFetching ? " · refreshing…" : ""}
            </span>
          </div>
        </TableContainer>
      )}

      {hasMore || page > 1 ? (
        // Matches are not counted, so the pager only knows whether another
        // page follows.
        <Pagination
          page={page}
          pageSize={pageSize}
          pageSizes={PAGE_SIZES}
          pagesUnknown
          isLastPage={!hasMore}
          onChange={({ page: nextPage, pageSize: nextSize }) => {
            setPage(nextSize === pageSize ? nextPage : 1);
            setPageSize(nextSize);
          }}
        />
      ) : null}
    </div>
  );
}
