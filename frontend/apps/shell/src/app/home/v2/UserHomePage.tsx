import { useMemo, useState, type ReactNode } from "react";
import { useSelector } from "react-redux";
import { Link as RouterLink } from "react-router-dom";
import { InlineLoading, Link, SkeletonText } from "@carbon/react";
import { Time, WarningAlt } from "@carbon/react/icons";

import { PERMISSIONS, selectUser, useAuthorization, useHealthContext } from "@moh-sso/auth";
import { useListMyAnnouncementsQuery } from "@moh-sso/announcements/api";

import { buildRailApps, type RailApp } from "@/app/layouts/user/railApps";
import { railIcon } from "@/app/layouts/user/railIcons";
import { useOpenRailApp } from "@/app/layouts/user/useOpenRailApp";

import { useGetMyAssignedIssuesQuery } from "./home.api";
import {
  actionSummary,
  greeting,
  issueBadge,
  noticeKind,
  openAssignedIssues,
  plainAbilities,
  readRecentApps,
  selectBannerNotice,
  selectForYou,
  usedLabel,
  type AssignedIssue,
  type Notice,
} from "./homeModel";
import "./user-home.scss";

const ISSUE_TRACKER = "/apps/dwh/issue-tracker/issues";
const ALL_ANNOUNCEMENTS = "/apps/news";
/** The application the issue tracker belongs to, for the row's source line and icon. */
const ISSUES_APP = { id: "data-statistics", name: "Data & Statistics" };
const ACCESS_PREVIEW = 4;

type Tone = "error" | "warning" | "info";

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
  notice: Notice & { link_url?: string | null };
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

function MaintenanceBanner({ notice }: { notice: Notice }) {
  const critical = notice.level === "CRITICAL";
  const Icon = critical ? WarningAlt : Time;
  return (
    <div
      className={`user-home__banner${critical ? " user-home__banner--critical" : ""}`}
      role="status"
    >
      <div className="user-home__banner-inner">
        <Icon size={20} aria-hidden="true" className="user-home__banner-icon" />
        <p>
          <strong>{notice.title}</strong>
          {notice.summary ? ` ${notice.summary}` : null}
        </p>
        <NoticeLink notice={notice} className="user-home__banner-link">
          Details
        </NoticeLink>
      </div>
    </div>
  );
}

function SourceLine({
  app,
  section,
}: {
  app: { id: string; name: string; icon?: string };
  section: string;
}) {
  const Icon = railIcon(app.id, app.icon);
  return (
    <span className="user-home__source">
      <Icon size={16} aria-hidden="true" />
      <span>
        {app.name} · {section}
      </span>
    </span>
  );
}

function ActionRow({
  issue,
  app,
}: {
  issue: AssignedIssue;
  app: { id: string; name: string; icon?: string };
}) {
  const badge = issueBadge(issue);
  const where = [issue.program, issue.district].filter(Boolean).join(", ");
  return (
    <li className="user-home__row">
      <div className="user-home__row-text">
        <SourceLine app={app} section="Registered Issues" />
        <span className="user-home__row-title">Issue assigned to you</span>
        <span className="user-home__row-detail">
          {issue.issue}
          {where ? ` · ${where}` : ""}
        </span>
      </div>
      <div className="user-home__row-actions">
        <Pill tone={badge.tone}>{badge.label}</Pill>
        <Link
          className="user-home__row-link"
          as={RouterLink}
          to={`${ISSUE_TRACKER}?issueCode=${encodeURIComponent(issue.issue_code)}`}
        >
          Open issue
        </Link>
      </div>
    </li>
  );
}

function RecentApps({ apps, onOpen }: { apps: RailApp[]; onOpen: (app: RailApp) => void }) {
  const now = Date.now();
  const recent = readRecentApps(typeof window === "undefined" ? undefined : window.localStorage)
    .map((entry) => ({ entry, app: apps.find((a) => a.id === entry.id) }))
    .filter((r): r is { entry: { id: string; at: number }; app: RailApp } => !!r.app)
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
                    <span className="user-home__muted">{usedLabel(entry.at, now)}</span>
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

function YourAccess({ area, abilities }: { area?: string; abilities: string[] }) {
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
              {(hidden > 0 || showAll) && abilities.length > ACCESS_PREVIEW ? (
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
      </dl>
      <p className="user-home__muted">Need more access? Ask your system administrator.</p>
    </Card>
  );
}

export default function UserHomePage() {
  const user = useSelector(selectUser);
  const { accessibleSystems, can } = useAuthorization();
  const { activeContext } = useHealthContext();
  const openApp = useOpenRailApp();

  const rail = useMemo(
    () => buildRailApps(accessibleSystems, (permission) => can(permission as never)),
    [accessibleSystems, can],
  );
  const allApps = useMemo(() => [...rail.apps, ...rail.extensions, ...rail.more], [rail]);
  const issuesApp = allApps.find((a) => a.id === ISSUES_APP.id) ?? ISSUES_APP;

  const announcements = useListMyAnnouncementsQuery(
    { limit: 50, offset: 0 },
    { refetchOnMountOrArgChange: true },
  );
  const canSeeIssues = can(PERMISSIONS.issueTrackerRead) && !!user?.email;
  const issuesQuery = useGetMyAssignedIssuesQuery(
    { email: user?.email ?? "" },
    { skip: !canSeeIssues },
  );

  // The server scopes /announcements/me to the person's audience, so no client-side system filter.
  const now = Date.now();
  const notices = (announcements.data ?? []) as Notice[];
  const banner = selectBannerNotice(notices, undefined, now);
  const forYou = selectForYou(notices, undefined, now);
  const issues = openAssignedIssues(issuesQuery.data ?? []).slice(0, 5);
  const abilities = plainAbilities(
    user?.permissions ?? [],
    allApps.map((a) => a.name),
  );

  if (!user) {
    return <InlineLoading description="Loading your workspace…" />;
  }

  const name = user.firstName || user.username;

  return (
    <div className="user-home">
      {banner && <MaintenanceBanner notice={banner} />}

      <div className="user-home__body">
        <header className="user-home__header">
          <h1>
            {greeting(new Date().getHours())}
            {name ? `, ${name}` : ""}
          </h1>
          <p>{issuesQuery.isLoading ? "Checking what needs you…" : actionSummary(issues.length)}</p>
        </header>

        <div className="user-home__grid">
          <div className="user-home__main">
            <Card title="Needs your action">
              {issuesQuery.isLoading ? (
                <SkeletonText paragraph lineCount={3} />
              ) : issues.length === 0 ? (
                <p className="user-home__muted">
                  You're all caught up. Work assigned to you will appear here.
                </p>
              ) : (
                <ul className="user-home__rows">
                  {issues.map((issue) => (
                    <ActionRow key={issue.issue_id} issue={issue} app={issuesApp} />
                  ))}
                </ul>
              )}
            </Card>

            <Card title="For you">
              {announcements.isLoading ? (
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
                        <Pill tone={kind.tone}>{kind.label}</Pill>
                        <NoticeLink notice={notice} className="user-home__notice-title">
                          {notice.title}
                        </NoticeLink>
                        <span className="user-home__row-detail">
                          {notice.summary || (from ? `From ${from}` : "")}
                        </span>
                      </li>
                    );
                  })}
                </ul>
              )}
              <p className="user-home__footnote">
                Showing notices meant for you.{" "}
                <Link as={RouterLink} to={ALL_ANNOUNCEMENTS} inline>
                  All announcements
                </Link>
              </p>
            </Card>
          </div>

          <aside className="user-home__side" aria-label="Your applications and access">
            <RecentApps apps={allApps} onOpen={openApp} />
            <YourAccess area={activeContext?.name} abilities={abilities} />
          </aside>
        </div>
      </div>
    </div>
  );
}
