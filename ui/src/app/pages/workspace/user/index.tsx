import { useCallback, useEffect, useState } from 'react';
import { Helmet } from '@/app/components/app-shell/helmet';
import { useCurrentCredential } from '@/hooks/use-credential';
import toast from 'react-hot-toast/headless';
import { useUserPageStore } from '@/stores/user';
import { SingleUser } from '@/app/pages/workspace/user/single-user';
import {
  Divider,
  IconOnlyButton,
  Pagination,
  Text,
} from '@/app/components/ui/primitives';
import { Renew, UserMultiple } from '@carbon/icons-react';
import {
  Table,
  TableHead,
  TableRow,
  TableHeader,
  TableBody,
  TableToolbar,
  TableToolbarContent,
  DataTable,
  DataTableSkeleton,
  TableCell,
} from '@/app/components/ui/primitives/carbon';
import { PageHeader } from '@/app/components/layout/page-header';
import { pageContentBoundaryClassName } from '@/app/components/layout/page-content';
import { TableSection } from '@/app/components/layout/sections/table-section';
import { EmptyState } from '@/app/components/ui/feedback';
import {
  UserQuerySearch,
  type OrganizationUserSearchFilter,
} from './user-query-search';
import { Access, ConsoleAccess } from '@/access';
import { InviteOrganizationUserAction, UserRowActions } from './user-actions';

const headers = [
  { key: 'id', header: 'ID' },
  { key: 'name', header: 'Name' },
  { key: 'email', header: 'Email' },
  { key: 'role', header: 'Organization Roles' },
  { key: 'createdDate', header: 'Date Created' },
  { key: 'status', header: 'Status' },
];

const skeletonHeaders = [...headers, { key: 'actions', header: 'Actions' }];

export function UserPage() {
  const [isFetching, setIsFetching] = useState(true);
  const [querySearchValue, setQuerySearchValue] = useState('');
  const [searchFilters, setSearchFilters] = useState<
    OrganizationUserSearchFilter[]
  >([]);
  const { organizationId, projectId, authId, token } = useCurrentCredential();
  const userActions = useUserPageStore();

  const onError = useCallback((err: string) => {
    setIsFetching(false);
    toast.error(err);
  }, []);

  const onSuccess = useCallback(() => {
    setIsFetching(false);
  }, []);

  const getUsers = useCallback(() => {
    setIsFetching(true);
    userActions.getAllUser(
      token,
      authId,
      organizationId,
      projectId,
      onError,
      onSuccess,
    );
  }, [
    authId,
    onError,
    onSuccess,
    organizationId,
    projectId,
    token,
    userActions.getAllUser,
  ]);

  useEffect(() => {
    getUsers();
  }, [getUsers, userActions.page, userActions.pageSize, userActions.criteria]);

  const tableRows = userActions.users.map(user => ({
    id: user.getId(),
    name: user.getName(),
    email: user.getEmail(),
    role: user
      .getOrganizationrolesList()
      .map(role => role.getName())
      .join(', '),
    createdDate: user.getCreateddate()?.toString() || '',
    status: user.getStatus?.() || '',
  }));
  const visibleTableRows = tableRows.filter(row =>
    searchFilters.every(filter => {
      const currentValue = String(row[filter.key] || '').toLowerCase();
      const expectedValue = filter.value.toLowerCase();
      return filter.logic === 'contains'
        ? currentValue.includes(expectedValue)
        : currentValue === expectedValue;
    }),
  );

  return (
    <main
      data-page-scroll
      className="min-h-0 flex-1 overflow-auto bg-surface text-foreground"
    >
      <div className="flex min-h-full flex-col">
        <Helmet title="User and Teams" />
        <PageHeader
          className="border-b-0"
          contentClassName={pageContentBoundaryClassName}
          title="Users"
          description="Manage organization access, roles, and project collaboration for your team."
          contextualActions={
            <Text variant="label-01" className="text-muted tabular-nums">
              {visibleTableRows.length} of {userActions.totalCount}
            </Text>
          }
          pageActions={
            <Access requirements={[ConsoleAccess.organization.members.invite]}>
              <InviteOrganizationUserAction
                variant="header"
                onCompleted={getUsers}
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
          {isFetching ? (
            <TableSection className="min-h-0 min-w-0 overflow-hidden bg-surface">
              <DataTableSkeleton
                headers={skeletonHeaders}
                columnCount={skeletonHeaders.length}
                rowCount={5}
                showHeader={false}
                showToolbar
                size="lg"
                className="w-full"
              />
            </TableSection>
          ) : (
            <TableSection className="min-h-0 min-w-0 bg-surface">
              <DataTable rows={visibleTableRows} headers={headers}>
                {({
                  rows,
                  headers: tableHeaders,
                  getHeaderProps,
                  getRowProps,
                  getTableProps,
                  getToolbarProps,
                }) => {
                  return (
                    <>
                      <TableToolbar
                        {...getToolbarProps()}
                        aria-label="User Toolbar"
                      >
                        <TableToolbarContent>
                          <UserQuerySearch
                            value={querySearchValue}
                            onChange={setQuerySearchValue}
                            onApply={filters => {
                              userActions.setPage(1);
                              setSearchFilters(filters);
                            }}
                          />
                          <IconOnlyButton
                            size="lg"
                            renderIcon={Renew}
                            iconDescription="Refresh"
                            kind="ghost"
                            onClick={getUsers}
                            tooltipPosition="bottom"
                          />
                        </TableToolbarContent>
                      </TableToolbar>

                      {visibleTableRows.length > 0 ? (
                        <>
                          <div
                            className="min-w-0 shrink-0 overflow-x-auto"
                            role="region"
                            aria-label="Users Table"
                          >
                            <Table
                              {...getTableProps()}
                              aria-label="Users"
                              tabIndex={0}
                              className="min-w-max"
                              overflowMenuOnHover={false}
                            >
                              <TableHead>
                                <TableRow>
                                  {tableHeaders.map(header => (
                                    <TableHeader
                                      {...getHeaderProps({ header })}
                                      key={header.key}
                                    >
                                      {header.header}
                                    </TableHeader>
                                  ))}
                                  <TableHeader
                                    className="z-[1] min-w-28 shadow-[-1px_0_0] shadow-border-subtle"
                                    style={{
                                      position: 'sticky',
                                      insetInlineEnd: 0,
                                    }}
                                  >
                                    Actions
                                  </TableHeader>
                                </TableRow>
                              </TableHead>
                              <TableBody>
                                {rows.map(tableRow => {
                                  const user = userActions.users.find(
                                    candidate =>
                                      candidate.getId() === tableRow.id,
                                  );
                                  if (!user) return null;

                                  return (
                                    <TableRow
                                      {...getRowProps({ row: tableRow })}
                                      key={tableRow.id}
                                      className="group"
                                    >
                                      <SingleUser user={user} />
                                      <TableCell className="sticky right-0 z-[1] min-w-28 bg-layer shadow-[-1px_0_0] shadow-border-subtle group-hover:bg-layer-hover">
                                        <UserRowActions
                                          user={user}
                                          onCompleted={getUsers}
                                        />
                                      </TableCell>
                                    </TableRow>
                                  );
                                })}
                              </TableBody>
                            </Table>
                          </div>
                          <nav
                            className="sticky bottom-0 z-10 mt-auto shrink-0 bg-surface"
                            aria-label="User Pagination"
                          >
                            <Pagination
                              totalItems={userActions.totalCount}
                              page={userActions.page}
                              pageSize={userActions.pageSize}
                              pageSizes={[10, 20, 50]}
                              onChange={({ page, pageSize }) => {
                                if (pageSize !== userActions.pageSize) {
                                  userActions.setPageSize(pageSize);
                                } else {
                                  userActions.setPage(page);
                                }
                              }}
                            />
                          </nav>
                        </>
                      ) : (
                        <div className="flex flex-1 items-center justify-center">
                          {searchFilters.length > 0 ? (
                            <EmptyState
                              icon={UserMultiple}
                              title="No users found"
                              subtitle="No users match your current filters."
                            />
                          ) : (
                            <Access
                              requirements={[
                                ConsoleAccess.organization.members.invite,
                              ]}
                              fallback={
                                <EmptyState
                                  icon={UserMultiple}
                                  title="No organization users"
                                  subtitle="No users are available in this organization."
                                />
                              }
                            >
                              <InviteOrganizationUserAction
                                variant="empty"
                                onCompleted={getUsers}
                              />
                            </Access>
                          )}
                        </div>
                      )}
                    </>
                  );
                }}
              </DataTable>
            </TableSection>
          )}
        </div>
      </div>
    </main>
  );
}
