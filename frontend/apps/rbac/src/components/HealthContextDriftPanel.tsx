import { useMemo, useState } from "react";
import {
  Button,
  Checkbox,
  InlineLoading,
  InlineNotification,
  Search,
  Select,
  SelectItem,
  Tag,
} from "@carbon/react";
import { Close, Renew, TrashCan } from "@carbon/react/icons";

import { formatDateTime, StatTile, StatTileGroup, useModal, useToast } from "@moh-sso/framework";
import {
  useApplyHealthContextSyncMutation,
  useGetHealthContextDriftQuery,
  usePreviewHealthContextSyncMutation,
  useReplaceGroupHealthContextsMutation,
} from "../api";
import type {
  HealthContextDriftReport,
  HealthContextGroupMappingDrift,
  HealthContextNode,
  HealthContextScopeMode,
  HealthContextSyncMapping,
} from "../types";
import { HealthContextPicker } from "./HealthContextPicker";
import { apiError } from "./governance/governance-utils";

type Status = HealthContextGroupMappingDrift["status"];

/** What each problem means, in plain words, and what fixes it. */
const STATUS: Record<
  Exclude<Status, "IN_SYNC">,
  { label: string; tag: "red" | "magenta" | "warm-gray" | "gray"; fixHere: boolean }
> = {
  UNMAPPED: { label: "No context", tag: "red", fixHere: true },
  INACTIVE_CONTEXT: { label: "Context disabled", tag: "magenta", fixHere: true },
  MISSING_KEYCLOAK_LINK: { label: "Not linked to Keycloak", tag: "warm-gray", fixHere: false },
  DISABLED_GROUP: { label: "Group disabled", tag: "gray", fixHere: false },
};

const PAGE = 10;

/** One group, with every mapping row the check returned for it. */
type GroupRow = {
  groupId: string;
  groupPath: string;
  status: Exclude<Status, "IN_SYNC">;
  /** Disabled or stale contexts the group is mapped to now. */
  problemContexts: string[];
  /** Enabled contexts the group is also mapped to, which a replace would remove. */
  healthyContexts: string[];
};

type Pick = { contextNodeId: string; scopeMode: HealthContextScopeMode; replace: boolean };

function splitPath(path: string) {
  const trimmed = path.replace(/\/+$/, "");
  const cut = trimmed.lastIndexOf("/");
  return cut > 0
    ? { name: trimmed.slice(cut + 1), parent: trimmed.slice(0, cut) }
    : { name: trimmed.replace(/^\//, "") || path, parent: "" };
}

function groupRows(report?: HealthContextDriftReport): GroupRow[] {
  if (!report) return [];
  const byGroup = new Map<string, HealthContextGroupMappingDrift[]>();
  for (const item of report.items) {
    byGroup.set(item.groupId, [...(byGroup.get(item.groupId) ?? []), item]);
  }
  const order: Exclude<Status, "IN_SYNC">[] = [
    "UNMAPPED",
    "INACTIVE_CONTEXT",
    "MISSING_KEYCLOAK_LINK",
    "DISABLED_GROUP",
  ];
  const rows: GroupRow[] = [];
  for (const [groupId, items] of byGroup) {
    const problems = items.filter((item) => item.status !== "IN_SYNC");
    if (problems.length === 0) continue;
    // A group's problem is the most serious one among its rows.
    const status = order.find((value) => problems.some((item) => item.status === value))!;
    rows.push({
      groupId,
      groupPath: items[0].groupPath,
      status,
      problemContexts: problems
        .map((item) => item.contextName || item.contextCode || "")
        .filter(Boolean),
      healthyContexts: items
        .filter((item) => item.status === "IN_SYNC")
        .map((item) => item.contextName || item.contextCode || "")
        .filter(Boolean),
    });
  }
  return rows.sort((a, b) => a.groupPath.localeCompare(b.groupPath));
}

function advice(row: GroupRow) {
  const current = row.problemContexts.join(", ");
  switch (row.status) {
    case "UNMAPPED":
      return "Pick the context this group's members work in.";
    case "INACTIVE_CONTEXT":
      return `Mapped to ${current || "a context"}, which is disabled. Pick another context, or enable it.`;
    case "MISSING_KEYCLOAK_LINK":
      return "Open the group under Groups and sync its members, or create it in Keycloak first. Then check again.";
    case "DISABLED_GROUP":
      return current
        ? `Still mapped to ${current}. Enable the group under Groups, or remove the mapping if it is no longer used.`
        : "Enable the group under Groups if it is still used.";
  }
}

export function HealthContextDriftPanel({ contexts }: { contexts: HealthContextNode[] }) {
  const toast = useToast();
  const { openModal, closeModal } = useModal();
  const drift = useGetHealthContextDriftQuery();
  const [previewSync, preview] = usePreviewHealthContextSyncMutation();
  const [applySync, applyState] = useApplyHealthContextSyncMutation();
  const [replaceGroup, removeState] = useReplaceGroupHealthContextsMutation();

  const [picks, setPicks] = useState<Record<string, Pick>>({});
  const [search, setSearch] = useState("");
  const [shown, setShown] = useState(PAGE);

  const rows = useMemo(() => groupRows(drift.data), [drift.data]);
  const term = search.trim().toLowerCase();
  const matches = (row: GroupRow) => !term || row.groupPath.toLowerCase().includes(term);
  const fixable = rows.filter((row) => STATUS[row.status].fixHere && matches(row));
  const elsewhere = rows.filter((row) => !STATUS[row.status].fixHere && matches(row));
  const counts = rows.reduce<Record<string, number>>((acc, row) => {
    acc[row.status] = (acc[row.status] ?? 0) + 1;
    return acc;
  }, {});

  const chosen = Object.entries(picks).filter(([, pick]) => pick.contextNodeId);
  const toMapping = ([groupId, pick]: [string, Pick]): HealthContextSyncMapping => ({
    groupId,
    contextNodeId: pick.contextNodeId,
    scopeMode: pick.scopeMode,
  });
  const allMappings = chosen.map(toMapping);

  const updatePick = (row: GroupRow, values: Partial<Pick>) => {
    setPicks((current) => ({
      ...current,
      [row.groupId]: {
        contextNodeId: current[row.groupId]?.contextNodeId ?? "",
        scopeMode: current[row.groupId]?.scopeMode ?? "NODE_AND_DESCENDANTS",
        // Swapping out a disabled context is the usual intent, unless that would
        // also drop contexts the group still uses.
        replace:
          current[row.groupId]?.replace ??
          (row.status === "INACTIVE_CONTEXT" && row.healthyContexts.length === 0),
        ...values,
      },
    }));
    preview.reset();
  };

  const clearPick = (groupId: string) => {
    setPicks((current) => {
      const next = { ...current };
      delete next[groupId];
      return next;
    });
    preview.reset();
  };

  const runPreview = async () => {
    try {
      await previewSync({ mappings: allMappings, replaceExisting: false }).unwrap();
    } catch (error) {
      toast.error("Preview failed", apiError(error, "Review the picked contexts and try again."));
    }
  };

  const apply = async () => {
    const replacing = chosen.filter(([, pick]) => pick.replace).map(toMapping);
    const adding = chosen.filter(([, pick]) => !pick.replace).map(toMapping);
    try {
      let applied = 0;
      let groups = 0;
      for (const [mappings, replaceExisting] of [
        [replacing, true],
        [adding, false],
      ] as const) {
        if (mappings.length === 0) continue;
        const result = await applySync({ mappings, replaceExisting }).unwrap();
        applied += result.appliedMappings;
        groups += result.affectedGroups;
      }
      closeModal();
      setPicks({});
      preview.reset();
      toast.success("Mappings applied", `${applied} mappings across ${groups} groups.`);
    } catch (error) {
      closeModal();
      toast.error(
        "Mappings not fully applied",
        apiError(error, "Check again to see what changed."),
      );
      void drift.refetch();
    }
  };

  const confirmApply = () => {
    if (!preview.data?.valid || chosen.length === 0) return;
    const replacing = chosen.filter(([, pick]) => pick.replace).length;
    openModal({
      title: "Apply group mappings?",
      content: (
        <p>
          {chosen.length} group{chosen.length === 1 ? "" : "s"} get the context you picked.
          {replacing > 0
            ? ` For ${replacing} of them it replaces the disabled context; their other mappings are removed.`
            : " Their existing mappings stay."}
        </p>
      ),
      primaryAction: { label: "Apply mappings", onClick: apply },
      secondaryAction: { label: "Cancel", onClick: closeModal },
      onClose: closeModal,
    });
  };

  const confirmRemove = (row: GroupRow) => {
    const { name } = splitPath(row.groupPath);
    openModal({
      title: "Remove this group's mappings?",
      content: (
        <p>
          <strong>{name}</strong> is disabled. Remove its health-context mapping
          {row.problemContexts.length > 1 ? "s" : ""} ({row.problemContexts.join(", ")})? Members
          keep any contexts given to them directly.
        </p>
      ),
      primaryAction: {
        label: "Remove mappings",
        kind: "danger",
        onClick: async () => {
          try {
            await replaceGroup({ targetId: row.groupId, assignments: [] }).unwrap();
            closeModal();
            toast.success("Mappings removed", `${name} no longer maps to a health context.`);
            void drift.refetch();
          } catch (error) {
            closeModal();
            toast.error("Mappings not removed", apiError(error, "Try again."));
          }
        },
      },
      secondaryAction: { label: "Cancel", onClick: closeModal },
      onClose: closeModal,
    });
  };

  const after = preview.data?.drift;
  const report = drift.data;
  const allGood = report && rows.length === 0;

  return (
    <div className="rbac-tool__block rbac-tool__block--ruled health-context-drift">
      <div className="rbac-tool__block-header">
        <div>
          <h4>Group mapping check</h4>
          <p className="rbac-tool__hint">
            Every Keycloak group should map to an enabled health context, so its members see the
            right data.
            {report?.generatedAt ? ` Checked ${formatDateTime(report.generatedAt)}.` : ""}
          </p>
        </div>
        <Button
          kind="ghost"
          size="sm"
          renderIcon={Renew}
          disabled={drift.isFetching}
          onClick={() => void drift.refetch()}
        >
          {drift.isFetching ? "Checking…" : "Check again"}
        </Button>
      </div>

      {drift.isLoading ? <InlineLoading description="Checking group mappings" /> : null}
      {drift.isError ? (
        <InlineNotification
          kind="error"
          lowContrast
          hideCloseButton
          title="Check unavailable"
          subtitle="The portal could not inspect group mappings. Try again."
        />
      ) : null}

      {report ? (
        <StatTileGroup label="Group mapping totals">
          <StatTile label="Groups in sync" value={report.inSync} />
          <StatTile label="No context" value={counts.UNMAPPED ?? 0} />
          <StatTile label="Context disabled" value={counts.INACTIVE_CONTEXT ?? 0} />
          <StatTile label="Not linked to Keycloak" value={counts.MISSING_KEYCLOAK_LINK ?? 0} />
          <StatTile label="Group disabled" value={counts.DISABLED_GROUP ?? 0} />
        </StatTileGroup>
      ) : null}

      {allGood ? (
        <InlineNotification
          kind="success"
          lowContrast
          hideCloseButton
          title="All groups are mapped"
          subtitle="Every linked group maps to an enabled health context."
        />
      ) : null}

      {rows.length > PAGE ? (
        <Search
          id="health-context-drift-search"
          labelText="Find a group"
          placeholder="Find a group by path"
          size="md"
          value={search}
          onChange={(event) => {
            setSearch(event.target.value);
            setShown(PAGE);
          }}
        />
      ) : null}

      {fixable.length > 0 ? (
        <div className="health-context-drift__section">
          <div className="rbac-tool__block-header">
            <h5>Pick a context ({fixable.length})</h5>
            {chosen.length > 0 ? (
              <Button
                kind="ghost"
                size="sm"
                onClick={() => {
                  setPicks({});
                  preview.reset();
                }}
              >
                Clear picks
              </Button>
            ) : null}
          </div>
          <ul className="rbac-tool__list">
            {fixable.slice(0, shown).map((row) => {
              const pick = picks[row.groupId];
              const { name, parent } = splitPath(row.groupPath);
              return (
                <li
                  className={`rbac-tool__item health-context-drift__item${pick?.contextNodeId ? " is-picked" : ""}`}
                  key={row.groupId}
                >
                  <div className="health-context-drift__group">
                    <div className="rbac-request-row__summary">
                      <strong>{name}</strong>
                      <Tag size="sm" type={STATUS[row.status].tag}>
                        {STATUS[row.status].label}
                      </Tag>
                    </div>
                    {parent ? <code>{parent}</code> : null}
                    <small>{advice(row)}</small>
                  </div>
                  <HealthContextPicker
                    id={`health-context-drift-context-${row.groupId}`}
                    titleText="Context"
                    contexts={contexts}
                    enabledOnly
                    value={pick?.contextNodeId ?? ""}
                    onChange={(contextNodeId) =>
                      contextNodeId ? updatePick(row, { contextNodeId }) : clearPick(row.groupId)
                    }
                  />
                  <Select
                    id={`health-context-drift-scope-${row.groupId}`}
                    labelText="Covers"
                    value={pick?.scopeMode ?? "NODE_AND_DESCENDANTS"}
                    disabled={!pick?.contextNodeId}
                    onChange={(event) =>
                      updatePick(row, { scopeMode: event.target.value as HealthContextScopeMode })
                    }
                  >
                    <SelectItem value="NODE_AND_DESCENDANTS" text="The context and all inside it" />
                    <SelectItem value="NODE_ONLY" text="The context only" />
                  </Select>
                  {pick?.contextNodeId ? (
                    <Button
                      hasIconOnly
                      kind="ghost"
                      size="sm"
                      renderIcon={Close}
                      iconDescription="Clear this pick"
                      onClick={() => clearPick(row.groupId)}
                    />
                  ) : (
                    <span />
                  )}
                  {row.status === "INACTIVE_CONTEXT" && pick?.contextNodeId ? (
                    <div className="health-context-drift__replace">
                      <Checkbox
                        id={`health-context-drift-replace-${row.groupId}`}
                        labelText={
                          row.healthyContexts.length > 0
                            ? `Replace all its mappings (also removes ${row.healthyContexts.join(", ")})`
                            : "Replace the disabled context"
                        }
                        checked={pick.replace}
                        onChange={(_event, { checked }) => updatePick(row, { replace: checked })}
                      />
                    </div>
                  ) : null}
                </li>
              );
            })}
          </ul>
          {fixable.length > shown ? (
            <Button kind="ghost" size="sm" onClick={() => setShown((value) => value + PAGE)}>
              Show {Math.min(PAGE, fixable.length - shown)} more
            </Button>
          ) : null}

          {after ? (
            <div className="rbac-tool__result" aria-live="polite">
              <strong>After applying</strong>
              <div className="rbac-effective-tags">
                <Tag type="green">{after.inSync} in sync</Tag>
                <Tag type={after.drifted > 0 ? "red" : "gray"}>{after.drifted} need review</Tag>
              </div>
              <small className="rbac-tool__hint">
                {preview.data?.mappingCount} mappings for {preview.data?.affectedGroups} groups.
                Groups whose disabled context is replaced come out in sync once applied.
              </small>
            </div>
          ) : null}

          <div className="rbac-sync-actions">
            <Button
              size="sm"
              kind="secondary"
              disabled={chosen.length === 0 || preview.isLoading}
              onClick={() => void runPreview()}
            >
              {preview.isLoading ? "Previewing…" : "Preview"}
            </Button>
            <Button
              size="sm"
              disabled={!preview.data?.valid || chosen.length === 0 || applyState.isLoading}
              onClick={confirmApply}
            >
              {applyState.isLoading
                ? "Applying…"
                : chosen.length > 0
                  ? `Apply ${chosen.length} mapping${chosen.length === 1 ? "" : "s"}`
                  : "Apply mappings"}
            </Button>
            <small className="rbac-tool__hint">
              {chosen.length === 0
                ? "Pick a context for at least one group."
                : !preview.data
                  ? "Preview before you apply."
                  : ""}
            </small>
          </div>
        </div>
      ) : null}

      {elsewhere.length > 0 ? (
        <div className="health-context-drift__section">
          <h5>Fix outside this page ({elsewhere.length})</h5>
          <ul className="rbac-tool__list">
            {elsewhere.map((row) => {
              const { name, parent } = splitPath(row.groupPath);
              return (
                <li className="rbac-tool__item health-context-drift__elsewhere" key={row.groupId}>
                  <div className="health-context-drift__group">
                    <div className="rbac-request-row__summary">
                      <strong>{name}</strong>
                      <Tag size="sm" type={STATUS[row.status].tag}>
                        {STATUS[row.status].label}
                      </Tag>
                    </div>
                    {parent ? <code>{parent}</code> : null}
                    <small>{advice(row)}</small>
                  </div>
                  {row.status === "DISABLED_GROUP" && row.problemContexts.length > 0 ? (
                    <Button
                      kind="danger--ghost"
                      size="sm"
                      renderIcon={TrashCan}
                      disabled={removeState.isLoading}
                      onClick={() => confirmRemove(row)}
                    >
                      Remove mapping
                    </Button>
                  ) : null}
                </li>
              );
            })}
          </ul>
        </div>
      ) : null}

      {report && rows.length > 0 && term && fixable.length + elsewhere.length === 0 ? (
        <p className="rbac-empty">No group matches “{search}”.</p>
      ) : null}
    </div>
  );
}
