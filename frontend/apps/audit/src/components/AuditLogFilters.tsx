import {
  Button,
  ComboBox,
  DatePicker,
  DatePickerInput,
  Search,
  Stack,
  OverflowMenu,
  OverflowMenuItem,
} from "@carbon/react";

import type { AuditSource, AuditSystem } from "../types";

import "./audit-components.scss";

type SuccessFilter = "true" | "false";

type SuccessOption = {
  id: SuccessFilter;
  label: string;
};

type TextOption = {
  id: string;
  label: string;
};

const SUCCESS_OPTIONS: SuccessOption[] = [
  { id: "true", label: "Success" },
  { id: "false", label: "Failure" },
];

type SourceOption = {
  id: AuditSource;
  label: string;
};

const SOURCE_OPTIONS: SourceOption[] = [
  { id: "portal", label: "Portal" },
  { id: "application", label: "Connected systems" },
];

interface AuditLogFiltersProps {
  /** The window, as RFC 3339 times; `to` is exclusive. */
  from: string;
  to: string;
  action?: string;
  actor?: string;
  module?: string;
  clientId?: string;
  source?: AuditSource;
  userId?: string;
  ip?: string;
  success?: SuccessFilter;
  actionOptions: string[];
  moduleOptions: string[];
  /** Systems in the window; connected ones send their own audit events. */
  systemOptions: AuditSystem[];

  onFromChange: (v: string) => void;
  onToChange: (v: string) => void;
  onActionChange: (v?: string) => void;
  onActorChange: (v?: string) => void;
  onModuleChange: (v?: string) => void;
  onClientChange: (v?: string) => void;
  onSourceChange: (v?: AuditSource) => void;
  onUserChange: (v?: string) => void;
  onIpChange: (v?: string) => void;
  onSuccessChange: (v?: SuccessFilter) => void;
  onClear: () => void;
  onExportLoadedCsv: () => void;
  onExportLoadedJson: () => void;
  onExportFilteredCsv: () => void;
  onExportFilteredJson: () => void;
}

function toRFC3339(d: Date) {
  return d.toISOString();
}

const DAY_MS = 24 * 60 * 60 * 1000;

// The picker's own format, so a placeholder reads like a picked date.
function formatDay(d: Date) {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getMonth() + 1)}/${pad(d.getDate())}/${d.getFullYear()}`;
}

function startOfDay(d: Date) {
  const day = new Date(d);
  day.setHours(0, 0, 0, 0);
  return day;
}

export function AuditLogFilters({
  from,
  to,
  action,
  actor,
  module,
  clientId,
  source,
  userId,
  ip,
  success,
  actionOptions,
  moduleOptions,
  systemOptions,
  onFromChange,
  onToChange,
  onActionChange,
  onActorChange,
  onModuleChange,
  onClientChange,
  onSourceChange,
  onUserChange,
  onIpChange,
  onSuccessChange,
  onClear,
  onExportLoadedCsv,
  onExportLoadedJson,
  onExportFilteredCsv,
  onExportFilteredJson,
}: AuditLogFiltersProps) {
  // The picker stays uncontrolled (a value prop makes it reset after the first
  // pick); its placeholders show the window in use.
  const firstDay = startOfDay(new Date(from));
  const lastDay = startOfDay(new Date(new Date(to).getTime() - 1));
  const actions = actionOptions.map(toTextOption);
  const modules = moduleOptions.map(toTextOption);
  const systems: TextOption[] = systemOptions.map((system) => ({
    id: system.id,
    label: system.connected ? `${system.id} (connected)` : system.id,
  }));

  return (
    <Stack orientation="horizontal" gap={5} className="audit-log-filters">
      <DatePicker
        datePickerType="range"
        onChange={(dates) => {
          // Only a finished range counts. The picker gives midnight at the start
          // of each day and the server's end is exclusive, so the window ends
          // the day after the last one picked. Reporting the shown range back
          // gives the same window, so an echo from the picker changes nothing.
          if (Array.isArray(dates) && dates[0] instanceof Date && dates[1] instanceof Date) {
            const nextFrom = toRFC3339(startOfDay(dates[0]));
            const nextTo = toRFC3339(new Date(startOfDay(dates[1]).getTime() + DAY_MS));
            if (nextFrom !== from) onFromChange(nextFrom);
            if (nextTo !== to) onToChange(nextTo);
          }
        }}
      >
        <DatePickerInput id="audit-from" labelText="From date" placeholder={formatDay(firstDay)} />

        <DatePickerInput id="audit-to" labelText="To date" placeholder={formatDay(lastDay)} />
      </DatePicker>

      <ComboBox
        id="audit-action"
        titleText="Action"
        placeholder="Action"
        className="audit-log-filters__field--lg"
        items={actions}
        itemToString={(item) => item?.label ?? ""}
        selectedItem={actions.find((item) => item.id === action) ?? null}
        onInputChange={(value) => onActionChange(value || undefined)}
        onChange={({ selectedItem }) => {
          onActionChange(selectedItem?.id);
        }}
      />

      <ComboBox
        id="audit-module"
        titleText="Module"
        placeholder="Module"
        className="audit-log-filters__field--md"
        items={modules}
        itemToString={(item) => item?.label ?? ""}
        selectedItem={modules.find((item) => item.id === module) ?? null}
        onInputChange={(value) => onModuleChange(value || undefined)}
        onChange={({ selectedItem }) => {
          onModuleChange(selectedItem?.id);
        }}
      />

      <Search
        id="audit-actor"
        labelText="Actor"
        placeholder="Actor"
        value={actor ?? ""}
        className="audit-log-filters__field--md"
        onChange={(event) => {
          onActorChange(event.target.value || undefined);
        }}
      />

      <ComboBox
        id="audit-client"
        titleText="System"
        placeholder="System"
        className="audit-log-filters__field--lg"
        items={systems}
        itemToString={(item) => item?.label ?? ""}
        selectedItem={systems.find((item) => item.id === clientId) ?? null}
        onInputChange={(value) => {
          // Typing a client ID that isn't listed still filters by it.
          const typed = value.replace(/ \(connected\)$/, "");
          onClientChange(typed || undefined);
        }}
        onChange={({ selectedItem }) => {
          onClientChange(selectedItem?.id);
        }}
      />

      <ComboBox
        id="audit-source"
        titleText="Source"
        placeholder="Source"
        className="audit-log-filters__field--sm"
        items={SOURCE_OPTIONS}
        itemToString={(item) => item?.label ?? ""}
        selectedItem={SOURCE_OPTIONS.find((item) => item.id === source) ?? null}
        onChange={({ selectedItem }) => {
          onSourceChange(selectedItem?.id);
        }}
      />

      <Search
        id="audit-user"
        labelText="User ID"
        placeholder="User ID"
        value={userId ?? ""}
        className="audit-log-filters__field--lg"
        onChange={(event) => {
          onUserChange(event.target.value || undefined);
        }}
      />

      <Search
        id="audit-ip"
        labelText="IP address"
        placeholder="IP address"
        value={ip ?? ""}
        className="audit-log-filters__field--sm"
        onChange={(event) => {
          onIpChange(event.target.value || undefined);
        }}
      />

      <ComboBox
        id="audit-result"
        titleText="Outcome"
        placeholder="Outcome"
        className="audit-log-filters__field--sm"
        items={SUCCESS_OPTIONS}
        itemToString={(item) => item?.label ?? ""}
        selectedItem={SUCCESS_OPTIONS.find((item) => item.id === success) ?? null}
        onChange={({ selectedItem }) => {
          onSuccessChange(selectedItem?.id);
        }}
      />

      <Stack orientation="horizontal" gap={3}>
        <Button kind="ghost" size="md" onClick={onClear}>
          Clear filters
        </Button>

        <OverflowMenu ariaLabel="Export audit logs" flipped>
          <OverflowMenuItem itemText="Export filtered CSV" onClick={onExportFilteredCsv} />
          <OverflowMenuItem itemText="Export filtered JSON" onClick={onExportFilteredJson} />
          <OverflowMenuItem itemText="Export loaded CSV" onClick={onExportLoadedCsv} />
          <OverflowMenuItem itemText="Export loaded JSON" onClick={onExportLoadedJson} />
        </OverflowMenu>
      </Stack>
    </Stack>
  );
}

function toTextOption(value: string): TextOption {
  return {
    id: value,
    label: value,
  };
}
