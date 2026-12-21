// Pure helpers for the Create user form: checking contact details and building
// the access a new account is given after it exists.

export const MAX_PROFILE_TEXT = 100;

/**
 * Loose check of a phone number before the server normalises it (it accepts
 * 0772 123 456, +256 772 123 456, 00256…): 8 to 15 digits once separators go.
 */
export function phoneProblem(value: string): string | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  if (/[^\d\s()+.-]/.test(trimmed)) return "Use digits only, with an optional leading +";
  const digits = trimmed.replace(/\D/g, "");
  if (digits.length < 9 || digits.length > 15) return "Enter a full number, e.g. 0772 123 456";
  return null;
}

export function textProblem(label: string, value: string): string | null {
  return value.trim().length > MAX_PROFILE_TEXT
    ? `${label} must be at most ${MAX_PROFILE_TEXT} characters`
    : null;
}

/** Access as the access endpoint reads and replaces it. */
export type DirectAccess = {
  realmRoles: string[];
  clientRoles: Record<string, string[]>;
};

/**
 * The access to send for a new account: what it already has (the standard
 * role it was given on creation), plus the chosen portal roles and
 * application roles. Nothing it has is removed.
 */
export function mergeAccess(
  current: DirectAccess,
  realmRoles: string[],
  applicationRoles: Record<string, string[]>,
): DirectAccess {
  const clientRoles: Record<string, string[]> = {};
  for (const [clientId, roles] of Object.entries(current.clientRoles)) {
    clientRoles[clientId] = [...roles];
  }
  for (const [clientId, roles] of Object.entries(applicationRoles)) {
    if (roles.length === 0) continue;
    clientRoles[clientId] = [...new Set([...(clientRoles[clientId] ?? []), ...roles])];
  }
  return {
    realmRoles: [...new Set([...current.realmRoles, ...realmRoles])],
    clientRoles,
  };
}

/** True when the chosen roles add anything at all. */
export function hasAccessToGive(
  realmRoles: string[],
  applicationRoles: Record<string, string[]>,
): boolean {
  return realmRoles.length > 0 || Object.values(applicationRoles).some((roles) => roles.length > 0);
}

/** The new account's only health-context assignment, used as its default. */
export function workAreaAssignment(contextNodeId: string, includeBelow: boolean) {
  return {
    contextNodeId,
    scopeMode: includeBelow ? ("NODE_AND_DESCENDANTS" as const) : ("NODE_ONLY" as const),
    isDefault: true,
    source: "PORTAL",
  };
}

type ExistingAssignment = {
  contextNodeId: string;
  scopeMode: "NODE_ONLY" | "NODE_AND_DESCENDANTS";
  isDefault: boolean;
  validFrom?: string;
  validUntil?: string;
  source: string;
  sourceReference?: string;
};

/**
 * A person's work areas with this one set as their default: the others
 * they have stay, no longer the default, so nothing is taken away.
 */
export function withDefaultWorkArea(
  existing: ExistingAssignment[],
  contextNodeId: string,
  includeBelow: boolean,
) {
  const others = existing
    .filter((assignment) => assignment.contextNodeId !== contextNodeId)
    .map((assignment) => ({
      contextNodeId: assignment.contextNodeId,
      scopeMode: assignment.scopeMode,
      isDefault: false,
      source: assignment.source,
      ...(assignment.validFrom ? { validFrom: assignment.validFrom } : {}),
      ...(assignment.validUntil ? { validUntil: assignment.validUntil } : {}),
      ...(assignment.sourceReference ? { sourceReference: assignment.sourceReference } : {}),
    }));
  return [workAreaAssignment(contextNodeId, includeBelow), ...others];
}
