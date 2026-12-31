import { useEffect, useMemo, useState } from "react";
import {
  Checkbox,
  Dropdown,
  InlineNotification,
  Modal,
  MultiSelect,
  ProgressBar,
  Stack,
} from "@carbon/react";
import {
  healthContextAdminApi,
  rbacApi,
  useGetAssignableUserAccessQuery,
  useReplaceUserHealthContextsMutation,
  useUpdateUserAccessMutation,
} from "@moh-sso/rbac/api";
import type { HealthContextNode, RbacAssignableSystemAccess } from "@moh-sso/rbac/types";

import { useSendUserEmailMutation, useToggleUserMutation } from "../api";
import type { User } from "../types";
import { getApiErrorMessage } from "./api-error";
import { mergeAccess, withDefaultWorkArea } from "./new-user-details";
import { WorkAreaComboBox } from "./NewUserAccessFields";
import {
  areaName,
  enableInvites,
  forEachLimited,
  nameList,
  waitForRateLimit,
} from "./user-directory";
import "./user-components.scss";

export type BulkUserTask = "application" | "workArea" | "invite" | "enable" | "disable";

export type BulkOutcome = {
  task: BulkUserTask;
  /** "Gave CLIMS to" / "Set Masaka district as the work area of" / "Sent an invite to" */
  summary: string;
  done: User[];
  failed: { user: User; reason: string }[];
  skipped: User[];
  /** Why the skipped people were left out. */
  skippedReason: string;
  /** Anything else to tell, such as who was emailed a set-password link. */
  note?: string;
};

type Props = {
  task: BulkUserTask | null;
  users: User[];
  /** Never disabled in bulk: the server refuses it, so it is skipped. */
  currentUserId?: string;
  onClose: () => void;
  onFinished: (outcome: BulkOutcome) => void;
};

/** Requests run a few at a time, so a large selection does not flood the server. */
const CONCURRENT = 4;

/**
 * Changes the server accepts per minute for these tasks (backend ratelimit:
 * RBACSensitiveWritePolicy and UsersEmailActionPolicy). Past it the dialog
 * waits for the next minute.
 */
const PER_MINUTE: Partial<Record<BulkUserTask, number>> = { application: 20, invite: 20 };

type Item = { id: string; text: string };

/** Bulk changes for the selected people: one dialog per task. */
export function UserBulkModal({ task, users, currentUserId, onClose, onFinished }: Props) {
  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState(0);
  const [error, setError] = useState<string | null>(null);
  /** When a pause for the server's rate limit ends. */
  const [pausedUntil, setPausedUntil] = useState<number | null>(null);

  // Grant application
  const { data: assignable, isLoading: loadingApps } = useGetAssignableUserAccessQuery(undefined, {
    skip: task !== "application",
  });
  const systems = useMemo(
    () => (assignable?.systems ?? []).filter((system) => system.roles.some((role) => role.enabled)),
    [assignable],
  );
  const [clientId, setClientId] = useState("");
  const [roles, setRoles] = useState<string[]>([]);
  const system = systems.find((item) => item.clientId === clientId);
  const [loadAccess] = rbacApi.useLazyGetUserAccessProfileQuery();
  const [updateAccess] = useUpdateUserAccessMutation();

  // Set health context
  const [contextId, setContextId] = useState("");
  const [area, setArea] = useState<HealthContextNode | null>(null);
  const [includeBelow, setIncludeBelow] = useState(true);
  const [loadAreas] = healthContextAdminApi.useLazyListUserHealthContextsQuery();
  const [replaceAreas] = useReplaceUserHealthContextsMutation();

  // Resend invite
  const [sendEmail] = useSendUserEmailMutation();
  const withoutEmail = users.filter((user) => !user.email);

  // Enable or disable: only those not already so, and never oneself.
  const [toggleUser] = useToggleUserMutation();
  const toChange =
    task === "enable"
      ? users.filter((user) => !user.isActive)
      : task === "disable"
        ? users.filter((user) => user.isActive && user.id !== currentUserId)
        : [];
  const unchanged = users.filter((user) => !toChange.includes(user));

  useEffect(() => {
    if (task) return;
    setClientId("");
    setRoles([]);
    setContextId("");
    setArea(null);
    setIncludeBelow(true);
    setError(null);
    setProgress(0);
    setPausedUntil(null);
  }, [task]);

  const chooseApplication = (next: RbacAssignableSystemAccess | null) => {
    setClientId(next?.clientId ?? "");
    if (!next) return setRoles([]);
    const enabled = next.roles.filter((role) => role.enabled).map((role) => role.name);
    const access = next.accessRoles.filter((role) => enabled.includes(role));
    setRoles(access.length > 0 ? access : enabled.slice(0, 1));
  };

  const ready =
    !running &&
    users.length > 0 &&
    (task === "application"
      ? Boolean(system) && roles.length > 0
      : task === "workArea"
        ? Boolean(contextId)
        : task === "enable" || task === "disable"
          ? toChange.length > 0
          : users.length > withoutEmail.length);

  const run = async () => {
    if (!task || !ready) return;
    setRunning(true);
    setError(null);
    setProgress(0);
    setPausedUntil(null);
    let finished = 0;

    const toggling = task === "enable" || task === "disable";
    const targets =
      task === "invite" ? users.filter((user) => user.email) : toggling ? toChange : users;
    const skipped = task === "invite" ? withoutEmail : toggling ? unchanged : [];
    const invites: { username: string; onboardingEmail?: string }[] = [];
    let summary = "";

    const result = await forEachLimited(
      targets,
      CONCURRENT,
      async (user) => {
        setPausedUntil(null);
        if (task === "application") {
          const profile = await loadAccess(user.id).unwrap();
          if (!profile.directAccess) throw new Error("Their current access could not be read.");
          await updateAccess({
            userId: user.id,
            data: mergeAccess(profile.directAccess, [], { [clientId]: roles }),
          }).unwrap();
        } else if (task === "workArea") {
          const existing = await loadAreas(user.id).unwrap();
          await replaceAreas({
            targetId: user.id,
            assignments: withDefaultWorkArea(existing, contextId, includeBelow),
          }).unwrap();
        } else if (toggling) {
          const result = await toggleUser({ id: user.id, enabled: task === "enable" }).unwrap();
          invites.push({ username: user.username, onboardingEmail: result.onboardingEmail });
        } else {
          await sendEmail({ id: user.id, kind: "onboarding" }).unwrap();
        }
      },
      {
        pauseAfter: waitForRateLimit,
        onPause: setPausedUntil,
        onSettled: () => {
          finished += 1;
          setProgress(finished);
        },
      },
    );

    if (task === "application") summary = `Gave ${system?.displayName || clientId} to`;
    else if (task === "workArea")
      summary = `Set ${area ? areaName(area.name, area.contextType) : "the work area"} for`;
    else if (task === "enable") summary = "Enabled";
    else if (task === "disable") summary = "Disabled";
    else summary = "Sent an invite to";

    let note: string | undefined;
    if (task === "enable") {
      const { emailed, failed } = enableInvites(invites);
      note = [
        emailed.length ? `Emailed a link to set a password: ${nameList(emailed)}.` : "",
        failed.length
          ? `The email to set a password could not be sent to ${nameList(failed)}; resend it with Resend invite.`
          : "",
      ]
        .filter(Boolean)
        .join(" ");
    }

    setRunning(false);
    setPausedUntil(null);
    onFinished({
      task,
      summary,
      done: result.done,
      failed: result.failed.map(({ item, error: failure }) => ({
        user: item,
        reason: getApiErrorMessage(failure, "It could not be saved."),
      })),
      skipped,
      skippedReason:
        task === "enable"
          ? "already enabled"
          : task === "disable"
            ? "already disabled, or your own account"
            : "no email address",
      note: note || undefined,
    });
  };

  const heading =
    task === "application"
      ? "Grant an application"
      : task === "workArea"
        ? "Set health context"
        : task === "enable"
          ? "Enable users"
          : task === "disable"
            ? "Disable users"
            : "Resend invite";
  const action =
    task === "application"
      ? "Grant application"
      : task === "workArea"
        ? "Set health context"
        : task === "enable"
          ? "Enable"
          : task === "disable"
            ? "Disable"
            : "Send invites";
  const people = `${users.length} ${users.length === 1 ? "person" : "people"}`;
  const total =
    task === "invite"
      ? users.length - withoutEmail.length
      : task === "enable" || task === "disable"
        ? toChange.length
        : users.length;

  const perMinute = task ? PER_MINUTE[task] : undefined;
  const slow = perMinute !== undefined && total > perMinute;

  const roleItems: Item[] = (system?.roles ?? [])
    .filter((role) => role.enabled)
    .map((role) => ({ id: role.name, text: role.displayName || role.name }));

  return (
    <Modal
      open={Boolean(task)}
      modalHeading={heading}
      primaryButtonText={running ? "Working…" : action}
      secondaryButtonText="Cancel"
      primaryButtonDisabled={!ready}
      onRequestClose={() => {
        if (!running) onClose();
      }}
      onRequestSubmit={() => void run().catch((failure) => setError(String(failure)))}
      preventCloseOnClickOutside
      danger={task === "disable"}
      size="sm"
    >
      <Stack gap={5} className="user-bulk-modal">
        <p className="user-bulk-modal__count">{people} selected</p>
        {task === "application" && (
          <>
            <p>
              Each person keeps the access they have; the roles below are added on top. Roles you
              are not allowed to give are refused by the server.
            </p>
            <Dropdown<RbacAssignableSystemAccess>
              id="bulk-application"
              titleText="Application"
              label={loadingApps ? "Loading applications…" : "Choose an application"}
              items={systems}
              selectedItem={system}
              itemToString={(item) => (item ? item.displayName || item.clientId : "")}
              onChange={({ selectedItem }) => chooseApplication(selectedItem ?? null)}
              disabled={running || loadingApps}
            />
            {system && (
              <MultiSelect<Item>
                key={system.clientId}
                id="bulk-application-roles"
                titleText={`${system.displayName || system.clientId} roles`}
                label="Choose roles"
                helperText="Starts with the roles needed to open it."
                items={roleItems}
                initialSelectedItems={roleItems.filter((item) => roles.includes(item.id))}
                itemToString={(item) => item?.text ?? ""}
                onChange={({ selectedItems }) =>
                  setRoles((selectedItems ?? []).map((item) => item.id))
                }
                disabled={running}
              />
            )}
          </>
        )}

        {task === "workArea" && (
          <>
            <p>
              This becomes each person&apos;s default work area, which decides the data they see
              first. Work areas they already have are kept.
            </p>
            <WorkAreaComboBox
              id="bulk-work-area"
              titleText="Health context"
              contextId={contextId}
              onChange={(next, selected) => {
                setContextId(next);
                setArea(selected);
              }}
              disabled={running}
            />
            {area && (
              <Checkbox
                id="bulk-work-area-below"
                labelText={`Include the areas within ${area.name}`}
                checked={includeBelow}
                disabled={running}
                onChange={(_, { checked }) => setIncludeBelow(checked)}
              />
            )}
          </>
        )}

        {task === "invite" && (
          <>
            <p>
              Emails {total === 1 ? "this person" : `these ${total} people`} a link to set their
              password and sign in. Links sent before still work until they expire.
            </p>
            {withoutEmail.length > 0 && (
              <InlineNotification
                kind="warning"
                lowContrast
                hideCloseButton
                title="Some have no email address"
                subtitle={`${nameList(withoutEmail.map((user) => user.username))} will be skipped.`}
              />
            )}
          </>
        )}

        {(task === "enable" || task === "disable") && (
          <>
            <p>
              {task === "enable"
                ? `Enables ${total === 1 ? "this person" : `these ${total} people`}, so they can sign in. Anyone who never set a password is emailed a link to set one.`
                : `Disables ${total === 1 ? "this person" : `these ${total} people`}. They can't sign in to the portal or any application until enabled again.`}
            </p>
            {unchanged.length > 0 && (
              <InlineNotification
                kind="info"
                lowContrast
                hideCloseButton
                title={task === "enable" ? "Some are already enabled" : "Some are left as they are"}
                subtitle={`${nameList(unchanged.map((user) => user.username))} will be skipped.`}
              />
            )}
          </>
        )}

        {slow && !running && (
          <InlineNotification
            kind="info"
            lowContrast
            hideCloseButton
            title="This takes a few minutes"
            subtitle={`The server accepts ${perMinute} of these changes a minute, so ${total} people take about ${Math.ceil(total / perMinute)} minutes. Keep this dialog open until it finishes.`}
          />
        )}
        {running && pausedUntil !== null && (
          <InlineNotification
            kind="info"
            lowContrast
            hideCloseButton
            title="Waiting for the server"
            subtitle={`It accepts ${perMinute ?? "only a few"} of these changes a minute. Continuing at ${new Date(pausedUntil).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" })}; keep this dialog open.`}
          />
        )}
        {running && (
          <ProgressBar
            label={`${progress} of ${total} done`}
            value={progress}
            max={Math.max(total, 1)}
            size="small"
          />
        )}
        {error && (
          <InlineNotification
            kind="error"
            lowContrast
            title="Stopped"
            subtitle={error}
            onCloseButtonClick={() => setError(null)}
          />
        )}
      </Stack>
    </Modal>
  );
}
