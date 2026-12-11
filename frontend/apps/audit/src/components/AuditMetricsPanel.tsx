import { InlineLoading } from "@carbon/react";
import { StatTile, StatTileGroup } from "@moh-sso/framework";
import type React from "react";

import { useAuditOverviewQuery } from "../api";
import "./audit-components.scss";

type Props = {
  from: string;
  to: string;
};

export const AuditMetricsPanel: React.FC<Props> = ({ from, to }) => {
  const { data, isLoading, isError } = useAuditOverviewQuery(
    { from, to },
    {
      skip: !from || !to,
    },
  );

  if (isLoading && !data) {
    return <InlineLoading description="Loading metrics..." />;
  }

  if (isError && !data) {
    return <div className="audit-metrics__error">Failed to load audit metrics.</div>;
  }

  return (
    <StatTileGroup label="Audit totals">
      <StatTile label="Total events" value={data?.total_events} />
      <StatTile label="Total failures" value={data?.total_failures} />
      <StatTile label="Failed sign-ins" value={data?.failed_logins} />
      <StatTile label="Successful sign-ins" value={data?.successful_logins} />
    </StatTileGroup>
  );
};
