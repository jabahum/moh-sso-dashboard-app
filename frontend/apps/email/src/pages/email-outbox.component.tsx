import {
  DataTable,
  Table,
  TableHead,
  TableRow,
  TableHeader,
  TableBody,
  TableCell,
  TableSelectRow,
  TableSelectAll,
  InlineLoading,
  Tile,
  Tag,
  Pagination,
  Button,
} from "@carbon/react";
import { Add } from "@carbon/react/icons";
import { useEffect, useMemo, useRef, useState } from "react";
import { navigateToUrl } from "single-spa";

import {
  useGetEmailByIdQuery,
  useListEmailsQuery,
  useListEmailsByStatusQuery,
  useRetryEmailMutation,
  useDeleteEmailMutation,
} from "../api";

import type { EmailStatus, EmailOutboxItem } from "../types";
import {
  apiErrorMessage,
  getRecipients,
  getStatusTagType,
  getSubject,
  isRateLimited,
} from "../utils";

import {
  ErrorState,
  formatCodeLabel,
  formatDateTime,
  PageLoading,
  PageShell,
  useAuthorization,
  useFirstLoad,
  useHeaderPanel,
  useModal,
  useToast,
} from "@moh-sso/framework";

import EmailPanelComponent from "../components/email-outbox-panel/email-outbox-panel.component";
import { EmailDetailsContent } from "../components/email-outbox-detail/email-outbox-details.component";
import { EmailOutboxActionsMenu } from "../components/email-outbox-actions-menu.component";

import "./email-outbox.scss";
import { EmailOutboxFilters } from "../components/email-outbox-filters.component";
import { EmailOutboxBulkActions } from "../components/email-outbox-bulk-actions.component";

/* -----------------------------
 * Filters
 * ----------------------------- */
type StatusFilter = "all" | Lowercase<EmailStatus>;

const STATUS_OPTIONS = [
  { id: "all", label: "All emails" },
  { id: "pending", label: "Pending" },
  { id: "processing", label: "Processing" },
  { id: "sent", label: "Sent" },
  { id: "failed", label: "Failed" },
  { id: "retrying", label: "Retrying" },
  { id: "cancelled", label: "Cancelled" },
] as const;

/** Notification deliveries, where every channel of a notification is logged. */
const DELIVERIES_PATH = "/admin/notifications/deliveries";

/** The ?status= filter from a link such as /admin/emails?status=failed. */
function statusFromUrl(): StatusFilter {
  const value = new URLSearchParams(window.location.search).get("status")?.toLowerCase();
  return STATUS_OPTIONS.some((option) => option.id === value) ? (value as StatusFilter) : "all";
}

/** Writes or clears one query parameter without reloading the page. */
function replaceUrlParam(name: string, value: string | null) {
  const url = new URL(window.location.href);
  if (value) url.searchParams.set(name, value);
  else url.searchParams.delete(name);
  if (url.href !== window.location.href) window.history.replaceState(window.history.state, "", url);
}

/* -----------------------------
 * Table headers
 * ----------------------------- */
const headers = [
  { key: "subject", header: "Subject" },
  { key: "to", header: "Recipient" },
  { key: "status", header: "Status" },
  { key: "attempts", header: "Attempts" },
  { key: "scheduledAt", header: "Scheduled" },
  { key: "sentAt", header: "Sent" },
  { key: "createdAt", header: "Created" },
  { key: "actions", header: "" },
  { key: "raw", header: "" }, // hidden
];

type BulkOutcome = {
  done: number;
  total: number;
  /** The server refused a request for sending too many; the rest were not tried. */
  rateLimited: boolean;
  failed: number;
  firstError?: unknown;
};

/**
 * Runs an action on each email one after another, not all at once: retry and
 * delete share a limit of 30 requests a minute, so a burst would be refused.
 * It stops at the first refusal for sending too many requests.
 */
async function runOneByOne(
  emails: EmailOutboxItem[],
  action: (email: EmailOutboxItem) => Promise<unknown>,
): Promise<BulkOutcome> {
  const outcome: BulkOutcome = { done: 0, total: emails.length, rateLimited: false, failed: 0 };
  for (const email of emails) {
    try {
      await action(email);
      outcome.done += 1;
    } catch (error) {
      if (isRateLimited(error)) {
        outcome.rateLimited = true;
        outcome.firstError ??= error;
        break;
      }
      outcome.failed += 1;
      outcome.firstError ??= error;
    }
  }
  return outcome;
}

function toApiStatus(status: StatusFilter): "ALL" | EmailStatus {
  if (status === "all") return "ALL";
  return status.toUpperCase() as EmailStatus;
}

export default function EmailOutbox() {
  const { openPanel, closePanel } = useHeaderPanel();
  const { openModal, closeModal } = useModal();
  const toast = useToast();
  const { can } = useAuthorization();
  const canSend = can("email:send");
  const canManage = can("email:manage");

  const [bulkAction, setBulkAction] = useState<"retry" | "delete" | null>(null);

  /* -----------------------------
   * Filters
   * ----------------------------- */
  const [statusFilter, setStatusFilter] = useState<StatusFilter>(statusFromUrl);
  // ?email=<id> opens that email's details, e.g. from a notification delivery.
  const [linkedEmailId] = useState(() => new URLSearchParams(window.location.search).get("email"));
  const linkedEmail = useGetEmailByIdQuery(linkedEmailId ?? "", { skip: !linkedEmailId });
  const openedLinkedEmail = useRef(false);

  /* -----------------------------
   * Pagination
   * ----------------------------- */
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const offset = (page - 1) * pageSize;
  const apiStatus = toApiStatus(statusFilter);

  /* -----------------------------
   * Data
   * ----------------------------- */
  const allEmailsQuery = useListEmailsQuery(
    {
      limit: pageSize,
      offset,
    },
    {
      skip: apiStatus !== "ALL",
    },
  );

  const statusEmailsQuery = useListEmailsByStatusQuery(
    {
      status: apiStatus,
      limit: pageSize,
      offset,
    },
    {
      skip: apiStatus === "ALL",
    },
  );

  const [retryEmail] = useRetryEmailMutation();
  const [deleteEmail] = useDeleteEmailMutation();

  const emails = useMemo(() => {
    if (apiStatus === "ALL") {
      return allEmailsQuery.data ?? [];
    }

    return statusEmailsQuery.data ?? [];
  }, [apiStatus, allEmailsQuery.data, statusEmailsQuery.data]);

  const isLoading = allEmailsQuery.isLoading || statusEmailsQuery.isLoading;
  // A status filter starts a new query; its first load must not unmount the page.
  const isFirstLoad = useFirstLoad(isLoading);
  const isFetching = allEmailsQuery.isFetching || statusEmailsQuery.isFetching;
  const isError = allEmailsQuery.isError || statusEmailsQuery.isError;
  const error = allEmailsQuery.error || statusEmailsQuery.error;

  /* -----------------------------
   * Reset page on filter change
   * ----------------------------- */
  useEffect(() => {
    setPage(1);
  }, [statusFilter]);

  // Keep the status filter in the address, so a filtered view can be shared.
  useEffect(() => {
    replaceUrlParam("status", statusFilter === "all" ? null : statusFilter);
  }, [statusFilter]);

  /* -----------------------------
   * Rows
   * ----------------------------- */
  const rows = useMemo(() => {
    return emails.map((item) => ({
      id: item.id,
      subject: getSubject(item),
      to: getRecipients(item),
      status: item.status,
      attempts: `${item.attempts ?? 0}/${item.max_attempts ?? "—"}`,
      scheduledAt: formatDateTime(item.scheduled_at),
      sentAt: formatDateTime(item.sent_at),
      createdAt: formatDateTime(item.created_at),
      actions: "",
      raw: item,
    }));
  }, [emails]);

  const refetchEmails = () => {
    if (apiStatus === "ALL") {
      allEmailsQuery.refetch();
      return;
    }

    statusEmailsQuery.refetch();
  };

  const handleOpenSendEmailPanel = () => {
    openPanel({
      title: "Send email",
      content: (
        <EmailPanelComponent
          onSuccess={() => {
            closePanel();
            refetchEmails();
          }}
        />
      ),
      size: "md",
    });
  };

  const handleRetry = async (item: EmailOutboxItem) => {
    try {
      await retryEmail(item.id).unwrap();

      toast.success({
        title: "Email re-queued",
        subtitle: getSubject(item),
      });
    } catch (error) {
      toast.error({
        title: "Retry failed",
        subtitle: apiErrorMessage(error, "Please check the email worker logs and try again."),
      });
    }
  };

  const deleteEmailRecord = async (item: EmailOutboxItem) => {
    try {
      await deleteEmail(item.id).unwrap();
      closeModal();

      toast.success({
        title: "Email deleted",
        subtitle: getSubject(item),
      });
    } catch (error) {
      toast.error({
        title: "Delete failed",
        subtitle: apiErrorMessage(error, "Please try again."),
      });
    }
  };

  /** Shows the notification an email came from in Notification deliveries. */
  const openNotification = (notificationId: string) => {
    closePanel();
    navigateToUrl(`${DELIVERIES_PATH}?search=${encodeURIComponent(notificationId)}`);
  };

  const handleView = (item: EmailOutboxItem) => {
    const canRetry = canManage && item.status === "FAILED";

    openPanel({
      title: "Email details",
      content: <EmailDetailsContent email={item} onOpenNotification={openNotification} />,
      size: "md",
      maximizable: true,
      ...(canRetry
        ? {
            primaryActionLabel: "Retry sending",
            onPrimaryAction: () => {
              closePanel();
              void handleRetry(item);
            },
          }
        : {}),
      ...(canManage
        ? {
            secondaryActionLabel: "Delete record",
            onSecondaryAction: () => {
              closePanel();
              handleDelete(item);
            },
          }
        : {}),
    });
  };

  const handleDelete = (item: EmailOutboxItem) => {
    openModal({
      title: "Delete email record",
      onClose: closeModal,
      content: (
        <p>
          Delete email record <strong>{getSubject(item)}</strong>?
        </p>
      ),
      primaryAction: {
        label: "Delete",
        kind: "danger",
        onClick: () => void deleteEmailRecord(item),
      },
      secondaryAction: {
        label: "Cancel",
        onClick: closeModal,
      },
    });
  };

  // Open the email named in ?email= once, then drop it from the address.
  const handleViewRef = useRef(handleView);
  useEffect(() => {
    handleViewRef.current = handleView;
  });

  useEffect(() => {
    if (openedLinkedEmail.current) return;
    if (linkedEmail.data) {
      openedLinkedEmail.current = true;
      replaceUrlParam("email", null);
      handleViewRef.current(linkedEmail.data);
    } else if (linkedEmail.isError) {
      openedLinkedEmail.current = true;
      replaceUrlParam("email", null);
      toast.warning({
        title: "Email record not found",
        subtitle: "It may have been deleted from the outbox.",
      });
    }
  }, [linkedEmail.data, linkedEmail.isError, toast]);

  /** Tells how a one-by-one bulk action went. */
  const reportBulkOutcome = (outcome: BulkOutcome, verb: "re-queued" | "deleted") => {
    const { done, total, failed, rateLimited, firstError } = outcome;
    if (rateLimited) {
      toast.warning({
        title: "Too many requests",
        subtitle: `${done} of ${total} done; try the rest in a minute.`,
      });
    } else if (failed > 0) {
      toast.error({
        title: verb === "deleted" ? "Delete failed" : "Retry failed",
        subtitle: `${done} of ${total} done. ${apiErrorMessage(firstError, "Some emails could not be changed.")}`,
      });
    } else {
      toast.success({
        title: verb === "deleted" ? "Emails deleted" : "Emails re-queued",
        subtitle: `${done} email record(s) ${verb}.`,
      });
    }
  };

  const retrySelectedEmails = async (
    selectedEmails: EmailOutboxItem[],
    clearSelection: () => void,
  ) => {
    // Only failed emails can be retried; others are skipped.
    const failed = selectedEmails.filter((email) => email.status === "FAILED");
    if (failed.length === 0) {
      toast.error({
        title: "Nothing to retry",
        subtitle: "Only failed emails can be retried.",
      });
      return;
    }
    setBulkAction("retry");
    try {
      const outcome = await runOneByOne(failed, (email) => retryEmail(email.id).unwrap());
      reportBulkOutcome(outcome, "re-queued");
      // Keep the selection when some were not done, so they can be tried again.
      if (outcome.done === outcome.total) clearSelection();
    } finally {
      setBulkAction(null);
    }
  };

  const deleteSelectedEmails = async (
    selectedEmails: EmailOutboxItem[],
    clearSelection: () => void,
  ) => {
    // The confirmation closes at once; the bulk bar shows progress.
    closeModal();
    setBulkAction("delete");
    try {
      const outcome = await runOneByOne(selectedEmails, (email) => deleteEmail(email.id).unwrap());
      reportBulkOutcome(outcome, "deleted");
      if (outcome.done === outcome.total) clearSelection();
    } finally {
      setBulkAction(null);
    }
  };

  const handleBulkDelete = (selectedEmails: EmailOutboxItem[], clearSelection: () => void) => {
    openModal({
      title: "Delete email records",
      onClose: closeModal,
      content: (
        <p>
          Delete <strong>{selectedEmails.length}</strong> selected email record(s)?
        </p>
      ),
      primaryAction: {
        label: "Delete",
        kind: "danger",
        onClick: () => void deleteSelectedEmails(selectedEmails, clearSelection),
      },
      secondaryAction: {
        label: "Cancel",
        onClick: closeModal,
      },
    });
  };

  if (isFirstLoad) return <PageLoading description="Loading emails…" />;

  return (
    <>
      <div className="email-outbox-page__content">
        <PageShell
          title="Email Outbox"
          subtitle="Every email the portal sends, from notifications and from Send email. Retry or delete emails here; see each notification across all its channels in Notification deliveries."
          actions={
            <>
              {isFetching && !isLoading && <InlineLoading description="Refreshing emails…" />}
              {canSend && (
                <Button
                  renderIcon={Add}
                  onClick={handleOpenSendEmailPanel}
                  disabled={isLoading || isError}
                >
                  Send email
                </Button>
              )}
            </>
          }
        >
          {isLoading ? (
            <InlineLoading description="Loading emails…" />
          ) : isError ? (
            <ErrorState
              title="Failed to load emails"
              description={apiErrorMessage(error, "Failed to load emails")}
              primaryAction={{ label: "Retry", onClick: refetchEmails }}
            />
          ) : (
            <>
              {/* Filters */}
              <Tile className="email-outbox-page__filter-tile">
                <EmailOutboxFilters
                  status={statusFilter}
                  statusOptions={STATUS_OPTIONS}
                  onStatusChange={setStatusFilter}
                  onReset={() => setStatusFilter("all")}
                />
              </Tile>

              {/* Table */}
              <Tile className="email-outbox-page__table-tile moh-table">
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
                    const selectedEmails = selectedRows.map(
                      (row) =>
                        row.cells.find((cell) => cell.info.header === "raw")
                          ?.value as EmailOutboxItem,
                    );

                    return (
                      <>
                        {canManage && (
                          <EmailOutboxBulkActions
                            onCancel={getBatchActionProps().onCancel}
                            emails={selectedEmails}
                            loadingAction={bulkAction}
                            onRetry={() =>
                              void retrySelectedEmails(
                                selectedEmails,
                                getBatchActionProps().onCancel,
                              )
                            }
                            onDelete={() =>
                              handleBulkDelete(selectedEmails, getBatchActionProps().onCancel)
                            }
                          />
                        )}

                        <Table>
                          <TableHead>
                            <TableRow>
                              {canManage && <TableSelectAll {...getSelectionProps()} />}

                              {headers
                                .filter((header) => header.key !== "raw")
                                .map((header) => (
                                  <TableHeader {...getHeaderProps({ header })}>
                                    {header.header}
                                  </TableHeader>
                                ))}
                            </TableRow>
                          </TableHead>

                          <TableBody>
                            {rows.length === 0 ? (
                              <TableRow>
                                <TableCell colSpan={headers.length}>
                                  <div className="email-outbox-page__empty-table">
                                    No emails found.
                                  </div>
                                </TableCell>
                              </TableRow>
                            ) : (
                              rows.map((row) => {
                                const email = row.cells.find((cell) => cell.info.header === "raw")
                                  ?.value as EmailOutboxItem;

                                return (
                                  <TableRow {...getRowProps({ row })}>
                                    {canManage && (
                                      <TableSelectRow {...getSelectionProps({ row })} />
                                    )}

                                    {row.cells.map((cell) => {
                                      if (cell.info.header === "raw") return null;

                                      if (cell.info.header === "subject") {
                                        return (
                                          <TableCell key={cell.id}>
                                            <div className="email-outbox-page__table-title">
                                              <strong>{getSubject(email)}</strong>

                                              <span className="email-outbox-page__recipient-preview">
                                                {getRecipients(email)}
                                              </span>
                                            </div>
                                          </TableCell>
                                        );
                                      }

                                      if (cell.info.header === "status") {
                                        return (
                                          <TableCell key={cell.id}>
                                            <Tag type={getStatusTagType(String(cell.value))}>
                                              {formatCodeLabel(String(cell.value))}
                                            </Tag>
                                          </TableCell>
                                        );
                                      }

                                      if (cell.info.header === "actions") {
                                        return (
                                          <TableCell key={cell.id}>
                                            <EmailOutboxActionsMenu
                                              email={email}
                                              isMutating={Boolean(bulkAction)}
                                              canManage={canManage}
                                              onView={() => handleView(email)}
                                              onRetry={() => handleRetry(email)}
                                              onDelete={() => handleDelete(email)}
                                            />
                                          </TableCell>
                                        );
                                      }

                                      return (
                                        <TableCell key={cell.id}>{cell.value || "—"}</TableCell>
                                      );
                                    })}
                                  </TableRow>
                                );
                              })
                            )}
                          </TableBody>
                        </Table>
                      </>
                    );
                  }}
                </DataTable>

                <Pagination
                  page={page}
                  pageSize={pageSize}
                  pageSizes={[10, 20, 50, 100]}
                  totalItems={
                    emails.length < pageSize ? offset + emails.length : offset + pageSize + 1
                  }
                  onChange={({ page, pageSize }) => {
                    setPage(page);
                    setPageSize(pageSize);
                  }}
                />
              </Tile>
            </>
          )}
        </PageShell>
      </div>
    </>
  );
}
