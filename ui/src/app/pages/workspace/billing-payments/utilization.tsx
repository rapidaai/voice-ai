import { Fragment, useEffect, useId, useState } from 'react';
import { ConsoleAccess, useAccess } from '@/access';
import {
  getOrganizationUsageSummary,
  type UsageSummaryParams,
  type UsageTotal,
} from '@/clients/product-usage.client';
import { useCurrentCredential } from '@/hooks/use-credential';
import { Pagination } from '@/app/components/ui/primitives';
import {
  Table,
  TableBody,
  TableCell,
  TableExpandHeader,
  TableExpandRow,
  TableExpandedRow,
  TableHead,
  TableHeader,
  TableRow,
  TableToolbar,
  TableToolbarContent,
  TableToolbarSearch,
} from '@/app/components/ui/primitives/carbon';
import {
  ActionNotification,
  EmptyState,
  Notification,
  PageLoading,
} from '@/app/components/ui/feedback';
import { DateFilter } from '@/app/components/ui/composites';
import { ScrollableTableSection } from '@/app/components/layout/sections/table-section';
import { formatUsageTotal, usageTypeLabels } from './billing';

export type UtilizationProject = { id: string; name: string };

function ProjectUsageRows({
  projectId,
  projectName,
  fromDate,
  toDate,
  auth,
}: Pick<UsageSummaryParams, 'projectId' | 'fromDate' | 'toDate' | 'auth'> & {
  projectName: string;
}) {
  const [retry, setRetry] = useState(0);
  const [result, setResult] = useState<{
    key: string;
    rows: UsageTotal[];
    error?: string;
  }>();
  const { organizationId, token, userId } = auth;
  const requestKey = JSON.stringify([
    organizationId,
    token,
    userId,
    projectId,
    fromDate,
    toDate,
    retry,
  ]);
  const currentResult = result?.key === requestKey ? result : undefined;

  useEffect(() => {
    let active = true;
    getOrganizationUsageSummary({
      projectId,
      fromDate,
      toDate,
      auth: { organizationId, token, userId },
    })
      .then(response => {
        if (!active) return;
        if (!response.getSuccess()) {
          setResult({
            key: requestKey,
            rows: [],
            error:
              response.getError()?.getHumanmessage() ||
              'Unable to load project usage.',
          });
          return;
        }
        const rows = response.toObject().dataList;
        setResult({
          key: requestKey,
          rows,
        });
      })
      .catch(() => {
        if (active)
          setResult({
            key: requestKey,
            rows: [],
            error: 'Unable to load project usage. Please try again.',
          });
      });
    return () => {
      active = false;
    };
  }, [organizationId, token, userId, projectId, fromDate, toDate, requestKey]);

  if (!currentResult) return <PageLoading />;
  if (currentResult.error)
    return (
      <ActionNotification
        kind="error"
        title="Unable to Load Usage"
        subtitle={currentResult.error}
        actionButtonLabel="Retry"
        onActionButtonClick={() => setRetry(value => value + 1)}
        inline
      />
    );
  return (
    <>
      <Table aria-label={projectName + ' service usage'} size="md">
        <TableHead>
          <TableRow>
            <TableHeader>Usage Type</TableHeader>
            <TableHeader>Total Usage</TableHeader>
            <TableHeader>Unit</TableHeader>
            <TableHeader>Events</TableHeader>
          </TableRow>
        </TableHead>
        <TableBody>
          {currentResult.rows.map(usage => {
            const quantity = formatUsageTotal(usage);
            return (
              <TableRow
                key={JSON.stringify([
                  usage.projectid,
                  usage.usagetype,
                  usage.unit,
                ])}
              >
                <TableCell>
                  {usageTypeLabels[usage.usagetype] || usage.usagetype}
                </TableCell>
                <TableCell className="tabular-nums">{quantity.value}</TableCell>
                <TableCell>{quantity.unit}</TableCell>
                <TableCell className="tabular-nums">
                  {usage.eventcount.toLocaleString()}
                </TableCell>
              </TableRow>
            );
          })}
          {!currentResult.rows.length && (
            <TableRow>
              <TableCell colSpan={4}>
                No usage recorded for this project in the selected period.
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </>
  );
}

export function Utilization({
  projects,
  period,
}: {
  projects: readonly UtilizationProject[];
  period: number;
}) {
  const { authId, token, organizationId } = useCurrentCredential();
  const canRead =
    useAccess([ConsoleAccess.organization.billing.read]) === 'allowed';
  return (
    <ProjectUsageList
      key={JSON.stringify([authId, token, organizationId, period])}
      projects={projects}
      period={period}
      auth={{ userId: authId, token, organizationId }}
      canRead={canRead}
    />
  );
}

function ProjectUsageList({
  projects,
  period,
  auth,
  canRead,
}: {
  projects: readonly UtilizationProject[];
  period: number;
  auth: UsageSummaryParams['auth'];
  canRead: boolean;
}) {
  const id = useId();
  const [search, setSearch] = useState('');
  const [expandedProjectId, setExpandedProjectId] = useState<string | null>(
    null,
  );
  const [projectPage, setProjectPage] = useState(1);
  const [projectPageSize, setProjectPageSize] = useState(10);
  const [today] = useState(() => new Date());
  const [range, setRange] = useState<{ from: string; to: string }>();
  const [filterError, setFilterError] = useState('');
  const fromDate =
    range?.from ??
    new Date(
      Date.UTC(today.getUTCFullYear(), today.getUTCMonth() - period, 1),
    ).toISOString();
  const toDate =
    range?.to ??
    new Date(
      Date.UTC(today.getUTCFullYear(), today.getUTCMonth() - period + 1, 1),
    ).toISOString();
  const tableProjects = projects.filter(project =>
    project.name.toLowerCase().includes(search.trim().toLowerCase()),
  );
  const currentProjectPage = Math.min(
    projectPage,
    Math.max(1, Math.ceil(tableProjects.length / projectPageSize)),
  );
  const visibleProjects = tableProjects.slice(
    (currentProjectPage - 1) * projectPageSize,
    currentProjectPage * projectPageSize,
  );

  if (!canRead)
    return (
      <EmptyState
        title="Usage Access Required"
        subtitle="You do not have permission to view organization usage."
      />
    );
  return (
    <div className="flex w-full min-w-0 flex-1 flex-col">
      <TableToolbar aria-label="Project Usage Toolbar">
        <TableToolbarContent>
          <TableToolbarSearch
            id={id + '-search'}
            persistent
            labelText="Search Projects"
            placeholder="Search Projects"
            value={search}
            onChange={event => {
              setSearch(event ? event.target.value : '');
              setProjectPage(1);
              setExpandedProjectId(null);
            }}
          />
          <DateFilter
            onApply={(from, to) => {
              const start = new Date(
                Date.UTC(from.getFullYear(), from.getMonth(), from.getDate()),
              );
              const end = new Date(
                Date.UTC(to.getFullYear(), to.getMonth(), to.getDate() + 1),
              );
              if (
                !Number.isFinite(start.getTime()) ||
                !Number.isFinite(end.getTime()) ||
                start >= end ||
                end.getTime() - start.getTime() > 366 * 24 * 60 * 60 * 1000
              ) {
                setFilterError('Choose a date range of up to 366 days.');
                return;
              }
              setRange({
                from: start.toISOString(),
                to: end.toISOString(),
              });
              setFilterError('');
            }}
            onReset={() => {
              setRange(undefined);
              setFilterError('');
            }}
          />
        </TableToolbarContent>
      </TableToolbar>
      {filterError && (
        <Notification
          kind="error"
          title="Invalid Date Range"
          subtitle={filterError}
        />
      )}
      {tableProjects.length ? (
        <ScrollableTableSection>
          <Table aria-label="Project Usage" size="lg">
            <TableHead>
              <TableRow>
                <TableExpandHeader id={id + '-expand'}>
                  <span className="sr-only">Project Usage Details</span>
                </TableExpandHeader>
                <TableHeader>Project</TableHeader>
              </TableRow>
            </TableHead>
            <TableBody>
              {visibleProjects.map(project => {
                const expanded = expandedProjectId === project.id;
                return (
                  <Fragment key={project.id}>
                    <TableExpandRow
                      aria-label={
                        (expanded ? 'Collapse ' : 'Expand ') +
                        project.name +
                        ' usage'
                      }
                      aria-controls={
                        expanded ? id + '-' + project.id : undefined
                      }
                      expandHeader={id + '-expand'}
                      isExpanded={expanded}
                      onExpand={() =>
                        setExpandedProjectId(expanded ? null : project.id)
                      }
                    >
                      <TableCell>{project.name}</TableCell>
                    </TableExpandRow>
                    {expanded && (
                      <TableExpandedRow id={id + '-' + project.id} colSpan={2}>
                        <section aria-label={`${project.name} usage`}>
                          {auth.userId && auth.token && auth.organizationId && (
                            <ProjectUsageRows
                              key={JSON.stringify([
                                project.id,
                                fromDate,
                                toDate,
                              ])}
                              projectId={project.id}
                              projectName={project.name}
                              fromDate={fromDate}
                              toDate={toDate}
                              auth={auth}
                            />
                          )}
                        </section>
                      </TableExpandedRow>
                    )}
                  </Fragment>
                );
              })}
            </TableBody>
          </Table>
        </ScrollableTableSection>
      ) : (
        <EmptyState
          title="No Projects Found"
          subtitle={
            search
              ? 'Try another search.'
              : 'Create a project to view its usage.'
          }
        />
      )}
      <nav aria-label="Project Pagination" className="mt-auto shrink-0">
        <Pagination
          totalItems={tableProjects.length}
          page={currentProjectPage}
          pageSize={projectPageSize}
          pageSizes={[10, 20, 50]}
          onChange={({ page, pageSize }) => {
            setProjectPage(pageSize === projectPageSize ? page : 1);
            setProjectPageSize(pageSize);
            setExpandedProjectId(null);
          }}
        />
      </nav>
    </div>
  );
}
