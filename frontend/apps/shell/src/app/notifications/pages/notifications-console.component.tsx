import {
  ActionableNotification,
  InlineNotification,
  MenuButton,
  MenuItem,
  Tab,
  TabList,
  TabPanel,
  TabPanels,
  Tabs,
} from "@carbon/react";
import { useCallback, useState } from "react";
import { useSearchParams } from "react-router-dom";

import { PERMISSIONS, useAuthorization } from "@moh-sso/auth";
import { PageShell, StatTile, StatTileGroup, useHeaderPanel } from "@moh-sso/ui";

import {
  ActivityTab,
  DEFAULT_ACTIVITY_FILTERS,
  type ActivityFilters,
} from "../console/ActivityTab";
import { ChannelsTab } from "../console/ChannelsTab";
import { useGetNotificationChannelsQuery } from "../console/console.api";
import { CHANNEL_ORDER, channelLabel } from "../console/console.format";
import type { NotificationChannelStatus } from "../console/console.types";
import { NoisiestPanel } from "../console/NoisiestPanel";
import { RulesTab } from "../console/RulesTab";
import { TestEmailPanel } from "../console/TestEmailPanel";
import { TestSMSPanel } from "./notification-deliveries.component";

import "../console/notifications-console.scss";

const TABS = ["activity", "rules", "channels"] as const;
type TabName = (typeof TABS)[number];

function SummaryCard({ name, channel }: { name: string; channel?: NotificationChannelStatus }) {
  const stuck = channel?.stuck ?? 0;
  const total = channel?.total ?? 0;
  let value = total.toLocaleString();
  let helper = `${(channel?.sent ?? 0).toLocaleString()} sent · ${(channel?.failed ?? 0).toLocaleString()} failed`;

  if (name === "in_app") {
    helper = `${(channel?.sent ?? 0).toLocaleString()} delivered`;
    if (stuck > 0) helper += ` · ${stuck.toLocaleString()} stuck in Pending`;
  }
  if (total === 0 && stuck === 0) {
    value = "—";
    helper = "Nothing sent in the last 7 days";
    if (name === "webhook" || (name === "email" && !channel?.configured)) helper = "Not set up";
    if (name === "sms" && !channel?.configured) helper = "Switched off";
  }

  const alert = stuck > 0 || (channel?.failed ?? 0) > 0;
  // The shared stat tile, so these match the other admin pages; a channel
  // with failed or stuck deliveries gets a red frame and helper line.
  return (
    <div
      className={`notifications-console__card${alert ? " notifications-console__card--alert" : ""}`}
    >
      <StatTile label={channelLabel(name)} value={value} helperText={helper} />
    </div>
  );
}

export default function NotificationsConsolePage() {
  const { can } = useAuthorization();
  const canWrite = can(PERMISSIONS.notificationsWrite);
  const { openPanel, closePanel } = useHeaderPanel();
  const [searchParams, setSearchParams] = useSearchParams();
  const [filters, setFilters] = useState<ActivityFilters>(DEFAULT_ACTIVITY_FILTERS);
  const { data: channels = [] } = useGetNotificationChannelsQuery(undefined, {
    pollingInterval: 60_000,
  });

  const tabParam = searchParams.get("tab") as TabName | null;
  const tab: TabName = tabParam && TABS.includes(tabParam) ? tabParam : "activity";
  const setTab = useCallback(
    (next: TabName) => {
      const params = new URLSearchParams(searchParams);
      if (next === "activity") params.delete("tab");
      else params.set("tab", next);
      setSearchParams(params, { replace: true });
    },
    [searchParams, setSearchParams],
  );

  const byChannel = new Map(channels.map((channel) => [channel.channel, channel]));
  const stuckChannel = [...channels]
    .sort((a, b) => b.stuck - a.stuck)
    .find((channel) => channel.stuck > 0);

  const openTest = (channel: "email" | "sms") => {
    openPanel(
      channel === "email"
        ? {
            title: "Send a test email",
            content: (
              <TestEmailPanel
                defaultTo={byChannel.get("email")?.details?.["Admin alerts go to"]}
                onSent={closePanel}
              />
            ),
          }
        : { title: "Send a test SMS", content: <TestSMSPanel onSent={closePanel} /> },
    );
  };

  const smsReady = Boolean(byChannel.get("sms")?.configured);

  return (
    <PageShell
      title="Notifications"
      subtitle="Everything the portal sends, on every channel, and the rules that decide who gets what."
      actions={
        canWrite ? (
          <MenuButton label="Send a test" kind="tertiary" menuAlignment="bottom-end">
            <MenuItem label="Test email" onClick={() => openTest("email")} />
            <MenuItem label="Test SMS" disabled={!smsReady} onClick={() => openTest("sms")} />
          </MenuButton>
        ) : null
      }
    >
      <div className="notifications-console">
        {stuckChannel ? (
          <ActionableNotification
            className="notifications-console__banner"
            kind="error"
            lowContrast
            hideCloseButton
            inline
            // Carbon's default "alertdialog" traps focus and re-focuses its
            // button on every render, which scrolls the page back up to it
            // and swallows clicks further down.
            role="alert"
            hasFocus={false}
            title={`${stuckChannel.stuck.toLocaleString()} ${channelLabel(stuckChannel.channel)} ${
              stuckChannel.stuck === 1 ? "notification is" : "notifications are"
            } stuck in Pending.`}
            subtitle={
              stuckChannel.channel === "in_app"
                ? "They have waited over 10 minutes, so people's unread counts keep growing."
                : "They have waited over 10 minutes. Check the channel's setup and the delivery worker."
            }
            actionButtonLabel="Show pending"
            onActionButtonClick={() => {
              setFilters({
                ...DEFAULT_ACTIVITY_FILTERS,
                channel: stuckChannel.channel,
                status: "PENDING",
              });
              setTab("activity");
            }}
          />
        ) : null}

        <StatTileGroup label="Deliveries by channel, last 7 days">
          {CHANNEL_ORDER.map((name) => (
            <SummaryCard key={name} name={name} channel={byChannel.get(name)} />
          ))}
        </StatTileGroup>

        <div
          className={`notifications-console__body${
            tab === "activity" ? "" : " notifications-console__body--full"
          }`}
        >
          <div className="notifications-console__main">
            <Tabs
              selectedIndex={TABS.indexOf(tab)}
              onChange={({ selectedIndex }) => setTab(TABS[selectedIndex])}
            >
              <TabList aria-label="Notification views">
                <Tab>Activity</Tab>
                <Tab>Rules</Tab>
                <Tab>Channels</Tab>
              </TabList>
              <TabPanels>
                <TabPanel>
                  {tab === "activity" && canWrite ? (
                    <ActivityTab
                      filters={filters}
                      onFiltersChange={setFilters}
                      canWrite={canWrite}
                    />
                  ) : null}
                  {tab === "activity" && !canWrite ? (
                    // Delivery records show who was sent what.
                    <InlineNotification
                      kind="info"
                      lowContrast
                      hideCloseButton
                      title="Delivery activity is for notification managers"
                      subtitle="It shows who was sent what, so it needs the notifications:write permission. The channel totals above and the Rules and Channels tabs are open to you."
                    />
                  ) : null}
                </TabPanel>
                <TabPanel>{tab === "rules" ? <RulesTab canWrite={canWrite} /> : null}</TabPanel>
                <TabPanel>
                  {tab === "channels" ? (
                    <ChannelsTab canWrite={canWrite} onTest={openTest} />
                  ) : null}
                </TabPanel>
              </TabPanels>
            </Tabs>
          </div>

          {tab === "activity" ? (
            <NoisiestPanel canWrite={canWrite} onShowAllRules={() => setTab("rules")} />
          ) : null}
        </div>
      </div>
    </PageShell>
  );
}
