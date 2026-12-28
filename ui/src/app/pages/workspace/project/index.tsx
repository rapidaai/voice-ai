import { useCallback, useContext, useEffect, useState } from 'react';
import { Helmet } from '@/app/components/app-shell/helmet';
import { GetAllProjectResponse, Project, ServiceError } from '@rapidaai/react';
import { useCredential } from '@/hooks/use-credential';
import toast from 'react-hot-toast/headless';
import {
  Divider,
  IconOnlyButton,
  Pagination,
  Text,
} from '@/app/components/ui/primitives';
import { Folders, Renew } from '@carbon/icons-react';
import { Tag } from '@/app/components/ui/primitives/tag';
import {
  DataTable,
  DataTableSkeleton,
  Table,
  TableHead,
  TableRow,
  TableHeader,
  TableBody,
  TableCell,
  TableToolbar,
  TableToolbarContent,
} from '@/app/components/ui/primitives/carbon';
import { ProjectUserGroupAvatar } from '@/app/components/domain/avatar/project-user-group-avatar';
import { toHumanReadableDate } from '@/utils/date';
import { PageHeader } from '@/app/components/layout/page-header';
import { pageContentBoundaryClassName } from '@/app/components/layout/page-content';
import { TableSection } from '@/app/components/layout/sections/table-section';
import { AuthContext } from '@/context/auth-context';
import { CarbonIconIndicator } from '@/app/components/ui/feedback';
import { listWorkspaceProjects } from '@/clients';
import { EmptyState } from '@/app/components/ui/feedback';
import {
  ProjectQuerySearch,
  type OrganizationProjectSearchFilter,
} from './project-query-search';
import { Access, ConsoleAccess } from '@/access';
import {
  ArchiveProjectAction,
  CreateProjectAction,
  UpdateProjectAction,
} from './project-actions';

const headers = [
  { key: 'name', header: 'Name' },
  { key: 'createdDate', header: 'Date Created' },
  { key: 'role', header: 'Your Role' },
  { key: 'collaborators', header: 'Collaborators' },
  { key: 'status', header: 'Status' },
];

const skeletonHeaders = [...headers, { key: 'actions', header: 'Actions' }];

export function ProjectPage() {
  const [userId, token, , organizationId] = useCredential();
  const [projects, setProjects] = useState<Project[]>([]);
  const [isFetching, setIsFetching] = useState(true);
  const [page, setPage] = useState<number>(1);
  const [pageSize, setPageSize] = useState(10);
  const [totalCount, setTotalCount] = useState(0);
  const [criteria] = useState<{ key: string; value: string }[]>([]);
  const [querySearchValue, setQuerySearchValue] = useState('');
  const [searchFilters, setSearchFilters] = useState<
    OrganizationProjectSearchFilter[]
  >([]);
  const { getProjects } = useContext(AuthContext);
  const authenticatedProjects = getProjects?.();

  const afterGettingProject = useCallback(
    (err: ServiceError | null, alpr: GetAllProjectResponse | null) => {
      setIsFetching(false);
      if (err) {
        toast.error('Unable to process your request. please try again later.');
        return;
      }
      if (alpr?.getSuccess()) {
        setProjects(alpr.getDataList());
        let paginated = alpr.getPaginated();
        if (paginated) {
          setTotalCount(paginated.getTotalitem());
        }
        return;
      }
      toast.error(
        alpr?.getError()?.getHumanmessage() ||
          'Unable to process your request. please try again later.',
      );
    },
    [],
  );

  const getAllProject = useCallback(
    (
      page: number,
      pageSize: number,
      criteria: { key: string; value: string }[],
    ) => {
      setIsFetching(true);
      return listWorkspaceProjects({
        page,
        pageSize,
        criteria,
        auth: { organizationId, token, userId },
        callback: afterGettingProject,
      });
    },
    [afterGettingProject, token, userId],
  );

  useEffect(() => {
    getAllProject(page, pageSize, criteria);
  }, [getAllProject, page, pageSize, criteria]);

  const tableRows = projects.map(project => ({
    id: project.getId(),
    name: project.getName(),
    createdDate: project.getCreateddate()
      ? toHumanReadableDate(project.getCreateddate()!)
      : '',
    role:
      authenticatedProjects
        ?.find(
          authenticatedProject => authenticatedProject.id === project.getId(),
        )
        ?.rolesList.map(role => role.name)
        .join(', ') || '',
    collaborators: project
      .getMembersList()
      .map(member => member.getName())
      .join(', '),
    status: project.getStatus?.() || '',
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
        <Helmet title="Projects" />
        <PageHeader
          className="border-b-0"
          contentClassName={pageContentBoundaryClassName}
          title="Projects"
          description="Organize assistants, endpoints, credentials, and collaborators across your workspace."
          contextualActions={
            <Text variant="label-01" className="text-muted tabular-nums">
              {visibleTableRows.length} of {totalCount}
            </Text>
          }
          pageActions={
            <Access requirements={[ConsoleAccess.organization.projects.create]}>
              <CreateProjectAction
                variant="header"
                onCreated={() => getAllProject(page, pageSize, criteria)}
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
                        aria-label="Project Toolbar"
                      >
                        <TableToolbarContent>
                          <ProjectQuerySearch
                            value={querySearchValue}
                            onChange={setQuerySearchValue}
                            onApply={filters => {
                              setPage(1);
                              setSearchFilters(filters);
                            }}
                          />
                          <IconOnlyButton
                            size="lg"
                            renderIcon={Renew}
                            iconDescription="Refresh"
                            kind="ghost"
                            onClick={() =>
                              getAllProject(page, pageSize, criteria)
                            }
                            tooltipPosition="bottom"
                          />
                        </TableToolbarContent>
                      </TableToolbar>

                      {visibleTableRows.length > 0 ? (
                        <>
                          <div
                            className="min-w-0 shrink-0 overflow-x-auto"
                            role="region"
                            aria-label="Projects Table"
                          >
                            <Table
                              {...getTableProps()}
                              aria-label="Projects"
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
                                  const project = projects.find(
                                    candidate =>
                                      candidate.getId() === tableRow.id,
                                  );
                                  if (!project) return null;
                                  const assignedRoles =
                                    authenticatedProjects?.find(
                                      authenticatedProject =>
                                        authenticatedProject.id ===
                                        project.getId(),
                                    )?.rolesList || [];

                                  return (
                                    <TableRow
                                      {...getRowProps({ row: tableRow })}
                                      key={tableRow.id}
                                      className="group"
                                    >
                                      <TableCell>{project.getName()}</TableCell>
                                      <TableCell>
                                        {project.getCreateddate() &&
                                          toHumanReadableDate(
                                            project.getCreateddate()!,
                                          )}
                                      </TableCell>
                                      <TableCell>
                                        <div className="flex flex-wrap gap-1">
                                          {assignedRoles.length > 0
                                            ? assignedRoles.map(role => (
                                                <Tag key={role.id} type="gray">
                                                  {role.name}
                                                </Tag>
                                              ))
                                            : '-'}
                                        </div>
                                      </TableCell>
                                      <TableCell>
                                        <ProjectUserGroupAvatar
                                          members={project
                                            .getMembersList()
                                            .map(member => ({
                                              name: member.getName(),
                                            }))}
                                          size="sm"
                                        />
                                      </TableCell>
                                      <TableCell>
                                        <CarbonIconIndicator
                                          state={project.getStatus?.()}
                                        />
                                      </TableCell>
                                      <TableCell className="sticky right-0 z-[1] min-w-28 bg-layer shadow-[-1px_0_0] shadow-border-subtle group-hover:bg-layer-hover">
                                        <div className="flex items-center justify-end">
                                          <Access
                                            requirements={[
                                              ConsoleAccess.project.update,
                                            ]}
                                            projectId={project.getId()}
                                          >
                                            <UpdateProjectAction
                                              project={project}
                                              onCompleted={() =>
                                                getAllProject(
                                                  page,
                                                  pageSize,
                                                  criteria,
                                                )
                                              }
                                            />
                                          </Access>
                                          <Access
                                            requirements={[
                                              ConsoleAccess.project.archive,
                                            ]}
                                            projectId={project.getId()}
                                          >
                                            <ArchiveProjectAction
                                              project={project}
                                              onCompleted={() =>
                                                setProjects(current =>
                                                  current.filter(
                                                    item =>
                                                      item.getId() !==
                                                      project.getId(),
                                                  ),
                                                )
                                              }
                                            />
                                          </Access>
                                        </div>
                                      </TableCell>
                                    </TableRow>
                                  );
                                })}
                              </TableBody>
                            </Table>
                          </div>
                          <nav
                            className="sticky bottom-0 z-10 mt-auto shrink-0 bg-surface"
                            aria-label="Project Pagination"
                          >
                            <Pagination
                              totalItems={totalCount}
                              page={page}
                              pageSize={pageSize}
                              pageSizes={[10, 20, 50]}
                              onChange={({
                                page: newPage,
                                pageSize: newSize,
                              }) => {
                                setPage(newPage);
                                setPageSize(newSize);
                              }}
                            />
                          </nav>
                        </>
                      ) : (
                        <div className="flex flex-1 items-center justify-center">
                          {searchFilters.length > 0 ? (
                            <EmptyState
                              icon={Folders}
                              title="No projects found"
                              subtitle="No projects match your current filters."
                            />
                          ) : (
                            <Access
                              requirements={[
                                ConsoleAccess.organization.projects.create,
                              ]}
                              fallback={
                                <EmptyState
                                  icon={Folders}
                                  title="No projects"
                                  subtitle="No projects are available in this organization."
                                />
                              }
                            >
                              <CreateProjectAction
                                variant="empty"
                                onCreated={() =>
                                  getAllProject(page, pageSize, criteria)
                                }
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
