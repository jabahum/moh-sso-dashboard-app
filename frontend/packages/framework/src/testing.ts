/**
 * @moh-sso/framework/testing: a harness for testing portal modules outside the
 * portal, in any test runner (node:test, Vitest, Jest, Playwright component tests).
 *
 * - `testUser`, `testHealthContext`: realistic signed-in user data.
 * - `createTestStore`: the portal's store (auth plus the API cache), signed in.
 * - `mockApi`: answers the portal API with canned data instead of the network.
 * - `TestProviders`: store, router and health context around a component.
 * - `createMicrofrontendProps`, `createTestEventBus`: the props the shell passes
 *   to a module's bootstrap, mount and unmount.
 *
 * It deliberately uses no runner-specific mocking (no vi.fn or jest.fn).
 */
import { configureStore, type Reducer } from "@reduxjs/toolkit";
import { createElement, type ReactNode } from "react";
import { Provider } from "react-redux";
import { MemoryRouter } from "react-router-dom";
import { baseApi } from "@moh-sso/api";
import {
  authLoaded,
  authReducer,
  HealthContextProvider,
  loginSuccess,
  type AuthUser,
  type EffectiveHealthContext,
} from "@moh-sso/auth";
import { API } from "@moh-sso/config";
import type { AppEvent, EventBus, MicrofrontendMountProps } from "@moh-sso/microfrontend";

/** A health context the test user is assigned to. Defaults to Uganda (national). */
export function testHealthContext(
  overrides: Partial<EffectiveHealthContext> = {},
): EffectiveHealthContext {
  return {
    id: "ctx-national",
    code: "UG",
    name: "Uganda (national)",
    contextType: "NATIONAL",
    source: "test",
    metadata: {},
    enabled: true,
    version: 1,
    scopeMode: "NODE_AND_DESCENDANTS",
    assignmentType: "DEFAULT",
    assignmentId: "assignment-national",
    isDefault: true,
    isActive: true,
    ...overrides,
  };
}

/** A signed-in portal user with no permissions unless given. */
export function testUser(overrides: Partial<AuthUser> = {}): AuthUser {
  const context = testHealthContext();
  return {
    id: "test-user",
    username: "test.user",
    email: "test.user@example.org",
    firstName: "Test",
    lastName: "User",
    fullName: "Test User",
    isAdmin: false,
    isUser: true,
    realmRoles: ["user"],
    clientRoles: {},
    permissions: [],
    systems: [],
    accessibleSystems: [],
    enabled: true,
    emailVerified: true,
    requirePwdChange: false,
    healthContexts: [context],
    activeHealthContext: context,
    ...overrides,
  };
}

export type TestStoreOptions = {
  /** The signed-in user; `null` for a signed-out portal. Defaults to `testUser()`. */
  user?: AuthUser | null;
  /** Extra slices the module under test adds to the store. */
  reducers?: Record<string, Reducer>;
};

/** The portal's store, with auth and the shared API cache, already signed in. */
export function createTestStore({ user = testUser(), reducers = {} }: TestStoreOptions = {}) {
  const store = configureStore({
    reducer: { auth: authReducer, [baseApi.reducerPath]: baseApi.reducer, ...reducers },
    middleware: (getDefault) => getDefault({ serializableCheck: false }).concat(baseApi.middleware),
  });
  if (user) store.dispatch(loginSuccess({ user }));
  else store.dispatch(authLoaded());
  return store;
}

export type TestStore = ReturnType<typeof createTestStore>;

export type MockApiRequest = { method: string; path: string; url: string; body: unknown };
export type MockApiHandler = unknown | ((request: MockApiRequest) => unknown);

/**
 * Replaces `fetch` so portal API calls get canned data. Keys are
 * `"METHOD /path"`, with the path relative to the API base (`/api/v1`), for
 * example `"GET /me/health-contexts"`. A value is returned as `{ success: true,
 * data: value }`, the portal's response envelope; a function receives the
 * request; a `Response` is returned as is. Unmatched requests get a 404.
 *
 * Call `restore()` when the test ends.
 */
export function mockApi(routes: Record<string, MockApiHandler> = {}) {
  const original = globalThis.fetch;
  const calls: MockApiRequest[] = [];
  const apiPath = new URL(API.base, "http://portal.test").pathname.replace(/\/+$/, "");
  const json = (status: number, payload: unknown) =>
    new Response(JSON.stringify(payload), {
      status,
      headers: { "Content-Type": "application/json" },
    });

  globalThis.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : new Request(absolute(input), init);
    const url = new URL(request.url);
    const path = url.pathname.startsWith(apiPath)
      ? url.pathname.slice(apiPath.length) || "/"
      : url.pathname;
    const text = request.method === "GET" || request.method === "HEAD" ? "" : await request.text();
    let body: unknown = text;
    try {
      body = text ? JSON.parse(text) : undefined;
    } catch {
      // Not JSON: keep the text.
    }
    const call = { method: request.method, path, url: request.url, body };
    calls.push(call);
    const key = `${request.method} ${path}`;
    if (!Object.hasOwn(routes, key)) {
      return json(404, { success: false, error: { message: `No mock for ${key}` } });
    }
    const handler = routes[key];
    const result = typeof handler === "function" ? await handler(call) : handler;
    return result instanceof Response ? result : json(200, { success: true, data: result });
  };

  return {
    /** Every request made while the mock was installed. */
    calls,
    restore() {
      globalThis.fetch = original;
    },
  };
}

function absolute(input: RequestInfo | URL) {
  const value = input instanceof URL ? input.href : String(input);
  const base = typeof location === "undefined" ? "http://portal.test" : location.href;
  return new URL(value, base).href;
}

/** The API answers a signed-in portal makes on every page, for `mockApi`. */
export function portalApiRoutes(user: AuthUser = testUser()): Record<string, MockApiHandler> {
  return {
    "GET /me/health-contexts": { healthContexts: user.healthContexts ?? [] },
    "POST /me/health-contexts/select": (request: MockApiRequest) => ({
      contextId: (request.body as { contextId?: string } | undefined)?.contextId,
    }),
  };
}

export type TestProvidersProps = {
  store: TestStore;
  /** The current URL inside the router. Defaults to `/`. */
  route?: string;
  children?: ReactNode;
};

/** Store, router and health context, as the portal shell provides them. */
export function TestProviders({ store, route = "/", children }: TestProvidersProps) {
  const withHealthContext = createElement(HealthContextProvider, { children });
  const withRouter = createElement(MemoryRouter, {
    initialEntries: [route],
    children: withHealthContext,
  });
  return createElement(Provider, { store, children: withRouter });
}

/** An event bus that records what is published. */
export function createTestEventBus(): EventBus & { published: AppEvent[] } {
  const handlers = new Map<string, Set<(event: AppEvent) => void>>();
  const published: AppEvent[] = [];
  return {
    published,
    publish(event) {
      published.push(event);
      for (const handler of handlers.get(event.type) ?? []) handler(event);
    },
    subscribe(type, handler) {
      if (!handlers.has(type)) handlers.set(type, new Set());
      handlers.get(type)!.add(handler);
      return () => handlers.get(type)?.delete(handler);
    },
  };
}

export type TestMicrofrontendPropsOptions = {
  user?: AuthUser | null;
  /** The manifest's `launch.config`. */
  config?: Record<string, string>;
  basename?: string;
  domElement?: HTMLElement;
};

/**
 * The props the shell passes to a hosted module's lifecycle: `config` entries
 * also appear as top-level props, and the shell's own props take precedence.
 */
export function createMicrofrontendProps({
  user = testUser(),
  config = {},
  basename = "/apps/extensions/test-module",
  domElement,
}: TestMicrofrontendPropsOptions = {}): MicrofrontendMountProps & Record<string, unknown> {
  const contexts = user?.healthContexts ?? [];
  const active = user?.activeHealthContext ?? contexts[0];
  const element =
    domElement ??
    (typeof document === "undefined"
      ? (undefined as unknown as HTMLElement)
      : document.createElement("div"));
  const selected: string[] = [];
  return {
    ...config,
    basename,
    domElement: element,
    config,
    apiBaseUrl: config.apiBaseUrl,
    auth: { isAuthenticated: Boolean(user), user: user ?? undefined },
    eventBus: createTestEventBus(),
    healthContext: {
      activeContext: active && {
        id: active.id,
        code: active.code,
        name: active.name,
        contextType: active.contextType,
      },
      contexts: contexts.map((context) => ({
        id: context.id,
        code: context.code,
        name: context.name,
        contextType: context.contextType,
        scopeMode: context.scopeMode,
        assignmentType: context.assignmentType,
      })),
      selectContext: async (contextId: string) => {
        selected.push(contextId);
      },
    },
  };
}
