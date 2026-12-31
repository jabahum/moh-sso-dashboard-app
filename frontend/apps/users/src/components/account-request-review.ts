// Plain helpers for reviewing account requests, kept free of React so node
// --test can cover them.

type System = {
  clientId: string;
  displayName?: string;
  accessRoles: string[];
  roles: { name: string; enabled: boolean }[];
};

/**
 * The roles an application starts with when it is chosen for someone: its
 * enabled roles that let them open it, or else its first enabled role.
 */
export function startingRoles(system: Pick<System, "accessRoles" | "roles">): string[] {
  const enabled = system.roles.filter((role) => role.enabled).map((role) => role.name);
  const opening = system.accessRoles.filter((role) => enabled.includes(role));
  return opening.length > 0 ? opening : enabled.slice(0, 1);
}

/**
 * The roles a reviewer starts from: for each application asked for that can be
 * given, the enabled roles that open it (or its first enabled role).
 */
export function initialApplications(
  requested: readonly string[],
  systems: readonly System[],
): Record<string, string[]> {
  const out: Record<string, string[]> = {};
  for (const clientId of requested) {
    const system = systems.find((s) => s.clientId === clientId);
    if (!system) continue;
    const roles = startingRoles(system);
    if (roles.length > 0) out[clientId] = roles;
  }
  return out;
}

/** Only applications a new account may be given (the public form's list). */
export function offeredSystems<T extends { clientId: string }>(
  systems: readonly T[],
  offered: readonly { clientId: string }[],
): T[] {
  const ids = new Set(offered.map((app) => app.clientId));
  return systems.filter((system) => ids.has(system.clientId));
}

/** The names of the applications asked for, in the form's wording. */
export function applicationNames(
  requested: readonly string[],
  offered: readonly { clientId: string; displayName: string }[],
): string[] {
  return requested.map(
    (clientId) => offered.find((app) => app.clientId === clientId)?.displayName ?? clientId,
  );
}

/** Keycloak's username rule, as the user form checks it. */
export const USERNAME_PATTERN = /^[a-z0-9][a-z0-9._@-]*$/;

export function usernameProblem(username: string): string | null {
  const value = username.trim();
  if (!value) return "Enter a username.";
  if (!USERNAME_PATTERN.test(value))
    return "Use lowercase letters, digits, dots, dashes, underscores or @, starting with a letter or digit.";
  return null;
}

/** The message after approving: what was done, and anything left to do. */
export function approvalMessage(result: {
  username: string;
  onboardingEmail: string;
  unfinished?: string[];
}): { kind: "success" | "warning"; title: string; subtitle: string } {
  const unfinished = result.unfinished ?? [];
  if (unfinished.length === 0) {
    return {
      kind: "success",
      title: `Account ${result.username} created`,
      subtitle:
        result.onboardingEmail === "sent"
          ? "They have been emailed a link to set their password."
          : "The account and its access are ready.",
    };
  }
  return {
    kind: "warning",
    title: `Account ${result.username} created`,
    subtitle: `But ${unfinished.join(", and ")}.`,
  };
}
