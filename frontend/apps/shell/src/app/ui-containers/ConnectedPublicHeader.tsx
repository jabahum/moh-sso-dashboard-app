import { useRef } from "react";
import { useNavigate } from "react-router-dom";

import { API } from "@moh-sso/config";
import { buildLoginURL } from "@moh-sso/auth";
import { PublicHeader } from "@moh-sso/ui";
import { BRAND, BRAND_FULL_NAME } from "@/portal";

export function ConnectedPublicHeader() {
  const navigate = useNavigate();
  const loginStartedRef = useRef(false);

  const handleLogin = () => {
    if (loginStartedRef.current) {
      return;
    }

    loginStartedRef.current = true;
    window.location.assign(buildLoginURL(API.auth.login()));
  };

  return (
    <PublicHeader
      appName={BRAND.name}
      brandPrefix={BRAND.prefix}
      logoSrc={BRAND.logo}
      logoAlt={`${BRAND_FULL_NAME} logo`}
      onNavigateHome={() => navigate("/")}
      onLogin={handleLogin}
    />
  );
}
