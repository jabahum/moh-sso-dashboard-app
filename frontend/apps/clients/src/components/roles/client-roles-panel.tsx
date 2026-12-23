import {
  Stack,
  Search,
  Button,
  Tile,
  DataTable,
  Table,
  TableHead,
  TableRow,
  TableHeader,
  TableBody,
  TableCell,
  InlineLoading,
  OverflowMenu,
  OverflowMenuItem,
} from "@carbon/react";

import { useListClientRolesQuery, useDeleteClientRoleMutation } from "../../api";
import { useState } from "react";
import { FormInlineAlert, useModal, usePagedRows, useToast } from "@moh-sso/framework";

import { CreateClientRoleForm } from "./create-client-role-form";

type Props = {
  clientUuid: string;
  clientId: string;
  active?: boolean;
};

const headers = [
  { key: "name", header: "Role" },
  { key: "description", header: "Description" },
  { key: "actions", header: "" },
  { key: "roleName", header: "" },
];

export function ClientRolesPanel({ clientUuid, clientId, active = true }: Props) {
  const toast = useToast();
  const [search, setSearch] = useState("");
  const [adding, setAdding] = useState(false);
  const { openModal, closeModal } = useModal();

  const { data: roles = [], isLoading, isError, refetch } = useListClientRolesQuery(clientUuid);

  const [deleteRole, { isLoading: deletingRole }] = useDeleteClientRoleMutation();

  const handleDelete = async (roleName: string) => {
    try {
      await deleteRole({ clientUuid, roleName }).unwrap();
      closeModal();
      toast.success("Role deleted", `"${roleName}" was removed`);
    } catch {
      toast.error("Failed to delete role", "Please try again");
    }
  };

  const handleDeleteRequest = (roleName: string) => {
    openModal({
      title: "Delete client role",
      onClose: closeModal,
      content: (
        <p>
          Are you sure you want to delete the role <strong>{roleName}</strong>?
        </p>
      ),
      primaryAction: {
        label: deletingRole ? "Deleting..." : "Delete role",
        kind: "danger",
        disabled: deletingRole,
        onClick: () => void handleDelete(roleName),
      },
      secondaryAction: {
        label: "Cancel",
        onClick: closeModal,
      },
    });
  };

  const query = search.trim().toLowerCase();
  const visibleRoles = roles.filter((role) =>
    [role.name, role.description].some((value) => value?.toLowerCase().includes(query)),
  );
  const { pageRows: pageRoles, pagination } = usePagedRows(visibleRoles, { resetKey: query });

  if (isLoading) {
    return <InlineLoading description="Loading roles…" />;
  }

  if (isError)
    return (
      <Stack gap={4}>
        <FormInlineAlert
          title="Roles unavailable"
          subtitle="The role catalog could not be loaded. Your client settings have not changed."
        />
        <Button kind="secondary" size="sm" onClick={() => void refetch()}>
          Retry roles
        </Button>
      </Stack>
    );
  if (adding)
    return (
      <div className="moh-panel-content">
        <div className="moh-panel-intro">
          <strong>Add a role to {clientId}</strong>
          <p>Define a role name and description. Assign it to users separately.</p>
        </div>
        <CreateClientRoleForm
          clientUuid={clientUuid}
          actionsActive={active}
          onCancel={() => setAdding(false)}
          onSuccess={() => setAdding(false)}
        />
      </div>
    );
  return (
    <Stack gap={5}>
      {/* -----------------------------
       * Create role
       * ----------------------------- */}
      <div className="moh-panel-intro">
        <strong>{clientId}</strong>
        <p>Manage the application's role catalog. Creating a role does not assign it to users.</p>
      </div>
      <Button kind="tertiary" size="sm" onClick={() => setAdding(true)}>
        Add a role
      </Button>

      {/* -----------------------------
       * Roles list
       * ----------------------------- */}
      <Tile>
        <Search
          id={`client-role-search-${clientUuid}`}
          labelText="Search client roles"
          placeholder="Search roles or descriptions"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          onClear={() => setSearch("")}
        />
        <p className="moh-panel-result-count" role="status">
          {visibleRoles.length} of {roles.length} roles
        </p>
        {visibleRoles.length === 0 ? (
          <div className="moh-panel-empty">
            <strong>{query ? "No matching roles" : "No client roles yet"}</strong>
            <p>
              {query
                ? "Try another name or description."
                : "Select Add a role to create the first role."}
            </p>
            {query && (
              <Button kind="ghost" size="sm" onClick={() => setSearch("")}>
                Clear search
              </Button>
            )}
          </div>
        ) : (
          <div
            className="moh-panel-table"
            role="region"
            aria-label="Scrollable client roles"
            tabIndex={0}
          >
            <DataTable
              rows={pageRoles.map((r) => ({
                id: r.id,
                name: r.name.replace(`${clientId}:`, ""),
                roleName: r.name,
                description: r.description ?? "—",
              }))}
              headers={headers}
            >
              {({ rows, headers, getHeaderProps, getRowProps }) => (
                <Table>
                  <TableHead>
                    <TableRow>
                      {headers
                        .filter((header) => header.key !== "roleName")
                        .map((header) => (
                          <TableHeader {...getHeaderProps({ header })}>{header.header}</TableHeader>
                        ))}
                    </TableRow>
                  </TableHead>

                  <TableBody>
                    {rows.map((row) => (
                      <TableRow {...getRowProps({ row })}>
                        {row.cells.map((cell) => {
                          if (cell.info.header === "roleName") {
                            return null;
                          }

                          if (cell.info.header === "actions") {
                            return (
                              <TableCell key={cell.id}>
                                <OverflowMenu size="sm">
                                  <OverflowMenuItem
                                    itemText="Delete"
                                    isDelete
                                    onClick={() => {
                                      const roleName = row.cells.find(
                                        (cell) => cell.info.header === "roleName",
                                      )?.value;
                                      if (typeof roleName === "string") {
                                        handleDeleteRequest(roleName);
                                      }
                                    }}
                                  />
                                </OverflowMenu>
                              </TableCell>
                            );
                          }

                          return <TableCell key={cell.id}>{cell.value}</TableCell>;
                        })}
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </DataTable>
            {pagination}
          </div>
        )}
      </Tile>
    </Stack>
  );
}
