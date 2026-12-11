import {
  ComingSoon,
  MohThemeProvider,
  PageShell,
  resolveRuntimeBasename,
} from "@moh-sso/framework";
import type { MicrofrontendRuntimeProps } from "@moh-sso/framework";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";

function UtilityPage({ title }: { title: string }) {
  return (
    <PageShell title={title} subtitle="Access your self-service tools and requests.">
      <ComingSoon title="Coming soon" />
    </PageShell>
  );
}

export function UtilitiesRoot(props: MicrofrontendRuntimeProps) {
  const base = resolveRuntimeBasename(props.basename || "/apps/utilities/self-service");
  const basename = base.endsWith("/apps/utilities") ? `${base}/self-service` : base;

  return (
    <div className="moh-microfrontend-root">
      <MohThemeProvider theme="white">
        <BrowserRouter basename={basename}>
          <Routes>
            <Route index element={<Navigate to="timesheet" replace />} />

            <Route path="timesheet" element={<UtilityPage title="Timesheet" />} />

            <Route path="elearning" element={<UtilityPage title="E-learning" />} />

            <Route path="leave-plan" element={<UtilityPage title="Leave Plan" />} />

            <Route path="absence-requests" element={<UtilityPage title="Absence Requests" />} />

            <Route path="absence-dashboard" element={<UtilityPage title="Absence Dashboard" />} />

            <Route path="eservice">
              <Route index element={<Navigate to="service-access" replace />} />
              <Route path="service-access" element={<UtilityPage title="Service Access" />} />
              <Route path="equipment-request" element={<UtilityPage title="Equipment Request" />} />
            </Route>

            <Route path="*" element={<Navigate to="timesheet" replace />} />
          </Routes>
        </BrowserRouter>
      </MohThemeProvider>
    </div>
  );
}
