import { Button } from "@carbon/react";
import { Launch } from "@carbon/react/icons";
import { PageShell } from "@moh-sso/ui";
import type { MicrofrontendRuntimeProps } from "@moh-sso/microfrontend";

import ReportBrowser, { reportBrowserUrl } from "./pages/report-broswer";

export function ReportBrowserRoot(props: MicrofrontendRuntimeProps) {
  void props;
  const src = reportBrowserUrl();

  return (
    <div className="moh-microfrontend-root">
      <PageShell
        title="Report Browser"
        subtitle="Browse health dashboards and reports."
        actions={
          // The embed is blank whenever the Report Browser host refuses to be
          // framed by the portal's origin; this always reaches it directly.
          <Button
            kind="tertiary"
            size="md"
            href={src}
            target="_blank"
            rel="noopener noreferrer"
            renderIcon={Launch}
          >
            Open in new tab
          </Button>
        }
      >
        <ReportBrowser src={src} />
      </PageShell>
    </div>
  );
}
