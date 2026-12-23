import { Button, InlineLoading, Toggle } from "@carbon/react";
import { useState } from "react";

import { useToast } from "@moh-sso/ui";

import {
  useGetNotificationRulesQuery,
  useResetNotificationRulesMutation,
  useUpdateNotificationRuleMutation,
} from "./console.api";
import { adminEmailLabel, ruleDiffersFromSuggestion, severityLabel } from "./console.format";
import type { NotificationRule } from "./console.types";

const SHOWN = 4;

/** The busiest notification types from the last week, with quick email switches. */
export function NoisiestPanel({
  canWrite,
  onShowAllRules,
}: {
  canWrite: boolean;
  onShowAllRules: () => void;
}) {
  const toast = useToast();
  const { data: rules = [], isLoading, isError } = useGetNotificationRulesQuery();
  const [updateRule] = useUpdateNotificationRuleMutation();
  const [resetRules, { isLoading: applying }] = useResetNotificationRulesMutation();
  const [savingType, setSavingType] = useState<string | null>(null);

  const busiest = rules.filter((rule) => rule.last_week > 0).slice(0, SHOWN);
  const differing = busiest.filter(ruleDiffersFromSuggestion);

  const toggle = async (rule: NotificationRule, on: boolean) => {
    setSavingType(rule.type);
    try {
      await updateRule({
        type: rule.type,
        admin_email: on ? "always" : "off",
      }).unwrap();
      toast.success({
        title: on ? `${rule.label}: email on` : `${rule.label}: in-app only`,
      });
    } catch {
      toast.error({ title: `Couldn't change ${rule.label}` });
    } finally {
      setSavingType(null);
    }
  };

  const applySuggestions = async () => {
    try {
      await resetRules(differing.map((rule) => rule.type)).unwrap();
      toast.success({ title: "Suggestions applied" });
    } catch {
      toast.error({ title: "Couldn't apply the suggestions" });
    }
  };

  return (
    <aside
      className="notifications-console__noisiest moh-card"
      aria-labelledby="notifications-noisiest-title"
    >
      <div className="moh-card__header">
        <div>
          <h4 id="notifications-noisiest-title">Noisiest notifications</h4>
          <p>
            What admins received most in the last 7 days. Email only the ones someone has to act on;
            the rest stay in the portal.
          </p>
        </div>
      </div>

      <div className="moh-card__body">
        {isLoading ? <InlineLoading description="Loading…" /> : null}
        {isError ? <p className="notifications-console__error">Couldn't load the rules.</p> : null}
        {!isLoading && !isError && busiest.length === 0 ? (
          <p className="notifications-console__muted">Nothing was sent in the last 7 days.</p>
        ) : null}

        <span id="notifications-noisiest-email-label" className="cds--visually-hidden">
          Email admins about
        </span>
        <ul className="notifications-console__noisiest-list">
          {busiest.map((rule) => {
            const differs = ruleDiffersFromSuggestion(rule);
            return (
              <li key={rule.type}>
                <div className="notifications-console__noisiest-head">
                  <div>
                    <strong id={`notifications-noisiest-${rule.type}-name`}>{rule.label}</strong>
                    <span className="notifications-console__muted">
                      {rule.action_needed ? "Action needed" : severityLabel(rule.severity)} ·{" "}
                      {rule.last_week} last week
                    </span>
                  </div>
                  <Toggle
                    id={`notifications-noisiest-${rule.type}`}
                    className="notifications-console__toggle"
                    size="sm"
                    // Carbon shows a hidden labelText beside the switch, so the
                    // name comes from the visible title instead.
                    aria-labelledby={`notifications-noisiest-email-label notifications-noisiest-${rule.type}-name`}
                    labelA=""
                    labelB=""
                    toggled={rule.admin_email !== "off"}
                    disabled={!canWrite || savingType === rule.type}
                    onToggle={(on) => toggle(rule, on)}
                  />
                </div>
                <p>
                  {differs ? "Now: " : ""}
                  {adminEmailLabel(rule.admin_email, rule.repeat_count, rule.repeat_window_minutes)}
                </p>
                {differs ? (
                  <p className="notifications-console__suggested">
                    <strong>Suggested:</strong> {adminEmailLabel(rule.suggested_admin_email)}
                  </p>
                ) : null}
              </li>
            );
          })}
        </ul>

        <div className="notifications-console__noisiest-actions">
          {canWrite ? (
            <Button
              size="md"
              disabled={differing.length === 0 || applying}
              onClick={applySuggestions}
            >
              Apply suggestions
            </Button>
          ) : null}
          <Button size="md" kind="ghost" onClick={onShowAllRules}>
            All rules
          </Button>
        </div>
      </div>
    </aside>
  );
}
