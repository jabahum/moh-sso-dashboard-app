/**
 * Answers GET /admin/users/directory from a test's list of users, with the
 * server's search, filters, sort and paging, so a spec that mocks the user
 * list also serves the Users page.
 *
 * @param {object[]} users the realm's users, as GET /admin/users returns them
 * @param {URL} url the request URL
 * @param {object} [access] what callers with rbac:read / health_contexts:read see
 * @param {{clientId: string, displayName: string}[]} [access.applications]
 * @param {Record<string, string[]>} [access.userApplications] user id → client ids
 * @param {object[]} [access.workAreas] work areas, each with a userId
 * @param {Record<string, string[]>} [access.areaUsers] context id → user ids within it
 */
export function directoryPage(users, url, access = {}) {
  const params = url.searchParams;
  const q = (params.get("q") ?? "").trim().toLowerCase();
  const digits = (value) => value.replace(/\D/g, "").replace(/^0/, "");
  const status = params.get("status") ?? "all";
  const organisation = (params.get("organisation") ?? "").trim().toLowerCase();
  const application = params.get("application") ?? "";
  const workArea = params.get("work_area") ?? "";
  const within = workArea ? new Set(access.areaUsers?.[workArea] ?? []) : null;
  const pageSize = Math.min(Number(params.get("page_size") ?? 10) || 10, 100);

  const enabled = (u) => u.enabled ?? u.isActive ?? false;
  let matched = users.filter((u) => {
    if (q) {
      const text = [u.username, u.email, u.firstName, u.lastName, u.jobTitle, u.organisation];
      const byText = text.some((value) => value?.toLowerCase().includes(q));
      const byPhone =
        digits(q).length >= 3 && u.phoneNumber && digits(u.phoneNumber).includes(digits(q));
      if (!byText && !byPhone) return false;
    }
    if (status === "active" && !enabled(u)) return false;
    if (status === "disabled" && enabled(u)) return false;
    if (status === "invite-pending" && (!u.requirePwdChange || u.lastLoginAt)) return false;
    if (params.get("never_logged_in") === "true" && u.lastLoginAt) return false;
    if (organisation && (u.organisation ?? "").trim().toLowerCase() !== organisation) return false;
    if (within && !within.has(u.id)) return false;
    if (application && !(access.userApplications?.[u.id] ?? []).includes(application)) return false;
    return true;
  });

  const name = (u) => [u.firstName, u.lastName].filter(Boolean).join(" ") || u.username;
  const sign = params.get("order") === "desc" ? -1 : 1;
  if (params.get("sort") === "name") {
    matched = [...matched].sort(
      (a, b) => sign * name(a).localeCompare(name(b), undefined, { sensitivity: "base" }),
    );
  } else if (params.get("sort") === "lastLogin") {
    matched = [...matched].sort((a, b) => {
      if (!a.lastLoginAt || !b.lastLoginAt)
        return !a.lastLoginAt === !b.lastLoginAt ? 0 : a.lastLoginAt ? -1 : 1;
      return sign * (Date.parse(a.lastLoginAt) - Date.parse(b.lastLoginAt));
    });
  }

  const lastPage = Math.max(1, Math.ceil(matched.length / pageSize));
  const page = Math.min(Math.max(Number(params.get("page") ?? 1) || 1, 1), lastPage);
  const organisations = new Map();
  for (const u of users) {
    const org = u.organisation?.trim();
    if (org && !organisations.has(org.toLowerCase())) organisations.set(org.toLowerCase(), org);
  }
  return {
    users: matched.slice((page - 1) * pageSize, page * pageSize).map((u) => ({
      ...u,
      applications: access.userApplications ? (access.userApplications[u.id] ?? []) : undefined,
      workAreas: access.workAreas
        ? access.workAreas.filter((area) => area.userId === u.id)
        : undefined,
    })),
    total: matched.length,
    allUsers: users.length,
    page,
    pageSize,
    organisations: [...organisations.values()].sort((a, b) => a.localeCompare(b)),
    applications: access.applications,
  };
}
