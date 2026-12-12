import type { ComponentType } from "react";
import {
  Activity,
  Application,
  Catalog,
  ChartColumn,
  Chemistry,
  Dashboard,
  Document,
  Education,
  Hospital,
  Microscope,
  Partnership,
  Report,
  Settings,
  Tools,
  UserMultiple,
  WarningAlt,
} from "@carbon/react/icons";

type Icon = ComponentType<{ size?: number | string; "aria-hidden"?: boolean | "true" }>;

// Registry icon names (system.icon) to rail icons. Names follow the launcher's set.
const BY_ICON: Record<string, Icon> = {
  activity: Activity,
  application: Application,
  catalog: Catalog,
  chart: ChartColumn,
  dashboard: Dashboard,
  document: Document,
  documents: Document,
  education: Education,
  home: ChartColumn,
  hospital: Hospital,
  lab: Chemistry,
  laboratory: Chemistry,
  microscope: Microscope,
  partners: Partnership,
  partnership: Partnership,
  report: Report,
  settings: Settings,
  tools: Tools,
  user: UserMultiple,
  users: UserMultiple,
  "warning-alt": Activity,
  warning: WarningAlt,
};

// Well-known systems whose registry entry has no icon of its own.
const BY_CLIENT: Record<string, Icon> = {
  "data-statistics": ChartColumn,
  "outbreak-management": Activity,
  clims: Chemistry,
  "digital-timesheets": UserMultiple,
  partners: Partnership,
};

export function railIcon(clientId: string, icon?: string): Icon {
  return BY_CLIENT[clientId] ?? BY_ICON[(icon ?? "").trim().toLowerCase()] ?? Application;
}
