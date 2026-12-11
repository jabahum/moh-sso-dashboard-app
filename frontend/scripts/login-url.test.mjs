import { test } from "node:test";
import assert from "node:assert/strict";
import { currentPortalReturnTo } from "../packages/auth/src/auth/login-url.ts";

function at(path, search = "", hash = "") {
  globalThis.window = { location: { pathname: path, search, hash } };
}

test("return-to keeps the page, query and an ordinary hash", () => {
  at("/admin/clients", "?page=2", "#details");
  assert.equal(currentPortalReturnTo(), "/admin/clients?page=2#details");
});

test("return-to drops an OIDC callback hash so it is not replayed after sign-in", () => {
  for (const hash of [
    "#state=abc&session_state=def&code=xyz",
    "#error=login_required&state=abc",
    "#iss=https%3A%2F%2Fsso.example.org&code=xyz",
    "#foo=1&code=xyz",
  ]) {
    at("/apps/news", "", hash);
    assert.equal(currentPortalReturnTo(), "/apps/news", hash);
  }
});

test("return-to falls back to the root outside a browser", () => {
  delete globalThis.window;
  assert.equal(currentPortalReturnTo(), "/");
});
