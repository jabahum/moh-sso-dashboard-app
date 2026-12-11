import { Component, type ComponentType, type ErrorInfo, type ReactNode } from "react";
import ReactDOMClient from "react-dom/client";

import { withProviders, type ReactLifecycleOptions } from "../react-lifecycle";
import {
  createParcelRoots,
  type ExtensionMountProps,
  type ExtensionParcel,
  type ExtensionSettings,
} from "@moh-sso/extensions";

/**
 * Providers each extension root gets. Redux (the page's shared store) and the
 * theme are on by default. Modal, toast and header-panel providers render their
 * own containers, so they are off unless the extension needs them.
 */
export type ReactExtensionOptions = ReactLifecycleOptions;

const extensionDefaults: Required<ReactLifecycleOptions> = {
  withRedux: true,
  withModal: false,
  withToast: false,
  withHeaderPanel: false,
};

type BoundaryProps = {
  extensionId: string;
  onRenderError?: (error: unknown) => void;
  children: ReactNode;
};

/** Stops a render error at the instance and reports it to the slot. */
class ExtensionRenderBoundary extends Component<BoundaryProps, { failed: boolean }> {
  public state = { failed: false };

  public static getDerivedStateFromError() {
    return { failed: true };
  }

  public componentDidCatch(error: Error, errorInfo: ErrorInfo) {
    if (this.props.onRenderError) {
      this.props.onRenderError(error);
    } else {
      console.error(`Extension ${this.props.extensionId} failed to render`, error, errorInfo);
    }
  }

  public render() {
    if (!this.state.failed) return this.props.children;
    // A slot shows its own error and retry for the instance; on its own, say something.
    return this.props.onRenderError ? null : (
      <div role="alert" className="moh-extension-render-error">
        This section could not be shown.
      </div>
    );
  }
}

/**
 * Turns a React component into an extension parcel. Each instance gets its own
 * React root and providers, so instances never share component state; new props
 * re-render the same root (`update`), and `unmount` removes the root.
 */
export function createReactExtensionParcel<S extends ExtensionSettings = ExtensionSettings>(
  ExtensionComponent: ComponentType<ExtensionMountProps<S>>,
  options: ReactExtensionOptions = {},
): ExtensionParcel {
  const providers = { ...extensionDefaults, ...options };
  return createParcelRoots<ReactNode>(
    (element) => ReactDOMClient.createRoot(element),
    (props) =>
      withProviders(
        <ExtensionRenderBoundary
          extensionId={props.extensionId}
          onRenderError={props.onRenderError}
        >
          <ExtensionComponent {...(props as ExtensionMountProps<S>)} />
        </ExtensionRenderBoundary>,
        providers,
      ),
  );
}
