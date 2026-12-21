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

import { useSendUserEmailMutation } from "../api";
import type { User } from "../types";
import { getApiErrorMessage } from "./api-error";
import { mergeAccess, withDefaultWorkArea } from "./new-user-details";
import { WorkAreaComboBox } from "./NewUserAccessFields";
import { areaName, forEachLimited, nameList } from "./user-directory";
import "./user-components.scss";

export type BulkUserTask = "application" | "workArea" | "invite";

export type BulkOutcome = {
  task: BulkUserTask;
  /** "Gave CLIMS to" / "Set Masaka district as the work area of" / "Sent an invite to" */
  summary: string;
  done: User[];
  failed: { user: User; reason: string }[];
  skipped: User[];
};

type Props = {
  task: BulkUserTask | null;
  users: User[];
  onClose: () => void;
  onFinished: (outcome: BulkOutcome) => void;
};

/** Requests run a few at a time, so a large selection does not flood the server. */
const CONCURRENT = 4;

type Item = { id: string; text: string };

/** Bulk changes for the selected people: one dialog per task. */
export function UserBulkModal({ task, users, onClose, onFinished }: Props) {
  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState(0);
  const [error, setError] = useState<string | null>(null);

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

  useEffect(() => {
    if (task) return;
    setClientId("");
    setRoles([]);
    setContextId("");
    setArea(null);
    setIncludeBelow(true);
    setError(null);
    setProgress(0);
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
        : users.length > withoutEmail.length);

  const run = async () => {
    if (!task || !ready) return;
    setRunning(true);
    setError(null);
    setProgress(0);
    let finished = 0;
    const step = async (work: () => Promise<void>) => {
      try {
        await work();
      } finally {
        finished += 1;
        setProgress(finished);
      }
    };

    const targets = task === "invite" ? users.filter((user) => user.email) : users;
    const skipped = task === "invite" ? withoutEmail : [];
    let summary = "";

    const result = await forEachLimited(targets, CONCURRENT, (user) =>
      step(async () => {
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
        } else {
          await sendEmail({ id: user.id, kind: "onboarding" }).unwrap();
        }
      }),
    );

    if (task === "application") summary = `Gave ${system?.displayName || clientId} to`;
    else if (task === "workArea")
      summary = `Set ${area ? areaName(area.name, area.contextType) : "the work area"} for`;
    else summary = "Sent an invite to";

    setRunning(false);
    onFinished({
      task,
      summary,
      done: result.done,
      failed: result.failed.map(({ item, error: failure }) => ({
        user: item,
        reason: getApiErrorMessage(failure, "It could not be saved."),
      })),
      skipped,
    });
  };

  const heading =
    task === "application"
      ? "Grant an application"
      : task === "workArea"
        ? "Set health context"
        : "Resend invite";
  const action =
    task === "application"
      ? "Grant application"
      : task === "workArea"
        ? "Set health context"
        : "Send invites";
  const people = `${users.length} ${users.length === 1 ? "person" : "people"}`;
  const total = task === "invite" ? users.length - withoutEmail.length : users.length;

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
