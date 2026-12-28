import { useState } from "react";
import { Button, InlineNotification, Tag, TextInput } from "@carbon/react";

import { useDecideAccessRequestMutation } from "../api";
import { formatDateTime, PermissionGuard, PERMISSIONS, useToast } from "@moh-sso/framework";
import type { RbacAccessRequest } from "../types";

type AccessRequestsPanelProps = {
  accessRequests: RbacAccessRequest[];
};

type Decision = "approved" | "rejected";

const STATUS_TAG: Record<string, "blue" | "green" | "red" | "gray"> = {
  pending: "blue",
  approved: "green",
  rejected: "red",
  cancelled: "gray",
};

function requesterName(request: RbacAccessRequest) {
  return request.username || request.email || request.userId || "Unknown user";
}

function errorMessage(err: unknown, fallback: string) {
  const data = (err as { data?: { error?: { message?: string } } })?.data;
  return data?.error?.message || fallback;
}

export function AccessRequestsPanel({ accessRequests }: AccessRequestsPanelProps) {
  const [decideAccessRequest] = useDecideAccessRequestMutation();
  const toast = useToast();
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [deciding, setDeciding] = useState<string | null>(null);
  const [failure, setFailure] = useState<{ id: string; text: string } | null>(null);

  const pending = accessRequests.filter((request) => request.status === "pending");
  const decided = accessRequests.filter((request) => request.status !== "pending").slice(0, 20);

  const decide = async (request: RbacAccessRequest, decision: Decision) => {
    setDeciding(request.id);
    setFailure(null);
    try {
      await decideAccessRequest({
        id: request.id,
        decision,
        data: { note: notes[request.id]?.trim() ?? "" },
      }).unwrap();
      toast.success({
        title: decision === "approved" ? "Request approved" : "Request rejected",
        subtitle:
          decision === "approved"
            ? `${requesterName(request)} now has ${request.requestedRole} on ${request.systemClientId}.`
            : `${requesterName(request)} will see that the request was rejected.`,
      });
    } catch (err) {
      setFailure({
        id: request.id,
        text: errorMessage(
          err,
          decision === "approved"
            ? "The role could not be given, so the request is still pending. Try again."
            : "The request could not be updated. Try again.",
        ),
      });
    } finally {
      setDeciding(null);
    }
  };

  return (
    <section
      className="rbac-governance-wide rbac-tool"
      aria-labelledby="rbac-access-requests-title"
    >
      <header className="rbac-tool__header">
        <h3 id="rbac-access-requests-title">Access requests</h3>
        <p>People asking for a role on a system. Approving gives them the role at once.</p>
      </header>
      <small className="rbac-tool__count">
        {pending.length === 0
          ? "No requests are waiting for review."
          : `${pending.length} waiting for review.`}
      </small>

      <div className="rbac-effective-stack">
        {pending.map((request) => (
          <article
            className="rbac-request-row"
            key={request.id}
            aria-label={`Request from ${requesterName(request)}`}
          >
            <div className="rbac-request-row__summary">
              <strong>{requesterName(request)}</strong>
              <Tag type="blue">
                {request.systemClientId}: {request.requestedRole}
              </Tag>
              {request.sourceClientId ? (
                <Tag type="gray">Asked from {request.sourceClientId}</Tag>
              ) : null}
              <small>{formatDateTime(request.createdAt)}</small>
            </div>
            {request.reason ? <p className="rbac-request-row__reason">“{request.reason}”</p> : null}
            <PermissionGuard permission={PERMISSIONS.rbacRolesWrite}>
              <TextInput
                id={`access-request-note-${request.id}`}
                labelText="Note to the requester (optional)"
                size="sm"
                maxLength={500}
                value={notes[request.id] ?? ""}
                disabled={deciding === request.id}
                onChange={(event) =>
                  setNotes((current) => ({ ...current, [request.id]: event.target.value }))
                }
              />
              {failure?.id === request.id && (
                <InlineNotification
                  kind="error"
                  lowContrast
                  hideCloseButton
                  title="Not done"
                  subtitle={failure.text}
                />
              )}
              <div className="rbac-sync-actions">
                <Button
                  size="sm"
                  kind="primary"
                  disabled={deciding === request.id}
                  onClick={() => decide(request, "approved")}
                >
                  Approve and give role
                </Button>
                <Button
                  size="sm"
                  kind="danger--tertiary"
                  disabled={deciding === request.id}
                  onClick={() => decide(request, "rejected")}
                >
                  Reject
                </Button>
              </div>
            </PermissionGuard>
          </article>
        ))}
      </div>

      {decided.length > 0 && (
        <>
          <h4 className="rbac-request-history__title">Recently decided</h4>
          <div className="rbac-effective-stack">
            {decided.map((request) => (
              <div className="rbac-request-row" key={request.id}>
                <div className="rbac-request-row__summary">
                  <span>{requesterName(request)}</span>
                  <Tag type="gray">
                    {request.systemClientId}: {request.requestedRole}
                  </Tag>
                  <Tag type={STATUS_TAG[request.status] ?? "gray"}>{request.status}</Tag>
                </div>
                {request.decisionNote ? <small>{request.decisionNote}</small> : null}
              </div>
            ))}
          </div>
        </>
      )}
    </section>
  );
}
