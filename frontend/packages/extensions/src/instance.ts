import type { MountParcel, SingleSpaParcel } from "./host";
import type { ExtensionFailure, ExtensionMountProps, ExtensionParcel } from "./types";

export type ExtensionInstanceState = "loading" | "mounting" | "mounted" | "failed" | "unmounted";

export type MountExtensionInstanceOptions = {
  /** Element the slot gives this instance. The instance mounts into a child element it creates. */
  host: HTMLElement;
  extensionId: string;
  /** Loads the parcel, normally `() => registry.loadExtension(extensionId)`. */
  load: () => Promise<ExtensionParcel>;
  props: ExtensionMountProps;
  /**
   * single-spa's mountParcel from the enclosing orchestrated application. Without
   * it (hybrid mode, or a slot in the shell), lifecycles are called directly.
   */
  mountParcel?: MountParcel;
  onError?: (failure: ExtensionFailure) => void;
  onStateChange?: (state: ExtensionInstanceState) => void;
};

export type ExtensionInstanceHandle = {
  readonly state: ExtensionInstanceState;
  /** Applies new props once mounted; while loading, the mount uses the latest props. */
  update: (props: ExtensionMountProps) => void;
  /**
   * Unmounts and removes the instance's element. Safe at any point, including
   * before the parcel has loaded, and more than once. Resolves when done.
   */
  unmount: () => Promise<void>;
  /** Settles once the first mount has succeeded or failed (never rejects). */
  readonly ready: Promise<void>;
};

/** How props reach a parcel: directly, or through single-spa's mountParcel. */
type Driver = {
  mount: (props: ExtensionMountProps) => Promise<void>;
  update: (props: ExtensionMountProps) => Promise<void>;
  unmount: () => Promise<void>;
};

function directDriver(parcel: ExtensionParcel, domElement: HTMLElement): Driver {
  let bootstrapped = false;
  // Set once mount is attempted: a mount that threw part-way may still have
  // created a root, and unmount must release it (parcel unmounts are idempotent).
  let attempted = false;
  let lastProps = {} as ExtensionMountProps;
  const mount = async (props: ExtensionMountProps) => {
    lastProps = props;
    if (!bootstrapped) {
      await parcel.bootstrap?.(props);
      bootstrapped = true;
    }
    attempted = true;
    await parcel.mount({ ...props, domElement });
  };
  const unmount = async () => {
    if (!attempted) return;
    attempted = false;
    await parcel.unmount({ ...lastProps, domElement });
  };
  return {
    mount,
    update: async (props) => {
      if (parcel.update) {
        lastProps = props;
        await parcel.update({ ...props, domElement });
        return;
      }
      await unmount();
      await mount(props);
    },
    unmount,
  };
}

function singleSpaDriver(
  parcel: ExtensionParcel,
  domElement: HTMLElement,
  mountParcel: MountParcel,
): Driver {
  let mounted: SingleSpaParcel | null = null;
  const mount = async (props: ExtensionMountProps) => {
    const instance = mountParcel(parcel, { ...props, domElement });
    mounted = instance;
    await instance.mountPromise;
  };
  const unmount = async () => {
    const instance = mounted;
    mounted = null;
    if (instance) await instance.unmount();
  };
  return {
    mount,
    update: async (props) => {
      if (mounted?.update) {
        await mounted.update({ ...props, domElement });
        return;
      }
      await unmount();
      await mount(props);
    },
    unmount,
  };
}

/**
 * Loads and mounts one extension instance, and owns it until `unmount`. Every
 * operation runs in order on one queue, so a late load, an update during mount
 * or an unmount at any moment can never leave a mounted parcel or its element
 * behind. Each instance mounts into its own new child element of `host`, so
 * two instances, or a remount racing a previous unmount (React Strict Mode),
 * never share a React root.
 */
export function mountExtensionInstance(
  options: MountExtensionInstanceOptions,
): ExtensionInstanceHandle {
  const { host, extensionId, load, mountParcel, onError, onStateChange } = options;
  const instanceId = options.props.instanceId;
  const domElement = host.ownerDocument.createElement("div");
  domElement.setAttribute("data-extension-parcel", instanceId);
  host.appendChild(domElement);

  let state: ExtensionInstanceState = "loading";
  let disposed = false;
  let driver: Driver | null = null;
  let latest = options.props;
  let applied: ExtensionMountProps | null = null;
  let queue: Promise<void> = Promise.resolve();

  const setState = (next: ExtensionInstanceState) => {
    if (state === next) return;
    state = next;
    onStateChange?.(next);
  };
  const withRenderErrors = (props: ExtensionMountProps): ExtensionMountProps => ({
    ...props,
    onRenderError: (error) => fail("render", error),
  });
  const fail = (stage: ExtensionFailure["stage"], error: unknown) => {
    if (disposed) return;
    setState("failed");
    onError?.({ stage, extensionId, instanceId, error });
    // Best effort: a parcel that failed part-way should still release what it created.
    const broken = driver;
    driver = null;
    applied = null;
    if (broken) enqueue(() => broken.unmount().catch(() => undefined));
  };
  const enqueue = (step: () => Promise<void>) => {
    queue = queue.then(step, step);
    return queue;
  };

  const ready = enqueue(async () => {
    let parcel: ExtensionParcel;
    try {
      parcel = await load();
    } catch (error) {
      fail("load", error);
      return;
    }
    if (disposed) return; // unmounted while loading: never mount
    setState("mounting");
    const candidate = mountParcel
      ? singleSpaDriver(parcel, domElement, mountParcel)
      : directDriver(parcel, domElement);
    driver = candidate;
    const props = latest;
    try {
      await candidate.mount(withRenderErrors(props));
    } catch (error) {
      fail("mount", error);
      return;
    }
    applied = props;
    if (!disposed) setState("mounted");
    if (latest !== applied) scheduleUpdate();
  });

  const scheduleUpdate = () => {
    void enqueue(async () => {
      const current = driver;
      if (disposed || !current || state !== "mounted" || latest === applied) return;
      const props = latest;
      try {
        await current.update(withRenderErrors(props));
        applied = props;
      } catch (error) {
        fail("update", error);
      }
    });
  };

  let unmounting: Promise<void> | null = null;
  const unmount = () => {
    if (unmounting) return unmounting;
    disposed = true;
    unmounting = enqueue(async () => {
      const current = driver;
      driver = null;
      try {
        if (current) await current.unmount();
      } catch (error) {
        onError?.({ stage: "unmount", extensionId, instanceId, error });
      } finally {
        domElement.remove();
        setState("unmounted");
      }
    });
    return unmounting;
  };

  return {
    get state() {
      return state;
    },
    update: (props) => {
      if (disposed) return;
      latest = props;
      if (state === "mounted") scheduleUpdate();
    },
    unmount,
    ready,
  };
}
