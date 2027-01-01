import { Button, InlineLoading, Tag } from "@carbon/react";
import { Link } from "react-router-dom";

import { ErrorState } from "@moh-sso/ui";

import { useGetNotificationChannelsQuery } from "./console.api";
import { channelLabel, formatShortDateTime } from "./console.format";
import type { NotificationChannelStatus } from "./console.types";

function statusTag(channel: NotificationChannelStatus) {
  if (channel.channel === "in_app") return <Tag type="green">Always on</Tag>;
  if (channel.configured) return <Tag type="green">Set up</Tag>;
  if (channel.channel === "sms") return <Tag type="gray">Switched off</Tag>;
  return <Tag type="gray">Not set up</Tag>;
}

const WHAT_IT_IS: Record<string, string> = {
  email: "Admin alerts, account invitations, announcements and scheduled reports.",
  in_app: "The bell in the portal header. Every notification lands here.",
  sms: "Text messages for announcements and access updates, when switched on.",
  webhook: "Sends notifications to another system. No webhook is set up.",
};

export function ChannelsTab({
  canWrite,
  onTest,
}: {
  canWrite: boolean;
  onTest: (channel: "email" | "sms") => void;
}) {
  const { data: channels = [], isLoading, isError, refetch } = useGetNotificationChannelsQuery();

  if (isError) {
    return (
      <ErrorState
        title="Couldn't load the channels"
        description="Try again in a moment."
        primaryAction={{ label: "Retry", onClick: refetch }}
      />
    );
  }
  if (isLoading) {
    return <InlineLoading description="Loading channels…" />;
  }

  return (
    <div className="notifications-console__channels">
      {channels.map((channel) => {
        const details = Object.entries(channel.details ?? {}).filter(([, value]) => value);
        return (
          <section key={channel.channel} className="notifications-console__channel">
            <header>
              <h4>{channelLabel(channel.channel)}</h4>
              {statusTag(channel)}
            </header>
            <p className="notifications-console__muted">{WHAT_IT_IS[channel.channel]}</p>

            {details.length > 0 ? (
              <dl className="notifications-console__facts">
                {details.map(([label, value]) => (
                  <div key={label} className="notifications-console__fact">
                    <dt>{label}</dt>
                    <dd>{value}</dd>
                  </div>
                ))}
              </dl>
            ) : null}

            <dl className="notifications-console__facts">
              <div className="notifications-console__fact">
                <dt>Sent, last 7 days</dt>
                <dd>
                  {channel.sent} of {channel.total}
                </dd>
              </div>
              <div className="notifications-console__fact">
                <dt>Failed, last 7 days</dt>
                <dd>{channel.failed}</dd>
              </div>
              <div className="notifications-console__fact">
                <dt>Waiting</dt>
                <dd>
                  {channel.pending}
                  {channel.stuck > 0 ? (
                    <span className="notifications-console__error">
                      {" "}
                      ({channel.stuck} for over 10 minutes)
                    </span>
                  ) : null}
                </dd>
              </div>
              <div className="notifications-console__fact">
                <dt>Last sent</dt>
                <dd>{formatShortDateTime(channel.last_sent_at)}</dd>
              </div>
            </dl>

            <div className="notifications-console__channel-actions">
              {canWrite && channel.channel === "email" ? (
                <Button
                  size="sm"
                  kind="tertiary"
                  disabled={!channel.configured}
                  onClick={() => onTest("email")}
                >
                  Send a test email
                </Button>
              ) : null}
              {canWrite && channel.channel === "sms" ? (
                <Button
                  size="sm"
                  kind="tertiary"
                  disabled={!channel.configured}
                  onClick={() => onTest("sms")}
                >
                  Send a test SMS
                </Button>
              ) : null}
              {channel.total > 0 || channel.pending > 0 ? (
                <Link className="cds--link" to="/admin/notifications/deliveries">
                  Delivery log
                </Link>
              ) : null}
            </div>
          </section>
        );
      })}
    </div>
  );
}
