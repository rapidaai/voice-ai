import { useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import {
  RoleDefinition,
  RoleDefinitionType,
  RoleScope,
  RoleSubject,
  ServiceError,
} from '@rapidaai/react';
import { ApiKey, Renew, Security, User, View } from '@carbon/icons-react';
import { Tag } from '@/app/components/ui/primitives/tag';
import {
  DataTable,
  DataTableSkeleton,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  TableToolbar,
  TableToolbarContent,
} from '@/app/components/ui/primitives/carbon';
import { Helmet } from '@/app/components/app-shell/helmet';
import { PageHeader } from '@/app/components/layout/page-header';
import { pageContentBoundaryClassName } from '@/app/components/layout/page-content';
import { TableSection } from '@/app/components/layout/sections/table-section';
import { EmptyState } from '@/app/components/ui/feedback';
import {
  Divider,
  IconOnlyButton,
  Pagination,
  Text,
  typographyClassNames,
} from '@/app/components/ui/primitives';
import { listAccessRoles } from '@/clients';
import { useCredential } from '@/hooks/use-credential';
import { toHumanReadableDateTime } from '@/utils/date';
import { RoleDetailsSidePanel } from './role-details-side-panel';
import { RoleQuerySearch, type RoleSearchCriteria } from './role-query-search';
import { Access, ConsoleAccess } from '@/access';
import {
  CreateRoleAction,
  DeleteRoleAction,
  EditRoleAction,
} from './role-actions';

const headers = [
  { key: 'name', header: 'Name' },
  { key: 'scope', header: 'Scope' },
  { key: 'subject', header: 'Subject' },
  { key: 'type', header: 'Type' },
  { key: 'actions', header: 'Actions' },
  { key: 'created', header: 'Created' },
  { key: 'updated', header: 'Updated' },
];

const roleColumnClassName: Record<string, string> = {
  name: 'min-w-56 whitespace-nowrap',
  scope: 'min-w-36 whitespace-nowrap',
  subject: 'min-w-40 whitespace-nowrap',
  type: 'min-w-28 whitespace-nowrap',
  actions: 'w-36 min-w-36 whitespace-nowrap',
  created: 'min-w-36 whitespace-nowrap',
  updated: 'min-w-36 whitespace-nowrap',
};

type RoleLocationState = {
  createdRoleDefinitionId?: string;
};

export function RoleCatalogPage() {
  const location = useLocation();
  const navigate = useNavigate();
  const [userId, token, , organizationId] = useCredential();
  const [roles, setRoles] = useState<RoleDefinition[]>([]);
  const [querySearchValue, setQuerySearchValue] = useState('');
  const [criteria, setCriteria] = useState<RoleSearchCriteria[]>([]);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(25);
  const [totalItems, setTotalItems] = useState(0);
  const [isLoading, setIsLoading] = useState(true);
  const [hasCompletedInitialLoad, setHasCompletedInitialLoad] = useState(false);
  const [error, setError] = useState('');
  const [refresh, setRefresh] = useState(0);
  const [selectedRoleDefinitionId, setSelectedRoleDefinitionId] = useState<
    string | null
  >(null);
  const requestSequence = useRef(0);
  const launcherButtonRef = useRef<HTMLButtonElement | null>(null);
  const createdRoleDefinitionId = (location.state as RoleLocationState | null)
    ?.createdRoleDefinitionId;

  useEffect(() => {
    if (!createdRoleDefinitionId) return;

    launcherButtonRef.current = null;
    setSelectedRoleDefinitionId(createdRoleDefinitionId);
    setRefresh(value => value + 1);
    navigate('/organization/roles', { replace: true, state: null });
  }, [createdRoleDefinitionId, navigate]);

  useEffect(() => {
    const requestId = ++requestSequence.current;
    setIsLoading(true);
    setError('');
    listAccessRoles({
      page,
      pageSize,
      criteria,
      auth: { organizationId, token, userId },
    })
      .then(response => {
        if (requestId !== requestSequence.current) return;
        setIsLoading(false);
        setHasCompletedInitialLoad(true);
        if (!response.getSuccess()) {
          setError(
            response.getError()?.getHumanmessage() || 'Unable to load roles.',
          );
          return;
        }
        setRoles(response.getRolesList());
        setTotalItems(response.getPaginated()?.getTotalitem() || 0);
      })
      .catch((requestError: ServiceError) => {
        if (requestId !== requestSequence.current) return;
        setIsLoading(false);
        setHasCompletedInitialLoad(true);
        setError(
          requestError.code === 7
            ? 'You do not have permission to manage roles.'
            : requestError.message || 'Unable to load roles.',
        );
      });
    return () => {
      requestSequence.current += 1;
    };
  }, [criteria, page, pageSize, refresh, token, userId]);

  const rows = roles.map(role => ({
    id: role.getId(),
    name: role.getName(),
    scope:
      role.getScope() === RoleScope.ROLE_SCOPE_ORGANIZATION
        ? 'Organization'
        : 'Project',
    subject:
      role.getSubject() === RoleSubject.ROLE_SUBJECT_PROJECT_TOKEN
        ? 'Project token'
        : 'User',
    type:
      role.getDefinitiontype() ===
      RoleDefinitionType.ROLE_DEFINITION_TYPE_BUILT_IN
        ? 'Built-in'
        : 'Custom',
    actions: '',
    created: role.getCreateddate()
      ? toHumanReadableDateTime(role.getCreateddate()!)
      : '-',
    updated: role.getUpdateddate()
      ? toHumanReadableDateTime(role.getUpdateddate()!)
      : '-',
  }));

  const toolbar = (
    <TableToolbar aria-label="Role Toolbar">
      <TableToolbarContent>
        <RoleQuerySearch
          value={querySearchValue}
          onChange={setQuerySearchValue}
          onApply={filters => {
            setPage(1);
            setCriteria(filters);
          }}
        />
        <IconOnlyButton
          size="md"
          renderIcon={Renew}
          iconDescription="Refresh roles"
          kind="ghost"
          tooltipPosition="bottom"
          onClick={() => setRefresh(value => value + 1)}
        />
      </TableToolbarContent>
    </TableToolbar>
  );

  return (
    <main
      data-page-scroll
      className="min-h-0 flex-1 overflow-auto bg-surface text-foreground"
    >
      <div className="flex min-h-full flex-col">
        <Helmet title="Roles & Permissions" />
        <PageHeader
          className="border-b-0"
          contentClassName={pageContentBoundaryClassName}
          title="Roles & Permissions"
          description="Define reusable roles from the permissions available in your organization and projects."
          contextualActions={
            <Text variant="label-01" className="text-muted tabular-nums">
              {roles.length} of {totalItems}
            </Text>
          }
          pageActions={
            <Access requirements={[ConsoleAccess.organization.roles.create]}>
              <CreateRoleAction
                createdRoleDefinitionId={createdRoleDefinitionId}
                variant="header"
              />
            </Access>
          }
        />
        <div className={`${pageContentBoundaryClassName} px-4 md:px-8`}>
          <Divider />
        </div>
        <div
          className={`${pageContentBoundaryClassName} flex min-w-0 flex-1 flex-col px-4 pt-4 md:px-8 md:pt-8`}
        >
          {isLoading && !hasCompletedInitialLoad ? (
            <TableSection className="min-h-0 min-w-0 overflow-hidden bg-surface">
              <DataTableSkeleton
                headers={headers}
                columnCount={headers.length}
                rowCount={5}
                showHeader={false}
                showToolbar
                size="lg"
                className="w-full"
              />
            </TableSection>
          ) : (
            <TableSection className="min-h-0 min-w-0 bg-surface">
              {toolbar}
              {error ? (
                <EmptyState
                  icon={Security}
                  title={error}
                  action="Try again"
                  actionIcon={Renew}
                  onAction={() => setRefresh(value => value + 1)}
                />
              ) : rows.length === 0 ? (
                <Access
                  requirements={[ConsoleAccess.organization.roles.create]}
                  fallback={
                    <EmptyState
                      icon={Security}
                      title="No roles found"
                      subtitle="Change the filters to find an available role."
                    />
                  }
                >
                  <CreateRoleAction
                    createdRoleDefinitionId={createdRoleDefinitionId}
                    variant="empty"
                  />
                </Access>
              ) : (
                <>
                  <div
                    className="min-w-0 shrink-0 overflow-x-auto"
                    role="region"
                    aria-label="Roles Table"
                    tabIndex={0}
                  >
                    <div className="min-w-max">
                      <DataTable rows={rows} headers={headers}>
                        {({
                          rows: tableRows,
                          headers: tableHeaders,
                          getTableProps,
                          getHeaderProps,
                          getRowProps,
                        }) => (
                          <Table {...getTableProps()} className="min-w-max">
                            <TableHead>
                              <TableRow>
                                {tableHeaders.map(header => (
                                  <TableHeader
                                    {...getHeaderProps({ header })}
                                    key={header.key}
                                    className={roleColumnClassName[header.key]}
                                  >
                                    {header.header}
                                  </TableHeader>
                                ))}
                              </TableRow>
                            </TableHead>
                            <TableBody>
                              {tableRows.map(row => {
                                const currentRole = roles.find(
                                  role => role.getId() === row.id,
                                );
                                if (!currentRole) return null;
                                const isCustomRole =
                                  currentRole.getDefinitiontype() ===
                                  RoleDefinitionType.ROLE_DEFINITION_TYPE_CUSTOM;

                                return (
                                  <TableRow
                                    {...getRowProps({ row })}
                                    key={row.id}
                                  >
                                    {row.cells.map(cell => (
                                      <TableCell
                                        key={cell.id}
                                        className={
                                          cell.info.header === 'created' ||
                                          cell.info.header === 'updated'
                                            ? `min-w-36 whitespace-nowrap ${typographyClassNames['body-compact-01']}`
                                            : typographyClassNames[
                                                'body-compact-01'
                                              ]
                                        }
                                      >
                                        {cell.info.header === 'actions' ? (
                                          <div className="app-button-group flex items-center gap-0">
                                            <IconOnlyButton
                                              size="md"
                                              kind="ghost"
                                              renderIcon={View}
                                              iconDescription={`View ${currentRole.getName()}`}
                                              tooltipPosition="bottom"
                                              onClick={event => {
                                                launcherButtonRef.current =
                                                  event.currentTarget;
                                                setSelectedRoleDefinitionId(
                                                  currentRole.getId(),
                                                );
                                              }}
                                            />
                                            <Access
                                              requirements={[
                                                ConsoleAccess.organization.roles
                                                  .update,
                                              ]}
                                            >
                                              <EditRoleAction
                                                disabled={!isCustomRole}
                                                role={currentRole}
                                                onCompleted={() =>
                                                  setRefresh(value => value + 1)
                                                }
                                              />
                                            </Access>
                                            <Access
                                              requirements={[
                                                ConsoleAccess.organization.roles
                                                  .archive,
                                              ]}
                                            >
                                              <DeleteRoleAction
                                                disabled={!isCustomRole}
                                                role={currentRole}
                                                onCompleted={() =>
                                                  setRefresh(value => value + 1)
                                                }
                                              />
                                            </Access>
                                          </div>
                                        ) : cell.info.header === 'subject' ? (
                                          <Tag
                                            type="gray"
                                            renderIcon={
                                              cell.value === 'Project token'
                                                ? ApiKey
                                                : User
                                            }
                                          >
                                            {cell.value}
                                          </Tag>
                                        ) : cell.info.header === 'type' ? (
                                          <Tag
                                            type={
                                              cell.value === 'Built-in'
                                                ? 'cool-gray'
                                                : 'purple'
                                            }
                                          >
                                            {cell.value}
                                          </Tag>
                                        ) : (
                                          cell.value
                                        )}
                                      </TableCell>
                                    ))}
                                  </TableRow>
                                );
                              })}
                            </TableBody>
                          </Table>
                        )}
                      </DataTable>
                    </div>
                  </div>
                  <nav
                    className="sticky bottom-0 z-10 mt-auto shrink-0 bg-surface"
                    aria-label="Role Pagination"
                  >
                    <Pagination
                      page={page}
                      pageSize={pageSize}
                      pageSizes={[10, 25, 50, 100]}
                      totalItems={totalItems}
                      onChange={value => {
                        setPage(value.page);
                        setPageSize(value.pageSize);
                      }}
                    />
                  </nav>
                </>
              )}
            </TableSection>
          )}
        </div>
      </div>

      <RoleDetailsSidePanel
        open={Boolean(selectedRoleDefinitionId)}
        roleDefinitionId={selectedRoleDefinitionId}
        launcherButtonRef={launcherButtonRef}
        onClose={() => setSelectedRoleDefinitionId(null)}
      />
    </main>
  );
}
