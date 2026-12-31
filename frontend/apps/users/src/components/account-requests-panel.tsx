import { useMemo, useState } from "react";
import {
  Button,
  Checkbox,
  ContentSwitcher,
  InlineLoading,
  InlineNotification,
  Stack,
  Switch,
  Tag,
  TextArea,
  TextInput,
} from "@carbon/react";
import { ArrowLeft } from "@carbon/react/icons";
import { formatDateTime, useAuthorization, useToast } from "@moh-sso/framework";
import { useGetAssignableUserAccessQuery } from "@moh-sso/rbac/api";

import {
  useApproveAccountRequestMutation,
  useGetAccountRequestChoicesQuery,
  useListAccountRequestsQuery,
  useRejectAccountRequestMutation,
} from "../api";
import type { AccountRequest, AccountRequestFormChoices } from "../types";
import { ApplicationAccessFields, WorkAreaField, type WorkArea } from "./NewUserAccessFields";
import {
  applicationNames,
  approvalMessage,
  initialApplications,
  offeredSystems,
  usernameProblem,
} from "./account-request-review";
import "./user-components.scss";

const STATUS_TAG: Record<string, "blue" | "green" | "red"> = {
  pending: "blue",
  approved: "green",
  rejected: "red",
};

function apiMessage(err: unknown, fallback: string) {
  const data = (err as { data?: { error?: { message?: string } } })?.data;
  return data?.error?.message || fallback;
}

const fullName = (request: AccountRequest) => `${request.firstName} ${request.lastName}`;

/** Requests from the public account request form, and their review. */
export function AccountRequestsPanel() {
  const [view, setView] = useState<"pending" | "">("pending");
  const [openId, setOpenId] = useState<string | null>(null);
  const { data: requests = [], isLoading, isError } = useListAccountRequestsQuery(view);
  const { data: choices } = useGetAccountRequestChoicesQuery();
  const open = requests.find((request) => request.id === openId);

  if (open && open.status === "pending") {
    return (
      <AccountRequestReview
        key={open.id}
        request={open}
        choices={choices}
        onBack={() => setOpenId(null)}
      />
    );
  }

  return (
    <Stack gap={5}>
      <p>
        People without an account ask for one on the portal&apos;s request form. Nothing is created
        until you approve: approving creates the account, gives the applications and work area you
        choose, and emails them a link to set their password.
      </p>
      <ContentSwitcher
        size="sm"
        selectedIndex={view === "pending" ? 0 : 1}
        onChange={({ index }) => setView(index === 0 ? "pending" : "")}
      >
        <Switch name="pending" text="Waiting for review" />
        <Switch name="all" text="All requests" />
      </ContentSwitcher>

      {isLoading ? (
        <InlineLoading description="Loading requests…" />
      ) : isError ? (
        <InlineNotification
          kind="error"
          lowContrast
          hideCloseButton
          title="Requests could not be loaded"
          subtitle="Reload the page to try again."
        />
      ) : requests.length === 0 ? (
        <p>{view === "pending" ? "No requests are waiting for review." : "No requests yet."}</p>
      ) : (
        <ul className="account-request-list" aria-label="Account requests">
          {requests.map((request) => (
            <li key={request.id} className="account-request-list__item">
              <div className="account-request-list__summary">
                <strong>{fullName(request)}</strong>
                <Tag type={STATUS_TAG[request.status] ?? "gray"} size="sm">
                  {request.status === "pending" ? "Waiting" : request.status}
                </Tag>
              </div>
              <small>
                {request.jobTitle} · {request.organisation} · {request.district}
              </small>
              <small>
                {applicationNames(request.applications, choices?.applications ?? []).join(", ")} ·
                asked {formatDateTime(request.createdAt)}
              </small>
              {request.status !== "pending" && request.decisionNote ? (
                <small>Note: {request.decisionNote}</small>
              ) : null}
              {request.status === "pending" ? (
                <Button kind="tertiary" size="sm" onClick={() => setOpenId(request.id)}>
                  Review
                </Button>
              ) : null}
            </li>
          ))}
        </ul>
      )}
    </Stack>
  );
}

function AccountRequestReview({
  request,
  choices,
  onBack,
}: {
  request: AccountRequest;
  choices?: AccountRequestFormChoices;
  onBack: () => void;
}) {
  const toast = useToast();
  const { permissions } = useAuthorization();
  const granted: readonly string[] = permissions;
  const canAssignArea =
    granted.includes("health_contexts:assign") && granted.includes("health_contexts:read");

  const { data: assignable, isLoading: loadingSystems } = useGetAssignableUserAccessQuery();
  const systems = useMemo(
    () => offeredSystems(assignable?.systems ?? [], choices?.applications ?? []),
    [assignable?.systems, choices?.applications],
  );

  const [username, setUsername] = useState(request.suggestedUsername ?? "");
  const [applications, setApplications] = useState<Record<string, string[]> | null>(null);
  const [workArea, setWorkArea] = useState<WorkArea>({
    contextId: request.suggestedWorkArea?.contextId ?? "",
    includeBelow: true,
  });
  const [note, setNote] = useState("");
  const [emailDecision, setEmailDecision] = useState(true);
  const [failure, setFailure] = useState<string | null>(null);
  const [approve, { isLoading: approving }] = useApproveAccountRequestMutation();
  const [reject, { isLoading: rejecting }] = useRejectAccountRequestMutation();
  const busy = approving || rejecting;

  // Start from the applications asked for once the roles are known.
  const chosen = applications ?? initialApplications(request.applications, systems);
  const usernameError = username ? usernameProblem(username) : null;

  const doApprove = async () => {
    const problem = usernameProblem(username);
    if (problem) {
      setFailure(problem);
      return;
    }
    setFailure(null);
    try {
      const result = await approve({
        id: request.id,
        data: {
          username: username.trim().toLowerCase(),
          applications: chosen,
          workArea: canAssignArea && workArea.contextId ? workArea : undefined,
          note: note.trim(),
        },
      }).unwrap();
      const message = approvalMessage(result);
      if (message.kind === "success")
        toast.success({ title: message.title, subtitle: message.subtitle });
      else toast.warning({ title: message.title, subtitle: message.subtitle, timeout: 0 });
      onBack();
    } catch (err) {
      setFailure(
        apiMessage(err, "The account could not be created. The request is still waiting."),
      );
    }
  };

  const doReject = async () => {
    setFailure(null);
    try {
      await reject({ id: request.id, note: note.trim(), emailApplicant: emailDecision }).unwrap();
      toast.success({
        title: "Request rejected",
        subtitle: emailDecision
          ? `No account was created. ${request.email} was emailed the decision.`
          : `No account was created, and ${request.email} was not emailed.`,
      });
      onBack();
    } catch (err) {
      setFailure(apiMessage(err, "The request could not be rejected. Try again."));
    }
  };

  const answers: [string, string][] = [
    ["Name", fullName(request)],
    ["Email", request.email],
    ["Phone number", request.phoneNumber],
    ["Job title", request.jobTitle],
    ["District", request.district],
    ["Organisation category", request.organisationCategory],
    ["Organisation", request.organisation],
    [
      "Applications asked for",
      applicationNames(request.applications, choices?.applications ?? []).join(", "),
    ],
    ["Asked", formatDateTime(request.createdAt)],
  ];

  return (
    <Stack gap={5}>
      <Button kind="ghost" size="sm" renderIcon={ArrowLeft} onClick={onBack} disabled={busy}>
        All requests
      </Button>
      <dl className="account-request-answers" aria-label="Their answers">
        {answers.map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>

      <TextInput
        id="accountRequestUsername"
        labelText="Username"
        helperText="Suggested from their email; change it if it is taken."
        value={username}
        invalid={Boolean(usernameError)}
        invalidText={usernameError ?? undefined}
        disabled={busy}
        onChange={(event) => setUsername(event.target.value)}
      />
      {canAssignArea && <WorkAreaField value={workArea} disabled={busy} onChange={setWorkArea} />}
      {request.suggestedWorkArea === undefined && canAssignArea ? (
        <small>No work area matches {request.district}; choose one or leave it to set later.</small>
      ) : null}
      {loadingSystems ? (
        <InlineLoading description="Loading applications…" />
      ) : (
        <ApplicationAccessFields
          systems={systems}
          value={chosen}
          disabled={busy}
          onChange={setApplications}
        />
      )}
      <TextArea
        id="accountRequestNote"
        labelText="Note (optional)"
        helperText="Kept with the decision. If you reject the request and email the decision, it is included."
        rows={2}
        maxCount={500}
        enableCounter
        value={note}
        disabled={busy}
        onChange={(event) => setNote(event.target.value)}
      />
      <Checkbox
        id="accountRequestEmailDecision"
        labelText="If I reject it, email the decision to this address"
        helperText="Untick for a request that looks made up: anyone can type someone else's email into the form."
        checked={emailDecision}
        disabled={busy}
        onChange={(_, { checked }) => setEmailDecision(checked)}
      />
      {failure && (
        <InlineNotification
          kind="error"
          lowContrast
          hideCloseButton
          title="Not done"
          subtitle={failure}
        />
      )}
      <div className="account-request-actions">
        <Button onClick={doApprove} disabled={busy || loadingSystems}>
          {approving ? "Creating account…" : "Approve and create account"}
        </Button>
        <Button kind="danger--tertiary" onClick={doReject} disabled={busy}>
          Reject
        </Button>
      </div>
    </Stack>
  );
}
