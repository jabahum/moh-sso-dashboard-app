import { test, expect } from "@playwright/test";
import { Buffer } from "node:buffer";
import { readFile } from "node:fs/promises";
import { URL } from "node:url";
import { expectPinnedPanelActions } from "./panel-assertions.mjs";

const user = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "import-admin",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "users:read", "users:write"],
  systems: [],
  accessibleSystems: [],
  emailVerified: true,
};
const id = "11111111-1111-4111-8111-111111111111";
const retryID = "22222222-2222-4222-8222-222222222222";
const records = Array.from({ length: 2000 }, (_, i) => ({
  row: i + 2,
  username: `person${i}`,
  email: `person${i}@example.org`,
  first_name: "First",
  last_name: "Person",
  status: "ready",
  message: "Ready to create",
}));
const csv = [
  "username,email,first_name,last_name",
  ...records.map((r) => [r.username, r.email, r.first_name, r.last_name].join(",")),
].join("\n");
const envelope = (data) => ({ success: true, data });
function job(jobID, status, total = 2000) {
  return {
    id: jobID,
    filename: "users-2000.csv",
    status,
    total,
    processed: status === "completed" ? total : 10,
    created: status === "completed" ? total : 10,
    skipped: 0,
    failed: 0,
    enabled: false,
    email_verified: false,
    created_at: "2026-12-19T10:00:00Z",
    updated_at: "2026-12-19T10:05:00Z",
    rows: [],
  };
}

for (const width of [1280, 390]) {
  test(`2000-user import is queued, paginated, and survives closure at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    const submissions = [];
    const errors = [];
    let queued = false;
    let finished = false;
    let previews = 0;
    page.on("pageerror", (error) => errors.push(error.message));
    await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      const path = url.pathname;
      if (path.endsWith("/auth/me")) return route.fulfill({ json: envelope({ user }) });
      if (path.endsWith("/import/preview")) {
        previews++;
        return route.fulfill({
          json: envelope({
            rows: records,
            ready: 2000,
            created: 0,
            skipped: 0,
            failed: 0,
            review_token: "review-" + previews,
            done: false,
            next_offset: 0,
          }),
        });
      }
      if (path.endsWith("/import/jobs") && request.method() === "POST") {
        submissions.push(request.postDataJSON());
        queued = true;
        if (submissions.length === 1)
          return route.fulfill({
            status: 503,
            json: {
              success: false,
              error: {
                code: "IMPORT_UNAVAILABLE",
                message: "Submission response interrupted; retry safely",
              },
            },
          });
        return route.fulfill({ status: 202, json: envelope(job(id, "queued")) });
      }
      if (path.endsWith("/import/jobs"))
        return route.fulfill({
          json: envelope(queued ? [job(id, finished ? "completed" : "running")] : []),
        });
      if (path.endsWith(`/import/${id}/results.csv`))
        return route.fulfill({
          contentType: "text/csv",
          body: "row,username,status\n2,person0,created\n",
        });
      if (path.endsWith(`/import/${id}`)) {
        const offset = Number(url.searchParams.get("offset") ?? 0),
          limit = Number(url.searchParams.get("limit") ?? 50);
        return route.fulfill({
          json: envelope({
            ...job(id, finished ? "completed" : "running"),
            rows: records
              .slice(offset, offset + limit)
              .map((r) => ({ ...r, status: finished || r.row < 12 ? "created" : "ready" })),
          }),
        });
      }
      return route.fulfill({ json: envelope(path.includes("unread") ? { count: 0 } : []) });
    });
    await page.goto("/admin/users");
    await page.getByRole("button", { name: "Import users", exact: true }).click();
    const panel = page.getByRole("dialog", { name: "Import users", exact: true });
    await expectPinnedPanelActions(panel);
    const templatePromise = page.waitForEvent("download");
    await panel.getByRole("button", { name: "Download CSV template" }).click();
    const template = await templatePromise;
    expect(await readFile(await template.path(), "utf8")).toContain(
      "username,email,first_name,last_name",
    );
    await panel
      .getByLabel("CSV file", { exact: true })
      .setInputFiles({ name: "users-2000.csv", mimeType: "text/csv", buffer: Buffer.from(csv) });
    await panel.getByRole("button", { name: "Validate and preview" }).click();
    const table = panel.getByRole("table", { name: "User import rows" });
    await expect(table.getByRole("row")).toHaveCount(51);
    await expect(panel.getByRole("button", { name: "Start background import" })).toBeDisabled();
    await panel.getByText("Enable new accounts", { exact: true }).click();
    await expect(panel.getByRole("heading", { name: "Review import" })).toHaveCount(0);
    await panel.getByRole("button", { name: "Validate and preview" }).click();
    await panel
      .getByText(
        "I reviewed 2000 new accounts and understand onboarding emails will be requested.",
        { exact: true },
      )
      .click();
    await panel.getByRole("button", { name: "Start background import" }).click();
    await expect(
      panel.getByText("Submission response interrupted; retry safely", { exact: true }),
    ).toBeVisible();
    await panel.getByRole("button", { name: "Start background import" }).click();
    await expect(panel.getByRole("progressbar", { name: "User import progress" })).toHaveAttribute(
      "max",
      "2000",
    );
    await expect(table.getByRole("row")).toHaveCount(51);
    expect(submissions).toHaveLength(2);
    expect(submissions[0].request_id).toBe(submissions[1].request_id);
    expect(submissions[1]).toMatchObject({
      csv,
      enabled: false,
      email_verified: false,
      filename: "users-2000.csv",
      review_token: "review-2",
    });
    await expectPinnedPanelActions(panel);
    await panel.getByRole("button", { name: "Continue in background", exact: true }).click();
    await expect(panel).toHaveCount(0);
    finished = true;
    await page.reload();
    await page.getByRole("button", { name: "Import users", exact: true }).click();
    await expect(panel.getByRole("status").filter({ hasText: "2000 of 2000" })).toContainText(
      "2000 created",
    );
    await expect(table.getByRole("row")).toHaveCount(51);
    const downloadPromise = page.waitForEvent("download");
    await panel.getByRole("button", { name: "Download results" }).click();
    const download = await downloadPromise;
    expect(await readFile(await download.path(), "utf8")).toContain("person0,created");
    await panel.getByRole("button", { name: "Done", exact: true }).click();
    await expect(panel).toHaveCount(0);
    expect(submissions).toHaveLength(2);
    expect(errors).toEqual([]);
  });
}

test("failed rows can be retried in a new background job", async ({ page }) => {
  const retries = [];
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/auth/me")) return route.fulfill({ json: envelope({ user }) });
    if (path.endsWith("/import/jobs"))
      return route.fulfill({
        json: envelope([{ ...job(id, "failed", 2), failed: 1, created: 1, processed: 2 }]),
      });
    if (path.endsWith(`/import/${id}/retry`)) {
      retries.push(route.request().postDataJSON());
      return route.fulfill({ status: 202, json: envelope(job(retryID, "queued", 1)) });
    }
    if (path.endsWith(`/import/${id}`))
      return route.fulfill({
        json: envelope({
          ...job(id, "failed", 2),
          failed: 1,
          created: 1,
          processed: 2,
          error: "Identity service unavailable",
          rows: [
            { ...records[0], status: "created" },
            { ...records[1], status: "not_processed" },
          ],
        }),
      });
    if (path.endsWith(`/import/${retryID}`))
      return route.fulfill({
        json: envelope({
          ...job(retryID, "completed", 1),
          rows: [{ ...records[1], status: "created" }],
        }),
      });
    return route.fulfill({ json: envelope(path.includes("unread") ? { count: 0 } : []) });
  });
  await page.goto("/admin/users");
  await page.getByRole("button", { name: "Import users", exact: true }).click();
  const panel = page.getByRole("dialog");
  await panel.getByText("Recent imports (1)", { exact: true }).click();
  await panel.getByRole("button", { name: /users-2000.csv.*failed/ }).click();
  await expect(panel.getByText("Identity service unavailable", { exact: true })).toBeVisible();
  await panel.getByRole("button", { name: "Retry failed rows", exact: true }).click();
  await expect(panel.getByRole("status").filter({ hasText: "1 of 1 processed" })).toContainText(
    "1 created",
  );
  expect(retries).toHaveLength(1);
  expect(retries[0].request_id).toMatch(/^[0-9a-f-]{36}$/);
});

test("read-only users do not see bulk import", async ({ page }) => {
  await page.route("http://127.0.0.1:5417/ssobackend/**", (route) =>
    route.fulfill({
      json: envelope(
        route.request().url().endsWith("/auth/me")
          ? {
              user: {
                ...user,
                isAdmin: false,
                realmRoles: ["user"],
                permissions: ["portal:access", "users:read"],
              },
            }
          : [],
      ),
    }),
  );
  await page.goto("/admin/users");
  await expect(page.getByRole("heading", { name: "Users", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Import users", exact: true })).toHaveCount(0);
});
