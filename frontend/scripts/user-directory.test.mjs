import test from "node:test";
import assert from "node:assert/strict";
import { setTimeout as sleep } from "node:timers/promises";
import {
  areaName,
  enableInvites,
  forEachLimited,
  nameList,
  nextSort,
  signUpState,
  sortUsers,
  workAreaSummary,
} from "../apps/users/src/components/user-directory.ts";

const people = [
  { username: "zed", lastLoginAt: "2026-12-01T08:00:00Z" },
  { username: "amy", firstName: "Sarah", lastName: "Nambi", lastLoginAt: null },
  { username: "bob", firstName: "joseph", lastLoginAt: "2026-12-20T08:00:00Z" },
];
const order = (list) => list.map((user) => user.username);

test("names sort by what the table shows, ignoring case", () => {
  assert.deepEqual(order(sortUsers(people, { key: "name", direction: "ASC" })), [
    "bob",
    "amy",
    "zed",
  ]);
  assert.deepEqual(order(sortUsers(people, { key: "name", direction: "DESC" })), [
    "zed",
    "amy",
    "bob",
  ]);
});

test("last sign-in sorts newest first, and never-signed-in stays last", () => {
  assert.deepEqual(order(sortUsers(people, { key: "lastLogin", direction: "DESC" })), [
    "bob",
    "zed",
    "amy",
  ]);
  assert.deepEqual(order(sortUsers(people, { key: "lastLogin", direction: "ASC" })), [
    "zed",
    "bob",
    "amy",
  ]);
  assert.equal(sortUsers(people, null), people);
});

test("clicking a header cycles through its two orders, then back to unsorted", () => {
  let sort = nextSort(null, "lastLogin");
  assert.deepEqual(sort, { key: "lastLogin", direction: "DESC" });
  sort = nextSort(sort, "lastLogin");
  assert.deepEqual(sort, { key: "lastLogin", direction: "ASC" });
  assert.equal(nextSort(sort, "lastLogin"), null);
  assert.deepEqual(nextSort(sort, "name"), { key: "name", direction: "ASC" });
});

test("work areas read as places", () => {
  assert.equal(areaName("Masaka", "DISTRICT"), "Masaka district");
  assert.equal(areaName("Masaka District", "DISTRICT"), "Masaka District");
  assert.equal(areaName("Uganda", "NATIONAL"), "Uganda (national)");
  assert.equal(areaName("Kalungu HC III", "HEALTH_FACILITY"), "Kalungu HC III health facility");
  assert.deepEqual(workAreaSummary(undefined), { label: "Uganda (national)", note: "Default" });
  const area = (name, viaGroup = false) => ({
    userId: "u",
    contextId: name,
    name,
    contextType: "DISTRICT",
    scopeMode: "NODE_ONLY",
    isDefault: !viaGroup,
    viaGroup,
  });
  assert.deepEqual(workAreaSummary([area("Masaka")]), {
    label: "Masaka district",
    note: undefined,
  });
  assert.deepEqual(workAreaSummary([area("Masaka", true), area("Rakai", true)]), {
    label: "Masaka district",
    note: "Through a group · +1 more",
  });
});

test("bulk work runs a few at a time and keeps going past failures", async () => {
  let running = 0;
  let peak = 0;
  const result = await forEachLimited([1, 2, 3, 4, 5, 6, 7], 3, async (n) => {
    running += 1;
    peak = Math.max(peak, running);
    await sleep(5);
    running -= 1;
    if (n % 3 === 0) throw new Error(`no ${n}`);
  });
  assert.equal(peak, 3);
  assert.deepEqual(result.done.sort(), [1, 2, 4, 5, 7]);
  assert.deepEqual(result.failed.map((f) => f.item).sort(), [3, 6]);
  assert.deepEqual(await forEachLimited([], 4, async () => {}), { done: [], failed: [] });
});

test("name lists stay short", () => {
  assert.equal(nameList(["ada"]), "ada");
  assert.equal(nameList(["ada", "bob"]), "ada and bob");
  assert.equal(nameList(["ada", "bob", "cy"]), "ada, bob and cy");
  assert.equal(nameList(["a", "b", "c", "d", "e"]), "a, b, c and 2 others");
});

test("sign-up state comes from Keycloak still asking for a password", () => {
  assert.equal(signUpState({ enabled: true, requirePwdChange: false }), null);
  assert.equal(signUpState({ enabled: true, requirePwdChange: true }), "invite-pending");
  assert.equal(signUpState({ enabled: false, requirePwdChange: true }), "invited-when-enabled");
  assert.equal(signUpState({ isActive: true, requirePwdChange: true, lastLoginAt: null }), "invite-pending");
  // Someone who signed in before was given a temporary password.
  assert.equal(
    signUpState({ enabled: true, requirePwdChange: true, lastLoginAt: "2026-12-01T08:00:00Z" }),
    "must-set-password",
  );
});

test("enabling reports who was emailed and whose email failed", () => {
  assert.deepEqual(
    enableInvites([
      { username: "ada", onboardingEmail: "sent" },
      { username: "ben" },
      { username: "cy", onboardingEmail: "failed" },
    ]),
    { emailed: ["ada"], failed: ["cy"] },
  );
});
