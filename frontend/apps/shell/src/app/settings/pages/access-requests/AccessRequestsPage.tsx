import { useMemo, useState } from "react";
import {
  Button,
  Dropdown,
  InlineLoading,
  InlineNotification,
  Tag,
  TextArea,
  Tile,
} from "@carbon/react";
import { Send } from "@carbon/react/icons";

import {
  useCancelMyAccessRequestMutation,
  useGetAccessRequestOptionsQuery,
  useGetMyAccessRequestsQuery,
  useRequestAccessMutation,
} from "@/app/api";

import {
  describeRequest,
  MAX_REASON,
  roleLabel,
  rolesToRequest,
  sortRequests,
  STATUS_LABELS,
  systemsToRequest,
  type RequestableRole,
  type RequestableSystem,
} from "./access-requests-model";

const STATUS_TAG: Record<string, "blue" | "green" | "red" | "gray"> = {
  pending: "blue",
  approved: "green",
  rejected: "red",
  cancelled: "gray",
};

function apiMessage(err: unknown, fallback: string) {
  const data = (err as { data?: { error?: { message?: string } } })?.data;
  return data?.error?.message || fallback;
}

function formatDate(value: string) {
  // Postgres text timestamps: "2026-12-21 16:02:40.12+00".
  const date = new Date(value.replace(" ", "T").replace(/([+-]\d\d)$/, "$1:00"));
  return Number.isNaN(date.getTime())
    ? value
    : date.toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" });
}

export default function AccessRequestsPage() {
  const { data: requests = [], isLoading: loadingRequests } = useGetMyAccessRequestsQuery();
  const {
    data: systems = [],
    isLoading: loadingOptions,
    isError: optionsFailed,
  } = useGetAccessRequestOptionsQuery();
  const [requestAccess, { isLoading: sending }] = useRequestAccessMutation();
  const [cancelRequest] = useCancelMyAccessRequestMutation();

  const [clientId, setClientId] = useState<string | null>(null);
  const [roleName, setRoleName] = useState<string | null>(null);
  const [reason, setReason] = useState("");
  const [notice, setNotice] = useState<{ kind: "success" | "error"; text: string } | null>(null);
  const [withdrawing, setWithdrawing] = useState<string | null>(null);
  // Remounts the form's dropdowns to clear them after a request is sent.
  const [formKey, setFormKey] = useState(0);

  const available = useMemo(() => systemsToRequest(systems, requests), [systems, requests]);
  const system = available.find((s) => s.clientId === clientId);
  const roles = useMemo(() => rolesToRequest(system, requests), [system, requests]);
  const role = roles.find((r) => r.name === roleName);
  const sorted = useMemo(() => sortRequests(requests), [requests]);
  const reasonTooLong = reason.trim().length > MAX_REASON;

  const submit = async () => {
    if (!system || !role || !reason.trim() || reasonTooLong) return;
    setNotice(null);
    try {
      await requestAccess({
        systemClientId: system.clientId,
        requestedRole: role.name,
        reason: reason.trim(),
      }).unwrap();
      setNotice({
        kind: "success",
        text: `Your request for ${roleLabel(role)} on ${system.displayName} was sent. You will see the decision here.`,
      });
      setClientId(null);
      setRoleName(null);
      setReason("");
      setFormKey((key) => key + 1);
    } catch (err) {
      setNotice({
        kind: "error",
        text: apiMessage(err, "The request could not be sent. Try again."),
      });
    }
  };

  const withdraw = async (id: string) => {
    setWithdrawing(id);
    setNotice(null);
    try {
      await cancelRequest(id).unwrap();
      setNotice({ kind: "success", text: "Your request was withdrawn." });
    } catch (err) {
      setNotice({ kind: "error", text: apiMessage(err, "The request could not be withdrawn.") });
    } finally {
      setWithdrawing(null);
    }
  };

  return (
    <div className="settings-page">
      <div className="settings-page__header">
        <h2>Access requests</h2>
        <p className="settings-page__description">
          Ask for a role in an application. An administrator reviews it, and once approved you can
          use the application the next time you sign in.
        </p>
      </div>

      {notice && (
        <InlineNotification
          kind={notice.kind}
          lowContrast
          title={notice.kind === "success" ? "Done" : "Not sent"}
          subtitle={notice.text}
          onClose={() => setNotice(null)}
        />
      )}

      <Tile className="settings-card">
        <h3>Request access</h3>
        {loadingOptions ? (
          <InlineLoading description="Loading applications…" />
        ) : optionsFailed ? (
          <p>Applications could not be loaded. Reload the page to try again.</p>
        ) : available.length === 0 ? (
          <p>There is nothing more to request: you have, or have asked for, every role on offer.</p>
        ) : (
          <div className="access-request-form" key={formKey}>
            <Dropdown<RequestableSystem>
              id="access-request-application"
              titleText="Application"
              label="Choose an application"
              items={available}
              itemToString={(item) => item?.displayName ?? ""}
              selectedItem={system}
              onChange={({ selectedItem }) => {
                setClientId(selectedItem?.clientId ?? null);
                setRoleName(null);
              }}
            />
            <Dropdown<RequestableRole>
              id="access-request-role"
              titleText="Role"
              label={system ? "Choose a role" : "Choose an application first"}
              items={roles}
              disabled={!system}
              itemToString={(item) => (item ? roleLabel(item) : "")}
              selectedItem={role}
              helperText={role?.description}
              onChange={({ selectedItem }) => setRoleName(selectedItem?.name ?? null)}
            />
            <TextArea
              id="access-request-reason"
              labelText="Why do you need it?"
              helperText="Say what you will use it for, so the reviewer can decide."
              rows={3}
              maxCount={MAX_REASON}
              enableCounter
              invalid={reasonTooLong}
              invalidText={`Keep it to ${MAX_REASON} characters.`}
              value={reason}
              onChange={(event) => setReason(event.target.value)}
            />
            <Button
              renderIcon={Send}
              disabled={!system || !role || !reason.trim() || reasonTooLong || sending}
              onClick={submit}
            >
              {sending ? "Sending…" : "Send request"}
            </Button>
          </div>
        )}
      </Tile>

      <Tile className="settings-card">
        <h3>Your requests</h3>
        {loadingRequests ? (
          <InlineLoading description="Loading your requests…" />
        ) : sorted.length === 0 ? (
          <p>You have not asked for access yet.</p>
        ) : (
          <ul className="access-request-list" aria-label="Your requests">
            {sorted.map((request) => {
              const { application, role: requestedRole } = describeRequest(request, systems);
              return (
                <li key={request.id} className="access-request-list__item">
                  <div className="access-request-list__summary">
                    <strong>
                      {requestedRole} on {application}
                    </strong>
                    <Tag type={STATUS_TAG[request.status] ?? "gray"}>
                      {STATUS_LABELS[request.status] ?? request.status}
                    </Tag>
                  </div>
                  <small>Asked {formatDate(request.createdAt)}</small>
                  {request.decisionNote && request.status !== "pending" ? (
                    <p className="access-request-list__note">{request.decisionNote}</p>
                  ) : null}
                  {request.status === "approved" ? (
                    <small>If you do not see it yet, sign out and in again.</small>
                  ) : null}
                  {request.status === "pending" ? (
                    <Button
                      kind="ghost"
                      size="sm"
                      disabled={withdrawing === request.id}
                      onClick={() => withdraw(request.id)}
                    >
                      Withdraw
                    </Button>
                  ) : null}
                </li>
              );
            })}
          </ul>
        )}
      </Tile>
    </div>
  );
}
