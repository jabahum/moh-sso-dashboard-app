// Tests for mounting extension instances (packages/extensions/src/
// instance.ts) and per-element parcel roots (parcel-roots.ts). Node runs the
// TypeScript source directly (type stripping); the DOM and parcels are fakes.
import assert from "node:assert/strict";
import process from "node:process";
import { test } from "node:test";
import { setTimeout as delay } from "node:timers/promises";
import { URL } from "node:url";

if (!process.features?.typescript) {
  throw new Error(
    `These tests run the TypeScript source directly and need Node 22.18 or later (CI uses Node 22); this is Node ${process.versions.node}.`,
  );
}

const source = (file) =>
  new URL(`../packages/extensions/src/${file}`, import.meta.url).href;
const { mountExtensionInstance } = await import(source("instance.ts"));
const { createParcelRoots } = await import(source("parcel-roots.ts"));

function fakeHost() {
  const children = [];
  return {
    children,
    ownerDocument: {
      createElement: () => {
        const element = {
          attributes: {},
          removed: false,
          setAttribute(name, value) {
            this.attributes[name] = value;
          },
          remove() {
            const index = children.indexOf(element);
            if (index >= 0) children.splice(index, 1);
            element.removed = true;
          },
        };
        return element;
      },
    },
    appendChild(element) {
      children.push(element);
    },
  };
}

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

/** A parcel that records its lifecycle calls and what is mounted where. */
function recordingParcel({ withUpdate = true, beforeMount } = {}) {
  const log = [];
  const live = new Map();
  const parcel = {
    bootstrap: async (props) => {
      log.push(["bootstrap", props.instanceId]);
    },
    mount: async (props) => {
      if (live.has(props.domElement)) throw new Error("element already has a mounted instance");
      live.set(props.domElement, props.settings);
      log.push(["mount", props.instanceId, props.settings]);
      if (beforeMount) await beforeMount();
    },
    unmount: async (props) => {
      live.delete(props.domElement);
      log.push(["unmount", props.instanceId]);
    },
  };
  if (withUpdate) {
    parcel.update = async (props) => {
      live.set(props.domElement, props.settings);
      log.push(["update", props.instanceId, props.settings]);
    };
  }
  return { parcel, log, live };
}

const props = (instanceId, settings = {}) => ({
  extensionId: "reports",
  instanceId,
  slotName: "admin.home.widgets",
  settings,
});

function mount(host, parcel, instanceId, settings, extra = {}) {
  const failures = [];
  const states = [];
  const handle = mountExtensionInstance({
    host,
    extensionId: "reports",
    load: async () => parcel,
    props: props(instanceId, settings),
    onError: (failure) => failures.push(failure),
    onStateChange: (state) => states.push(state),
    ...extra,
  });
  return { handle, failures, states };
}

const flush = () => delay(0);

test("two instances of one parcel mount separately and unmount independently", async () => {
  const host = fakeHost();
  const { parcel, live } = recordingParcel();
  const a = mount(host, parcel, "reports", { limit: 5 });
  const b = mount(host, parcel, "reports:failed", { status: "failed" });
  await Promise.all([a.handle.ready, b.handle.ready]);

  assert.equal(host.children.length, 2, "each instance has its own element");
  assert.notEqual(host.children[0], host.children[1]);
  assert.deepEqual([...live.values()], [{ limit: 5 }, { status: "failed" }]);
  assert.equal(host.children[1].attributes["data-extension-parcel"], "reports:failed");
  assert.deepEqual(a.states, ["mounting", "mounted"]);

  await a.handle.unmount();
  assert.deepEqual([...live.values()], [{ status: "failed" }], "the other instance is untouched");
  assert.equal(host.children.length, 1);
  assert.equal(a.handle.state, "unmounted");
  await b.handle.unmount();
  assert.equal(live.size, 0);
  assert.equal(host.children.length, 0);
});

test("an instance unmounted while its parcel is loading never mounts", async () => {
  const host = fakeHost();
  const { parcel, log } = recordingParcel();
  const loading = deferred();
  const handle = mountExtensionInstance({
    host,
    extensionId: "reports",
    load: () => loading.promise,
    props: props("reports"),
  });
  const unmounted = handle.unmount();
  loading.resolve(parcel); // the late load arrives after the host has gone
  await unmounted;
  await flush();
  assert.deepEqual(log, []);
  assert.equal(host.children.length, 0);
  assert.equal(handle.state, "unmounted");
});

test("an unmount during mount waits for the mount, then removes it", async () => {
  const host = fakeHost();
  const mounting = deferred();
  const { parcel, log, live } = recordingParcel({ beforeMount: () => mounting.promise });
  const { handle } = mount(host, parcel, "reports");
  await flush();
  const unmounted = handle.unmount();
  mounting.resolve();
  await unmounted;
  assert.deepEqual(
    log.map(([stage]) => stage),
    ["bootstrap", "mount", "unmount"],
  );
  assert.equal(live.size, 0);
  assert.equal(host.children.length, 0);
});

test("props updated before the mount are used by the mount", async () => {
  const host = fakeHost();
  const { parcel, log } = recordingParcel();
  const { handle } = mount(host, parcel, "reports", { limit: 1 });
  handle.update(props("reports", { limit: 2 }));
  handle.update(props("reports", { limit: 3 }));
  await handle.ready;
  await flush();
  assert.deepEqual(log, [
    ["bootstrap", "reports"],
    ["mount", "reports", { limit: 3 }],
  ]);
  await handle.unmount();
});

test("updates while mounted use the parcel's update and collapse to the latest props", async () => {
  const host = fakeHost();
  const { parcel, log, live } = recordingParcel();
  const { handle } = mount(host, parcel, "reports", { limit: 1 });
  await handle.ready;
  handle.update(props("reports", { limit: 2 }));
  handle.update(props("reports", { limit: 3 }));
  handle.update(props("reports", { limit: 4 }));
  await flush();
  assert.deepEqual(
    log.filter(([stage]) => stage === "update"),
    [["update", "reports", { limit: 4 }]],
  );
  assert.deepEqual([...live.values()], [{ limit: 4 }]);
  await handle.unmount();
});

test("without an update lifecycle a change remounts, bootstrapping only once", async () => {
  const host = fakeHost();
  const { parcel, log, live } = recordingParcel({ withUpdate: false });
  const { handle } = mount(host, parcel, "reports", { limit: 1 });
  await handle.ready;
  handle.update(props("reports", { limit: 2 }));
  await flush();
  assert.deepEqual(log, [
    ["bootstrap", "reports"],
    ["mount", "reports", { limit: 1 }],
    ["unmount", "reports"],
    ["mount", "reports", { limit: 2 }],
  ]);
  assert.deepEqual([...live.values()], [{ limit: 2 }]);
  await handle.unmount();
});

test("a React Strict Mode mount, unmount, mount leaves exactly one instance", async () => {
  const host = fakeHost();
  const { parcel, live } = recordingParcel();
  const first = mount(host, parcel, "reports", { limit: 1 });
  void first.handle.unmount();
  const second = mount(host, parcel, "reports", { limit: 1 });
  await Promise.all([first.handle.ready, second.handle.ready]);
  await flush();
  assert.equal(live.size, 1);
  assert.equal(host.children.length, 1);
  assert.equal(second.handle.state, "mounted");
  assert.deepEqual(first.failures, []);
  await second.handle.unmount();
  assert.equal(live.size, 0);
});

test("a failed load is reported, and unmount still removes the element", async () => {
  const host = fakeHost();
  const failures = [];
  const handle = mountExtensionInstance({
    host,
    extensionId: "reports",
    load: async () => {
      throw new Error("network down");
    },
    props: props("reports"),
    onError: (failure) => failures.push(failure),
  });
  await handle.ready; // never rejects
  assert.equal(handle.state, "failed");
  assert.equal(failures.length, 1);
  assert.equal(failures[0].stage, "load");
  assert.equal(failures[0].instanceId, "reports");
  assert.match(failures[0].error.message, /network down/);
  await handle.unmount();
  assert.equal(host.children.length, 0);
});

test("a mount that throws is reported and cleaned up", async () => {
  const host = fakeHost();
  const { parcel, log } = recordingParcel({
    beforeMount: () => {
      throw new Error("render crashed");
    },
  });
  const { handle, failures } = mount(host, parcel, "reports");
  await handle.ready;
  await flush();
  assert.equal(handle.state, "failed");
  assert.deepEqual(
    failures.map((f) => f.stage),
    ["mount"],
  );
  assert.ok(
    log.some(([stage]) => stage === "unmount"),
    "the half-mounted parcel is released",
  );
  await handle.unmount();
  assert.equal(host.children.length, 0);
});

test("a failed update is reported and the instance is released", async () => {
  const host = fakeHost();
  const { parcel, live } = recordingParcel();
  parcel.update = async () => {
    throw new Error("bad settings");
  };
  const { handle, failures } = mount(host, parcel, "reports");
  await handle.ready;
  handle.update(props("reports", { limit: 9 }));
  await flush();
  assert.deepEqual(
    failures.map((f) => f.stage),
    ["update"],
  );
  assert.equal(handle.state, "failed");
  assert.equal(live.size, 0);
  handle.update(props("reports", { limit: 10 })); // ignored once failed
  await flush();
  assert.equal(live.size, 0);
  await handle.unmount();
});

test("render errors a parcel reports go to the slot as render failures", async () => {
  const host = fakeHost();
  let reportRenderError;
  const parcel = {
    mount: async (mountProps) => {
      reportRenderError = mountProps.onRenderError;
    },
    unmount: async () => {},
  };
  const { handle, failures } = mount(host, parcel, "reports");
  await handle.ready;
  assert.equal(typeof reportRenderError, "function", "the adapter supplies onRenderError");
  reportRenderError(new Error("component threw"));
  await flush();
  assert.deepEqual(
    failures.map((f) => f.stage),
    ["render"],
  );
  assert.equal(handle.state, "failed");
  await handle.unmount();
});

test("a failing unmount is reported, the element is still removed, and unmount runs once", async () => {
  const host = fakeHost();
  let unmounts = 0;
  const parcel = {
    mount: async () => {},
    unmount: async () => {
      unmounts += 1;
      throw new Error("cleanup failed");
    },
  };
  const { handle, failures } = mount(host, parcel, "reports");
  await handle.ready;
  const first = handle.unmount();
  assert.equal(handle.unmount(), first, "a second unmount returns the same promise");
  await first;
  assert.equal(unmounts, 1);
  assert.deepEqual(
    failures.map((f) => f.stage),
    ["unmount"],
  );
  assert.equal(host.children.length, 0);
  assert.equal(handle.state, "unmounted");
});

test("in orchestrated mode instances mount through single-spa's mountParcel", async () => {
  const host = fakeHost();
  const { parcel } = recordingParcel();
  const calls = [];
  const mountParcel = (config, parcelProps) => {
    const record = { config, props: parcelProps, updates: [], unmounted: false };
    calls.push(record);
    return {
      mountPromise: Promise.resolve(),
      update: async (next) => {
        record.updates.push(next.settings);
      },
      unmount: async () => {
        record.unmounted = true;
      },
    };
  };
  const { handle } = mount(host, parcel, "reports", { limit: 1 }, { mountParcel });
  await handle.ready;
  assert.equal(calls.length, 1);
  assert.equal(calls[0].config, parcel, "single-spa receives the extension's parcel");
  assert.equal(calls[0].props.domElement, host.children[0]);
  assert.equal(calls[0].props.instanceId, "reports");
  handle.update(props("reports", { limit: 2 }));
  await flush();
  assert.deepEqual(calls[0].updates, [{ limit: 2 }]);
  await handle.unmount();
  assert.equal(calls[0].unmounted, true);
  assert.equal(host.children.length, 0);
});

test("a single-spa parcel without update is remounted on change", async () => {
  const host = fakeHost();
  const { parcel } = recordingParcel({ withUpdate: false });
  const mounted = [];
  const mountParcel = (_config, parcelProps) => {
    const record = { settings: parcelProps.settings, unmounted: false };
    mounted.push(record);
    return {
      mountPromise: Promise.resolve(),
      unmount: async () => {
        record.unmounted = true;
      },
    };
  };
  const { handle } = mount(host, parcel, "reports", { limit: 1 }, { mountParcel });
  await handle.ready;
  handle.update(props("reports", { limit: 2 }));
  await flush();
  assert.deepEqual(
    mounted.map((m) => [m.settings, m.unmounted]),
    [
      [{ limit: 1 }, true],
      [{ limit: 2 }, false],
    ],
  );
  await handle.unmount();
  assert.equal(mounted[1].unmounted, true);
});

test("parcel roots keep one root per element", () => {
  const created = [];
  const parcel = createParcelRoots(
    (element) => {
      const root = { element, rendered: [], unmounted: 0 };
      created.push(root);
      return {
        render: (node) => root.rendered.push(node),
        unmount: () => {
          root.unmounted += 1;
        },
      };
    },
    (renderProps) => `limit ${renderProps.settings.limit}`,
  );
  const one = {};
  const two = {};
  parcel.mount({ ...props("a", { limit: 1 }), domElement: one });
  parcel.mount({ ...props("b", { limit: 2 }), domElement: two });
  assert.equal(parcel.size, 2);
  assert.throws(() => parcel.mount({ ...props("a"), domElement: one }), /already mounted/);

  parcel.update({ ...props("a", { limit: 3 }), domElement: one });
  assert.deepEqual(created[0].rendered, ["limit 1", "limit 3"], "update re-renders the same root");
  assert.deepEqual(created[1].rendered, ["limit 2"]);
  assert.throws(() => parcel.update({ ...props("c"), domElement: {} }), /No extension instance/);

  parcel.unmount({ ...props("a"), domElement: one });
  parcel.unmount({ ...props("a"), domElement: one }); // idempotent
  assert.equal(created[0].unmounted, 1);
  assert.equal(parcel.size, 1);
  parcel.mount({ ...props("a", { limit: 4 }), domElement: one }); // remount after unmount
  assert.equal(created.length, 3);
});
