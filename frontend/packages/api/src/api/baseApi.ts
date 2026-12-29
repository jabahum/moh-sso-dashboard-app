import {
  createApi,
  fetchBaseQuery,
  type BaseQueryFn,
  type FetchArgs,
  type FetchBaseQueryError,
} from "@reduxjs/toolkit/query/react";

import { API } from "@moh-sso/config";
import { loginSuccess, logout } from "../../../auth/src/auth/auth.slice";
import type { AuthUser } from "../../../auth/src/auth/auth.types";

type ApiEnvelope<T> = {
  success: boolean;
  data: T;
};

type MeResponse = ApiEnvelope<{
  user: AuthUser;
}>;

/**
 * Raw base query
 *
 * Important:
 * Since tokens are now stored in HttpOnly cookies,
 * we do NOT attach Authorization: Bearer token manually.
 *
 * Browser sends cookies automatically because credentials is "include".
 */
const prepareHeaders: NonNullable<Parameters<typeof fetchBaseQuery>[0]>["prepareHeaders"] = (
  headers,
  { getState },
) => {
  if (typeof window !== "undefined") {
    const state = getState() as {
      auth?: {
        user?: Pick<AuthUser, "healthContexts" | "activeHealthContext"> | null;
      };
    };
    const storedContextID = window.localStorage.getItem("moh.activeHealthContextId");
    const contextID = storedContextID ?? state.auth?.user?.activeHealthContext?.id ?? null;
    const contextBelongsToCurrentUser =
      contextID && state.auth?.user?.healthContexts?.some((context) => context.id === contextID);

    if (contextBelongsToCurrentUser) {
      headers.set("X-Health-Context-ID", contextID);
    } else {
      headers.delete("X-Health-Context-ID");
    }
  }
  return headers;
};

const transportBaseQuery = fetchBaseQuery({
  baseUrl: API.base,
  credentials: "include",
  prepareHeaders,
});

const proxyTransportBaseQuery = fetchBaseQuery({
  baseUrl: "",
  credentials: "include",
  prepareHeaders,
});

function isVisualizerProxyUrl(url: string): boolean {
  return /^\/visualizer[-_]proxy(?:\/|\?|$)/.test(url);
}

// RTK Query joins root-relative URLs to baseUrl as endpoint fragments.
// API constants already include API.base, so remove that prefix once before
// joining. Short endpoint fragments and absolute URLs retain their semantics.
const rawBaseQuery: BaseQueryFn<string | FetchArgs, unknown, FetchBaseQueryError> = (
  args,
  api,
  extraOptions,
) => {
  const base = API.base.replace(/\/+$/, "");
  const url = typeof args === "string" ? args : args.url;
  if (isVisualizerProxyUrl(url)) {
    return proxyTransportBaseQuery(args, api, extraOptions);
  }
  const hasApiPrefix =
    base.startsWith("/") &&
    (url === base || url.startsWith(`${base}/`) || url.startsWith(`${base}?`));
  if (hasApiPrefix) {
    const relativeURL = url.slice(base.length) || "/";
    args = typeof args === "string" ? relativeURL : { ...args, url: relativeURL };
  }
  return transportBaseQuery(args, api, extraOptions);
};

/**
 * Single-flight refresh promise.
 *
 * This prevents multiple simultaneous refresh requests,
 * which can break Keycloak refresh-token rotation.
 */
let refreshPromise: Promise<RefreshOutcome> | null = null;

/**
 * - refreshed: new cookies are set; retry the request.
 * - rejected: the server answered 401, so the session has ended.
 * - unavailable: a network drop, timeout or server error. Nothing says the
 *   session ended, so the user stays signed in (and keeps unsaved work); the
 *   request just fails and can be tried again.
 */
type RefreshOutcome = "refreshed" | "rejected" | "unavailable";

function getUrl(args: string | FetchArgs): string {
  if (typeof args === "string") {
    return args;
  }

  return String(args.url);
}

function isAuthRefreshRequest(args: string | FetchArgs): boolean {
  return getUrl(args).includes("/auth/refresh");
}

function isAuthLoginRequest(args: string | FetchArgs): boolean {
  return getUrl(args).includes("/auth/login");
}

function isAuthLogoutRequest(args: string | FetchArgs): boolean {
  return getUrl(args).includes("/auth/logout");
}

function isAuthCallbackRequest(args: string | FetchArgs): boolean {
  return getUrl(args).includes("/auth/callback");
}

function isAuthMeRequest(args: string | FetchArgs): boolean {
  return getUrl(args).includes("/auth/me");
}

function shouldSkipRefresh(args: string | FetchArgs): boolean {
  return (
    isAuthRefreshRequest(args) ||
    isAuthLoginRequest(args) ||
    isAuthLogoutRequest(args) ||
    isAuthCallbackRequest(args)
  );
}

/**
 * Base query with safe 401 refresh handling.
 */
const baseQueryWithReauth: BaseQueryFn<string | FetchArgs, unknown, FetchBaseQueryError> = async (
  args,
  api,
  extraOptions,
) => {
  let result = await rawBaseQuery(args, api, extraOptions);

  /**
   * If the request succeeded or failed for anything other than 401,
   * just return the result.
   */
  if (result.error?.status !== 401) {
    return result;
  }

  /**
   * Never refresh when the failed request itself is auth refresh/login/logout/callback.
   * This prevents infinite loops.
   */
  if (shouldSkipRefresh(args)) {
    api.dispatch(logout());
    return result;
  }

  /**
   * Send only one refresh request even if many API calls failed with 401.
   */
  if (!refreshPromise) {
    refreshPromise = (async () => {
      try {
        const refreshResult = await rawBaseQuery(
          {
            url: "/auth/refresh",
            method: "POST",
            credentials: "include",
          },
          api,
          extraOptions,
        );

        if (!refreshResult.error) return "refreshed";
        return refreshResult.error.status === 401 ? "rejected" : "unavailable";
      } catch {
        return "unavailable";
      } finally {
        refreshPromise = null;
      }
    })();
  }

  const outcome = await refreshPromise;

  if (outcome === "rejected") {
    api.dispatch(logout());
    return result;
  }
  if (outcome === "unavailable") {
    return result;
  }

  /**
   * Retry the original request after backend sets new HttpOnly cookies.
   */
  result = await rawBaseQuery(args, api, extraOptions);

  // A successful refresh does not guarantee the session is usable. Clear auth
  // if the retry is still unauthorized so ProtectedRoute sends the user to login,
  // unless the request went through the local visualizer dev proxy (where a 401
  // indicates an unauthenticated upstream proxy target rather than an expired
  // local portal session).
  if (result.error?.status === 401 && !isVisualizerProxyUrl(getUrl(args))) {
    api.dispatch(logout());
    return result;
  }

  /**
   * If this was /auth/me and it succeeded, sync Redux auth state.
   */
  if (!result.error && isAuthMeRequest(args)) {
    const envelope = result.data as MeResponse | undefined;
    const user = envelope?.data?.user;

    if (user) {
      api.dispatch(
        loginSuccess({
          accessToken: null,
          user,
        }),
      );
    }
  }

  return result;
};

export const baseApi = createApi({
  reducerPath: "api",
  baseQuery: baseQueryWithReauth,

  tagTypes: [
    "Auth",
    "User",
    "Client",
    "Audit",
    "Metrics",
    "Notification",
    "ClientRole",
    "UserClientRole",
    "Document",
    "Documents",
    "DocumentProcesses",
    "StorageLocations",
    "StorageLocation",
    "UserSession",
    "UserSessions",
    "Announcements",
    "ThemeElement",
    "Surveillance",
    "GeoJson",
    "Issues",
    "Transactions",
    "Emails",
    "DocumentTemplates",
    "DocumentSheets",
    "DocumentColumns",
    "RbacSystem",
    "RbacGroup",
    "RbacPermission",
    "RbacRealmRole",
    "RbacAccessRequest",
    "RbacChangeRequest",
    "RbacAudit",
    "IdentitySync",
    "Datasets",
    "DataElements",
    "DataValidationRules",
    "HealthContext",
    "DQATables",
    "DQARules",
    "DQARuns",
    "DQASchedules",
    "DQAFlags",
  ],

  endpoints: () => ({}),
});
