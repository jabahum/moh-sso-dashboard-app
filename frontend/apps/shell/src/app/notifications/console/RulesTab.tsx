import {
  Button,
  InlineLoading,
  NumberInput,
  Search,
  Select,
  SelectItem,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableHeader,
  TableRow,
  Tag,
} from "@carbon/react";
import { useMemo, useState } from "react";

import { ErrorState, useToast } from "@moh-sso/ui";

import {
  useGetNotificationRulesQuery,
  useResetNotificationRulesMutation,
  useUpdateNotificationRuleMutation,
} from "./console.api";
import { apiErrorMessage } from "../../api";
import { usePagedRows } from "../../ui-containers/usePagedRows";
import { adminEmailLabel, formatShortDateTime, ruleDiffersFromSuggestion } from "./console.format";
import type { AdminEmailMode, NotificationRule } from "./console.types";

const MODES: { value: AdminEmailMode; text: string }[] = [
  { value: "off", text: "In-app only" },
  { value: "always", text: "Every time" },
  { value: "repeated", text: "When it repeats" },
];

function RepeatEditor({
  rule,
  disabled,
  onSave,
}: {
  rule: NotificationRule;
  disabled: boolean;
  onSave: (count: number, windowMinutes: number) => void;
}) {
  const [count, setCount] = useState(rule.repeat_count);
  const [windowMinutes, setWindowMinutes] = useState(rule.repeat_window_minutes);
  const dirty = count !== rule.repeat_count || windowMinutes !== rule.repeat_window_minutes;
  const valid = count >= 2 && count <= 1000 && windowMinutes >= 1 && windowMinutes <= 10080;

  return (
    <div className="notifications-console__repeat">
      <NumberInput
        id={`notifications-rule-count-${rule.type}`}
        label="Times"
        size="sm"
        min={2}
        max={1000}
        value={count}
        disabled={disabled}
        onChange={(_event, { value }) => setCount(Number(value))}
      />
      <NumberInput
        id={`notifications-rule-window-${rule.type}`}
        label="Within (minutes)"
        size="sm"
        min={1}
        max={10080}
        value={windowMinutes}
        disabled={disabled}
        onChange={(_event, { value }) => setWindowMinutes(Number(value))}
      />
      {dirty ? (
        <Button
          size="sm"
          kind="tertiary"
          disabled={disabled || !valid}
          onClick={() => onSave(count, windowMinutes)}
        >
          Save
        </Button>
      ) : null}
    </div>
  );
}

export function RulesTab({ canWrite }: { canWrite: boolean }) {
  const toast = useToast();
  const { data: rules = [], isLoading, isError, refetch } = useGetNotificationRulesQuery();
  const [updateRule] = useUpdateNotificationRuleMutation();
  const [resetRules] = useResetNotificationRulesMutation();
  const [savingType, setSavingType] = useState<string | null>(null);
  const [search, setSearch] = useState("");

  const shown = useMemo(() => {
    const term = search.trim().toLowerCase();
    if (!term) return rules;
    return rules.filter((rule) =>
      [rule.label, rule.type, rule.category].some((value) => value.toLowerCase().includes(term)),
    );
  }, [rules, search]);
  const { pageRows: pageRules, pagination } = usePagedRows(shown, { resetKey: search });

  const differing = rules.filter(ruleDiffersFromSuggestion);

  const save = async (
    rule: NotificationRule,
    mode: AdminEmailMode,
    repeatCount = rule.repeat_count,
    repeatWindowMinutes = rule.repeat_window_minutes,
  ) => {
    setSavingType(rule.type);
    try {
      await updateRule({
        type: rule.type,
        admin_email: mode,
        repeat_count: repeatCount,
        repeat_window_minutes: repeatWindowMinutes,
      }).unwrap();
      toast.success({
        title: `${rule.label} saved`,
        subtitle: adminEmailLabel(mode, repeatCount, repeatWindowMinutes),
      });
    } catch (error) {
      toast.error({
        title: `Couldn't save ${rule.label}`,
        subtitle: apiErrorMessage(error, "Try again in a moment."),
      });
    } finally {
      setSavingType(null);
    }
  };

  const reset = async (types: string[], title: string) => {
    try {
      await resetRules(types).unwrap();
      toast.success({ title });
    } catch {
      toast.error({ title: "Couldn't reset the rules" });
    }
  };

  if (isError) {
    return (
      <ErrorState
        title="Couldn't load the rules"
        description="Try again in a moment."
        primaryAction={{ label: "Retry", onClick: refetch }}
      />
    );
  }
  if (isLoading) {
    return <InlineLoading description="Loading rules…" />;
  }

  return (
    <div className="notifications-console__rules">
      <div className="notifications-console__rules-intro">
        <p className="notifications-console__muted">
          Every notification is shown in the portal. These rules decide which ones are also emailed
          to the admin address. Changes apply within 30 seconds.
        </p>
        {canWrite && differing.length > 0 ? (
          <Button
            size="sm"
            kind="tertiary"
            onClick={() =>
              reset(
                differing.map((rule) => rule.type),
                "All rules are back to the suggestions",
              )
            }
          >
            Use all suggestions ({differing.length})
          </Button>
        ) : null}
      </div>

      <Search
        id="notifications-rules-search"
        labelText="Search rules"
        placeholder="Notification, type or category"
        size="md"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />

      <TableContainer className="notifications-console__table moh-table">
        <Table size="lg" aria-label="Notification rules">
          <TableHead>
            <TableRow>
              <TableHeader>Notification</TableHeader>
              <TableHeader>Last 7 days</TableHeader>
              <TableHeader>Email to admins</TableHeader>
              <TableHeader>Suggested</TableHeader>
            </TableRow>
          </TableHead>
          <TableBody>
            {pageRules.map((rule) => {
              const differs = ruleDiffersFromSuggestion(rule);
              const saving = savingType === rule.type;
              return (
                <TableRow key={rule.type}>
                  <TableCell>
                    <strong className="notifications-console__rule-label">{rule.label}</strong>
                    <div className="notifications-console__meta">
                      {rule.action_needed ? (
                        <Tag type="red" size="sm">
                          Action needed
                        </Tag>
                      ) : null}
                      <span>{rule.category}</span>
                      <code>{rule.type}</code>
                    </div>
                  </TableCell>
                  <TableCell>
                    {rule.last_week}
                    {rule.last_sent_at ? (
                      <div className="notifications-console__muted notifications-console__nowrap">
                        Last {formatShortDateTime(rule.last_sent_at)}
                      </div>
                    ) : null}
                  </TableCell>
                  <TableCell>
                    <Select
                      id={`notifications-rule-mode-${rule.type}`}
                      className="notifications-console__mode-select"
                      labelText={`Email to admins for ${rule.label}`}
                      hideLabel
                      size="sm"
                      value={rule.admin_email}
                      disabled={!canWrite || saving}
                      onChange={(event) => save(rule, event.target.value as AdminEmailMode)}
                    >
                      {MODES.map((mode) => (
                        <SelectItem key={mode.value} value={mode.value} text={mode.text} />
                      ))}
                    </Select>
                    {rule.admin_email === "repeated" ? (
                      <RepeatEditor
                        key={`${rule.repeat_count}-${rule.repeat_window_minutes}`}
                        rule={rule}
                        disabled={!canWrite || saving}
                        onSave={(count, windowMinutes) =>
                          save(rule, "repeated", count, windowMinutes)
                        }
                      />
                    ) : null}
                    {rule.customized && rule.updated_by ? (
                      <div className="notifications-console__muted">
                        Changed by {rule.updated_by}
                        {rule.updated_at ? `, ${formatShortDateTime(rule.updated_at)}` : ""}
                      </div>
                    ) : null}
                  </TableCell>
                  <TableCell>
                    {adminEmailLabel(rule.suggested_admin_email)}
                    {canWrite && differs ? (
                      <div>
                        <Button
                          size="sm"
                          kind="ghost"
                          disabled={saving}
                          onClick={() =>
                            reset([rule.type], `${rule.label} is back to the suggestion`)
                          }
                        >
                          Use suggestion
                        </Button>
                      </div>
                    ) : null}
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
        {pagination}
      </TableContainer>
    </div>
  );
}
