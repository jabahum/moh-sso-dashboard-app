// Plain helpers for the Access requests page, kept free of React so they can
// be tested with node --test.

export type AccessRequestStatus = "pending" | "approved" | "rejected" | "cancelled";

export interface MyAccessRequest {
  id: string;
  systemClientId: string;
  requestedRole: string;
  reason?: string;
  status: AccessRequestStatus | string;
  decisionNote?: string;
  reviewedAt?: string;
  createdAt: string;
}

export interface RequestableRole {
  name: string;
  displayName?: string;
  description?: string;
  held: boolean;
}

export interface RequestableSystem {
  clientId: string;
  displayName: string;
  roles: RequestableRole[];
}

export const MAX_REASON = 500;

export const STATUS_LABELS: Record<string, string> = {
  pending: "Waiting for review",
  approved: "Approved",
  rejected: "Rejected",
  cancelled: "Withdrawn",
};

export function roleLabel(role: { name: string; displayName?: string }): string {
  return role.displayName?.trim() || role.name;
}

/**
 * The roles of one application the person can still ask for: not held and not
 * already waiting for review.
 */
export function rolesToRequest(
  system: RequestableSystem | undefined,
  requests: MyAccessRequest[],
): RequestableRole[] {
  if (!system) return [];
  const waiting = new Set(
    requests
      .filter((r) => r.status === "pending" && r.systemClientId === system.clientId)
      .map((r) => r.requestedRole),
  );
  return system.roles.filter((role) => !role.held && !waiting.has(role.name));
}

/** Applications with at least one role left to ask for. */
export function systemsToRequest(
  systems: RequestableSystem[],
  requests: MyAccessRequest[],
): RequestableSystem[] {
  return systems.filter((system) => rolesToRequest(system, requests).length > 0);
}

/** Names the application and role of a request, from the options when known. */
export function describeRequest(
  request: Pick<MyAccessRequest, "systemClientId" | "requestedRole">,
  systems: RequestableSystem[],
): { application: string; role: string } {
  const system = systems.find((s) => s.clientId === request.systemClientId);
  const role = system?.roles.find((r) => r.name === request.requestedRole);
  return {
    application: system?.displayName || request.systemClientId,
    role: role ? roleLabel(role) : request.requestedRole,
  };
}

/** Waiting requests first, then the newest. */
export function sortRequests(requests: MyAccessRequest[]): MyAccessRequest[] {
  return [...requests].sort((a, b) => {
    const pending = Number(b.status === "pending") - Number(a.status === "pending");
    return pending || b.createdAt.localeCompare(a.createdAt);
  });
}
