import test from "node:test";
import assert from "node:assert/strict";
import {
  hasAccessToGive,
  mergeAccess,
  phoneProblem,
  textProblem,
  withDefaultWorkArea,
  workAreaAssignment,
} from "../apps/users/src/components/new-user-details.ts";

test("phone numbers: empty is fine, local and international forms pass, junk fails", () => {
  for (const ok of ["", "0772 123 456", "+256 772-123-456", "(0772) 123456", "00256772123456"]) {
    assert.equal(phoneProblem(ok), null, ok);
  }
  assert.match(phoneProblem("0772 ABC"), /digits only/);
  assert.match(phoneProblem("0772"), /full number/);
  assert.match(phoneProblem("1234567890123456"), /full number/);
});

test("job title and organisation are limited to 100 characters", () => {
  assert.equal(textProblem("Job title", "a".repeat(100)), null);
  assert.match(textProblem("Organisation", "a".repeat(101)), /at most 100/);
});

test("access for a new account keeps what it has and adds the chosen roles", () => {
  const merged = mergeAccess(
    { realmRoles: ["user"], clientRoles: { clims: ["clims_viewer"] } },
    ["data_officer", "user"],
    { clims: ["clims_access", "clims_viewer"], poes: ["poes_access"], empty: [] },
  );
  assert.deepEqual(merged, {
    realmRoles: ["user", "data_officer"],
    clientRoles: { clims: ["clims_viewer", "clims_access"], poes: ["poes_access"] },
  });
  assert.equal(hasAccessToGive([], { clims: [] }), false);
  assert.equal(hasAccessToGive([], { clims: ["clims_access"] }), true);
});

test("the work area becomes the default assignment, with or without the areas below", () => {
  assert.deepEqual(workAreaAssignment("ctx-1", true), {
    contextNodeId: "ctx-1",
    scopeMode: "NODE_AND_DESCENDANTS",
    isDefault: true,
    source: "PORTAL",
  });
  assert.equal(workAreaAssignment("ctx-1", false).scopeMode, "NODE_ONLY");
});

test("setting a default work area keeps the others, no longer default", () => {
  const next = withDefaultWorkArea(
    [
      { contextNodeId: "old", scopeMode: "NODE_ONLY", isDefault: true, source: "PORTAL" },
      {
        contextNodeId: "sync",
        scopeMode: "NODE_AND_DESCENDANTS",
        isDefault: false,
        source: "IDENTITY_SYNC",
        sourceReference: "clims",
        validUntil: "2027-01-01T00:00:00Z",
      },
      { contextNodeId: "masaka", scopeMode: "NODE_ONLY", isDefault: false, source: "PORTAL" },
    ],
    "masaka",
    true,
  );
  assert.deepEqual(next, [
    {
      contextNodeId: "masaka",
      scopeMode: "NODE_AND_DESCENDANTS",
      isDefault: true,
      source: "PORTAL",
    },
    { contextNodeId: "old", scopeMode: "NODE_ONLY", isDefault: false, source: "PORTAL" },
    {
      contextNodeId: "sync",
      scopeMode: "NODE_AND_DESCENDANTS",
      isDefault: false,
      source: "IDENTITY_SYNC",
      validUntil: "2027-01-01T00:00:00Z",
      sourceReference: "clims",
    },
  ]);
});
