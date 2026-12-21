import { Checkbox, ComboBox, FilterableMultiSelect, MultiSelect, Stack } from "@carbon/react";
import { useDeferredValue, useMemo, useState } from "react";
import { useListHealthContextsQuery } from "@moh-sso/rbac/api";
import type { HealthContextNode, RbacAssignableSystemAccess } from "@moh-sso/rbac/types";

type Item = { id: string; text: string };

export type WorkArea = { contextId: string; includeBelow: boolean };

const AREA_RESULTS = 50;
const areaLabel = (item: HealthContextNode) =>
  `${item.name} (${item.contextType.toLowerCase().replace(/_/g, " ")})`;

/** Applications a new account can open, and the roles it has in each. */
export function ApplicationAccessFields({
  systems,
  value,
  onChange,
  disabled,
}: {
  systems: RbacAssignableSystemAccess[];
  value: Record<string, string[]>;
  onChange: (next: Record<string, string[]>) => void;
  disabled: boolean;
}) {
  const appItems = useMemo<Item[]>(
    () =>
      systems
        .filter((system) => system.roles.some((role) => role.enabled))
        .map((system) => ({ id: system.clientId, text: system.displayName || system.clientId })),
    [systems],
  );
  const chosen = appItems.filter((item) => value[item.id]?.length);

  const choose = (selected: Item[]) => {
    const next: Record<string, string[]> = {};
    for (const item of selected) {
      const system = systems.find((s) => s.clientId === item.id);
      if (!system) continue;
      // A newly chosen application starts with the roles that let them open it.
      const enabled = system.roles.filter((role) => role.enabled).map((role) => role.name);
      const opening = system.accessRoles.filter((role) => enabled.includes(role));
      next[item.id] = value[item.id]?.length
        ? value[item.id]
        : opening.length > 0
          ? opening
          : enabled.slice(0, 1);
    }
    onChange(next);
  };

  return (
    <Stack gap={4}>
      <FilterableMultiSelect<Item>
        id="newUserApplications"
        titleText="Applications"
        placeholder="Find applications"
        helperText="Each application starts with the roles needed to open it; adjust them below."
        autoAlign
        items={appItems}
        itemToString={(item) => item?.text ?? ""}
        selectedItems={chosen}
        disabled={disabled || appItems.length === 0}
        onChange={({ selectedItems }) => choose(selectedItems ?? [])}
      />
      {chosen.map((app) => {
        const system = systems.find((s) => s.clientId === app.id);
        if (!system) return null;
        const roleItems: Item[] = system.roles
          .filter((role) => role.enabled)
          .map((role) => ({ id: role.name, text: role.displayName || role.name }));
        return (
          <MultiSelect<Item>
            key={app.id}
            id={`newUserRoles-${app.id}`}
            titleText={`${app.text} roles`}
            label="Choose roles"
            autoAlign
            items={roleItems}
            itemToString={(item) => item?.text ?? ""}
            selectedItems={roleItems.filter((role) => value[app.id]?.includes(role.id))}
            disabled={disabled}
            onChange={({ selectedItems }) => {
              const next = { ...value, [app.id]: (selectedItems ?? []).map((role) => role.id) };
              if (next[app.id].length === 0) delete next[app.id];
              onChange(next);
            }}
          />
        );
      })}
    </Stack>
  );
}

/** Where the person works: one health context, used as their default. */
/** Searches enabled health contexts, bounded as the health-context admin does. */
export function WorkAreaComboBox({
  id,
  titleText,
  helperText,
  placeholder = "Search a region, district or facility",
  size,
  contextId,
  onChange,
  disabled,
}: {
  id: string;
  titleText: string;
  helperText?: string;
  placeholder?: string;
  size?: "sm" | "md" | "lg";
  contextId: string;
  onChange: (contextId: string, area: HealthContextNode | null) => void;
  disabled?: boolean;
}) {
  const { data: contexts = [], isLoading } = useListHealthContextsQuery();
  const [search, setSearch] = useState("");
  const term = useDeferredValue(search).trim().toLowerCase();
  const selected = contexts.find((item) => item.id === contextId) ?? null;
  // Keep the selection listed while searching.
  const items = useMemo(() => {
    const matches: HealthContextNode[] = [];
    for (const item of contexts) {
      if (!item.enabled) continue;
      if (`${item.name} ${item.code} ${item.contextType}`.toLowerCase().includes(term)) {
        matches.push(item);
        if (matches.length === AREA_RESULTS) break;
      }
    }
    if (selected && !matches.some((item) => item.id === selected.id)) matches.unshift(selected);
    return matches;
  }, [contexts, selected, term]);

  return (
    <ComboBox<HealthContextNode>
      id={id}
      titleText={titleText}
      placeholder={isLoading ? "Loading areas…" : placeholder}
      helperText={helperText}
      size={size}
      items={items}
      selectedItem={selected}
      itemToString={(item) => (item ? areaLabel(item) : "")}
      shouldFilterItem={() => true}
      onInputChange={setSearch}
      onChange={({ selectedItem }) => onChange(selectedItem?.id ?? "", selectedItem ?? null)}
      disabled={disabled || isLoading}
    />
  );
}

export function WorkAreaField({
  value,
  onChange,
  disabled,
}: {
  value: WorkArea;
  onChange: (next: WorkArea) => void;
  disabled: boolean;
}) {
  const [area, setArea] = useState<HealthContextNode | null>(null);
  return (
    <Stack gap={3}>
      <WorkAreaComboBox
        id="newUserWorkArea"
        titleText="Work area"
        helperText="Decides which data they see. Leave empty to set it later."
        contextId={value.contextId}
        onChange={(contextId, selected) => {
          setArea(selected);
          onChange({ ...value, contextId });
        }}
        disabled={disabled}
      />
      {value.contextId && area && (
        <Checkbox
          id="newUserWorkAreaBelow"
          labelText={`Include the areas within ${area.name}`}
          checked={value.includeBelow}
          disabled={disabled}
          onChange={(_, { checked }) => onChange({ ...value, includeBelow: checked })}
        />
      )}
    </Stack>
  );
}
