import test from "node:test";
import assert from "node:assert/strict";
import {
  describeRequest,
  roleLabel,
  rolesToRequest,
  sortRequests,
  systemsToRequest,
} from "../apps/shell/src/app/settings/pages/access-requests/access-requests-model.ts";

const clims = {
  clientId: "clims",
  displayName: "CLIMS",
  roles: [
    { name: "clims_access", displayName: "CLIMS access", held: true },
    { name: "clims_lab", displayName: "Lab technician", held: false },
    { name: "clims_admin", held: false },
  ],
};
const dhis = {
  clientId: "dhis2",
  displayName: "Data & Statistics",
  roles: [{ name: "dhis_access", held: true }],
};
const request = (id, systemClientId, requestedRole, status, createdAt) => ({
  id,
  systemClientId,
  requestedRole,
  status,
  createdAt,
});

test("only roles the person lacks and is not already waiting for are offered", () => {
  const waiting = [request("1", "clims", "clims_lab", "pending", "2026-12-20")];
  assert.deepEqual(
    rolesToRequest(clims, waiting).map((r) => r.name),
    ["clims_admin"],
  );
  // A decided request does not block asking again.
  const rejected = [request("1", "clims", "clims_lab", "rejected", "2026-12-20")];
  assert.deepEqual(
    rolesToRequest(clims, rejected).map((r) => r.name),
    ["clims_lab", "clims_admin"],
  );
  assert.deepEqual(rolesToRequest(undefined, []), []);
});

test("applications with nothing left to ask for are hidden", () => {
  assert.deepEqual(
    systemsToRequest([clims, dhis], []).map((s) => s.clientId),
    ["clims"],
  );
  const everything = [
    request("1", "clims", "clims_lab", "pending", "2026-12-20"),
    request("2", "clims", "clims_admin", "pending", "2026-12-20"),
  ];
  assert.deepEqual(systemsToRequest([clims, dhis], everything), []);
});

test("requests are named from the options and sorted waiting first, newest next", () => {
  assert.deepEqual(
    describeRequest({ systemClientId: "clims", requestedRole: "clims_lab" }, [clims]),
    {
      application: "CLIMS",
      role: "Lab technician",
    },
  );
  // Unknown to the options (the role was retired): the raw names.
  assert.deepEqual(describeRequest({ systemClientId: "old", requestedRole: "old_role" }, [clims]), {
    application: "old",
    role: "old_role",
  });
  assert.equal(roleLabel({ name: "clims_admin" }), "clims_admin");
  const sorted = sortRequests([
    request("a", "clims", "x", "approved", "2026-12-21 10:00:00+00"),
    request("b", "clims", "y", "pending", "2026-12-01 10:00:00+00"),
    request("c", "clims", "z", "rejected", "2026-12-22 10:00:00+00"),
  ]);
  assert.deepEqual(
    sorted.map((r) => r.id),
    ["b", "c", "a"],
  );
});
