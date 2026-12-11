import { Login } from "@carbon/react/icons";
import { Header, HeaderName, HeaderGlobalBar, Button, SkipToContent } from "@carbon/react";
import type React from "react";

import "./public-header.scss";
import imagePath from "../assets/logo.png";

export type PublicHeaderProps = {
  onNavigateHome?: () => void;
  homeHref?: string;
  onLogin?: () => void;
  /** Product name next to the logo. */
  appName?: string;
  /** Short prefix before the name; an empty string hides it. */
  brandPrefix?: string;
  /** Logo URL; defaults to the Ministry of Health logo. */
  logoSrc?: string;
  /** Logo alternative text. */
  logoAlt?: string;
};

const PublicHeader: React.FC<PublicHeaderProps> = ({
  onNavigateHome,
  onLogin,
  homeHref = "/",
  appName = "Integrated Health Portal",
  brandPrefix = "MOH",
  logoSrc = imagePath,
  logoAlt = "Ministry of Health logo",
}) => {
  const fullName = [brandPrefix, appName].filter(Boolean).join(" ");
  return (
    <Header aria-label={fullName} className="moh-shell-header">
      <SkipToContent />

      <img src={logoSrc} className="moh-image-style" alt={logoAlt} />

      <HeaderName
        prefix={brandPrefix}
        href={homeHref}
        onClick={(event) => {
          if (
            onNavigateHome &&
            !event.metaKey &&
            !event.ctrlKey &&
            !event.shiftKey &&
            !event.altKey
          ) {
            event.preventDefault();
            onNavigateHome();
          }
        }}
        className="moh-header-name"
      >
        {appName}
      </HeaderName>

      <HeaderGlobalBar>
        <Button
          kind="ghost"
          size="lg"
          renderIcon={Login}
          className="moh-header-login"
          onClick={onLogin}
        >
          Sign in
        </Button>
      </HeaderGlobalBar>
    </Header>
  );
};

export default PublicHeader;
