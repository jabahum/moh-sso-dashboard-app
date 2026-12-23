import { useState } from "react";
import { Tab, TabList, Tabs } from "@carbon/react";

import { useListAccessRequestsQuery, useListRbacPermissionsQuery } from "../api";
import { AccessRequestsPanel } from "./AccessRequestsPanel";
import { AuditTrailPanel } from "./AuditTrailPanel";
import { ChangeRequestsPanel } from "./ChangeRequestsPanel";
import { ImportExportPanel } from "./ImportExportPanel";
import { PermissionCatalogPanel } from "./PermissionCatalogPanel";
import { PolicySimulatorPanel } from "./PolicySimulatorPanel";
import { RoleTemplatesPanel } from "./RoleTemplatesPanel";
import { HealthContextsPanel } from "./HealthContextsPanel";

type GovernanceSection =
  | "permissions"
  | "import-export"
  | "templates"
  | "changes"
  | "access"
  | "audit"
  | "health-contexts"
  | "simulator";

const governanceSections: { id: GovernanceSection; label: string }[] = [
  { id: "permissions", label: "Permissions" },
  { id: "access", label: "Access requests" },
  { id: "changes", label: "Change requests" },
  { id: "templates", label: "Templates" },
  { id: "simulator", label: "Simulator" },
  { id: "health-contexts", label: "Health contexts" },
  { id: "audit", label: "Audit trail" },
  { id: "import-export", label: "Import / Export" },
];

type GovernanceToolsPanelProps = {
  activeClientId: string;
};

export function GovernanceToolsPanel({ activeClientId }: GovernanceToolsPanelProps) {
  const [activeSection, setActiveSection] = useState<GovernanceSection>("permissions");
  const { data: permissions = [], isLoading: permissionsLoading } = useListRbacPermissionsQuery();
  // Requests load only when their tab is open, so opening Governance stays cheap.
  const { data: accessRequests = [] } = useListAccessRequestsQuery(undefined, {
    skip: activeSection !== "access",
  });

  return (
    <section className="rbac-card moh-card">
      <div className="rbac-page__panel-header moh-card__header">
        <div>
          <h2>Governance Tools</h2>
          <p>
            Review requests, look after the permission catalog, and test changes before you make
            them.
          </p>
        </div>
      </div>

      <div className="rbac-governance-navigation">
        <Tabs
          selectedIndex={governanceSections.findIndex((item) => item.id === activeSection)}
          onChange={({ selectedIndex }) => setActiveSection(governanceSections[selectedIndex].id)}
        >
          <TabList aria-label="Governance tasks">
            {governanceSections.map((item) => (
              <Tab key={item.id}>{item.label}</Tab>
            ))}
          </TabList>
        </Tabs>
      </div>

      <div className="rbac-governance-grid">
        {activeSection === "permissions" && (
          <PermissionCatalogPanel permissions={permissions} loading={permissionsLoading} />
        )}
        {activeSection === "import-export" && <ImportExportPanel />}
        {activeSection === "templates" && <RoleTemplatesPanel activeClientId={activeClientId} />}
        {activeSection === "changes" && <ChangeRequestsPanel />}
        {activeSection === "access" && <AccessRequestsPanel accessRequests={accessRequests} />}
        {activeSection === "audit" && <AuditTrailPanel />}
        {activeSection === "health-contexts" && <HealthContextsPanel />}
        {activeSection === "simulator" && <PolicySimulatorPanel />}
      </div>
    </section>
  );
}
