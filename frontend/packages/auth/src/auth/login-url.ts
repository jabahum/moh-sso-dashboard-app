const OIDC_HASH_PARAM_PATTERN = /(?:^|[#&])(error|state|code|session_state|iss)=/i;

export function currentPortalReturnTo(): string {
  if (typeof window === "undefined") {
    return "/";
  }

  const hash = OIDC_HASH_PARAM_PATTERN.test(window.location.hash) ? "" : window.location.hash;
  return `${window.location.pathname}${window.location.search}${hash}`;
}

export function buildLoginURL(loginURL: string, returnTo = currentPortalReturnTo()): string {
  const target = new URL(
    loginURL,
    typeof window === "undefined" ? "http://localhost" : window.location.origin,
  );
  target.searchParams.set("returnTo", returnTo);
  return target.toString();
}
