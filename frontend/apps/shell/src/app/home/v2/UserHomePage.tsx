import { useMemo, useState, type ReactNode } from "react";
import { useSelector } from "react-redux";
import { Link as RouterLink } from "react-router-dom";
import { InlineLoading, Link, SkeletonText } from "@carbon/react";
import { Home, Time, WarningAlt } from "@carbon/react/icons";

import { PERMISSIONS, selectUser, useAuthorization, useHealthContext } from "@moh-sso/auth";
import { useListMyAnnouncementsQuery } from "@moh-sso/announcements/api";

import { APP_CONFIG } from "../../../config";
import { buildRailApps, type RailApp } from "@/app/layouts/user/railApps";
import { railIcon } from "@/app/layouts/user/railIcons";
import { useOpenRailApp } from "@/app/layouts/user/useOpenRailApp";

import { useGetMyAssignedIssuesQuery } from "./home.api";
import {
  actionSummary,
  greeting,
  issueToAction,
  noticeKind,
  openAssignedIssues,
  plainAbilities,
  readRecentApps,
  selectBannerNotice,
  selectForYou,
  usedLabel,
  type ActionItem,
  type AppRef,
  type Notice,
  type Tone,
} from "./homeModel";
import {
  REQUEST_ACCESS_PATH,
  SAMPLE_APPS,
  SAMPLE_WAITING,
  sampleActions,
  sampleNotices,
  sampleRecent,
} from "./sampleData";
import "./user-home.scss";

const ALL_ANNOUNCEMENTS = "/apps/news";
const ACCESS_PREVIEW = 4;

/** A notice as Home shows it: optionally the systems it affects and when. */
type ShownNotice = Notice & { link_url?: string | null; affects?: string[]; when?: string };

function formatDay(value: string | null | undefined): string | null {
  if (!value) return null;
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return null;
  return new Intl.DateTimeFormat(undefined, { dateStyle: "medium" }).format(date);
}

function Pill({ tone, children }: { tone: Tone; children: ReactNode }) {
  return <span className={`user-home__pill user-home__pill--${tone}`}>{children}</span>;
}

function Card({ title, children }: { title: string; children: ReactNode }) {
  const id = `user-home-${title.toLowerCase().replace(/\W+/g, "-")}`;
  return (
    <section className="user-home__card" aria-labelledby={id}>
      <h2 id={id} className="user-home__card-title">
        {title}
      </h2>
      {children}
    </section>
  );
}

function NoticeLink({
  notice,
  className,
  children,
}: {
  notice: ShownNotice;
  className?: string;
  children: string;
}) {
  if (notice.link_url && /^https?:\/\//i.test(notice.link_url)) {
    return (
      <Link className={className} href={notice.link_url} target="_blank" rel="noopener noreferrer">
        {children}
      </Link>
    );
  }
  return (
    <Link className={className} as={RouterLink} to={notice.link_url || ALL_ANNOUNCEMENTS}>
      {children}
    </Link>
  );
}

function MaintenanceBanner({ notice }: { notice: ShownNotice }) {
  const critical = notice.level === "CRITICAL";
  const Icon = critical ? WarningAlt : Time;
  const lead = notice.affects?.length
    ? `${notice.affects.join(", ")} will be unavailable`
    : notice.title;
  return (
    <div
      className={`user-home__banner${critical ? " user-home__banner--critical" : ""}`}
      role="status"
    >
      <div className="user-home__banner-inner">
        <Icon size={20} aria-hidden="true" className="user-home__banner-icon" />
        <p>
          <strong>{lead}</strong>
          {notice.summary ? ` ${notice.summary}` : null}
        </p>
        <NoticeLink notice={notice} className="user-home__banner-link">
          Details
        </NoticeLink>
      </div>
    </div>
  );
}

function ActionRow({ item }: { item: ActionItem }) {
  // The rail maps a "home" icon to a chart for legacy registry entries; the portal's
  // own rows (such as access requests) use the house the rail's Home item shows.
  const Icon = item.app.id === SAMPLE_APPS.portal.id ? Home : railIcon(item.app.id, item.app.icon);
  return (
    <li className="user-home__row">
      <div className="user-home__row-text">
        <span className="user-home__source">
          <Icon size={16} aria-hidden="true" />
          <span>
            {item.app.name} · {item.section}
          </span>
        </span>
        <span className="user-home__row-title">{item.title}</span>
        <span className="user-home__row-detail">{item.detail}</span>
      </div>
      <div className="user-home__row-actions">
        <Pill tone={item.badge.tone}>{item.badge.label}</Pill>
        <Link className="user-home__row-link" as={RouterLink} to={item.link.to}>
          {item.link.label}
        </Link>
      </div>
    </li>
  );
}

type RecentEntry = { id: string; at: number; status?: string };

function RecentApps({
  apps,
  entries,
  onOpen,
}: {
  apps: RailApp[];
  entries: RecentEntry[];
  onOpen: (app: RailApp) => void;
}) {
  const now = Date.now();
  const recent = entries
    .map((entry) => ({ entry, app: apps.find((a) => a.id === entry.id) }))
    .filter((r): r is { entry: RecentEntry; app: RailApp } => !!r.app)
    .slice(0, 3);

  return (
    <Card title="Recently used">
      {recent.length === 0 ? (
        <p className="user-home__muted">Applications you open will appear here.</p>
      ) : (
        <ul className="user-home__recent">
          {recent.map(({ entry, app }) => {
            const Icon = railIcon(app.id, app.icon);
            return (
              <li key={app.id}>
                <button
                  type="button"
                  className="user-home__recent-item"
                  onClick={() => onOpen(app)}
                >
                  <span className="user-home__recent-icon">
                    <Icon size={20} aria-hidden="true" />
                  </span>
                  <span className="user-home__recent-text">
                    <span className="user-home__recent-name">{app.name}</span>
                    {entry.status ? (
                      <span className="user-home__recent-status">{entry.status}</span>
                    ) : (
                      <span className="user-home__muted">{usedLabel(entry.at, now)}</span>
                    )}
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </Card>
  );
}

function YourAccess({
  area,
  abilities,
  waiting,
  canRequest,
}: {
  area?: string;
  abilities: string[];
  waiting: string[];
  canRequest: boolean;
}) {
  const [showAll, setShowAll] = useState(false);
  const shown = showAll ? abilities : abilities.slice(0, ACCESS_PREVIEW);
  const hidden = abilities.length - shown.length;
  return (
    <Card title="Your access">
      <dl className="user-home__access">
        <dt>Area</dt>
        <dd>
          <strong>{area ?? "No area assigned"}</strong>
        </dd>
        <dt>You can</dt>
        <dd>
          {abilities.length === 0 ? (
            "Nothing yet"
          ) : (
            <>
              <ul>
                {shown.map((ability) => (
                  <li key={ability}>{ability}</li>
                ))}
              </ul>
              {abilities.length > ACCESS_PREVIEW ? (
                <button
                  type="button"
                  className="user-home__more"
                  aria-expanded={showAll}
                  onClick={() => setShowAll((value) => !value)}
                >
                  {showAll ? "Show less" : `Show ${hidden} more`}
                </button>
              ) : null}
            </>
          )}
        </dd>
        {waiting.length > 0 ? (
          <>
            <dt>Waiting</dt>
            <dd>{waiting.join("; ")}</dd>
          </>
        ) : null}
      </dl>
      {canRequest ? (
        <Link as={RouterLink} to={REQUEST_ACCESS_PATH} className="user-home__request" inline>
          Request more access
        </Link>
      ) : (
        <p className="user-home__muted">Need more access? Ask your system administrator.</p>
      )}
    </Card>
  );
}

export default function UserHomePage() {
  const user = useSelector(selectUser);
  const { accessibleSystems, can } = useAuthorization();
  const { activeContext } = useHealthContext();
  const openApp = useOpenRailApp();
  const sample = APP_CONFIG.homeSampleData === true;

  const rail = useMemo(
    () => buildRailApps(accessibleSystems, (permission) => can(permission as never)),
    [accessibleSystems, can],
  );
  const allApps = useMemo(() => [...rail.apps, ...rail.extensions, ...rail.more], [rail]);
  const appRef = (fallback: AppRef): AppRef => {
    const app = allApps.find((a) => a.id === fallback.id);
    return app ? { id: app.id, name: app.name, icon: app.icon } : fallback;
  };

  const announcements = useListMyAnnouncementsQuery(
    { limit: 50, offset: 0 },
    { refetchOnMountOrArgChange: true },
  );
  const canSeeIssues = can(PERMISSIONS.issueTrackerRead) && !!user?.email;
  const issuesQuery = useGetMyAssignedIssuesQuery(
    { email: user?.email ?? "" },
    { skip: !canSeeIssues },
  );

  const now = Date.now();
  const dataApp = appRef(SAMPLE_APPS.data);

  // Real work first. With homeSampleData, sample rows fill the parts that have no
  // backend yet (data-check tasks, access requests), and a sample issue stands in
  // when nothing real is assigned.
  const realActions = openAssignedIssues(issuesQuery.data ?? [])
    .slice(0, 5)
    .map((issue) => issueToAction(issue, dataApp));
  const actions: ActionItem[] = sample
    ? (() => {
        const [dqa, issue, access] = sampleActions(now, { data: dataApp });
        return [dqa, ...(realActions.length ? realActions : [issue]), access];
      })()
    : realActions;

  // The server scopes /announcements/me to the person's audience, so no client-side system filter.
  const notices = (announcements.data ?? []) as ShownNotice[];
  const samples: ShownNotice[] = sample ? sampleNotices(now) : [];
  const banner = selectBannerNotice(notices, undefined, now) ?? samples[0];
  const forYou: ShownNotice[] = sample
    ? [...samples, ...selectForYou(notices, undefined, now)].slice(0, 3)
    : selectForYou(notices, undefined, now);

  const stored = readRecentApps(typeof window === "undefined" ? undefined : window.localStorage);
  const recent: RecentEntry[] = sample
    ? [...stored, ...sampleRecent(now).filter((s) => !stored.some((e) => e.id === s.id))]
    : stored;

  const abilities = plainAbilities(
    user?.permissions ?? [],
    allApps.map((a) => a.name),
  );

  if (!user) {
    return <InlineLoading description="Loading your workspace…" />;
  }

  const name = user.firstName || user.username;
  const waitingForIssues = canSeeIssues && issuesQuery.isLoading;

  return (
    <div className="user-home">
      {banner && <MaintenanceBanner notice={banner} />}

      <div className="user-home__body">
        <header className="user-home__header">
          <h1>
            {greeting(new Date().getHours())}
            {name ? `, ${name}` : ""}
          </h1>
          <p>{waitingForIssues ? "Checking what needs you…" : actionSummary(actions.length)}</p>
          {sample ? (
            <p className="user-home__sample-note">
              Showing sample data where the portal has none yet.
            </p>
          ) : null}
        </header>

        <div className="user-home__grid">
          <div className="user-home__main">
            <Card title="Needs your action">
              {waitingForIssues ? (
                <SkeletonText paragraph lineCount={3} />
              ) : actions.length === 0 ? (
                <p className="user-home__muted">
                  You're all caught up. Work assigned to you will appear here.
                </p>
              ) : (
                <ul className="user-home__rows">
                  {actions.map((item) => (
                    <ActionRow key={item.id} item={item} />
                  ))}
                </ul>
              )}
            </Card>

            <Card title="For you">
              {announcements.isLoading && !sample ? (
                <SkeletonText paragraph lineCount={3} />
              ) : forYou.length === 0 ? (
                <p className="user-home__muted">No notices for you right now.</p>
              ) : (
                <ul className="user-home__rows">
                  {forYou.map((notice) => {
                    const kind = noticeKind(notice);
                    const from = formatDay(notice.published_at ?? notice.publish_at);
                    return (
                      <li key={notice.id} className="user-home__notice">
                        <span className="user-home__notice-meta">
                          <Pill tone={kind.tone}>{kind.label}</Pill>
                          {notice.affects?.length ? (
                            <span>Affects: {notice.affects.join(", ")}</span>
                          ) : null}
                        </span>
                        <NoticeLink notice={notice} className="user-home__notice-title">
                          {notice.title}
                        </NoticeLink>
                        <span className="user-home__row-detail">
                          {notice.when || notice.summary || (from ? `From ${from}` : "")}
                        </span>
                      </li>
                    );
                  })}
                </ul>
              )}
              <p className="user-home__footnote">
                Showing notices for the systems you use.{" "}
                <Link as={RouterLink} to={ALL_ANNOUNCEMENTS} inline>
                  All announcements
                </Link>
              </p>
            </Card>
          </div>

          <aside className="user-home__side" aria-label="Your applications and access">
            <RecentApps apps={allApps} entries={recent} onOpen={openApp} />
            <YourAccess
              area={activeContext?.name}
              abilities={abilities}
              waiting={sample ? SAMPLE_WAITING : []}
              canRequest={sample}
            />
          </aside>
        </div>
      </div>
    </div>
  );
}
