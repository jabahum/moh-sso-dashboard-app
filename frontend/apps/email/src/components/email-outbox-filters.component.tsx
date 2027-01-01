import { Button, Dropdown } from "@carbon/react";
import "../pages/email-outbox.scss";

type Option = {
  id: string;
  label: string;
};

type EmailOutboxFiltersProps<TStatus extends string> = {
  status: TStatus;
  statusOptions: readonly Option[];

  onStatusChange: (value: TStatus) => void;
  onReset: () => void;
};

export function EmailOutboxFilters<TStatus extends string>({
  status,
  statusOptions,
  onStatusChange,
  onReset,
}: EmailOutboxFiltersProps<TStatus>) {
  const statusItems: Option[] = [...statusOptions];

  return (
    <div className="email-outbox-filter-grid">
      <Dropdown
        id="email-status-filter"
        titleText="Status"
        label="Status"
        items={statusItems}
        itemToString={(item) => item?.label ?? ""}
        selectedItem={statusItems.find((item) => item.id === status)}
        onChange={({ selectedItem }) => {
          if (selectedItem) {
            onStatusChange(selectedItem.id as TStatus);
          }
        }}
      />

      <Button kind="ghost" size="md" onClick={onReset}>
        Clear filters
      </Button>
    </div>
  );
}
