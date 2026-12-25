import {
  Button,
  DataTable,
  InlineLoading,
  OverflowMenu,
  OverflowMenuItem,
  Search,
  Select,
  SelectItem,
  Stack,
  Table,
  TableBatchAction,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  TableSelectAll,
  TableSelectRow,
  Tag,
  TextArea,
  TextInput,
} from "@carbon/react";
import { ArrowRight, Close, Email, Renew, Send } from "@carbon/react/icons";
import { useEffect, useMemo, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";

import {
  useCancelNotificationDeliveryMutation,
  useGetAllNotificationDeliveriesQuery,
  useGetNotificationDeliveryMetricsQuery,
  useRetryNotificationDeliveryMutation,
  useSendTestSMSMutation,
} from "../../api";
import type { NotificationDelivery } from "@moh-sso/types";
import {
  DataTablePagination,
  DataTableShell,
  ErrorState,
  formatCodeLabel,
  formatDateTime,
  RowActionsCell,
  StatTile,
  StatTileGroup,
  TableBulkActions,
  TableStatusTag,
  useHeaderPanel,
  useToast,
} from "@moh-sso/ui";

import {
  deliveryEmail,
  deliveryOutcome,
  EMAIL_OUTBOX_PATH,
  outboxEmailPath,
} from "../delivery-outcome";

import "./notification-deliveries.scss";

const CHANNEL_OPTIONS = ["", "in_app", "email", "sms", "webhook"];
const STATUS_OPTIONS = ["", "PENDING", "PROCESSING", "SENT", "FAILED", "RETRY", "CANCELLED"];

function deliveryStatusKind(status: string) {
  switch (status.toUpperCase()) {
    case "SENT":
      return "green";
    case "FAILED":
      return "red";
    case "RETRY":
      return "magenta";
    case "PENDING":
    case "PROCESSING":
      return "blue";
    default:
      return "gray";
  }
}

const headers = [
  { key: "channel", header: "Channel" },
  { key: "recipient", header: "Recipient" },
  { key: "status", header: "Status" },
  { key: "provider", header: "Provider" },
  { key: "attempts", header: "Attempts" },
  { key: "scheduled", header: "Scheduled" },
  { key: "sent", header: "Sent" },
  { key: "updated", header: "Updated" },
  { key: "actions", header: "" },
  { key: "raw", header: "" },
];

function displayRecipient(delivery: NotificationDelivery) {
  const recipient = delivery.recipient ?? {};
  return String(
    recipient.email ??
      recipient.phone ??
      recipient.phone_number ??
      recipient.target_role ??
      recipient.user_id ??
      delivery.notification_id,
  );
}

function jsonPreview(value?: Record<string, unknown>) {
  if (!value || Object.keys(value).length === 0) return "—";
  return JSON.stringify(value, null, 2);
}

function DeliveryDetailPanel({
  delivery,
  onOpenEmail,
}: {
  delivery: NotificationDelivery;
  onOpenEmail: (outboxId: string) => void;
}) {
  const email = deliveryEmail(delivery);
  return (
    <div className="notification-delivery-panel">
      <Stack gap={5}>
        <section className="notification-delivery-panel__grid">
          <div>
            <span>Delivery ID</span>
            <strong>{delivery.id}</strong>
          </div>
          <div>
            <span>Notification ID</span>
            <strong>{delivery.notification_id}</strong>
          </div>
          <div>
            <span>Channel</span>
            <strong>{formatCodeLabel(delivery.channel)}</strong>
          </div>
          <div>
            <span>Status</span>
            <strong>{formatCodeLabel(deliveryOutcome(delivery))}</strong>
          </div>
          <div>
            <span>Provider</span>
            <strong>{formatCodeLabel(delivery.provider)}</strong>
          </div>
          <div>
            <span>Provider message</span>
            <strong>{delivery.provider_message_id || "—"}</strong>
          </div>
        </section>

        {email && (
          <section aria-label="Email">
            <h5>Email</h5>
            <p className="notification-delivery-panel__note">
              Handed to the email outbox, which sends it and retries it.{" "}
              {email.status === "SENT"
                ? "The email was sent."
                : email.status === "FAILED"
                  ? "The email could not be sent."
                  : "The email has not been sent yet."}
            </p>
            <section className="notification-delivery-panel__grid">
              <div>
                <span>Email status</span>
                <strong>{formatCodeLabel(email.status)}</strong>
              </div>
              <div>
                <span>Email attempts</span>
                <strong>
                  {email.attempts}/{email.max_attempts}
                </strong>
              </div>
            </section>
            {email.last_error && (
              <p className="notification-delivery-panel__error">{email.last_error}</p>
            )}
            <Button
              kind="tertiary"
              size="sm"
              renderIcon={ArrowRight}
              onClick={() => onOpenEmail(email.outbox_id)}
            >
              Open in email outbox
            </Button>
          </section>
        )}

        {delivery.last_error && (
          <section>
            <h5>Last error</h5>
            <p className="notification-delivery-panel__error">{delivery.last_error}</p>
          </section>
        )}

        <section>
          <h5>Recipient</h5>
          <pre>{jsonPreview(delivery.recipient)}</pre>
        </section>

        <section>
          <h5>Provider metadata</h5>
          <pre>{jsonPreview(delivery.provider_metadata)}</pre>
        </section>
      </Stack>
    </div>
  );
}

export function TestSMSPanel({ onSent }: { onSent: () => void }) {
  const toast = useToast();
  const [to, setTo] = useState("");
  const [message, setMessage] = useState("This is a test SMS from MOH Integrated Health Portal.");
  const [sendTestSMS, { isLoading }] = useSendTestSMSMutation();

  return (
    <div className="notification-delivery-panel">
      <Stack gap={5}>
        <TextInput
          id="test-sms-recipient"
          labelText="Phone number"
          placeholder="+256..."
          value={to}
          onChange={(event) => setTo(event.target.value)}
        />
        <TextArea
          id="test-sms-message"
          labelText="Message"
          rows={5}
          maxCount={320}
          enableCounter
          value={message}
          onChange={(event) => setMessage(event.target.value)}
        />
        <Button
          renderIcon={Send}
          disabled={isLoading || !to.trim() || !message.trim()}
          onClick={async () => {
            try {
              await sendTestSMS({ to, message }).unwrap();
              toast.success({
                title: "Test SMS queued",
                subtitle: "The delivery worker will send it.",
              });
              onSent();
            } catch {
              toast.error({ title: "Unable to queue test SMS" });
            }
          }}
        >
          Queue test SMS
        </Button>
      </Stack>
    </div>
  );
}

export default function NotificationDeliveriesPage() {
  const toast = useToast();
  const { openPanel, closePanel } = useHeaderPanel();
  const navigate = useNavigate();
  // Filters live in the address, so a filtered view can be bookmarked or
  // shared, and the summary tiles and other pages can link to one.
  const [searchParams, setSearchParams] = useSearchParams();
  const channel = searchParams.get("channel") ?? "";
  const status = (searchParams.get("status") ?? "").toUpperCase();
  const search = searchParams.get("search") ?? "";
  const setFilter = (name: string, value: string) =>
    setSearchParams(
      (current) => {
        const next = new URLSearchParams(current);
        if (value) next.set(name, value);
        else next.delete(name);
        return next;
      },
      { replace: true },
    );
  const [page, setPage] = useState(1);
  // A tile or another page can change the filters through the address too.
  useEffect(() => {
    setPage(1);
  }, [channel, status, search]);
  const [pageSize, setPageSize] = useState(20);

  const query = {
    channel,
    status,
    search,
    limit: pageSize,
    offset: (page - 1) * pageSize,
  };
  const { data, isLoading, isFetching, isError, error, refetch } =
    useGetAllNotificationDeliveriesQuery(query);
  const { data: metricsData, isLoading: isLoadingMetrics } =
    useGetNotificationDeliveryMetricsQuery();
  const [retryDelivery] = useRetryNotificationDeliveryMutation();
  const [cancelDelivery] = useCancelNotificationDeliveryMutation();
  const [bulkAction, setBulkAction] = useState<"retry" | "cancel" | null>(null);

  const rows = useMemo(
    () =>
      (data?.items ?? []).map((delivery) => ({
        id: delivery.id,
        channel: delivery.channel,
        recipient: displayRecipient(delivery),
        status: deliveryOutcome(delivery),
        provider: formatCodeLabel(delivery.provider),
        attempts: `${delivery.attempts}/${delivery.max_attempts}`,
        scheduled: formatDateTime(delivery.scheduled_at),
        sent: formatDateTime(delivery.sent_at),
        updated: formatDateTime(delivery.updated_at),
        actions: "",
        raw: delivery,
      })),
    [data?.items],
  );

  const metrics = metricsData?.items ?? [];
  const total = data?.total ?? 0;

  const openEmail = (outboxId: string) => {
    closePanel();
    navigate(outboxEmailPath(outboxId));
  };

  const openDelivery = (delivery: NotificationDelivery) => {
    openPanel({
      title: `Delivery: ${formatCodeLabel(delivery.channel)}`,
      content: <DeliveryDetailPanel delivery={delivery} onOpenEmail={openEmail} />,
    });
  };

  const canRetry = (delivery: NotificationDelivery) =>
    ["FAILED", "RETRY", "PENDING", "CANCELLED"].includes(String(delivery.status).toUpperCase());
  const canCancel = (delivery: NotificationDelivery) =>
    ["PENDING", "RETRY", "PROCESSING"].includes(String(delivery.status).toUpperCase());

  // Bulk actions apply only to the selected rows the row menu would allow.
  const runBulk = async (
    action: "retry" | "cancel",
    selected: NotificationDelivery[],
    onDone: () => void,
  ) => {
    const targets = selected.filter(action === "retry" ? canRetry : canCancel);
    if (targets.length === 0) return;
    setBulkAction(action);
    const results = await Promise.allSettled(
      targets.map((delivery) => {
        const args = { deliveryId: delivery.id, notificationId: delivery.notification_id };
        return (action === "retry" ? retryDelivery(args) : cancelDelivery(args)).unwrap();
      }),
    );
    setBulkAction(null);
    const failed = results.filter((result) => result.status === "rejected").length;
    const done = targets.length - failed;
    if (failed > 0) {
      toast.error({
        title: action === "retry" ? "Some retries failed" : "Some cancellations failed",
        subtitle: `${done} of ${targets.length} deliveries updated.`,
      });
    } else if (action === "retry") {
      toast.success({ title: "Deliveries queued for retry", subtitle: `${done} queued.` });
    } else {
      toast.warning({ title: "Deliveries cancelled", subtitle: `${done} cancelled.` });
    }
    onDone();
  };

  return (
    <DataTableShell
      title="Notification Deliveries"
      description="One log of every notification delivery, across in-app, email, SMS and webhook. An email delivery shows whether the email was actually sent; retry or delete emails in the Email outbox."
      rows={rows}
      headers={headers}
      getRowId={(row) => row.id}
      isLoading={isLoading}
      loadingDescription="Loading notification deliveries..."
      emptyTitle="No deliveries found"
      emptyDescription="No delivery records match the selected filters."
      tableState={
        isError ? (
          <ErrorState
            title="Failed to load notification deliveries"
            description={String((error as { message?: string })?.message ?? "Please try again.")}
            primaryAction={{ label: "Retry", onClick: refetch }}
          />
        ) : undefined
      }
      toolbarActions={
        <>
          <Button kind="tertiary" renderIcon={Email} onClick={() => navigate(EMAIL_OUTBOX_PATH)}>
            Email outbox
          </Button>
          <Button
            renderIcon={Send}
            onClick={() =>
              openPanel({
                title: "Send test SMS",
                content: <TestSMSPanel onSent={closePanel} />,
              })
            }
          >
            Send test SMS
          </Button>
        </>
      }
      topContent={
        isLoadingMetrics ? (
          <InlineLoading description="Loading delivery metrics..." />
        ) : (
          <StatTileGroup label="Delivery totals">
            {metrics.length === 0 ? (
              <StatTile label="No delivery metrics yet" value={0} />
            ) : (
              metrics.map((metric) => (
                <StatTile
                  key={`${metric.channel}-${metric.provider || "default"}`}
                  href={`?channel=${encodeURIComponent(metric.channel)}`}
                  label={`${formatCodeLabel(metric.channel)}${
                    metric.provider ? ` · ${formatCodeLabel(metric.provider)}` : ""
                  }`}
                  value={metric.total}
                  helperText={`Sent ${metric.sent} · Failed ${metric.failed} · Retry ${metric.retry}`}
                />
              ))
            )}
          </StatTileGroup>
        )
      }
      filters={
        <div className="notification-delivery-filters">
          <Search
            id="notification-delivery-search"
            labelText="Search deliveries"
            placeholder="Search by recipient, notification ID, delivery ID, provider message ID..."
            value={search}
            onChange={(event) => {
              setFilter("search", event.target.value);
              setPage(1);
            }}
          />
          <Select
            id="notification-delivery-channel"
            labelText="Channel"
            value={channel}
            onChange={(event) => {
              setFilter("channel", event.target.value);
              setPage(1);
            }}
          >
            {CHANNEL_OPTIONS.map((option) => (
              <SelectItem
                key={option || "all"}
                value={option}
                text={option ? formatCodeLabel(option) : "All channels"}
              />
            ))}
          </Select>
          <Select
            id="notification-delivery-status"
            labelText="Status"
            value={status}
            onChange={(event) => {
              setFilter("status", event.target.value);
              setPage(1);
            }}
          >
            {STATUS_OPTIONS.map((option) => (
              <SelectItem
                key={option || "all"}
                value={option}
                text={option ? formatCodeLabel(option) : "All statuses"}
              />
            ))}
          </Select>
        </div>
      }
    >
      {({ rows, headers }) => (
        <>
          {isFetching && !isLoading ? <InlineLoading description="Refreshing..." /> : null}
          <DataTable rows={rows} headers={headers}>
            {({
              rows,
              headers,
              getHeaderProps,
              getRowProps,
              getSelectionProps,
              getBatchActionProps,
              selectedRows,
            }) => {
              const selectedDeliveries = selectedRows
                .map((row) => row.cells.find((cell) => cell.info.header === "raw")?.value)
                .filter(Boolean) as NotificationDelivery[];
              const { onCancel } = getBatchActionProps();
              const busy = bulkAction !== null;

              return (
                <>
                  <TableBulkActions
                    label="Delivery bulk actions"
                    totalSelected={selectedDeliveries.length}
                    onCancel={onCancel}
                    busy={busy}
                    busyLabel={bulkAction === "cancel" ? "Cancelling…" : "Retrying…"}
                  >
                    <TableBatchAction
                      renderIcon={Renew}
                      iconDescription="Retry"
                      disabled={busy || !selectedDeliveries.some(canRetry)}
                      onClick={() => runBulk("retry", selectedDeliveries, onCancel)}
                    >
                      Retry
                    </TableBatchAction>
                    <TableBatchAction
                      renderIcon={Close}
                      iconDescription="Cancel deliveries"
                      disabled={busy || !selectedDeliveries.some(canCancel)}
                      onClick={() => runBulk("cancel", selectedDeliveries, onCancel)}
                    >
                      Cancel deliveries
                    </TableBatchAction>
                  </TableBulkActions>
                  <Table size="lg">
                    <TableHead>
                      <TableRow>
                        <TableSelectAll {...getSelectionProps()} />
                        {headers
                          .filter((header) => header.key !== "raw")
                          .map((header) => {
                            const { key, ...headerProps } = getHeaderProps({ header });
                            return (
                              <TableHeader key={key} {...headerProps}>
                                {header.header}
                              </TableHeader>
                            );
                          })}
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {rows.map((row) => {
                        const delivery = row.cells.find((cell) => cell.info.header === "raw")
                          ?.value as NotificationDelivery;
                        const { key, ...rowProps } = getRowProps({ row });

                        return (
                          <TableRow key={key} {...rowProps}>
                            <TableSelectRow {...getSelectionProps({ row })} />
                            {row.cells.map((cell) => {
                              if (cell.info.header === "raw") return null;
                              if (cell.info.header === "status") {
                                return (
                                  <TableCell key={cell.id}>
                                    <TableStatusTag
                                      status={formatCodeLabel(String(cell.value))}
                                      kind={deliveryStatusKind(String(cell.value))}
                                    />
                                  </TableCell>
                                );
                              }
                              if (cell.info.header === "channel") {
                                return (
                                  <TableCell key={cell.id}>
                                    <Tag type={cell.value === "sms" ? "purple" : "blue"}>
                                      {formatCodeLabel(String(cell.value))}
                                    </Tag>
                                  </TableCell>
                                );
                              }
                              if (cell.info.header === "actions") {
                                return (
                                  <RowActionsCell key={cell.id}>
                                    <OverflowMenu
                                      size="sm"
                                      flipped
                                      aria-label={`Actions for delivery to ${displayRecipient(delivery)}`}
                                    >
                                      <OverflowMenuItem
                                        itemText="View details"
                                        onClick={() => openDelivery(delivery)}
                                      />
                                      {deliveryEmail(delivery) && (
                                        <OverflowMenuItem
                                          itemText="View email"
                                          onClick={() =>
                                            openEmail(deliveryEmail(delivery)!.outbox_id)
                                          }
                                        />
                                      )}
                                      <OverflowMenuItem
                                        itemText="Retry delivery"
                                        disabled={!canRetry(delivery)}
                                        onClick={async () => {
                                          try {
                                            await retryDelivery({
                                              deliveryId: delivery.id,
                                              notificationId: delivery.notification_id,
                                            }).unwrap();
                                            toast.success({ title: "Delivery queued for retry" });
                                          } catch {
                                            toast.error({ title: "Unable to retry delivery" });
                                          }
                                        }}
                                      />
                                      <OverflowMenuItem
                                        itemText="Cancel delivery"
                                        isDelete
                                        hasDivider
                                        disabled={!canCancel(delivery)}
                                        onClick={async () => {
                                          try {
                                            await cancelDelivery({
                                              deliveryId: delivery.id,
                                              notificationId: delivery.notification_id,
                                            }).unwrap();
                                            toast.warning({ title: "Delivery cancelled" });
                                          } catch {
                                            toast.error({ title: "Unable to cancel delivery" });
                                          }
                                        }}
                                      />
                                    </OverflowMenu>
                                  </RowActionsCell>
                                );
                              }
                              return <TableCell key={cell.id}>{cell.value}</TableCell>;
                            })}
                          </TableRow>
                        );
                      })}
                    </TableBody>
                  </Table>
                </>
              );
            }}
          </DataTable>
          <DataTablePagination
            page={page}
            pageSize={pageSize}
            totalItems={total}
            onChange={({ page, pageSize }) => {
              setPage(page);
              setPageSize(pageSize);
            }}
          />
        </>
      )}
    </DataTableShell>
  );
}
