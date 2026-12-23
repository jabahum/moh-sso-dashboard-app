import {
  Button,
  ContentSwitcher,
  InlineNotification,
  Select,
  SelectItem,
  Switch,
  Tag,
  TextArea,
  TextInput,
} from "@carbon/react";
import { useMemo, useState } from "react";

import { formatDateTime, PermissionGuard, PERMISSIONS, useToast } from "@moh-sso/framework";
import {
  useCreateChangeRequestMutation,
  useDecideChangeRequestMutation,
  useListChangeRequestsQuery,
  usePreviewRbacChangeMutation,
} from "../api";
import type { RbacChangePreview, RbacChangeRequest } from "../types";
import { apiError, humanize } from "./governance/governance-utils";

/** The changes the backend has risk rules for, and what each one acts on. */
const ACTIONS: { value: string; label: string; resourceType: string; needsPermission?: boolean }[] =
  [
    {
      value: "add-permission",
      label: "Add a permission to a role",
      resourceType: "system-role",
      needsPermission: true,
    },
    {
      value: "remove-permission",
      label: "Remove a permission from a role",
      resourceType: "system-role",
      needsPermission: true,
    },
    { value: "delete-role", label: "Delete a role", resourceType: "system-role" },
    {
      value: "bulk-remove-permission",
      label: "Remove a permission from many roles",
      resourceType: "permission",
      needsPermission: true,
    },
    { value: "disable-system", label: "Disable a system", resourceType: "system" },
    { value: "import-prune", label: "Prune records missing from a seed", resourceType: "seed" },
  ];

const RESOURCE_LABEL: Record<string, string> = {
  "system-role": "Role ID or name",
  permission: "Roles affected (IDs or names)",
  system: "System client ID",
  seed: "Seed or ticket reference",
};

const STATUS_TAG: Record<string, "blue" | "green" | "red" | "purple" | "gray"> = {
  pending: "blue",
  approved: "green",
  applied: "purple",
  rejected: "red",
};

type Filter = "pending" | "all";

const emptyForm = {
  action: ACTIONS[0].value,
  resourceId: "",
  systemClientId: "",
  permissionKey: "",
  reason: "",
};

export function ChangeRequestsPanel() {
  const toast = useToast();
  const { data: requests = [], isLoading } = useListChangeRequestsQuery();
  const [previewChange, { isLoading: previewing }] = usePreviewRbacChangeMutation();
  const [createChangeRequest, { isLoading: creating }] = useCreateChangeRequestMutation();
  const [decideChangeRequest] = useDecideChangeRequestMutation();

  const [form, setForm] = useState(emptyForm);
  const [preview, setPreview] = useState<RbacChangePreview | null>(null);
  const [filter, setFilter] = useState<Filter>("pending");
  const [deciding, setDeciding] = useState<string | null>(null);

  const action = ACTIONS.find((item) => item.value === form.action) ?? ACTIONS[0];
  const ready =
    form.resourceId.trim() !== "" && (!action.needsPermission || form.permissionKey.trim() !== "");

  const update = (patch: Partial<typeof emptyForm>) => {
    setForm((current) => ({ ...current, ...patch }));
    setPreview(null);
  };

  const payload = () => ({
    action: action.value,
    resourceType: action.resourceType,
    resourceId: form.resourceId.trim(),
    systemClientId: form.systemClientId.trim() || undefined,
    permissionKey: form.permissionKey.trim() || undefined,
  });

  const runPreview = async () => {
    try {
      const result = await previewChange(payload()).unwrap();
      setPreview(result);
      return result;
    } catch (error) {
      toast.error("Risk check failed", apiError(error, "Try again."));
      return null;
    }
  };

  const handleCreate = async () => {
    // Every request carries a risk level, so check the risk first if it has not been checked.
    const risk = preview ?? (await runPreview());
    if (!risk) return;
    try {
      await createChangeRequest({
        action: action.value,
        resourceType: action.resourceType,
        resourceId: form.resourceId.trim(),
        riskLevel: risk.riskLevel,
        reason: form.reason.trim(),
        payload: {
          systemClientId: form.systemClientId.trim(),
          permissionKey: form.permissionKey.trim(),
        },
      }).unwrap();
      toast.success("Change request created", "It is waiting for another admin to review it.");
      setForm(emptyForm);
      setPreview(null);
      setFilter("pending");
    } catch (error) {
      toast.error("Request not created", apiError(error, "Try again."));
    }
  };

  const handleDecision = async (
    request: RbacChangeRequest,
    decision: "approved" | "rejected" | "applied",
  ) => {
    setDeciding(request.id);
    try {
      await decideChangeRequest({
        id: request.id,
        decision,
        data: { note: `Marked ${decision} from RBAC console` },
      }).unwrap();
      toast.success(
        `Request ${decision}`,
        `${humanize(request.action)} · ${request.resourceId || request.resourceType}`,
      );
    } catch (error) {
      toast.error("Request not updated", apiError(error, "Try again."));
    } finally {
      setDeciding(null);
    }
  };

  const pendingCount = requests.filter((request) => request.status === "pending").length;
  const shown = useMemo(() => {
    const list =
      filter === "pending" ? requests.filter((request) => request.status === "pending") : requests;
    return [...list].sort((a, b) => (b.createdAt ?? "").localeCompare(a.createdAt ?? ""));
  }, [requests, filter]);

  return (
    <section className="rbac-governance-wide rbac-tool" aria-labelledby="rbac-changes-title">
      <header className="rbac-tool__header">
        <h3 id="rbac-changes-title">Change requests</h3>
        <p>Propose a risky RBAC change so another admin can review it before anyone applies it.</p>
      </header>

      <div className="rbac-tool__split">
        <div className="rbac-tool__block">
          <h4>New request</h4>
          <Select
            id="rbac-change-action"
            labelText="Change"
            value={form.action}
            onChange={(event) => update({ action: event.target.value })}
          >
            {ACTIONS.map((item) => (
              <SelectItem key={item.value} value={item.value} text={item.label} />
            ))}
          </Select>
          <TextInput
            id="rbac-change-resource"
            labelText={RESOURCE_LABEL[action.resourceType] ?? "Resource"}
            value={form.resourceId}
            onChange={(event) => update({ resourceId: event.target.value })}
          />
          <div className="rbac-tool__pair">
            <TextInput
              id="rbac-change-system"
              labelText="System client ID (optional)"
              placeholder="outbreak-management"
              value={form.systemClientId}
              onChange={(event) => update({ systemClientId: event.target.value })}
            />
            {action.needsPermission ? (
              <TextInput
                id="rbac-change-permission"
                labelText="Permission key"
                placeholder="users:read"
                value={form.permissionKey}
                onChange={(event) => update({ permissionKey: event.target.value })}
              />
            ) : null}
          </div>
          <TextArea
            id="rbac-change-reason"
            labelText="Reason"
            helperText="Tell the reviewer why this change is needed."
            rows={3}
            value={form.reason}
            onChange={(event) => setForm((current) => ({ ...current, reason: event.target.value }))}
          />

          {preview && (
            <div className="rbac-tool__result" aria-live="polite">
              <div className="rbac-effective-tags">
                <Tag
                  type={
                    preview.highRisk
                      ? "red"
                      : preview.riskLevel === "medium"
                        ? "warm-gray"
                        : "green"
                  }
                >
                  {humanize(preview.riskLevel)} risk
                </Tag>
                {preview.permissionsAdded.map((key) => (
                  <Tag key={`add-${key}`} type="green">
                    + {key}
                  </Tag>
                ))}
                {preview.permissionsRemoved.map((key) => (
                  <Tag key={`remove-${key}`} type="red">
                    − {key}
                  </Tag>
                ))}
              </div>
              {preview.warnings.map((warning) => (
                <InlineNotification
                  key={warning}
                  kind={preview.highRisk ? "warning" : "info"}
                  lowContrast
                  hideCloseButton
                  title={preview.highRisk ? "High risk" : "Note"}
                  subtitle={warning}
                />
              ))}
            </div>
          )}

          <div className="rbac-sync-actions">
            <Button size="sm" kind="secondary" disabled={!ready || previewing} onClick={runPreview}>
              {previewing ? "Checking…" : "Check risk"}
            </Button>
            <PermissionGuard permission={PERMISSIONS.rbacWrite}>
              <Button
                size="sm"
                disabled={!ready || !form.reason.trim() || creating}
                onClick={handleCreate}
              >
                {creating ? "Creating…" : "Create request"}
              </Button>
            </PermissionGuard>
          </div>
        </div>

        <div className="rbac-tool__block">
          <div className="rbac-tool__block-header">
            <h4>Requests</h4>
            <ContentSwitcher
              size="sm"
              selectedIndex={filter === "pending" ? 0 : 1}
              onChange={({ name }) => setFilter(name as Filter)}
            >
              <Switch name="pending" text={`Waiting (${pendingCount})`} />
              <Switch name="all" text={`All (${requests.length})`} />
            </ContentSwitcher>
          </div>

          {isLoading ? (
            <p className="rbac-empty">Loading requests…</p>
          ) : shown.length === 0 ? (
            <p className="rbac-empty rbac-empty--card">
              {filter === "pending"
                ? "No requests are waiting for review."
                : "No change requests yet."}
            </p>
          ) : (
            <ul className="rbac-tool__list">
              {shown.map((request) => (
                <li className="rbac-tool__item" key={request.id}>
                  <div className="rbac-request-row__summary">
                    <strong>{humanize(request.action)}</strong>
                    <Tag size="sm" type={STATUS_TAG[request.status] ?? "gray"}>
                      {humanize(request.status)}
                    </Tag>
                    <Tag size="sm" type={request.riskLevel === "high" ? "red" : "gray"}>
                      {humanize(request.riskLevel)} risk
                    </Tag>
                  </div>
                  <small>
                    {request.resourceId || request.resourceType}
                    {request.createdAt ? ` · ${formatDateTime(request.createdAt)}` : ""}
                  </small>
                  {request.reason ? (
                    <p className="rbac-request-row__reason">“{request.reason}”</p>
                  ) : null}
                  {request.decisionNote ? <small>{request.decisionNote}</small> : null}
                  <PermissionGuard permission={PERMISSIONS.rbacWrite}>
                    {request.status === "pending" && (
                      <div className="rbac-sync-actions">
                        <Button
                          size="sm"
                          disabled={deciding === request.id}
                          onClick={() => handleDecision(request, "approved")}
                        >
                          Approve
                        </Button>
                        <Button
                          size="sm"
                          kind="danger--tertiary"
                          disabled={deciding === request.id}
                          onClick={() => handleDecision(request, "rejected")}
                        >
                          Reject
                        </Button>
                      </div>
                    )}
                    {request.status === "approved" && (
                      <div className="rbac-sync-actions">
                        <Button
                          size="sm"
                          kind="tertiary"
                          disabled={deciding === request.id}
                          onClick={() => handleDecision(request, "applied")}
                        >
                          Mark applied
                        </Button>
                      </div>
                    )}
                  </PermissionGuard>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </section>
  );
}
