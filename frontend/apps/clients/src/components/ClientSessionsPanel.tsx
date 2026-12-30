import { useState } from "react";
import { createPortal } from "react-dom";
import {
  Button,
  Search,
  InlineLoading,
  InlineNotification,
  Modal,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  Tag,
} from "@carbon/react";
import { usePanelActions, formatDateTime, usePagedRows, useToast } from "@moh-sso/framework";
import type { Client } from "@moh-sso/framework";

import { useEndClientSessionsMutation, useListClientSessionsQuery } from "../api";
import "./client-components.scss";

type ClientSessionsPanelProps = {
  client: Client;
  /** Signing everyone out needs clients:write. */
  canWrite: boolean;
};

function errorMessage(error: unknown, fallback: string): string {
  const data = (error as { data?: { error?: { message?: string }; message?: string } })?.data;
  return data?.error?.message || data?.message || fallback;
}

/** Who is signed in through a client, with signing them all out. */
export function ClientSessionsPanel({ client, canWrite }: ClientSessionsPanelProps) {
  const toast = useToast();
  const {
    data: list,
    isLoading,
    isFetching,
    error,
    refetch,
  } = useListClientSessionsQuery(client.id);
  const sessions = list?.sessions ?? [];
  // Keycloak has more than the list holds: never claim a total.
  const more = Boolean(list?.more);
  const total = more ? `${sessions.length}+` : `${sessions.length}`;
  const [endAll, { isLoading: ending }] = useEndClientSessionsMutation();
  const [confirming, setConfirming] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const query = search.trim().toLowerCase();
  const visibleSessions = sessions.filter((session) =>
    [session.username, session.userId, session.ipAddress, ...session.clients].some((value) =>
      value?.toLowerCase().includes(query),
    ),
  );
  const { pageRows: pageSessions, pagination } = usePagedRows(visibleSessions, {
    resetKey: query,
  });

  const handleEndAll = async () => {
    try {
      setFailure(null);
      const result = await endAll(client.id).unwrap();
      setConfirming(false);
      if (!result.complete) {
        const notEnded =
          result.failed > 0 ? ` ${result.failed} could not be ended, and the` : " The";
        toast.success({
          title: "Ending sessions",
          subtitle: `${result.ended} sessions ended so far.${notEnded} rest are still being ended. Refresh the list in a minute to see who is still signed in.`,
        });
      } else if (result.remaining === null) {
        setFailure(
          `${result.ended} sessions ended, but the portal could not check whether any are left. Refresh the list to see who is still signed in.`,
        );
      } else if (result.remaining > 0) {
        setFailure(
          `${result.ended} sessions ended; ${result.remaining} are still signed in. Try again to end the rest.`,
        );
      } else {
        toast.success({
          title: "Sessions ended",
          subtitle: `${result.ended} sessions that used ${client.clientId} were ended.`,
        });
      }
    } catch (err) {
      setConfirming(false);
      setFailure(errorMessage(err, "The sessions could not be ended."));
    }
  };

  usePanelActions(
    <>
      <small>Signs out all {total} sessions, including sessions hidden by search.</small>
      <Button
        kind="danger--tertiary"
        size="md"
        disabled={ending}
        onClick={() => setConfirming(true)}
      >
        Sign everyone out
      </Button>
    </>,
    { active: canWrite && !isLoading && !error && sessions.length > 0 },
  );

  return (
    <div className="client-sessions moh-panel-content">
      <div className="moh-panel-intro">
        <strong>{client.clientId}</strong>
        <p>
          People signed in to <strong>{client.clientId}</strong> right now
          {more ? `: the first ${sessions.length} are shown` : ""}. A session covers every
          application that browser signed in to.
        </p>
      </div>
      <div className="moh-panel-toolbar">
        {!isLoading && !error && (
          <Tag type="blue">
            {total} {sessions.length === 1 && !more ? "session" : "sessions"}
          </Tag>
        )}
        <Button
          size="sm"
          kind="ghost"
          disabled={isFetching || ending}
          onClick={() => void refetch()}
        >
          {isFetching ? "Refreshing…" : "Refresh sessions"}
        </Button>
      </div>
      {sessions.length > 0 && (
        <Search
          id="client-session-search"
          size="md"
          labelText="Search sessions"
          placeholder="Search by user, IP address or application"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          onClear={() => setSearch("")}
        />
      )}

      {failure && (
        <InlineNotification
          kind="error"
          lowContrast
          title="Not all signed out"
          subtitle={failure}
          onCloseButtonClick={() => setFailure(null)}
        />
      )}
      {isLoading ? (
        <InlineLoading description="Loading sessions…" />
      ) : error ? (
        <>
          <InlineNotification
            kind="error"
            lowContrast
            hideCloseButton
            title="Sessions unavailable"
            subtitle={errorMessage(error, "The sessions could not be loaded.")}
          />
          <Button size="sm" kind="ghost" onClick={() => void refetch()}>
            Retry
          </Button>
        </>
      ) : sessions.length === 0 ? (
        <p className="client-sessions__empty">Nobody is signed in to {client.clientId}.</p>
      ) : (
        <>
          {query && (
            <small role="status">
              {visibleSessions.length} of {sessions.length} sessions
              {more ? " shown" : ""} match your search.
            </small>
          )}
          <div
            className="moh-panel-table moh-panel-table--sessions"
            role="region"
            aria-label="Scrollable sessions table"
            tabIndex={0}
          >
            <Table size="sm" aria-label={`Sessions using ${client.clientId}`}>
              <TableHead>
                <TableRow>
                  <TableHeader>User</TableHeader>
                  <TableHeader>IP address</TableHeader>
                  <TableHeader>Last active</TableHeader>
                  <TableHeader>Applications</TableHeader>
                </TableRow>
              </TableHead>
              <TableBody>
                {pageSessions.map((session) => (
                  <TableRow key={session.id}>
                    <TableCell>{session.username || session.userId}</TableCell>
                    <TableCell>{session.ipAddress || "—"}</TableCell>
                    <TableCell>{formatDateTime(session.lastAccess)}</TableCell>
                    <TableCell>
                      {session.clients.map((name) => (
                        <Tag key={name} size="sm" type="cool-gray">
                          {name}
                        </Tag>
                      ))}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
          {pagination}
          {visibleSessions.length === 0 && (
            <div className="moh-panel-empty">
              <strong>No matching sessions</strong>
              <p>Try a different name, address or application.</p>
              <Button kind="ghost" size="sm" onClick={() => setSearch("")}>
                Clear search
              </Button>
            </div>
          )}
        </>
      )}
      {/* The panel is a positioning container: render the dialog over the page. */}
      {createPortal(
        <Modal
          open={confirming}
          danger
          size="sm"
          modalHeading={`Sign everyone out of ${client.clientId}?`}
          primaryButtonText={ending ? "Signing out…" : "Sign everyone out"}
          secondaryButtonText="Cancel"
          primaryButtonDisabled={ending}
          onRequestClose={() => setConfirming(false)}
          onRequestSubmit={() => void handleEndAll()}
        >
          <p>
            All {total} sessions end. Those people are signed out of every application they opened
            in that browser, not only {client.clientId}, and can sign in again straight away. To
            stop new sign-ins, disable the client.
          </p>
        </Modal>,
        document.body,
      )}
    </div>
  );
}
