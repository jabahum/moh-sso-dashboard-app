import {
  Button,
  DataTable,
  Link,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  TableSelectAll,
  TableSelectRow,
} from "@carbon/react";
import { Add } from "@carbon/react/icons";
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
import { AccountRequestsPanel } from "../components/account-requests-panel";
import { UserFormPanel } from "../components/create-user-panel";
import { useEnableUserModal } from "../components/useEnableUserModal";
import { useResetPasswordModal } from "../components/useResetPasswordModal";
import { UserFilters } from "../components/UserFilters";
import {
  useListAccountRequestsQuery,
  useListUsersQuery,
  useListWorkAreaUserIdsQuery,
  useListUserApplicationsQuery,
  useListUserWorkAreasQuery,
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
import { UserBulkModal, type BulkOutcome, type BulkUserTask } from "../components/UserBulkModals";
import {
  displayName,
  enableInvites,
  nameList,
  nextSort,
  SIGN_UP_LABELS,
  signUpState,
  sortUsers,
  workAreaSummary,
  type UserSort,
  type UserSortKey,
  type UserWorkArea,
} from "../components/user-directory";

/* -----------------------------
 * Table headers
 * ----------------------------- */
const ALL_HEADERS = [
  { key: "username", header: "User" },
  { key: "organisation", header: "Organisation" },
  { key: "applications", header: "Applications" },
  { key: "healthContext", header: "Health context" },
  { key: "phone", header: "Phone" },
  { key: "status", header: "Status" },
  { key: "lastLogin", header: "Last sign-in" },
  { key: "actions", header: "" },
  { key: "raw", header: "" },
];

/* Columns the table can sort by, and the order each sorts in. */
const SORTABLE: Record<string, UserSortKey | undefined> = {
  username: "name",
  lastLogin: "lastLogin",
};

/* Lower-priority columns are hidden on narrow screens so Status stays visible. */
const RESPONSIVE_COLUMN_CLASS: Record<string, string | undefined> = {
  organisation: "users-table__col--hide-md",
  applications: "users-table__col--hide-lg",
  healthContext: "users-table__col--hide-md",
  phone: "users-table__col--hide-lg",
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
  // Requests from the public account request form, waiting for review.
  const { data: waitingRequests = [] } = useListAccountRequestsQuery("pending", {
    skip: !canWriteUsers,
    pollingInterval: 120_000,
  });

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
  const canSeeApplications = granted.includes("rbac:read");
  const canGrantApplications = canSeeApplications && granted.includes("rbac:roles:write");
  const canSetWorkArea = canFilterByArea && granted.includes("health_contexts:assign");
  const [applicationFilter, setApplicationFilter] = useState("all");
  const [sort, setSort] = useState<UserSort | null>(null);
  const [bulkTask, setBulkTask] = useState<BulkUserTask | null>(null);
  const [bulkUsers, setBulkUsers] = useState<User[]>([]);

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

  const { data: userApplications, isError: applicationsFailed } = useListUserApplicationsQuery(
    undefined,
    { skip: !canSeeApplications },
  );
  const applicationNames = useMemo(
    () =>
      new Map((userApplications?.applications ?? []).map((app) => [app.clientId, app.displayName])),
    [userApplications],
  );
  const { data: workAreaList, isError: workAreasFailed } = useListUserWorkAreasQuery(undefined, {
    skip: !canFilterByArea,
  });
  const workAreas = useMemo(() => {
    const byUser = new Map<string, UserWorkArea[]>();
    for (const area of workAreaList ?? []) {
      byUser.set(area.userId, [...(byUser.get(area.userId) ?? []), area]);
    }
    return byUser;
  }, [workAreaList]);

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
  }, [
    statusFilter,
    roleFilter,
    neverLoggedIn,
    search,
    organisationFilter,
    areaFilter,
    applicationFilter,
  ]);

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
      if (statusFilter === "invite-pending") {
        const state = signUpState(u);
        if (state !== "invite-pending" && state !== "invited-when-enabled") return false;
      }
      if (neverLoggedIn && u.lastLoginAt) return false;
      if (roleFilter !== "all" && !u.realmRoles?.includes(roleFilter)) return false;
      if (
        organisationFilter !== "all" &&
        u.organisation?.trim().toLowerCase() !== organisationFilter.toLowerCase()
      )
        return false;
      if (areaFilter && !areaUsers.has(u.id)) return false;
      if (
        applicationFilter !== "all" &&
        !userApplications?.users[u.id]?.includes(applicationFilter)
      )
        return false;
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
    applicationFilter,
    userApplications,
  ]);
  const sortedUsers = useMemo(() => sortUsers(filteredUsers, sort), [filteredUsers, sort]);

  /* -----------------------------
   * Pagination
   * ----------------------------- */
  const paginatedUsers = useMemo(() => {
    const start = (page - 1) * pageSize;
    return sortedUsers.slice(start, start + pageSize);
  }, [sortedUsers, page, pageSize]);

  /* -----------------------------
   * Rows
   * ----------------------------- */
  const headers = ALL_HEADERS.filter(
    (h) =>
      (h.key !== "applications" || canSeeApplications) &&
      (h.key !== "healthContext" || canFilterByArea),
  );
  const rows = paginatedUsers.map((u) => ({
    id: u.id,
    username: displayName(u),
    organisation: u.organisation || "—",
    applications: applicationsFailed
      ? "Unavailable"
      : (userApplications?.users[u.id] ?? [])
          .map((clientId) => applicationNames.get(clientId) ?? clientId)
          .join(", ") || "—",
    healthContext: workAreasFailed ? "Unavailable" : workAreaSummary(workAreas.get(u.id)).label,
    phone: formatPhone(u.phoneNumber) || "—",
    status: (u.enabled ?? u.isActive) ? "Active" : "Disabled",
    lastLogin: u.lastLoginAt ? formatDateTime(u.lastLoginAt) : "Not recorded",
    actions: "",
    raw: u,
  }));

  const openUser = (user: User) => {
    if (canWriteUsers) {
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
    } else {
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
    }
  };

  const reportBulk = (outcome: BulkOutcome) => {
    setBulkTask(null);
    const people = (list: User[]) => list.map((user) => displayName(user));
    const count = (n: number) => `${n} ${n === 1 ? "person" : "people"}`;
    const done = outcome.done.length ? `${outcome.summary} ${nameList(people(outcome.done))}.` : "";
    const skipped = outcome.skipped.length
      ? ` Skipped ${nameList(people(outcome.skipped))}: no email address.`
      : "";
    if (outcome.failed.length === 0) {
      toast.success({
        title: `Done for ${count(outcome.done.length)}`,
        subtitle: `${done}${skipped}`.trim(),
      });
      return;
    }
    const [first] = outcome.failed;
    toast.warning({
      title: `${count(outcome.failed.length)} not changed`,
      subtitle: `${done} Not done for ${nameList(people(outcome.failed.map((f) => f.user)))}${
        outcome.failed.length === 1 ? `: ${first.reason}` : ` (first reason: ${first.reason})`
      }.${skipped}`.trim(),
      timeout: 0,
    });
  };

  const clearFilters = () => {
    setSearch("");
    setStatusFilter("all");
    setRoleFilter("all");
    setNeverLoggedIn(false);
    setOrganisationFilter("all");
    setAreaFilter("");
    setApplicationFilter("all");
  };

  const hasActiveFilters =
    search.trim() !== "" ||
    statusFilter !== "all" ||
    roleFilter !== "all" ||
    neverLoggedIn ||
    organisationFilter !== "all" ||
    areaFilter !== "" ||
    applicationFilter !== "all";

  if (isLoading) return <PageLoading description="Loading users…" />;

  const userActions = canWriteUsers ? (
    <>
      <Button
        kind="ghost"
        onClick={() =>
          openPanel({
            title: "Account requests",
            size: "lg",
            content: <AccountRequestsPanel />,
          })
        }
      >
        {waitingRequests.length > 0
          ? `Account requests (${waitingRequests.length})`
          : "Account requests"}
      </Button>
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
          application={
            canSeeApplications && userApplications
              ? {
                  options: userApplications.applications,
                  value: applicationFilter,
                  onChange: setApplicationFilter,
                }
              : undefined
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

                      const results = await Promise.all(
                        selectedUsers.map(async (u) => ({
                          username: u.username,
                          ...(await toggleUser({ id: u.id, enabled: true }).unwrap()),
                        })),
                      );
                      const { emailed, failed } = enableInvites(results);
                      const parts = [`${selectedUsers.length} user(s) enabled.`];
                      if (emailed.length > 0)
                        parts.push(`Emailed a link to set a password: ${nameList(emailed)}.`);
                      if (failed.length > 0) {
                        parts.push(
                          `The email to set a password could not be sent to ${nameList(failed)}; resend it with Resend invite.`,
                        );
                        toast.warning({ title: "Users enabled", subtitle: parts.join(" "), timeout: 0 });
                      } else {
                        toast.success({ title: "Users enabled", subtitle: parts.join(" ") });
                      }
                    } catch {
                      toast.error({
                        title: "Enable failed",
                        subtitle: "Some users could not be enabled.",
                      });
                    } finally {
                      setBulkAction(null);
                    }
                  }}
                  onGrantApplication={
                    canGrantApplications
                      ? () => {
                          setBulkUsers(selectedUsers);
                          setBulkTask("application");
                        }
                      : undefined
                  }
                  onSetWorkArea={
                    canSetWorkArea
                      ? () => {
                          setBulkUsers(selectedUsers);
                          setBulkTask("workArea");
                        }
                      : undefined
                  }
                  onResendInvite={
                    canWriteUsers
                      ? () => {
                          setBulkUsers(selectedUsers);
                          setBulkTask("invite");
                        }
                      : undefined
                  }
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
                            {...(SORTABLE[h.key]
                              ? {
                                  isSortable: true,
                                  isSortHeader: sort?.key === SORTABLE[h.key],
                                  sortDirection:
                                    sort && sort.key === SORTABLE[h.key] ? sort.direction : "NONE",
                                  onClick: () =>
                                    setSort((current) =>
                                      nextSort(current, SORTABLE[h.key] as UserSortKey),
                                    ),
                                }
                              : {})}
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
                                      <Link
                                        href="#"
                                        className="users-table__name users-table__name-link"
                                        onClick={(event) => {
                                          event.preventDefault();
                                          openUser(user);
                                        }}
                                      >
                                        {name || user.username}
                                      </Link>
                                      {name && name !== user.username && (
                                        <span className="users-table__secondary">
                                          {user.username}
                                        </span>
                                      )}
                                      {user.email && (
                                        <span className="users-table__secondary">{user.email}</span>
                                      )}
                                    </div>
                                  </div>
                                </TableCell>
                              );
                            }

                            if (cell.info.header === "organisation") {
                              return (
                                <TableCell
                                  key={cell.id}
                                  className={RESPONSIVE_COLUMN_CLASS.organisation}
                                >
                                  {user.organisation || user.jobTitle ? (
                                    <div className="users-table__cell-stack">
                                      <span>{user.organisation || "—"}</span>
                                      {user.jobTitle && (
                                        <span className="users-table__secondary">
                                          {user.jobTitle}
                                        </span>
                                      )}
                                    </div>
                                  ) : (
                                    "—"
                                  )}
                                </TableCell>
                              );
                            }

                            if (cell.info.header === "healthContext") {
                              const area = workAreasFailed
                                ? { label: "Unavailable", note: undefined }
                                : workAreaSummary(workAreas.get(user.id));
                              return (
                                <TableCell
                                  key={cell.id}
                                  className={RESPONSIVE_COLUMN_CLASS.healthContext}
                                >
                                  <div className="users-table__cell-stack">
                                    <span>{area.label}</span>
                                    {area.note && (
                                      <span className="users-table__secondary">{area.note}</span>
                                    )}
                                  </div>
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

                            if (cell.info.header === "status") {
                              return (
                                <TableCell key={cell.id}>
                                  <div className="users-table__cell-stack">
                                    <TableStatusTag status={String(cell.value)} />
                                    {signUpState(user) ? (
                                      <span className="users-table__secondary">
                                        {SIGN_UP_LABELS[signUpState(user)!]}
                                      </span>
                                    ) : (
                                      !user.emailVerified && (
                                        <span className="users-table__secondary">
                                          Email not verified
                                        </span>
                                      )
                                    )}
                                  </div>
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
                                            const result = await toggleUser({
                                              id: user.id,
                                              enabled: !isEnabled,
                                            }).unwrap();

                                            if (result.onboardingEmail === "failed") {
                                              toast.warning({
                                                title: "User updated",
                                                subtitle: `${user.username} enabled, but the email to set a password could not be sent; resend it from their actions.`,
                                                timeout: 0,
                                              });
                                            } else {
                                              toast.success({
                                                title: "User updated",
                                                subtitle:
                                                  result.onboardingEmail === "sent"
                                                    ? `${user.username} enabled and emailed a link to set their password.`
                                                    : `${user.username} ${isEnabled ? "disabled" : "enabled"}.`,
                                              });
                                            }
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
      <UserBulkModal
        key={bulkTask ? `${bulkTask}:${bulkUsers.map((user) => user.id).join(",")}` : "closed"}
        task={bulkTask}
        users={bulkUsers}
        onClose={() => setBulkTask(null)}
        onFinished={reportBulk}
      />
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
