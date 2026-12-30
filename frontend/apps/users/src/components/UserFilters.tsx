import { Button, Checkbox, Dropdown } from "@carbon/react";

import { WorkAreaComboBox } from "./NewUserAccessFields";
import "./user-components.scss";

interface FilterOption {
  id: string;
  label: string;
}

const STATUS_OPTIONS: FilterOption[] = [
  { id: "all", label: "All statuses" },
  { id: "active", label: "Active" },
  { id: "disabled", label: "Disabled" },
  { id: "invite-pending", label: "Invite pending" },
];

interface UserFiltersProps {
  onReset: () => void;
  status: string;
  neverLoggedIn: boolean;
  hasActiveFilters?: boolean;
  onStatusChange: (v: string) => void;
  onToggleNeverLoggedIn: () => void;
  /** Organisations found on the listed users; the filter is hidden when there are none. */
  organisations?: string[];
  organisation?: string;
  onOrganisationChange?: (v: string) => void;
  /** Present only when the admin may see who has which application. */
  application?: {
    options: { clientId: string; displayName: string }[];
    value: string;
    onChange: (clientId: string) => void;
  };
  /** Present only when the admin may read health contexts. */
  workArea?: { contextId: string; onChange: (contextId: string) => void };
}

export function UserFilters({
  onReset,
  status,
  neverLoggedIn,
  hasActiveFilters = true,
  onStatusChange,
  onToggleNeverLoggedIn,
  organisations = [],
  organisation = "all",
  onOrganisationChange,
  workArea,
  application,
}: UserFiltersProps) {
  const applicationOptions: FilterOption[] = [
    { id: "all", label: "All applications" },
    ...(application?.options ?? []).map((app) => ({ id: app.clientId, label: app.displayName })),
  ];
  const organisationOptions: FilterOption[] = [
    { id: "all", label: "All organisations" },
    ...organisations.map((name) => ({ id: name, label: name })),
  ];

  return (
    <div className="user-filters">
      {/* Status */}
      <Dropdown
        id="user-status-filter"
        label="Status"
        titleText="Status"
        size="md"
        items={STATUS_OPTIONS}
        selectedItem={STATUS_OPTIONS.find((option) => option.id === status) ?? null}
        itemToString={(item) => item?.label ?? ""}
        className="user-filters__field--status"
        onChange={({ selectedItem }) => {
          if (selectedItem) onStatusChange(selectedItem.id);
        }}
      />

      {/* Organisation */}
      {onOrganisationChange && organisations.length > 0 && (
        <Dropdown
          id="user-organisation-filter"
          label="Organisation"
          titleText="Organisation"
          size="md"
          items={organisationOptions}
          selectedItem={organisationOptions.find((option) => option.id === organisation) ?? null}
          itemToString={(item) => item?.label ?? ""}
          className="user-filters__field--organisation"
          onChange={({ selectedItem }) => {
            if (selectedItem) onOrganisationChange(selectedItem.id);
          }}
        />
      )}

      {/* Application */}
      {application && application.options.length > 0 && (
        <Dropdown
          id="user-application-filter"
          label="Application"
          titleText="Application"
          size="md"
          items={applicationOptions}
          selectedItem={
            applicationOptions.find((option) => option.id === application.value) ?? null
          }
          itemToString={(item) => item?.label ?? ""}
          className="user-filters__field--application"
          onChange={({ selectedItem }) => {
            if (selectedItem) application.onChange(selectedItem.id);
          }}
        />
      )}

      {/* Work area: the place and everywhere within it */}
      {workArea && (
        <div className="user-filters__field--area">
          <WorkAreaComboBox
            id="user-work-area-filter"
            titleText="Health context"
            placeholder="Any area"
            size="md"
            contextId={workArea.contextId}
            onChange={(contextId) => workArea.onChange(contextId)}
          />
        </div>
      )}

      {/* Never logged in */}
      <div className="user-filters__field--checkbox">
        <Checkbox
          id="user-never-logged-in-filter"
          labelText="No recorded login"
          checked={neverLoggedIn}
          onChange={() => onToggleNeverLoggedIn()}
        />
      </div>

      <Button kind="ghost" size="md" disabled={!hasActiveFilters} onClick={onReset}>
        Clear filters
      </Button>
    </div>
  );
}
