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

import {
  useEndUserSessionMutation,
  useListUserSessionsQuery,
  useSignOutUserMutation,
} from "../api";
import type { User } from "../types";
import { getApiErrorMessage } from "./api-error";
import "./user-components.scss";

type UserSessionsPanelProps = {
  user: User;
  /** Ending sessions needs users:write; reading needs users:read. */
  canWrite: boolean;
};

/** A user's sign-in sessions, with ending one or all of them. */
export function UserSessionsPanel({ user, canWrite }: UserSessionsPanelProps) {
  const toast = useToast();
  const {
    data: sessions = [],
    isLoading,
    isFetching,
    error,
    refetch,
  } = useListUserSessionsQuery(user.id);
  const [endSession, { isLoading: ending }] = useEndUserSessionMutation();
  const [signOut, { isLoading: signingOut }] = useSignOutUserMutation();
  const [confirmAll, setConfirmAll] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const query = search.trim().toLowerCase();
  const visibleSessions = sessions.filter((session) =>
    [session.ipAddress, ...Object.values(session.clients ?? {})].some((value) =>
      value?.toLowerCase().includes(query),
    ),
  );
  const { pageRows: pageSessions, pagination } = usePagedRows(visibleSessions, {
    resetKey: query,
  });

  const handleEnd = async (sessionId: string) => {
    try {
      setFailure(null);
      await endSession({ id: user.id, sessionId }).unwrap();
      toast.success({ title: "Session ended", subtitle: `${user.username} was signed out there.` });
    } catch (err) {
      setFailure(getApiErrorMessage(err, "The session could not be ended."));
    }
  };

  const handleSignOutEverywhere = async () => {
    try {
      setFailure(null);
      await signOut(user.id).unwrap();
      setConfirmAll(false);
      toast.success({
        title: "Signed out everywhere",
        subtitle: `${user.username} must sign in again on every device.`,
      });
    } catch (err) {
      setConfirmAll(false);
      setFailure(getApiErrorMessage(err, "The user could not be signed out."));
    }
  };

  usePanelActions(
    <>
      <small>Signs out all {sessions.length} sessions, including sessions hidden by search.</small>
      <Button
        kind="danger--tertiary"
        size="md"
        disabled={ending || signingOut}
        onClick={() => setConfirmAll(true)}
      >
        Sign out everywhere
      </Button>
    </>,
    { active: canWrite && !isLoading && !error && sessions.length > 0 },
  );

  return (
    <div className="user-sessions moh-panel-content">
      <div className="moh-panel-intro">
        <strong>{user.username}</strong>
        <p>
          Each session is one browser where <strong>{user.username}</strong> is signed in, with the
          applications it opened. Ending a session signs them out of all of those applications.
        </p>
      </div>
      <div className="moh-panel-toolbar">
        {!isLoading && !error && (
          <Tag type="blue">
            {sessions.length} {sessions.length === 1 ? "session" : "sessions"}
          </Tag>
        )}
        <Button
          size="sm"
          kind="ghost"
          disabled={isFetching || ending || signingOut}
          onClick={() => void refetch()}
        >
          {isFetching ? "Refreshing…" : "Refresh sessions"}
        </Button>
      </div>
      {sessions.length > 0 && (
        <Search
          id="user-session-search"
          size="md"
          labelText="Search sessions"
          placeholder="Search by IP address or application"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          onClear={() => setSearch("")}
        />
      )}

      {failure && (
        <InlineNotification
          kind="error"
          lowContrast
          title="Not signed out"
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
            subtitle={getApiErrorMessage(error, "The sessions could not be loaded.")}
          />
          <Button size="sm" kind="ghost" onClick={() => void refetch()}>
            Retry
          </Button>
        </>
      ) : sessions.length === 0 ? (
        <p className="user-sessions__empty">{user.username} is not signed in anywhere.</p>
      ) : (
        <>
          {query && (
            <small role="status">
              {visibleSessions.length} of {sessions.length} sessions match your search.
            </small>
          )}
          <div
            className="moh-panel-table moh-panel-table--sessions"
            role="region"
            aria-label="Scrollable sessions table"
            tabIndex={0}
          >
            <Table size="sm" aria-label={`Sessions of ${user.username}`}>
              <TableHead>
                <TableRow>
                  <TableHeader>IP address</TableHeader>
                  <TableHeader>Started</TableHeader>
                  <TableHeader>Last active</TableHeader>
                  <TableHeader>Applications</TableHeader>
                  {canWrite && <TableHeader aria-label="Actions" />}
                </TableRow>
              </TableHead>
              <TableBody>
                {pageSessions.map((session) => (
                  <TableRow key={session.id}>
                    <TableCell>{session.ipAddress || "—"}</TableCell>
                    <TableCell>{formatDateTime(session.start)}</TableCell>
                    <TableCell>{formatDateTime(session.lastAccess)}</TableCell>
                    <TableCell>
                      {Object.values(session.clients ?? {}).map((client) => (
                        <Tag key={client} size="sm" type="cool-gray">
                          {client}
                        </Tag>
                      ))}
                    </TableCell>
                    {canWrite && (
                      <TableCell>
                        <Button
                          size="sm"
                          kind="danger--ghost"
                          disabled={ending || signingOut}
                          onClick={() => void handleEnd(session.id)}
                        >
                          End
                        </Button>
                      </TableCell>
                    )}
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
          open={confirmAll}
          danger
          size="sm"
          modalHeading={`Sign ${user.username} out everywhere?`}
          primaryButtonText={signingOut ? "Signing out…" : "Sign out everywhere"}
          secondaryButtonText="Cancel"
          primaryButtonDisabled={signingOut}
          onRequestClose={() => setConfirmAll(false)}
          onRequestSubmit={() => void handleSignOutEverywhere()}
        >
          <p>
            Every session ends, on every device and in every application. Their account stays
            enabled: they can sign in again straight away. To stop that, disable the account.
          </p>
        </Modal>,
        document.body,
      )}
    </div>
  );
}
