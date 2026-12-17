import { useSelector } from "react-redux";
import { useNavigate } from "react-router-dom";

import { selectUser } from "@moh-sso/auth";
import { API } from "@moh-sso/config";
import { UserHeader, useHeaderPanel } from "@moh-sso/ui";

import { HeaderExtensionActions } from "@/app/extensions/HeaderExtensionActions";
import { BRAND } from "@/portal";

import { AccountAvatar, initialsFor } from "./AccountAvatar";
import { ConnectedAccountPanel } from "./ConnectedAccountPanel";
import { ConnectedAppMenu } from "./ConnectedAppMenu";
import { ConnectedNotificationsAction } from "./ConnectedNotificationsAction";
import { HealthContextSelector } from "./HealthContextSelector";

type Props = {
  navigationExpanded?: boolean;
  onToggleNavigation?: () => void;
  onGlobalAction?: () => void;
};

export function ConnectedUserHeader({
  navigationExpanded,
  onToggleNavigation,
  onGlobalAction,
}: Props) {
  const navigate = useNavigate();
  const user = useSelector(selectUser);
  const { openPanel } = useHeaderPanel();

  const openAccount = () =>
    openPanel({
      title: "Your account",
      size: "md",
      maximizable: false,
      content: <ConnectedAccountPanel />,
    });

  const handleLogout = () => {
    window.location.replace(API.auth.logout());
  };

  return (
    <UserHeader
      appName={BRAND.name}
      brandPrefix={BRAND.prefix}
      logoSrc={BRAND.logo}
      username={user?.username}
      // Production builds the shell against the published @moh-sso/ui, so the
      // module actions and the bell ride in the existing contextSelector slot
      // rather than new props.
      contextSelector={
        <>
          <HeaderExtensionActions />
          <HealthContextSelector />
          <ConnectedNotificationsAction />
          <AccountAvatar
            username={user?.username}
            initials={initialsFor(user ?? undefined)}
            onOpen={openAccount}
          />
        </>
      }
      navigationExpanded={navigationExpanded}
      onToggleNavigation={onToggleNavigation}
      onGlobalAction={onGlobalAction}
      // The published header's icon button is hidden (user-layout.scss); the
      // initials avatar above opens the same panel.
      onProfile={openAccount}
      appMenu={<ConnectedAppMenu />}
      onNavigateHome={() => navigate("/apps")}
      onLogout={handleLogout}
    />
  );
}
