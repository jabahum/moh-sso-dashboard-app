import {
  Button,
  SkeletonText,
  Tile,
  Table,
  TableHead,
  TableRow,
  TableHeader,
  TableBody,
  TableCell,
} from "@carbon/react";
import { WarningAlt } from "@carbon/react/icons";
import { useState } from "react";
import { EmptyState, formatDateTime, useHeaderPanel } from "@moh-sso/ui";
import {
  useGetAdminOverviewFailedLoginsQuery,
  type FailedSignInsSummary,
} from "../api/admin-overview.api";

function FailedSignInsPanel({ summary }: { summary: FailedSignInsSummary }) {
  return (
    <div className="home-failed-signins-panel">
      <p>
        {formatDateTime(summary.from)} – {formatDateTime(summary.to)}
      </p>
      {summary.count === 0 ? (
        <EmptyState
          title="No failed sign-ins"
          description="No failed sign-in attempts were recorded during this period."
        />
      ) : (
        <>
          <p>
            Showing {summary.items.length.toLocaleString()} of {summary.count.toLocaleString()}{" "}
            failed attempts, most recent first.
          </p>
          <p>
            Only recorded portal sign-ins are included. An unidentified account appears as Unknown
            user.
          </p>
          <div className="home-failed-signins-panel__table moh-table">
            <Table size="sm" aria-label="Recent failed sign-ins">
              <TableHead>
                <TableRow>
                  <TableHeader>Time</TableHeader>
                  <TableHeader>Account</TableHeader>
                  <TableHeader>Client</TableHeader>
                  <TableHeader>IP address</TableHeader>
                </TableRow>
              </TableHead>
              <TableBody>
                {summary.items.map((item) => (
                  <TableRow key={item.id}>
                    <TableCell>{formatDateTime(item.createdAt)}</TableCell>
                    <TableCell>{item.username}</TableCell>
                    <TableCell>{item.clientId || "Not recorded"}</TableCell>
                    <TableCell>{item.ip || "Not recorded"}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </>
      )}
    </div>
  );
}

export function FailedSignInsTile() {
  const { openPanel } = useHeaderPanel();
  const [range] = useState(() => {
    const to = new Date();
    return {
      from: new Date(to.getTime() - 24 * 60 * 60 * 1000).toISOString(),
      to: to.toISOString(),
    };
  });
  const { data, isLoading, isError, isFetching, refetch } = useGetAdminOverviewFailedLoginsQuery(
    range,
    { refetchOnMountOrArgChange: true },
  );
  const available = !isError && data != null;
  const unavailable = isError || data === null;
  return (
    <Tile
      className={`moh-stat-tile home-failed-signins${available && data.count > 0 ? " home-failed-signins--warning" : ""}`}
    >
      <button
        type="button"
        className="moh-stat-tile__label home-failed-signins__button"
        disabled={!available}
        onClick={() => {
          if (available)
            openPanel({
              title: "Failed sign-ins (24h)",
              size: "lg",
              content: <FailedSignInsPanel summary={data} />,
            });
        }}
      >
        Failed sign-ins (24h)
      </button>
      {isLoading ? (
        <SkeletonText heading width="40%" className="moh-stat-tile__skeleton" />
      ) : (
        <div className="moh-stat-tile__value">{available ? data.count.toLocaleString() : "—"}</div>
      )}
      {!isLoading && (
        <div className="moh-stat-tile__helper">
          {unavailable ? (
            <>
              <span>Could not load sign-ins.</span>{" "}
              <Button kind="ghost" size="sm" disabled={isFetching} onClick={() => void refetch()}>
                Retry
              </Button>
            </>
          ) : available ? (
            <span className="home-failed-signins__hint">
              {data.count > 0 && <WarningAlt size={16} aria-hidden="true" />}
              {data.count > 0 ? "Review recent attempts" : "No failures recorded"}
            </span>
          ) : (
            "Sign-in history is unavailable"
          )}
        </div>
      )}
    </Tile>
  );
}
