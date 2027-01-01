import { Button, Stack, TextInput } from "@carbon/react";
import { useState } from "react";

import { useToast } from "@moh-sso/ui";

import { apiErrorMessage } from "../../api";
import { useSendTestEmailMutation } from "./console.api";

export function TestEmailPanel({ defaultTo, onSent }: { defaultTo?: string; onSent: () => void }) {
  const toast = useToast();
  const [to, setTo] = useState(defaultTo ?? "");
  const [sendTestEmail, { isLoading }] = useSendTestEmailMutation();
  const valid = /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(to.trim());

  return (
    <div className="notifications-console__test-panel">
      <Stack gap={5}>
        <p className="notifications-console__muted">
          Sends one email through the same account and worker as every other notification.
        </p>
        <TextInput
          id="test-email-recipient"
          labelText="Email address"
          type="email"
          value={to}
          onChange={(event) => setTo(event.target.value)}
        />
        <Button
          disabled={isLoading || !valid}
          onClick={async () => {
            try {
              await sendTestEmail({ to: to.trim() }).unwrap();
              toast.success({
                title: "Test email queued",
                subtitle: "It shows in Activity once the worker sends it.",
              });
              onSent();
            } catch (error) {
              toast.error({
                title: "Couldn't queue the test email",
                subtitle: apiErrorMessage(error, "Try again in a moment."),
              });
            }
          }}
        >
          Send test email
        </Button>
      </Stack>
    </div>
  );
}
