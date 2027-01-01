import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { expectPinnedPanelActions } from "./panel-assertions.mjs";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "communication-admin",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  systems: [],
  accessibleSystems: [],
  emailVerified: true,
  requirePwdChange: false,
  permissions: [
    "portal:access",
    "announcements:read",
    "announcements:write",
    "email:read",
    "email:send",
    "email:manage",
  ],
};
const announcement = {
  id: "notice-1",
  title: "Existing notice",
  message: "Original notice body",
  summary: null,
  level: "INFO",
  priority: 0,
  status: "DRAFT",
  audience_type: "ALL_USERS",
  is_pinned: false,
  notify_by_email: false,
  notify_by_sms: false,
  attachment_count: 0,
  created_at: "2026-12-15T00:00:00Z",
  updated_at: "2026-12-15T00:00:00Z",
  version: 1,
};

async function mockCommunications(page) {
  const writes = [];
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    let data = [];
    if (path.endsWith("/auth/me")) data = { user: admin };
    else if (["POST", "PUT"].includes(request.method())) {
      writes.push({ path, method: request.method(), body: request.postDataJSON() });
      if (writes.length === 1)
        return route.fulfill({
          status: 500,
          json: {
            success: false,
            error: { code: "INTERNAL_ERROR", message: "Delivery service unavailable" },
          },
        });
      data = path.includes("/announcements")
        ? { ...announcement, ...request.postDataJSON() }
        : { message: "Accepted" };
    } else if (path.endsWith("/admin/announcements")) data = [announcement];
    else if (path.includes("unread")) data = { count: 0 };
    await route.fulfill({ json: { success: true, data } });
  });
  return { writes, errors };
}

for (const width of [1280, 390]) {
  test(`announcement create and edit actions stay pinned at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const { writes, errors } = await mockCommunications(page);
    await page.goto("/admin/announcements");
    await page.getByRole("button", { name: "New announcement", exact: true }).click();
    const panel = page.getByRole("dialog");
    await expectPinnedPanelActions(panel);
    const save = panel.getByRole("button", { name: "Create announcement", exact: true });
    await expect(save).toBeDisabled();
    await panel.getByRole("textbox", { name: "Title", exact: true }).fill("New notice");
    await panel
      .getByRole("textbox", { name: "Message", exact: true })
      .fill("Important announcement");
    await save.click();
    await expect(page.getByText("Delivery service unavailable", { exact: true })).toBeVisible();
    await expect(panel.getByRole("textbox", { name: "Title", exact: true })).toHaveValue(
      "New notice",
    );
    await expectPinnedPanelActions(panel);
    await save.click();
    await expect(panel).toHaveCount(0);
    expect(writes).toHaveLength(2);
    expect(writes[1]).toEqual(writes[0]);
    expect(writes[1].body).toMatchObject({
      title: "New notice",
      message: "Important announcement",
      status: "DRAFT",
    });
    const row = page.getByRole("row").filter({ hasText: "Existing notice" });
    await row.locator("button.cds--overflow-menu").click();
    await page.getByRole("menuitem", { name: "Edit", exact: true }).click();
    await expectPinnedPanelActions(panel);
    await panel.getByRole("textbox", { name: "Title", exact: true }).fill("Edited notice");
    await panel.getByRole("button", { name: "Reset", exact: true }).click();
    await expect(panel.getByRole("textbox", { name: "Title", exact: true })).toHaveValue(
      "Existing notice",
    );
    await panel.getByRole("textbox", { name: "Title", exact: true }).fill("Edited notice");
    await panel.getByRole("button", { name: "Save changes", exact: true }).click();
    await expect(panel).toHaveCount(0);
    expect(writes).toHaveLength(3);
    expect(writes[2]).toMatchObject({
      path: "/ssobackend/api/v1/admin/announcements/notice-1",
      method: "PUT",
      body: { title: "Edited notice" },
    });
    await page.getByRole("button", { name: "New announcement", exact: true }).click();
    await panel.getByRole("button", { name: "Cancel", exact: true }).click();
    await expect(panel).toHaveCount(0);
    expect(writes).toHaveLength(3);
    expect(errors).toEqual([]);
  });

  test(`email queue and send actions stay pinned at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const { writes, errors } = await mockCommunications(page);
    await page.goto("/admin/emails");
    await page.getByRole("button", { name: "Send email", exact: true }).click();
    const panel = page.getByRole("dialog");
    const footer = panel.locator(".app-side-panel__action-host");
    await expectPinnedPanelActions(panel);
    await panel
      .getByRole("textbox", { name: "Recipient email", exact: true })
      .fill("reviewer@example.org");
    await panel.getByRole("textbox", { name: "Subject", exact: true }).fill("Delivery check");
    await footer.getByRole("button", { name: "Queue email", exact: true }).click();
    expect(writes).toHaveLength(0);
    await panel
      .getByRole("textbox", { name: "Plain text message", exact: true })
      .fill("Review this draft");
    await footer.getByRole("button", { name: "Queue email", exact: true }).click();
    await expect(page.getByText("Delivery service unavailable", { exact: true })).toBeVisible();
    await expectPinnedPanelActions(panel);
    await expect(panel.getByRole("textbox", { name: "Subject", exact: true })).toHaveValue(
      "Delivery check",
    );
    await footer.getByRole("button", { name: "Queue email", exact: true }).click();
    await expect(panel).toHaveCount(0);
    expect(writes).toHaveLength(2);
    expect(writes[1]).toEqual(writes[0]);
    expect(writes[1]).toMatchObject({
      path: "/ssobackend/api/v1/emails/queue",
      body: {
        to: [{ email: "reviewer@example.org" }],
        subject: "Delivery check",
        text_body: "Review this draft",
      },
    });
    await page.getByRole("button", { name: "Send email", exact: true }).click();
    await panel.getByText("Send now", { exact: true }).click();
    await panel.getByRole("textbox", { name: "Subject", exact: true }).fill("Discard draft");
    await footer.getByRole("button", { name: "Clear", exact: true }).click();
    await expect(panel.getByRole("textbox", { name: "Subject", exact: true })).toHaveValue("");
    await panel
      .getByRole("textbox", { name: "Recipient email", exact: true })
      .fill("reviewer@example.org");
    await panel.getByRole("textbox", { name: "Subject", exact: true }).fill("Send check");
    await panel
      .getByRole("textbox", { name: "Plain text message", exact: true })
      .fill("Send this message");
    await expectPinnedPanelActions(panel);
    await footer.getByRole("button", { name: "Send email", exact: true }).click();
    await expect(panel).toHaveCount(0);
    expect(writes).toHaveLength(3);
    expect(writes[2]).toMatchObject({
      path: "/ssobackend/api/v1/emails/send",
      body: { subject: "Send check", text_body: "Send this message" },
    });
    expect(errors).toEqual([]);
  });
}
