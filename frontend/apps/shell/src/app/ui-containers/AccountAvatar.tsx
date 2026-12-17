import "./account-avatar.scss";

/** Up to two initials: first and last name, else the username's first two letters. */
export function initialsFor(user?: {
  firstName?: string | null;
  lastName?: string | null;
  username?: string | null;
}): string {
  const first = user?.firstName?.trim() ?? "";
  const last = user?.lastName?.trim() ?? "";
  if (first || last) return `${first.charAt(0)}${last.charAt(0) || first.charAt(1)}`.toUpperCase();
  return (user?.username?.trim().slice(0, 2) || "?").toUpperCase();
}

type Props = {
  username?: string | null;
  initials: string;
  onOpen: () => void;
};

/**
 * The header's account button as initials in a circle. It keeps the name
 * "Signed in as <username>" that the published header's icon button had, and
 * user-layout.scss hides that icon button, so there is still exactly one.
 */
export function AccountAvatar({ username, initials, onOpen }: Props) {
  return (
    <button
      type="button"
      className="account-avatar"
      aria-label={`Signed in as ${username ?? "user"}`}
      title={`Signed in as ${username ?? "user"}`}
      onClick={onOpen}
    >
      <span aria-hidden="true">{initials}</span>
    </button>
  );
}
