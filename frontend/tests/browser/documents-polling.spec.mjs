// The Documents list checks a spreadsheet's processing status only while it
// is still being processed; finished spreadsheets are not polled.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "documents-admin",
  firstName: "Documents",
  email: "documents-admin@example.invalid",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "systems:launch", "documents:read", "documents:write"],
  // The DWH apps open only for people with the data-statistics system.
  systems: ["data-statistics"],
  accessibleSystems: [],
  emailVerified: true,
  requirePwdChange: false,
};

const spreadsheet = (id, filename, status) => ({
  id,
  original_filename: filename,
  content_type: "text/csv",
  size: 120,
  status,
  uploaded_by: admin.id,
  created_at: "2026-12-29T08:00:00Z",
  metadata: { template_code: "", report_date: "2026-12-28" },
});

const process = (documentId, status) => ({
  id: `p-${documentId}`,
  document_id: documentId,
  status,
  progress: status === "COMPLETED" ? 100 : 40,
  created_at: "2026-12-29T08:00:01Z",
  started_at: "2026-12-29T08:00:01Z",
  finished_at: status === "COMPLETED" ? "2026-12-29T08:00:05Z" : "",
  updated_at: "2026-12-29T08:00:05Z",
});

test("finished spreadsheets are not polled; one being processed is, until it finishes", async ({
  page,
}) => {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const calls = { done: 0, busy: 0 };
  let busyStatus = "PROCESSING";

  await page.route("**/ssobackend/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    let data = [];
    if (path.endsWith("/auth/me")) data = { user: admin };
    else if (path.endsWith("/documents"))
      data = [
        spreadsheet("doc-done", "finished.csv", "COMPLETED"),
        spreadsheet("doc-busy", "running.csv", "PROCESSING"),
      ];
    else if (path.endsWith("/documents/doc-done/processes")) {
      calls.done += 1;
      data = [process("doc-done", "COMPLETED")];
    } else if (path.endsWith("/documents/doc-busy/processes")) {
      calls.busy += 1;
      data = [process("doc-busy", busyStatus)];
    } else if (path.includes("unread")) data = { count: 0 };
    else if (path.endsWith("/documents/stats")) data = {};
    await route.fulfill({ json: { success: true, data } });
  });

  await page.goto("/apps/dwh/documents");
  await expect(page.getByText("finished.csv")).toBeAttached();
  await expect(page.getByText("running.csv")).toBeAttached();

  // The running spreadsheet is checked again every few seconds.
  await expect.poll(() => calls.busy, { timeout: 15_000 }).toBeGreaterThanOrEqual(3);
  // The finished one was fetched once and never again.
  expect(calls.done).toBe(1);

  // Once processing finishes, its checks stop too.
  busyStatus = "COMPLETED";
  await expect.poll(() => calls.busy, { timeout: 10_000 }).toBeGreaterThanOrEqual(4);
  const settled = calls.busy;
  await page.waitForTimeout(7_000);
  expect(calls.busy).toBe(settled);
  expect(calls.done).toBe(1);
  expect(errors).toEqual([]);
});
