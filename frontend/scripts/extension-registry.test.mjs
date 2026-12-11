// Tests for the extension registry and configuration resolver in
// packages/extensions/src. Node runs the TypeScript source directly
// (type stripping), so these need no build.
import assert from "node:assert/strict";
import process from "node:process";
import { test } from "node:test";
import { URL } from "node:url";

if (!process.features?.typescript) {
  throw new Error(
    `These tests run the TypeScript source directly and need Node 22.18 or later (CI uses Node 22); this is Node ${process.versions.node}.`,
  );
}

const registryUrl = new URL(
  "../packages/extensions/src/registry.ts",
  import.meta.url,
);
const {
  EXTENSION_API_VERSION,
  createExtensionRegistry,
  extensionInstanceId,
  getExtensionRegistry,
} = await import(registryUrl.href);

const SLOT = "admin.home.widgets";

const allowAll = {
  hasAllPermissions: () => true,
  hasAnyPermission: () => true,
  hasSystem: () => true,
  hasSystemRole: () => true,
  isFeatureEnabled: () => true,
};

function accessFor({ permissions = [], systems = [], roles = {}, flags = [] } = {}) {
  return {
    hasAllPermissions: (required) => required.every((p) => permissions.includes(p)),
    hasAnyPermission: (required) => required.some((p) => permissions.includes(p)),
    hasSystem: (system) => systems.includes(system),
    hasSystemRole: (system, role) => (roles[system] ?? []).includes(role),
    isFeatureEnabled: (flag) => flags.includes(flag),
  };
}

const parcel = () => ({ mount: async () => {}, unmount: async () => {} });

function extension(id, overrides = {}) {
  return {
    id,
    module: "@moh-sso/test",
    apiVersion: EXTENSION_API_VERSION,
    title: id,
    load: async () => parcel(),
    ...overrides,
  };
}

function registryWithSlot(slot = { name: SLOT, owner: "@moh-sso/shell" }) {
  const registry = createExtensionRegistry();
  assert.equal(registry.registerSlot(slot), true);
  return registry;
}

const ids = (resolution) => resolution.instances.map((instance) => instance.instanceId);
const codes = (diagnostics) => diagnostics.map((diagnostic) => diagnostic.code);

test("orders by order, then instance id, with unordered instances last", () => {
  const registry = registryWithSlot();
  registry.registerExtension(extension("charlie", { defaultSlots: [{ slot: SLOT }] }));
  registry.registerExtension(extension("alpha", { defaultSlots: [{ slot: SLOT }] }));
  registry.registerExtension(extension("bravo", { defaultSlots: [{ slot: SLOT, order: 1 }] }));
  registry.registerExtension(extension("delta", { defaultSlots: [{ slot: SLOT, order: 1 }] }));
  registry.registerExtension(extension("echo", { defaultSlots: [{ slot: SLOT, order: -5 }] }));
  assert.deepEqual(ids(registry.resolveSlot(SLOT, allowAll)), [
    "echo",
    "bravo",
    "delta",
    "alpha",
    "charlie",
  ]);
});

test("the result does not depend on registration order", () => {
  const definitions = ["x", "y", "z"].map((id) =>
    extension(id, { defaultSlots: [{ slot: SLOT }, { slot: SLOT, key: "second" }] }),
  );
  const forward = registryWithSlot();
  const backward = registryWithSlot();
  definitions.forEach((d) => forward.registerExtension(d));
  [...definitions].reverse().forEach((d) => backward.registerExtension(d));
  assert.deepEqual(forward.resolveSlot(SLOT, allowAll), backward.resolveSlot(SLOT, allowAll));
});

test("later configuration layers override earlier ones and the defaults", () => {
  const registry = registryWithSlot();
  registry.registerExtension(
    extension("reports", {
      defaultSettings: { limit: 5, title: "Reports" },
      defaultSlots: [{ slot: SLOT, order: 1, settings: { limit: 10 } }],
    }),
  );
  registry.registerExtension(extension("news", { defaultSlots: [{ slot: SLOT, order: 2 }] }));

  const deployment = {
    source: "deployment",
    slots: { [SLOT]: { configure: { reports: { limit: 20 } }, order: { news: 0 } } },
  };
  const organization = {
    source: "organization",
    slots: { [SLOT]: { configure: { reports: { title: "Our reports" } }, order: { reports: -1 } } },
  };
  const resolution = registry.resolveSlot(SLOT, allowAll, [deployment, organization]);
  assert.deepEqual(ids(resolution), ["reports", "news"]);
  assert.deepEqual(resolution.instances[0].settings, { limit: 20, title: "Our reports" });
  assert.deepEqual(resolution.diagnostics, []);
});

test("a layer removes before it adds, so a later layer can restore a removed instance", () => {
  const registry = registryWithSlot();
  registry.registerExtension(
    extension("reports", { defaultSlots: [{ slot: SLOT, settings: { limit: 3 } }] }),
  );
  const hide = { source: "deployment", slots: { [SLOT]: { remove: ["reports"] } } };
  assert.deepEqual(ids(registry.resolveSlot(SLOT, allowAll, [hide])), []);

  const restore = {
    source: "organization",
    slots: { [SLOT]: { add: [{ extension: "reports", settings: { limit: 7 } }] } },
  };
  const restored = registry.resolveSlot(SLOT, allowAll, [hide, restore]);
  assert.deepEqual(ids(restored), ["reports"]);
  assert.deepEqual(
    restored.instances[0].settings,
    { limit: 7 },
    "a re-added instance starts from its add",
  );

  const replace = {
    source: "deployment",
    slots: {
      [SLOT]: { remove: ["reports"], add: [{ extension: "reports", settings: { limit: 9 } }] },
    },
  };
  assert.deepEqual(registry.resolveSlot(SLOT, allowAll, [replace]).instances[0].settings, {
    limit: 9,
  });
});

test("several instances of one extension keep separate settings", () => {
  const registry = registryWithSlot();
  registry.registerExtension(
    extension("reports", { defaultSettings: { limit: 5 }, defaultSlots: [{ slot: SLOT }] }),
  );
  const layer = {
    source: "deployment",
    slots: {
      [SLOT]: {
        add: [{ extension: "reports", key: "failed", order: 2, settings: { status: "failed" } }],
        configure: { "reports:failed": { limit: 2 } },
      },
    },
  };
  const resolution = registry.resolveSlot(SLOT, allowAll, [layer]);
  assert.deepEqual(ids(resolution), ["reports:failed", "reports"]);
  const [failed, plain] = resolution.instances;
  assert.equal(failed.extensionId, "reports");
  assert.deepEqual(failed.settings, { limit: 2, status: "failed" });
  assert.deepEqual(plain.settings, { limit: 5 });
  assert.notEqual(failed.settings, plain.settings);
  assert.equal(extensionInstanceId("reports", "failed"), "reports:failed");
});

test("resolving never changes the definitions or configuration it reads", () => {
  const registry = registryWithSlot();
  const defaultSettings = Object.freeze({ limit: 5 });
  const slotSettings = Object.freeze({ limit: 6 });
  registry.registerExtension(
    extension("reports", {
      defaultSettings,
      defaultSlots: [Object.freeze({ slot: SLOT, settings: slotSettings })],
    }),
  );
  const layer = Object.freeze({
    source: "deployment",
    slots: Object.freeze({
      [SLOT]: Object.freeze({ configure: Object.freeze({ reports: Object.freeze({ limit: 8 }) }) }),
    }),
  });
  const first = registry.resolveSlot(SLOT, allowAll, [layer]);
  const second = registry.resolveSlot(SLOT, allowAll);
  assert.deepEqual(first.instances[0].settings, { limit: 8 });
  assert.deepEqual(second.instances[0].settings, { limit: 6 });
});

test("access uses the route-guard semantics and is re-evaluated on every resolve", () => {
  const registry = registryWithSlot();
  registry.registerExtension(extension("open", { defaultSlots: [{ slot: SLOT, order: 1 }] }));
  registry.registerExtension(
    extension("reports", {
      requirements: {
        requiredPermissions: ["report_scheduler:read"],
        requiredSystems: ["data-statistics"],
      },
      defaultSlots: [{ slot: SLOT, order: 2 }],
    }),
  );
  registry.registerExtension(
    extension("quality", {
      requirements: { requiredAnyPermissions: ["documents:read", "data_quality:read"] },
      defaultSlots: [{ slot: SLOT, order: 3 }],
    }),
  );
  registry.registerExtension(
    extension("admin-only", {
      requirements: { requiredSystemRoles: [{ system: "settings", role: "admin" }] },
      defaultSlots: [{ slot: SLOT, order: 4 }],
    }),
  );
  registry.registerExtension(
    extension("pilot", {
      requirements: { featureFlags: ["extensions-pilot"] },
      defaultSlots: [{ slot: SLOT, order: 5 }],
    }),
  );

  const nobody = registry.resolveSlot(SLOT, accessFor());
  assert.deepEqual(ids(nobody), ["open"]);
  assert.deepEqual(nobody.hiddenByAccess, ["reports", "quality", "admin-only", "pilot"]);

  const permissionWithoutSystem = registry.resolveSlot(
    SLOT,
    accessFor({ permissions: ["report_scheduler:read"] }),
  );
  assert.deepEqual(
    ids(permissionWithoutSystem),
    ["open"],
    "a permission alone is not enough without the system",
  );

  const everyone = registry.resolveSlot(
    SLOT,
    accessFor({
      permissions: ["report_scheduler:read", "data_quality:read"],
      systems: ["data-statistics"],
      roles: { settings: ["admin"] },
      flags: ["extensions-pilot"],
    }),
  );
  assert.deepEqual(ids(everyone), ["open", "reports", "quality", "admin-only", "pilot"]);

  const withoutFlagSupport = { ...allowAll, isFeatureEnabled: undefined };
  assert.ok(
    !ids(registry.resolveSlot(SLOT, withoutFlagSupport)).includes("pilot"),
    "no flag check means flags are off",
  );
});

test("unauthorized extensions are never loaded by resolving", () => {
  const registry = registryWithSlot();
  let loads = 0;
  registry.registerExtension(
    extension("secret", {
      requirements: { requiredPermissions: ["audit:read"] },
      defaultSlots: [{ slot: SLOT }],
      load: async () => {
        loads += 1;
        return parcel();
      },
    }),
  );
  registry.resolveSlot(SLOT, accessFor());
  registry.resolveSlot(SLOT, allowAll);
  assert.equal(loads, 0, "resolving only decides; slots load visible instances themselves");
});

test("duplicate and invalid registrations are rejected with diagnostics", () => {
  const registry = registryWithSlot();
  assert.equal(
    registry.registerSlot({ name: SLOT, owner: "@moh-sso/shell" }),
    true,
    "same slot again is fine",
  );
  assert.equal(registry.registerSlot({ name: SLOT, owner: "@moh-sso/other" }), false);
  assert.equal(registry.registerSlot({ name: "Bad Name", owner: "@moh-sso/shell" }), false);

  assert.equal(registry.registerExtension(extension("reports")), true);
  assert.equal(
    registry.registerExtension(extension("reports", { module: "@moh-sso/other" })),
    false,
  );
  assert.equal(
    registry.registerExtension(extension("future", { apiVersion: EXTENSION_API_VERSION + 1 })),
    false,
  );
  assert.equal(registry.registerExtension(extension("no-load", { load: undefined })), false);
  assert.equal(
    registry.getExtension("reports").module,
    "@moh-sso/test",
    "the first registration is kept",
  );
  assert.equal(registry.getExtension("future"), undefined);
  assert.deepEqual(codes(registry.getDiagnostics()), [
    "duplicate-slot",
    "invalid-definition",
    "duplicate-extension",
    "incompatible-api-version",
    "invalid-definition",
  ]);
});

test("the same module registering again replaces its definition", () => {
  const registry = registryWithSlot();
  registry.registerExtension(
    extension("reports", { title: "Old", defaultSlots: [{ slot: SLOT }] }),
  );
  assert.equal(
    registry.registerExtension(
      extension("reports", { title: "New", defaultSlots: [{ slot: SLOT }] }),
    ),
    true,
  );
  assert.equal(registry.resolveSlot(SLOT, allowAll).instances[0].title, "New");
  assert.deepEqual(registry.getDiagnostics(), []);
});

test("invalid configuration is reported and skipped, never applied", () => {
  const registry = registryWithSlot();
  registry.registerExtension(
    extension("reports", {
      defaultSettings: { limit: 5 },
      validateSettings: (settings) =>
        typeof settings.limit === "number" && settings.limit > 0
          ? []
          : ["limit must be a positive number"],
      defaultSlots: [{ slot: SLOT }],
    }),
  );
  registry.registerExtension(extension("news", { defaultSlots: [{ slot: SLOT }] }));
  const layer = {
    source: "deployment",
    slots: {
      [SLOT]: {
        add: [{ extension: "missing" }, { extension: "news" }],
        remove: ["ghost"],
        configure: { reports: { limit: -1 }, phantom: { a: 1 } },
        order: { nowhere: 1 },
      },
    },
  };
  const resolution = registry.resolveSlot(SLOT, allowAll, [layer]);
  assert.deepEqual(
    ids(resolution),
    ["news"],
    "the instance with invalid settings is hidden, not shown with them",
  );
  assert.deepEqual(codes(resolution.diagnostics).sort(), [
    "duplicate-instance",
    "invalid-settings",
    "unknown-extension",
    "unknown-instance",
    "unknown-instance",
    "unknown-instance",
  ]);
  for (const diagnostic of resolution.diagnostics) assert.equal(diagnostic.slot, SLOT);
  assert.ok(
    resolution.diagnostics.some((d) => d.source === "deployment" && d.extensionId === "missing"),
  );
});

test("an unknown slot resolves to nothing", () => {
  const registry = createExtensionRegistry();
  const resolution = registry.resolveSlot("nowhere.slot", allowAll);
  assert.deepEqual(resolution.instances, []);
  assert.deepEqual(codes(resolution.diagnostics), ["unknown-slot"]);
});

test("a slot's maximum applies after access filtering and ordering", () => {
  const registry = registryWithSlot({ name: SLOT, owner: "@moh-sso/shell", maxInstances: 2 });
  registry.registerExtension(extension("a", { defaultSlots: [{ slot: SLOT, order: 1 }] }));
  registry.registerExtension(
    extension("b", {
      requirements: { requiredPermissions: ["x"] },
      defaultSlots: [{ slot: SLOT, order: 2 }],
    }),
  );
  registry.registerExtension(extension("c", { defaultSlots: [{ slot: SLOT, order: 3 }] }));
  registry.registerExtension(extension("d", { defaultSlots: [{ slot: SLOT, order: 4 }] }));
  const resolution = registry.resolveSlot(SLOT, accessFor());
  assert.deepEqual(ids(resolution), ["a", "c"]);
  assert.deepEqual(codes(resolution.diagnostics), ["slot-full"]);
  assert.equal(resolution.diagnostics[0].instanceId, "d");
});

test("loading is cached per extension, validated, and retried after a failure", async () => {
  const registry = createExtensionRegistry();
  let calls = 0;
  let fail = true;
  registry.registerExtension(
    extension("flaky", {
      load: async () => {
        calls += 1;
        if (fail) throw new Error("network");
        return parcel();
      },
    }),
  );
  await assert.rejects(registry.loadExtension("flaky"), /network/);
  fail = false;
  const [first, second] = await Promise.all([
    registry.loadExtension("flaky"),
    registry.loadExtension("flaky"),
  ]);
  assert.equal(first, second, "concurrent loads share one module");
  assert.equal(calls, 2, "the failed load was not cached; the retry loaded once");

  registry.registerExtension(extension("broken", { load: async () => ({ mount: () => {} }) }));
  await assert.rejects(registry.loadExtension("broken"), /mount and unmount/);
  await assert.rejects(registry.loadExtension("unregistered"), /not registered/);

  registry.registerExtension(
    extension("thrower", {
      load: () => {
        throw new Error("sync");
      },
    }),
  );
  await assert.rejects(
    registry.loadExtension("thrower"),
    /sync/,
    "a synchronous throw becomes a rejection",
  );
});

test("re-registering an extension drops its cached module", async () => {
  const registry = createExtensionRegistry();
  const v1 = parcel();
  const v2 = parcel();
  registry.registerExtension(extension("reports", { load: async () => v1 }));
  assert.equal(await registry.loadExtension("reports"), v1);
  registry.registerExtension(extension("reports", { load: async () => v2 }));
  assert.equal(await registry.loadExtension("reports"), v2);
});

test("subscribers hear about registration changes until they unsubscribe", () => {
  const registry = createExtensionRegistry();
  let calls = 0;
  const unsubscribe = registry.subscribe(() => {
    calls += 1;
  });
  registry.registerSlot({ name: SLOT, owner: "@moh-sso/shell" });
  registry.registerSlot({ name: SLOT, owner: "@moh-sso/shell" }); // unchanged: no notification
  registry.registerExtension(extension("reports"));
  registry.registerExtension(extension("reports", { module: "@moh-sso/other" })); // rejected
  assert.equal(calls, 2);
  unsubscribe();
  registry.registerExtension(extension("news"));
  assert.equal(calls, 2);
});

test("every copy of the package on a page shares one registry", async () => {
  const key = Symbol.for("@moh-sso/microfrontend/extension-registry");
  delete globalThis[key];
  // A second import of the module file stands in for a remote module's own bundled copy.
  const copy = await import(`${registryUrl.href}?bundle=remote`);
  const shell = getExtensionRegistry();
  assert.equal(copy.getExtensionRegistry(), shell);
  assert.notEqual(
    copy.createExtensionRegistry,
    createExtensionRegistry,
    "the copy really is a separate module",
  );

  shell.registerSlot({ name: SLOT, owner: "@moh-sso/shell" });
  copy
    .getExtensionRegistry()
    .registerExtension(extension("remote", { defaultSlots: [{ slot: SLOT }] }));
  assert.deepEqual(ids(shell.resolveSlot(SLOT, allowAll)), ["remote"]);
  delete globalThis[key];
});

test("a module built for another registry API version fails loudly instead of forking the registry", () => {
  const key = Symbol.for("@moh-sso/microfrontend/extension-registry");
  globalThis[key] = { apiVersion: EXTENSION_API_VERSION + 1 };
  try {
    assert.throws(() => getExtensionRegistry(), /built for/);
  } finally {
    delete globalThis[key];
  }
});
