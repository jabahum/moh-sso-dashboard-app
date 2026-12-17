import { test } from "node:test";
import assert from "node:assert/strict";
import {
  actionSummary,
  areaInSentence,
  dueBadge,
  issueToAction,
  affectedSystemNames,
  greeting,
  issueBadge,
  openAssignedIssues,
  plainAbilities,
  readRecentApps,
  recordRecentApp,
  selectBannerNotice,
  selectForYou,
  usedLabel,
} from "../apps/shell/src/app/home/v2/homeModel.ts";
import {
  sampleActions,
  sampleMaintenanceWindow,
  sampleNotices,
} from "../apps/shell/src/app/home/v2/sampleData.ts";

const NOW = Date.parse("2026-12-17T09:00:00Z");
const notice = (over) => ({
  id: "n",
  title: "t",
  summary: null,
  level: "INFO",
  tag: null,
  client_ids: [],
  publish_at: "2026-12-10T00:00:00Z",
  expires_at: null,
  is_pinned: false,
  priority: 0,
  ...over,
});
const mine = new Set(["clims", "dwh"]);

test("banner picks active maintenance for the person's systems only", () => {
  const notices = [
    notice({ id: "other", tag: "Maintenance", client_ids: ["poes"] }),
    notice({
      id: "expired",
      tag: "maintenance",
      client_ids: ["clims"],
      expires_at: "2026-12-16T00:00:00Z",
    }),
    notice({ id: "info", client_ids: ["clims"] }),
    notice({ id: "clims", tag: "Scheduled maintenance", client_ids: ["clims"] }),
  ];
  assert.equal(selectBannerNotice(notices, mine, NOW)?.id, "clims");
  assert.equal(selectBannerNotice([notices[0], notices[2]], mine, NOW), undefined);
});

test("without system ids every active notice counts, since the server scoped the list", () => {
  assert.equal(
    selectBannerNotice([notice({ id: "m", tag: "maintenance", client_ids: ["x"] })], undefined, NOW)
      ?.id,
    "m",
  );
});

test("a critical notice for everyone earns the banner", () => {
  assert.equal(selectBannerNotice([notice({ id: "c", level: "CRITICAL" })], mine, NOW)?.id, "c");
});

test("for you keeps untargeted and own-system notices, pinned first, then newest", () => {
  const list = selectForYou(
    [
      notice({ id: "old", published_at: "2026-12-01T00:00:00Z" }),
      notice({ id: "new", published_at: "2026-12-15T00:00:00Z" }),
      notice({ id: "pinned", is_pinned: true, published_at: "2026-11-01T00:00:00Z" }),
      notice({ id: "poes", client_ids: ["poes"] }),
      notice({ id: "future", publish_at: "2026-12-20T00:00:00Z" }),
    ],
    mine,
    NOW,
  );
  assert.deepEqual(
    list.map((n) => n.id),
    ["pinned", "new", "old"],
  );
});

test("affected names come from the systems the person can see", () => {
  const names = affectedSystemNames(notice({ client_ids: ["clims", "unknown"] }), [
    { clientId: "clims", displayName: "CLIMS" },
  ]);
  assert.deepEqual(names, ["CLIMS"]);
});

test("recently used keeps the newest four without duplicates and survives bad storage", () => {
  const data = new Map();
  const store = { getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, v) };
  for (const [i, id] of ["a", "b", "c", "d", "b", "e"].entries()) recordRecentApp(store, id, i);
  assert.deepEqual(
    readRecentApps(store).map((e) => e.id),
    ["e", "b", "d", "c"],
  );
  data.set("moh.home.recentApps", "{not json");
  assert.deepEqual(readRecentApps(store), []);
  assert.deepEqual(readRecentApps(undefined), []);
});

test("used label counts calendar days", () => {
  assert.equal(usedLabel(NOW - 60_000, NOW), "Opened today");
  assert.equal(usedLabel(NOW - 86_400_000, NOW), "Opened yesterday");
  assert.equal(usedLabel(NOW - 5 * 86_400_000, NOW), "Opened 5 days ago");
});

test("abilities read in plain words and prefer the stronger permission", () => {
  assert.deepEqual(
    plainAbilities(
      ["metrics:read", "data_quality:read", "data_quality:write", "issue_tracker:read"],
      ["CLIMS"],
    ),
    ["View dashboards", "Run and review data checks", "Follow reported issues", "Open CLIMS"],
  );
  assert.deepEqual(plainAbilities([], ["A", "B", "C", "D", "E"]), [
    "Open A",
    "Open B",
    "Open C",
    "Open 2 more applications",
  ]);
});

test("greeting, summary and issue badges", () => {
  assert.equal(greeting(8), "Good morning");
  assert.equal(greeting(14), "Good afternoon");
  assert.equal(greeting(19), "Good evening");
  assert.equal(actionSummary(0), "Nothing needs your action right now.");
  assert.equal(actionSummary(1), "1 thing needs you today.");
  assert.equal(actionSummary(3), "3 things need you today.");
  const issues = [
    { issue_id: "1", issue_code: "A", issue: "x", status: "open", priority: "High" },
    { issue_id: "2", issue_code: "B", issue: "y", status: "Resolved" },
    { issue_id: "3", issue_code: "C", issue: "z", status: "in_progress" },
  ];
  assert.deepEqual(
    openAssignedIssues(issues).map((i) => i.issue_code),
    ["A", "C"],
  );
  assert.deepEqual(issueBadge(issues[0]), { label: "High priority", tone: "error" });
  assert.deepEqual(issueBadge(issues[2]), { label: "In progress", tone: "info" });
});

test("due badges read like the design", () => {
  const day = 86_400_000;
  assert.deepEqual(dueBadge(NOW - day, NOW), { label: "Overdue", tone: "error" });
  assert.deepEqual(dueBadge(NOW + 1000, NOW), { label: "Due tomorrow", tone: "warning" });
  assert.deepEqual(dueBadge(NOW + 2 * day, NOW), { label: "Due in 2 days", tone: "warning" });
  assert.deepEqual(dueBadge(NOW + 9 * day, NOW), { label: "Due in 9 days", tone: "info" });
});

test("an assigned issue becomes an action row that opens it", () => {
  const item = issueToAction(
    {
      issue_id: "7",
      issue_code: "ISS 7",
      issue: "Stock-out",
      district: "Masaka",
      priority: "High",
    },
    { id: "data-statistics", name: "Data & Statistics" },
  );
  assert.equal(item.section, "Registered Issues");
  assert.equal(item.detail, "Stock-out · Masaka");
  assert.equal(item.link.to, "/apps/dwh/issue-tracker/issues?issueCode=ISS%207");
  assert.equal(item.badge.label, "High priority");
});

test("sample data is labelled, covers the missing panels and stays in the future", () => {
  const actions = sampleActions(NOW);
  assert.ok(actions.every((a) => a.sample));
  assert.deepEqual(
    actions.map((a) => a.badge.label),
    ["Overdue", "Due in 2 days", "Approved, not active yet"],
  );
  const { start, end } = sampleMaintenanceWindow(NOW);
  assert.ok(start > NOW + 86_400_000);
  assert.equal(new Date(start).getDay(), 6);
  assert.equal(end - start, 12 * 3_600_000);
  const notices = sampleNotices(NOW);
  assert.deepEqual(
    notices.map((n) => n.affects),
    [["CLIMS"], ["Data & Statistics"]],
  );
  assert.equal(selectBannerNotice(notices, undefined, NOW)?.id, "sample-maintenance");
});

test("dashboards are named after the person's area", () => {
  assert.equal(areaInSentence("Masaka district", "DISTRICT"), "Masaka");
  assert.equal(areaInSentence("Uganda", "NATIONAL"), "national");
  assert.equal(areaInSentence(undefined, undefined), undefined);
  assert.deepEqual(plainAbilities(["metrics:read"], [], 3, "Masaka"), ["View Masaka dashboards"]);
});
