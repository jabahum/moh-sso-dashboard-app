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
const csv =
  "username,email,first_name,last_name\nalice,alice@example.org,Alice,Doe\nbad,invalid,Bad,Email\nexisting,existing@example.org,Existing,Person\ndana,dana@example.org,Dana,Doe\n";
const row = (line, username, status, message) => ({
  row: line,
  username,
  email: `${username}@example.org`,
  first_name: username,
  last_name: "Doe",
  status,
  message,
});
const originalRows = [
  row(2, "alice", "ready", "Ready to create"),
  row(3, "bad", "invalid", "Invalid email"),
  row(4, "existing", "exists", "Account already exists"),
  row(5, "dana", "ready", "Ready to create"),
];
const envelope = (data) => ({ success: true, data });

for (const width of [1280, 390]) {
  test(`bulk import validates, reviews batches, recovers, and exports results at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    let previews = 0;
    const writes = [];
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
      const request = route.request();
      const path = new URL(request.url()).pathname;
      if (path.endsWith("/auth/me")) return route.fulfill({ json: envelope({ user }) });
      if (path.endsWith("/admin/users/import/preview")) {
        previews++;
        if (previews === 1)
          return route.fulfill({
            status: 502,
            json: {
              success: false,
              error: { code: "USER_LOOKUP_FAILED", message: "Unable to check existing users" },
            },
          });
        const rows =
          previews >= 4
            ? originalRows.map((r) =>
                r.username === "alice" ? { ...r, status: "exists", message: "Already created" } : r,
              )
            : originalRows;
        return route.fulfill({
          json: envelope({
            rows,
            ready: previews >= 4 ? 1 : 2,
            skipped: previews >= 4 ? 3 : 2,
            created: 0,
            failed: 0,
            done: false,
            next_offset: 0,
            review_token: "review-" + previews,
          }),
        });
      }
      if (path.endsWith("/admin/users/import/execute")) {
        const body = request.postDataJSON();
        writes.push(body);
        if (writes.length === 1)
          return route.fulfill({
            json: envelope({
              rows: [
                { ...originalRows[0], status: "created", message: "Created", user_id: "new-alice" },
              ],
              ready: 0,
              created: 1,
              skipped: 0,
              failed: 0,
              next_offset: 1,
              done: false,
            }),
          });
        if (writes.length === 2)
          return route.fulfill({
            status: 502,
            json: {
              success: false,
              error: { code: "UPSTREAM_ERROR", message: "Connection interrupted; preview again" },
            },
          });
        return route.fulfill({
          json: envelope({
            rows: originalRows.map((r) =>
              r.username === "alice"
                ? { ...r, status: "exists" }
                : r.username === "dana"
                  ? { ...r, status: "created", message: "Created", user_id: "new-dana" }
                  : r,
            ),
            ready: 0,
            created: 1,
            skipped: 3,
            failed: 0,
            next_offset: 4,
            done: true,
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
      .setInputFiles({ name: "users.csv", mimeType: "text/csv", buffer: Buffer.from(csv) });
    await panel.getByRole("button", { name: "Validate and preview" }).click();
    await expect(panel.getByText("Unable to check existing users", { exact: true })).toBeVisible();
    await expect(panel.getByText("Selected: users.csv")).toBeVisible();
    await panel.getByRole("button", { name: "Validate and preview" }).click();
    await expect(panel.getByRole("button", { name: "Import 2 users" })).toBeDisabled();
    await panel
      .getByText("I reviewed 2 new accounts and understand onboarding emails will be requested.", {
        exact: true,
      })
      .click();
    await panel.getByText("Enable new accounts", { exact: true }).click();
    await expect(panel.getByRole("button", { name: "Import 2 users" })).toHaveCount(0);
    expect(writes).toHaveLength(0);
    await panel.getByRole("button", { name: "Validate and preview" }).click();
    await panel
      .getByText("I reviewed 2 new accounts and understand onboarding emails will be requested.", {
        exact: true,
      })
      .click();
    await expectPinnedPanelActions(panel);
    await panel.getByRole("button", { name: "Import 2 users" }).click();
    await expect(panel.getByRole("heading", { name: "Import results" })).toBeVisible();
    await expect(
      panel.getByText("Connection interrupted; preview again", { exact: true }),
    ).toBeVisible();
    await expect(panel.getByRole("status").filter({ hasText: "1 created" })).toContainText(
      "1 created · 2 skipped · 1 failed",
    );
    expect(writes).toHaveLength(2);
    expect(writes[0]).toMatchObject({
      csv,
      enabled: false,
      email_verified: false,
      review_token: "review-3",
      offset: 0,
    });
    expect(writes[1].offset).toBe(1);
    const resultPromise = page.waitForEvent("download");
    await panel.getByRole("button", { name: "Download results" }).click();
    const result = await resultPromise;
    const resultCSV = await readFile(await result.path(), "utf8");
    expect(resultCSV).toContain('"created"');
    expect(resultCSV).toContain('"not_processed"');
    await panel.getByRole("button", { name: "Preview file again" }).click();
    await panel
      .getByText("I reviewed 1 new account and understand onboarding emails will be requested.", {
        exact: true,
      })
      .click();
    await panel.getByRole("button", { name: "Import 1 user" }).click();
    await expect(panel.getByRole("status").filter({ hasText: "1 created" })).toContainText(
      "1 created · 3 skipped · 0 failed",
    );
    await expectPinnedPanelActions(panel);
    await panel.getByRole("button", { name: "Done", exact: true }).click();
    await expect(panel).toHaveCount(0);
    expect(writes).toHaveLength(3);
    expect(errors).toEqual([]);
  });
}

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
