/* global clearTimeout, document, setTimeout, window */
import { URL } from "node:url";
import { test, expect } from "@playwright/test";

// Hosted modules sign in to their own backend with keycloak-js check-sso, which
// redirects a hidden iframe to this portal page (docs/hosted-modules.md).
test("the portal serves the silent sign-in page and it reports back to the portal window", async ({
  page,
}) => {
  const response = await page.request.get("/silent-check-sso.html");
  expect(response.ok()).toBe(true);
  expect(response.headers()["content-type"]).toContain("text/html");

  await page.goto("/offline.html");
  const callback = "/silent-check-sso.html#state=abc&session_state=def&code=xyz";
  const received = await page.evaluate(
    (callback) =>
      new Promise((resolve, reject) => {
        const timer = setTimeout(() => reject(new Error("no message")), 5000);
        window.addEventListener("message", (event) => {
          if (event.origin !== window.location.origin) return;
          clearTimeout(timer);
          resolve(event.data);
        });
        const frame = document.createElement("iframe");
        frame.src = callback;
        document.body.append(frame);
      }),
    callback,
  );
  expect(received).toBe(new URL(callback, page.url()).href);
});
