import {
  Button,
  Checkbox,
  InlineLoading,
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

import { DataTablePagination, EmptyState, ErrorState, useHeaderPanel, useToast } from "@moh-sso/ui";

import {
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
import type { NotificationActivityDelivery, NotificationActivityItem } from "./console.types";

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

const STATUSES = ["PENDING", "PROCESSING", "RETRY", "SENT", "FAILED", "CANCELLED"];

function sortedDeliveries(deliveries: NotificationActivityDelivery[]) {
  return [...deliveries].sort((a, b) => {
    // Failures first, then the usual channel order.
    const failed = Number(b.status === "FAILED") - Number(a.status === "FAILED");
    return failed || CHANNEL_ORDER.indexOf(a.channel) - CHANNEL_ORDER.indexOf(b.channel);
  });
}

export function DeliveryChip({ delivery }: { delivery: NotificationActivityDelivery }) {
  return (
    <span
      className={`notifications-console__chip notifications-console__chip--${statusTone(delivery.status)}`}
    >
      {channelLabel(delivery.channel)} · {statusLabel(delivery.status)}
    </span>
  );
}

function canRetry(delivery: NotificationActivityDelivery) {
  return ["FAILED", "RETRY", "PENDING", "CANCELLED"].includes(delivery.status.toUpperCase());
}

function canCancel(delivery: NotificationActivityDelivery) {
  return ["PENDING", "RETRY", "PROCESSING"].includes(delivery.status.toUpperCase());
}

function ActivityDetailPanel({
  item,
  canWrite,
  onChanged,
}: {
  item: NotificationActivityItem;
  canWrite: boolean;
  onChanged: () => void;
}) {
  const toast = useToast();
  const [retry, { isLoading: retrying }] = useRetryNotificationDeliveryMutation();
  const [cancel, { isLoading: cancelling }] = useCancelNotificationDeliveryMutation();
  const busy = retrying || cancelling;

  const run = async (action: "retry" | "cancel", delivery: NotificationActivityDelivery) => {
    const args = { deliveryId: delivery.id, notificationId: item.notification_id };
    try {
      await (action === "retry" ? retry(args) : cancel(args)).unwrap();
      toast.success({
        title: action === "retry" ? "Queued to send again" : "Delivery cancelled",
      });
      onChanged();
    } catch {
      toast.error({ title: action === "retry" ? "Couldn't retry it" : "Couldn't cancel it" });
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
          {sortedDeliveries(item.deliveries).map((delivery) => (
            <li key={delivery.id}>
              <div className="notifications-console__delivery-head">
                <DeliveryChip delivery={delivery} />
                <span className="notifications-console__muted">
                  {delivery.attempts}/{delivery.max_attempts} attempts ·{" "}
                  {formatShortDateTime(delivery.updated_at)}
                </span>
              </div>
              {delivery.last_error ? (
                <p className="notifications-console__error">{delivery.last_error}</p>
              ) : null}
              {canWrite && (canRetry(delivery) || canCancel(delivery)) ? (
                <div className="notifications-console__delivery-actions">
                  {canRetry(delivery) ? (
                    <Button
                      size="sm"
                      kind="tertiary"
                      disabled={busy}
                      onClick={() => run("retry", delivery)}
                    >
                      Retry {channelLabel(delivery.channel)}
                    </Button>
                  ) : null}
                  {canCancel(delivery) ? (
                    <Button
                      size="sm"
                      kind="ghost"
                      disabled={busy}
                      onClick={() => run("cancel", delivery)}
                    >
                      Cancel
                    </Button>
                  ) : null}
                </div>
              ) : null}
            </li>
          ))}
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

  const { data, isLoading, isFetching, isError, refetch } = useGetNotificationActivityQuery({
    ...filters,
    limit: pageSize,
    offset: (page - 1) * pageSize,
  });

  const items = data?.items ?? [];
  const total = data?.total ?? 0;
  const first = total === 0 ? 0 : (page - 1) * pageSize + 1;
  const last = Math.min(total, page * pageSize);

  const openItem = (item: NotificationActivityItem) => {
    openPanel({
      title: item.title,
      content: <ActivityDetailPanel item={item} canWrite={canWrite} onChanged={refetch} />,
    });
  };

  const retryFailed = async (
    item: NotificationActivityItem,
    delivery: NotificationActivityDelivery,
  ) => {
    setRetryingId(delivery.id);
    try {
      await retry({ deliveryId: delivery.id, notificationId: item.notification_id }).unwrap();
      toast.success({ title: `${channelLabel(delivery.channel)} queued to send again` });
      refetch();
    } catch {
      toast.error({ title: `Couldn't retry the ${channelLabel(delivery.channel)}` });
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
                const failed = item.deliveries.find((delivery) => delivery.status === "FAILED");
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
                          <DeliveryChip key={delivery.id} delivery={delivery} />
                        ))}
                      </div>
                    </TableCell>
                    <TableCell className="notifications-console__nowrap">
                      {formatShortDateTime(item.last_at)}
                    </TableCell>
                    <TableCell className="notifications-console__row-action">
                      {canWrite && failed ? (
                        <Button
                          size="sm"
                          kind="tertiary"
                          disabled={retryingId === failed.id}
                          onClick={() => retryFailed(item, failed)}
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
              Showing {first}–{last} of {total} · newest first
              {isFetching ? " · refreshing…" : ""}
            </span>
          </div>
        </TableContainer>
      )}

      {total > pageSize ? (
        <DataTablePagination
          page={page}
          pageSize={pageSize}
          totalItems={total}
          onChange={({ page: nextPage, pageSize: nextSize }) => {
            setPage(nextPage);
            setPageSize(nextSize);
          }}
        />
      ) : null}
    </div>
  );
}
