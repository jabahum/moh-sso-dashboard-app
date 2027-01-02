import { describe, expect, it } from "vitest";

import { MobileAuthError, mapAccessError, mapTokenError } from "../src/core/errors.js";
import { decodeJwtClaims } from "../src/core/jwt.js";

describe("mapTokenError", () => {
  it.each([
    [400, { error: "invalid_grant", error_description: "User disabled" }, "suspended"],
    [400, { error: "invalid_grant", error_description: "Account disabled" }, "suspended"],
    [400, { error: "invalid_grant", error_description: "Session not active" }, "session_ended"],
    [400, { error: "invalid_grant", error_description: "Token is not active" }, "session_ended"],
    [401, { error: "invalid_client" }, "session_ended"],
    [503, undefined, "network"],
    [429, undefined, "network"],
  ] as const)("%i %j -> %s", (status, body, code) => {
    expect(mapTokenError(status, body)).toBe(code);
  });
});

describe("mapAccessError", () => {
  it.each([
    [401, "INVALID_IDENTITY", "unauthorized"],
    [403, "APPLICATION_ACCESS_DENIED", "not_assigned"],
    [403, "ACCOUNT_SUSPENDED", "suspended"],
    [404, "NOT_FOUND", "not_assigned"],
    [503, "PLATFORM_UNAVAILABLE", "network"],
    [500, "PLATFORM_ERROR", "network"],
  ] as const)("%i %s -> %s", (status, code, expected) => {
    expect(mapAccessError(status, { error: { code } })).toBe(expected);
  });
});

describe("MobileAuthError", () => {
  it("marks every code except network as ending the session", () => {
    expect(new MobileAuthError("network").sessionEnded).toBe(false);
    expect(new MobileAuthError("suspended").sessionEnded).toBe(true);
    expect(new MobileAuthError("offline_too_long").message).toMatch(/offline/);
  });
});

describe("decodeJwtClaims", () => {
  it("reads base64url UTF-8 claims", () => {
    const payload = Buffer.from(JSON.stringify({ sub: "x", name: "Ñàmé ✓" })).toString("base64url");
    expect(decodeJwtClaims(`h.${payload}.s`)).toEqual({ sub: "x", name: "Ñàmé ✓" });
  });
  it("rejects a malformed token", () => {
    expect(() => decodeJwtClaims("nope")).toThrow();
  });
});
