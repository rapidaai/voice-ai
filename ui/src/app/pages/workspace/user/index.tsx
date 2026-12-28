import { useCallback, useEffect, useState } from 'react';
import { Helmet } from '@/app/components/app-shell/helmet';
import { useCurrentCredential } from '@/hooks/use-credential';
import toast from 'react-hot-toast/headless';
import { useUserPageStore } from '@/stores/user';
import { SingleUser } from '@/app/pages/workspace/user/single-user';
import { Pagination, Text } from '@/app/components/ui/primitives';
import { Renew, UserMultiple } from '@carbon/icons-react';
import {
  Table,
  TableHead,
  TableRow,
  TableHeader,
  TableBody,
  TableToolbar,
  TableBatchActions,
  TableToolbarContent,
  Button,
  DataTable,
  DataTableSkeleton,
  TableSelectRow,
} from '@/app/components/ui/primitives/carbon';
import {
  PageHeader,
  PageHeaderStickyToolbar,
} from '@/app/components/layout/page-header';
import { TableSection } from '@/app/components/layout/sections/table-section';
import { EmptyState } from '@/app/components/ui/feedback';
import {
  UserQuerySearch,
  type OrganizationUserSearchFilter,
} from './user-query-search';
import { Access, ConsoleAccess } from '@/access';
import {
  InviteOrganizationUserAction,
  InviteProjectUserAction,
  ManageOrganizationUserRolesAction,
  RemoveOrganizationUserAction,
} from './user-actions';

const headers = [
  { key: 'id', header: 'ID' },
  { key: 'name', header: 'Name' },
  { key: 'email', header: 'Email' },
  { key: 'role', header: 'Organization Roles' },
  { key: 'createdDate', header: 'Date Created' },
  { key: 'status', header: 'Status' },
];

const skeletonHeaders = [{ key: 'select', header: '' }, ...headers];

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
    <div
      data-page-scroll
      className="flex min-h-0 flex-1 flex-col overflow-y-auto overflow-x-hidden bg-surface"
    >
      <Helmet title="User and Teams" />
      <PageHeader
        eyebrow={
          <Text variant="label-01" className="text-primary">
            Organization
          </Text>
        }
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
      {isFetching ? (
        <TableSection className="min-h-0 overflow-hidden bg-surface">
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
        <TableSection className="min-h-0 bg-surface">
          <DataTable rows={visibleTableRows} headers={headers} radio>
            {({
              rows,
              headers: tableHeaders,
              selectedRows,
              getBatchActionProps,
              getHeaderProps,
              getRowProps,
              getSelectionProps,
              getTableProps,
              getToolbarProps,
            }) => {
              const batchActionProps = getBatchActionProps();
              const selectedUser = selectedRows[0]
                ? userActions.users.find(
                    user => user.getId() === selectedRows[0].id,
                  )
                : undefined;
              const selectedUserIsOwner = selectedUser
                ?.getOrganizationrolesList()
                .some(role => role.getRoledefinitionid() === '101');
              return (
                <>
                  <PageHeaderStickyToolbar>
                    <TableToolbar {...getToolbarProps()}>
                      {selectedUser && (
                        <TableBatchActions
                          {...batchActionProps}
                          shouldShowBatchActions
                        >
                          <Access
                            requirements={[
                              ConsoleAccess.organization.access.manage,
                            ]}
                          >
                            <InviteProjectUserAction
                              user={selectedUser}
                              onActionStart={batchActionProps.onCancel}
                              onCompleted={getUsers}
                            />
                          </Access>
                          {!selectedUserIsOwner && (
                            <Access
                              requirements={[
                                ConsoleAccess.organization.access.manage,
                              ]}
                            >
                              <ManageOrganizationUserRolesAction
                                user={selectedUser}
                                onActionStart={batchActionProps.onCancel}
                                onCompleted={getUsers}
                              />
                            </Access>
                          )}
                          {!selectedUserIsOwner && (
                            <Access
                              requirements={[
                                ConsoleAccess.organization.members.remove,
                              ]}
                            >
                              <RemoveOrganizationUserAction
                                user={selectedUser}
                                onActionStart={batchActionProps.onCancel}
                                onCompleted={getUsers}
                              />
                            </Access>
                          )}
                        </TableBatchActions>
                      )}
                      <TableToolbarContent>
                        <UserQuerySearch
                          value={querySearchValue}
                          onChange={setQuerySearchValue}
                          onApply={filters => {
                            userActions.setPage(1);
                            setSearchFilters(filters);
                          }}
                        />
                        <Button
                          hasIconOnly
                          renderIcon={Renew}
                          iconDescription="Refresh"
                          kind="ghost"
                          onClick={getUsers}
                          tooltipPosition="bottom"
                        />
                      </TableToolbarContent>
                    </TableToolbar>
                  </PageHeaderStickyToolbar>

                  {visibleTableRows.length > 0 ? (
                    <>
                      <div className="shrink-0 overflow-x-auto">
                        <Table {...getTableProps()} className="min-w-max">
                          <TableHead>
                            <TableRow>
                              <TableHeader className="!w-12" />
                              {tableHeaders.map(header => (
                                <TableHeader
                                  {...getHeaderProps({ header })}
                                  key={header.key}
                                >
                                  {header.header}
                                </TableHeader>
                              ))}
                            </TableRow>
                          </TableHead>
                          <TableBody>
                            {rows.map(tableRow => {
                              const user = userActions.users.find(
                                candidate => candidate.getId() === tableRow.id,
                              );
                              if (!user) return null;

                              return (
                                <TableRow
                                  {...getRowProps({ row: tableRow })}
                                  key={tableRow.id}
                                >
                                  <TableSelectRow
                                    {...getSelectionProps({ row: tableRow })}
                                  />
                                  <SingleUser user={user} />
                                </TableRow>
                              );
                            })}
                          </TableBody>
                        </Table>
                      </div>
                      <Pagination
                        sticky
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
  );
}
