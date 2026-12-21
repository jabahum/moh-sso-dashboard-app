import {
  Button,
  DataTable,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  TableSelectAll,
  TableSelectRow,
} from "@carbon/react";
import { Add, CheckmarkFilled, WarningAlt } from "@carbon/react/icons";
import { useEffect, useMemo, useRef, useState } from "react";
import { useSelector } from "react-redux";
import {
  API,
  DataTablePagination,
  DataTableShell,
  ErrorState,
  formatDateTime,
  PageLoading,
  RowActionsCell,
  selectUser,
  TableStatusTag,
  useAppExtensionSlot,
  useAuthorization,
  useHeaderPanel,
  useResolvedSlot,
  useToast,
} from "@moh-sso/framework";

import { UserAccessPanel } from "../components/access-control/UserAccessPanel";
import { ImportUsersPanel } from "../components/import-users-panel";
import { UserFormPanel } from "../components/create-user-panel";
import { useEnableUserModal } from "../components/useEnableUserModal";
import { useResetPasswordModal } from "../components/useResetPasswordModal";
import { UserFilters } from "../components/UserFilters";
import {
  useListUsersQuery,
  useListWorkAreaUserIdsQuery,
  useListUserImportJobsQuery,
  useResetUserPasswordMutation,
  useSendUserEmailMutation,
  useToggleUserMutation,
} from "../api";
import type { User } from "../types";

import { UserActionsMenu } from "./user-actions-menu.component";
import { USER_ACTIONS_SLOT, UserExtensionActionPanel } from "../components/user-extension-actions";
import { UserBulkActions } from "./user-bulk-actions.component";
import { getApiErrorMessage } from "../components/api-error";
import { DeleteUserModal } from "../components/DeleteUserModal";
import { UserSessionsPanel } from "../components/UserSessionsPanel";

/* -----------------------------
 * Table headers
 * ----------------------------- */
const headers = [
  { key: "username", header: "User" },
  { key: "email", header: "Email" },
  { key: "work", header: "Work" },
  { key: "phone", header: "Phone" },
  { key: "status", header: "Status" },
  { key: "verified", header: "Verification" },
  { key: "lastLogin", header: "Last login" },
  { key: "actions", header: "" },
  { key: "raw", header: "" },
];

/* Lower-priority columns are hidden on narrow screens so Status stays visible. */
const RESPONSIVE_COLUMN_CLASS: Record<string, string | undefined> = {
  email: "users-table__col--hide-sm",
  work: "users-table__col--hide-lg",
  phone: "users-table__col--hide-lg",
  verified: "users-table__col--hide-md",
  lastLogin: "users-table__col--hide-md",
};

type BulkAction = "enable" | "disable" | null;

/** "+256772123456" → "+256 772 123 456"; other numbers are shown as stored. */
function formatPhone(phone?: string): string {
  if (!phone) return "";
  const ug = /^\+256(\d{3})(\d{3})(\d{3})$/.exec(phone);
  return ug ? `+256 ${ug[1]} ${ug[2]} ${ug[3]}` : phone;
}

/** Digits a search for a phone number compares, ignoring a local leading 0. */
function phoneDigits(value: string): string {
  return value.replace(/\D/g, "").replace(/^0/, "");
}

export default function UsersPage() {
  const currentUser = useSelector(selectUser);
  const { openPanel, closePanel } = useHeaderPanel();
  const extensionSlot = useAppExtensionSlot(USER_ACTIONS_SLOT, {
    apiBaseUrl: API.base,
    onNavigate: closePanel,
  });
  const extensionActions = useResolvedSlot(extensionSlot, USER_ACTIONS_SLOT.name);
  const { openEnableUserModal } = useEnableUserModal();
  const { openResetPasswordModal } = useResetPasswordModal();
  const toast = useToast();
  const { can, permissions } = useAuthorization();
  const canWriteUsers = can("users:write");

  const [bulkAction, setBulkAction] = useState<BulkAction>(null);

  /* -----------------------------
   * Filters
   * ----------------------------- */
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");
  const [roleFilter, setRoleFilter] = useState("all");
  const [neverLoggedIn, setNeverLoggedIn] = useState(false);
  const [organisationFilter, setOrganisationFilter] = useState("all");
  const [areaFilter, setAreaFilter] = useState("");
  // The permission names are not in the shared Permission type yet.
  const granted: readonly string[] = permissions;
  const canFilterByArea = granted.includes("health_contexts:read");

  /* -----------------------------
   * Pagination
   * ----------------------------- */
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);

  /* -----------------------------
   * Data
   * ----------------------------- */
  const {
    data: users = [],
    isLoading,
    isError,
    error,
    refetch,
  } = useListUsersQuery(undefined, {
    refetchOnMountOrArgChange: true,
  });

  const { data: importJobs = [] } = useListUserImportJobsQuery(undefined, {
    skip: !canWriteUsers,
    pollingInterval: 5000,
    skipPollingIfUnfocused: true,
  });
  const previousImports = useRef(new Map<string, string>());
  useEffect(() => {
    const completed = importJobs.some(
      (job) =>
        ["queued", "running"].includes(previousImports.current.get(job.id) ?? "") &&
        ["completed", "failed"].includes(job.status),
    );
    previousImports.current = new Map(importJobs.map((job) => [job.id, job.status]));
    if (completed) void refetch();
  }, [importJobs, refetch]);

  const { data: areaUserIds, isFetching: loadingArea } = useListWorkAreaUserIdsQuery(areaFilter, {
    skip: !areaFilter,
  });
  const areaUsers = useMemo(() => new Set(areaUserIds ?? []), [areaUserIds]);

  /* Organisations on the listed users, spelled as first seen, A–Z. */
  const organisations = useMemo(() => {
    const byKey = new Map<string, string>();
    for (const u of users) {
      const name = u.organisation?.trim();
      if (name && !byKey.has(name.toLowerCase())) byKey.set(name.toLowerCase(), name);
    }
    return [...byKey.values()].sort((a, b) => a.localeCompare(b));
  }, [users]);

  const [toggleUser] = useToggleUserMutation();
  const [resetUserPassword] = useResetUserPasswordMutation();
  const [userToDelete, setUserToDelete] = useState<User | null>(null);
  const [sendUserEmail] = useSendUserEmailMutation();

  const handleSendEmail = async (user: User, kind: "onboarding" | "verification") => {
    const what = kind === "onboarding" ? "Onboarding email" : "Verification email";
    try {
      await sendUserEmail({ id: user.id, kind }).unwrap();
      toast.success({ title: `${what} sent`, subtitle: `Sent to ${user.email}.` });
    } catch (err) {
      toast.error({
        title: `${what} not sent`,
        subtitle: getApiErrorMessage(err, `Could not email ${user.username}. Try again later.`),
      });
    }
  };

  useEffect(() => {
    setPage(1);
  }, [statusFilter, roleFilter, neverLoggedIn, search, organisationFilter, areaFilter]);

  /* -----------------------------
   * Roles
   * ----------------------------- */
  const roles = useMemo(() => {
    const set = new Set<string>();
    users.forEach((u) => {
      u.realmRoles?.forEach((r) => set.add(r));
    });
    return ["all", ...Array.from(set)];
  }, [users]);

  /* -----------------------------
   * Filtering
   * ----------------------------- */
  const filteredUsers = useMemo(() => {
    const query = search.trim().toLowerCase();
    return users.filter((u) => {
      if (
        query &&
        ![u.username, u.email, u.firstName, u.lastName, u.jobTitle, u.organisation].some((value) =>
          value?.toLowerCase().includes(query),
        ) &&
        !(
          u.phoneNumber &&
          phoneDigits(query).length >= 3 &&
          phoneDigits(u.phoneNumber).includes(phoneDigits(query))
        )
      ) {
        return false;
      }
      const isEnabled = u.enabled ?? u.isActive ?? false;
      if (statusFilter === "active" && !isEnabled) return false;
      if (statusFilter === "disabled" && isEnabled) return false;
      if (neverLoggedIn && u.lastLoginAt) return false;
      if (roleFilter !== "all" && !u.realmRoles?.includes(roleFilter)) return false;
      if (
        organisationFilter !== "all" &&
        u.organisation?.trim().toLowerCase() !== organisationFilter.toLowerCase()
      )
        return false;
      if (areaFilter && !areaUsers.has(u.id)) return false;
      return true;
    });
  }, [
    users,
    statusFilter,
    roleFilter,
    neverLoggedIn,
    search,
    organisationFilter,
    areaFilter,
    areaUsers,
  ]);

  /* -----------------------------
   * Pagination
   * ----------------------------- */
  const paginatedUsers = useMemo(() => {
    const start = (page - 1) * pageSize;
    return filteredUsers.slice(start, start + pageSize);
  }, [filteredUsers, page, pageSize]);

  /* -----------------------------
   * Rows
   * ----------------------------- */
  const rows = paginatedUsers.map((u) => ({
    id: u.id,
    username: u.username,
    email: u.email ?? "—",
    work: [u.jobTitle, u.organisation].filter(Boolean).join(", ") || "—",
    phone: formatPhone(u.phoneNumber) || "—",
    status: (u.enabled ?? u.isActive) ? "Active" : "Disabled",
    verified: u.emailVerified ? "Verified" : "Not verified",
    lastLogin: u.lastLoginAt ? formatDateTime(u.lastLoginAt) : "Not recorded",
    actions: "",
    raw: u,
  }));

  const clearFilters = () => {
    setSearch("");
    setStatusFilter("all");
    setRoleFilter("all");
    setNeverLoggedIn(false);
    setOrganisationFilter("all");
    setAreaFilter("");
  };

  const hasActiveFilters =
    search.trim() !== "" ||
    statusFilter !== "all" ||
    roleFilter !== "all" ||
    neverLoggedIn ||
    organisationFilter !== "all" ||
    areaFilter !== "";

  if (isLoading) return <PageLoading description="Loading users…" />;

  const userActions = canWriteUsers ? (
    <>
      <Button
        kind="secondary"
        onClick={() =>
          openPanel({
            title: "Import users",
            size: "lg",
            content: <ImportUsersPanel onClose={closePanel} />,
          })
        }
      >
        Import users
      </Button>
      <Button
        renderIcon={Add}
        onClick={() =>
          openPanel({
            title: "Create user",
            size: "md",
            content: <UserFormPanel key="create-user" mode="create" onSuccess={closePanel} />,
          })
        }
      >
        Create user
      </Button>
    </>
  ) : undefined;

  const table = (
    <DataTableShell
      title="Users"
      description="Manage users, roles, and access to applications."
      toolbarActions={userActions}
      rows={rows}
      headers={headers}
      getRowId={(row) => row.id}
      isLoading={isLoading}
      loadingDescription="Loading users…"
      tableState={
        isError ? (
          <ErrorState
            title="Failed to load users"
            description={getApiErrorMessage(error, "Failed to load users")}
            primaryAction={{ label: "Retry", onClick: refetch }}
          />
        ) : undefined
      }
      searchValue={search}
      onSearch={setSearch}
      searchPlaceholder="Search name, email, work or phone"
      resultsDescription={
        !isLoading && !isError
          ? hasActiveFilters
            ? `${filteredUsers.length.toLocaleString()} of ${users.length.toLocaleString()} users match your filters`
            : `${users.length.toLocaleString()} users`
          : undefined
      }
      emptyActions={
        users.length > 0 && hasActiveFilters ? (
          <Button kind="ghost" onClick={clearFilters}>
            Clear filters
          </Button>
        ) : undefined
      }
      emptyTitle={
        users.length === 0
          ? "No users yet"
          : areaFilter && loadingArea
            ? "Finding people in this area…"
            : "No matching users"
      }
      emptyDescription={
        users.length === 0
          ? "Users will appear here once they are created or synced."
          : areaFilter && loadingArea
            ? undefined
            : "No users match the current search or filters."
      }
      filters={
        <UserFilters
          onReset={clearFilters}
          status={statusFilter}
          roles={roles}
          selectedRole={roleFilter}
          neverLoggedIn={neverLoggedIn}
          hasActiveFilters={hasActiveFilters}
          onStatusChange={setStatusFilter}
          onRoleChange={setRoleFilter}
          onToggleNeverLoggedIn={() => {
            setNeverLoggedIn((v) => !v);
          }}
          organisations={organisations}
          organisation={organisationFilter}
          onOrganisationChange={setOrganisationFilter}
          workArea={
            canFilterByArea ? { contextId: areaFilter, onChange: setAreaFilter } : undefined
          }
        />
      }
    >
      {({ rows, headers }) => (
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
            const selectedUsers = selectedRows.map(
              (r) => r.cells.find((c) => c.info.header === "raw")?.value as User,
            );

            return (
              <>
                {/* ================= BULK ACTIONS ================= */}
                <UserBulkActions
                  onCancel={getBatchActionProps().onCancel}
                  users={selectedUsers}
                  currentUserId={currentUser?.id}
                  loadingAction={bulkAction}
                  onEnable={async () => {
                    try {
                      setBulkAction("enable");

                      await Promise.all(
                        selectedUsers.map((u) => toggleUser({ id: u.id, enabled: true }).unwrap()),
                      );

                      toast.success({
                        title: "Users enabled",
                        subtitle: `${selectedUsers.length} user(s) enabled.`,
                      });
                    } catch {
                      toast.error({
                        title: "Enable failed",
                        subtitle: "Some users could not be enabled.",
                      });
                    } finally {
                      setBulkAction(null);
                    }
                  }}
                  onDisable={async () => {
                    if (selectedUsers.some((user) => user.id === currentUser?.id)) {
                      toast.error({
                        title: "Cannot disable your own account",
                        subtitle: "Deselect your account before disabling other users.",
                      });
                      return;
                    }
                    try {
                      setBulkAction("disable");

                      await Promise.all(
                        selectedUsers.map((u) => toggleUser({ id: u.id, enabled: false }).unwrap()),
                      );

                      toast.warning({
                        title: "Users disabled",
                        subtitle: `${selectedUsers.length} user(s) disabled.`,
                      });
                    } catch {
                      toast.error({
                        title: "Disable failed",
                        subtitle: "Some users could not be disabled.",
                      });
                    } finally {
                      setBulkAction(null);
                    }
                  }}
                />

                {/* ================= TABLE ================= */}
                <Table className="users-table" aria-label="Users">
                  <TableHead>
                    <TableRow>
                      <TableSelectAll {...getSelectionProps()} />
                      {headers
                        .filter((h) => h.key !== "raw")
                        .map((h) => (
                          <TableHeader
                            {...getHeaderProps({ header: h })}
                            className={RESPONSIVE_COLUMN_CLASS[h.key]}
                          >
                            {h.key === "actions" ? (
                              <span className="cds--visually-hidden">Actions</span>
                            ) : (
                              h.header
                            )}
                          </TableHeader>
                        ))}
                    </TableRow>
                  </TableHead>

                  <TableBody>
                    {rows.map((row) => {
                      const user = row.cells.find((c) => c.info.header === "raw")?.value as User;

                      return (
                        <TableRow {...getRowProps({ row })}>
                          <TableSelectRow {...getSelectionProps({ row })} />

                          {row.cells.map((cell) => {
                            if (cell.info.header === "raw") return null;

                            if (cell.info.header === "username") {
                              const name = [user.firstName, user.lastName]
                                .filter(Boolean)
                                .join(" ");
                              const initials = name
                                ? [user.firstName?.[0], user.lastName?.[0]].filter(Boolean).join("")
                                : user.username.slice(0, 2);
                              return (
                                <TableCell key={cell.id}>
                                  <div className="users-table__identity">
                                    <span className="users-table__avatar" aria-hidden="true">
                                      {initials.toUpperCase()}
                                    </span>
                                    <div className="users-table__identity-text">
                                      <span className="users-table__name">
                                        {name || user.username}
                                      </span>
                                      {name && name !== user.username && (
                                        <span className="users-table__secondary">
                                          {user.username}
                                        </span>
                                      )}
                                    </div>
                                  </div>
                                </TableCell>
                              );
                            }

                            if (cell.info.header === "work") {
                              return (
                                <TableCell key={cell.id} className={RESPONSIVE_COLUMN_CLASS.work}>
                                  {user.jobTitle || user.organisation ? (
                                    <div className="users-table__identity-text">
                                      <span>{user.jobTitle || user.organisation}</span>
                                      {user.jobTitle && user.organisation && (
                                        <span className="users-table__secondary">
                                          {user.organisation}
                                        </span>
                                      )}
                                    </div>
                                  ) : (
                                    "—"
                                  )}
                                </TableCell>
                              );
                            }

                            if (cell.info.header === "phone" && user.phoneNumber) {
                              return (
                                <TableCell key={cell.id} className={RESPONSIVE_COLUMN_CLASS.phone}>
                                  <a
                                    href={`tel:${user.phoneNumber}`}
                                    className="users-table__phone"
                                  >
                                    {cell.value}
                                  </a>
                                </TableCell>
                              );
                            }

                            if (cell.info.header === "verified") {
                              const Icon = user.emailVerified ? CheckmarkFilled : WarningAlt;
                              return (
                                <TableCell
                                  key={cell.id}
                                  className={RESPONSIVE_COLUMN_CLASS.verified}
                                >
                                  <span
                                    className={`users-table__verification${user.emailVerified ? " users-table__verification--verified" : ""}`}
                                  >
                                    <Icon size={16} aria-hidden="true" />
                                    {cell.value}
                                  </span>
                                </TableCell>
                              );
                            }

                            if (cell.info.header === "status") {
                              return (
                                <TableCell key={cell.id}>
                                  <TableStatusTag status={String(cell.value)} />
                                </TableCell>
                              );
                            }

                            if (cell.info.header === "actions") {
                              return (
                                <RowActionsCell key={cell.id}>
                                  <UserActionsMenu
                                    user={user}
                                    isCurrentUser={user.id === currentUser?.id}
                                    extensionActions={extensionActions}
                                    onExtensionAction={(instanceId) => {
                                      const instance = extensionActions.find(
                                        (item) => item.instanceId === instanceId,
                                      );
                                      if (!extensionSlot || !instance) return;
                                      openPanel({
                                        title: `${instance.title}: ${user.username}`,
                                        size: "md",
                                        content: (
                                          <UserExtensionActionPanel
                                            key={`${instanceId}-${user.id}`}
                                            slot={extensionSlot}
                                            instance={instance}
                                            offered={extensionActions}
                                            user={user}
                                          />
                                        ),
                                      });
                                    }}
                                    onEdit={() => {
                                      openPanel({
                                        title: "Edit user",
                                        content: (
                                          <UserFormPanel
                                            key={`edit-user-${user.id}`}
                                            mode="edit"
                                            initialUser={user}
                                            onSuccess={closePanel}
                                          />
                                        ),
                                        size: "md",
                                      });
                                    }}
                                    onManageRoles={() => {
                                      openPanel({
                                        title: "Roles and access",
                                        size: "lg",
                                        content: (
                                          <UserAccessPanel
                                            key={`user-access-${user.id}`}
                                            userId={user.id}
                                            userLabel={user.username}
                                          />
                                        ),
                                      });
                                    }}
                                    onViewSessions={() => {
                                      openPanel({
                                        title: "User sessions",
                                        size: "lg",
                                        content: (
                                          <UserSessionsPanel
                                            key={`user-sessions-${user.id}`}
                                            user={user}
                                            canWrite={canWriteUsers}
                                          />
                                        ),
                                      });
                                    }}
                                    onToggleStatus={() => {
                                      const isEnabled = user.enabled ?? user.isActive ?? false;

                                      openEnableUserModal({
                                        username: user.username,
                                        enabled: isEnabled,
                                        onConfirm: async () => {
                                          try {
                                            await toggleUser({
                                              id: user.id,
                                              enabled: !isEnabled,
                                            }).unwrap();

                                            toast.success({
                                              title: "User updated",
                                              subtitle: `${user.username} ${
                                                isEnabled ? "disabled" : "enabled"
                                              }.`,
                                            });
                                          } catch (err) {
                                            toast.error({
                                              title: "Update failed",
                                              subtitle: getApiErrorMessage(
                                                err,
                                                `Failed to update ${user.username}.`,
                                              ),
                                            });
                                          }
                                        },
                                      });
                                    }}
                                    onSendEmail={
                                      canWriteUsers
                                        ? (kind) => void handleSendEmail(user, kind)
                                        : undefined
                                    }
                                    onDelete={
                                      canWriteUsers ? () => setUserToDelete(user) : undefined
                                    }
                                    onResetPassword={() => {
                                      openResetPasswordModal({
                                        username: user.username,
                                        email: user.email,
                                        onConfirm: async () => {
                                          try {
                                            await resetUserPassword(user.id).unwrap();

                                            toast.success({
                                              title: "Password reset sent",
                                              subtitle: user.email
                                                ? `Reset email sent to ${user.email}.`
                                                : `Password reset started for ${user.username}.`,
                                            });
                                          } catch (err) {
                                            toast.error({
                                              title: "Password reset failed",
                                              subtitle: getApiErrorMessage(
                                                err,
                                                `Failed to reset password for ${user.username}.`,
                                              ),
                                            });
                                          }
                                        },
                                      });
                                    }}
                                  />
                                </RowActionsCell>
                              );
                            }

                            return (
                              <TableCell
                                key={cell.id}
                                className={RESPONSIVE_COLUMN_CLASS[cell.info.header]}
                              >
                                {cell.value}
                              </TableCell>
                            );
                          })}
                        </TableRow>
                      );
                    })}
                  </TableBody>
                </Table>

                <DataTablePagination
                  page={page}
                  pageSize={pageSize}
                  totalItems={filteredUsers.length}
                  onChange={({ page, pageSize }) => {
                    setPage(page);
                    setPageSize(pageSize);
                  }}
                />
              </>
            );
          }}
        </DataTable>
      )}
    </DataTableShell>
  );

  return (
    <div className="users-page">
      {table}
      <DeleteUserModal
        user={userToDelete}
        onClose={() => setUserToDelete(null)}
        onDeleted={(deleted) => {
          setUserToDelete(null);
          toast.success({ title: "User deleted", subtitle: `${deleted.username} was deleted.` });
        }}
      />
    </div>
  );
}
