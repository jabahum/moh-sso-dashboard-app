import { PageShell } from "@moh-sso/framework";
import type { MicrofrontendRuntimeProps } from "@moh-sso/framework";

import ReportBrowser from "./pages/report-broswer";

export function ReportBrowserRoot(props: MicrofrontendRuntimeProps) {
  return (
    <div className="moh-microfrontend-root">
      <PageShell
        title="Report Browser"
        subtitle="Browse health dashboards and reports."
      >
        <ReportBrowser runtime={props} />
      </PageShell>
    </div>
  );
}
