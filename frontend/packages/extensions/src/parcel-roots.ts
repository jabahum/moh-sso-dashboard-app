import type { ExtensionMountProps, ExtensionParcel } from "./types";

/** The part of a React root a parcel needs. */
export type ParcelRoot<N> = {
  render: (node: N) => void;
  unmount: () => void;
};

/**
 * A parcel that keeps one root per mount element. One parcel object serves every
 * instance of its extension, so roots are never shared between instances.
 * `update` re-renders the same root with new props; `unmount` is idempotent, so a
 * cleanup after a failed mount is always safe.
 */
export function createParcelRoots<N, P extends ExtensionMountProps = ExtensionMountProps>(
  createRoot: (element: HTMLElement) => ParcelRoot<N>,
  render: (props: P) => N,
): ExtensionParcel<P> & { readonly size: number } {
  const roots = new Map<HTMLElement, ParcelRoot<N>>();
  return {
    get size() {
      return roots.size;
    },
    mount({ domElement, ...props }) {
      if (roots.has(domElement)) {
        throw new Error(`An extension instance is already mounted in this element.`);
      }
      const root = createRoot(domElement);
      roots.set(domElement, root);
      root.render(render(props as unknown as P));
    },
    update({ domElement, ...props }) {
      const root = roots.get(domElement);
      if (!root) throw new Error(`No extension instance is mounted in this element.`);
      root.render(render(props as unknown as P));
    },
    unmount({ domElement }) {
      const root = roots.get(domElement);
      if (!root) return;
      roots.delete(domElement);
      root.unmount();
    },
  };
}
