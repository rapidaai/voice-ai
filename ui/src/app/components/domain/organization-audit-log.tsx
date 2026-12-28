import { Fragment, useEffect, useId, useState } from 'react';
import type { OrganizationAuditEvent } from '@rapidaai/react';
import { listWorkspaceOrganizationAuditEvents } from '@/clients';
import { useCurrentCredential } from '@/hooks/use-credential';
import { ErrorMessage } from '@/app/components/ui/feedback';
import { Tag } from '@/app/components/ui/primitives/tag';
import { GhostButton, Pagination, Text } from '@/app/components/ui/primitives';
import {
  Table,
  TableHead,
  TableRow,
  TableHeader,
  TableBody,
  TableCell,
  TableExpandHeader,
  TableExpandRow,
  TableExpandedRow,
} from '@/app/components/ui/primitives/carbon';

export function OrganizationAuditLog({
  organizationId,
}: {
  organizationId: string;
}) {
  const {
    authId,
    token,
    organizationId: selectedOrganizationId,
  } = useCurrentCredential();
  return (
    <OrganizationAuditLogContent
      key={`${authId}:${token}:${selectedOrganizationId}:${organizationId}`}
      organizationId={organizationId}
    />
  );
}

function OrganizationAuditLogContent({
  organizationId,
}: {
  organizationId: string;
}) {
  const { authId, token } = useCurrentCredential();
  const id = useId();
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [selectedId, setSelectedId] = useState<string>();
  const [events, setEvents] = useState<OrganizationAuditEvent.AsObject[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    let active = true;
    setLoading(true);
    setError('');
    setEvents([]);
    setSelectedId(undefined);
    listWorkspaceOrganizationAuditEvents({
      page,
      pageSize,
      auth: { organizationId, token, userId: authId },
    })
      .then(response => {
        if (!active) return;
        const paginated = response.getPaginated();
        if (!response.getSuccess() || !paginated) {
          setError(
            response.getError()?.getHumanmessage() ||
              'Unable to load audit events. Try again.',
          );
          return;
        }
        setEvents(response.getDataList().map(event => event.toObject()));
        setTotal(paginated.getTotalitem());
      })
      .catch(() => {
        if (active) setError('Unable to load audit events. Try again.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [organizationId, token, authId, page, pageSize, revision]);

  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden bg-surface">
      <div
        className="min-h-0 flex-1 overflow-auto"
        role="region"
        aria-label="Organization Audit Table"
        tabIndex={0}
      >
        {loading ? (
          <Text role="status" className="p-4">
            Loading audit events…
          </Text>
        ) : error ? (
          <div className="space-y-4 p-4">
            <ErrorMessage message={error} />
            <GhostButton
              size="sm"
              onClick={() => setRevision(value => value + 1)}
            >
              Retry
            </GhostButton>
          </div>
        ) : events.length === 0 ? (
          <Text className="p-4">No audit events in the last year.</Text>
        ) : (
          <Table
            aria-label="Organization audit events"
            className="min-w-[44rem]"
            size="lg"
          >
            <TableHead>
              <TableRow>
                <TableExpandHeader id={`${id}-expand`}>
                  <span className="sr-only">Event Details</span>
                </TableExpandHeader>
                <TableHeader>Time</TableHeader>
                <TableHeader>Actor</TableHeader>
                <TableHeader>Action</TableHeader>
                <TableHeader>Outcome</TableHeader>
              </TableRow>
            </TableHead>
            <TableBody>
              {events.map(event => (
                <Fragment key={event.id}>
                  <TableExpandRow
                    aria-label={`${selectedId === event.id ? 'Collapse' : 'Expand'} ${event.action} details`}
                    aria-controls={
                      selectedId === event.id ? `${id}-${event.id}` : undefined
                    }
                    expandHeader={`${id}-expand`}
                    isExpanded={selectedId === event.id}
                    onExpand={() =>
                      setSelectedId(
                        selectedId === event.id ? undefined : event.id,
                      )
                    }
                  >
                    <TableCell className="whitespace-nowrap">
                      {event.createddate
                        ? new Date(
                            event.createddate.seconds * 1000 +
                              event.createddate.nanos / 1000000,
                          ).toLocaleString(undefined, {
                            timeZone: 'UTC',
                            timeZoneName: 'short',
                          })
                        : 'Unavailable'}
                    </TableCell>
                    <TableCell>
                      {event.actorname ||
                        (event.actortype === 'system'
                          ? 'System'
                          : event.actortype === 'service'
                            ? 'Service'
                            : 'Member')}
                    </TableCell>
                    <TableCell>{event.action}</TableCell>
                    <TableCell>
                      <Tag
                        type={event.outcome === 'SUCCEEDED' ? 'green' : 'red'}
                      >
                        {event.outcome === 'SUCCEEDED'
                          ? 'Success'
                          : event.outcome === 'FAILED'
                            ? 'Failed'
                            : event.outcome}
                      </Tag>
                    </TableCell>
                  </TableExpandRow>
                  {selectedId === event.id && (
                    <TableExpandedRow id={`${id}-${event.id}`} colSpan={5}>
                      <section
                        aria-label={`${event.action} details`}
                        className="space-y-4 px-4 py-5"
                      >
                        <dl className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
                          {[
                            ['Event ID', event.id],
                            ...(event.actoremail
                              ? [['Email', event.actoremail]]
                              : []),
                            ['Category', event.category],
                          ].map(([label, value]) => (
                            <div key={label}>
                              <Text
                                as="dt"
                                variant="label-01"
                                className="text-muted"
                              >
                                {label}
                              </Text>
                              <Text
                                as="dd"
                                variant="body-01"
                                className="mt-1 break-words"
                              >
                                {value}
                              </Text>
                            </div>
                          ))}
                        </dl>
                        <div>
                          <Text as="h3" variant="heading-compact-01">
                            Summary
                          </Text>
                          <Text as="p" variant="body-01" className="mt-2">
                            {event.summary}
                          </Text>
                        </div>
                      </section>
                    </TableExpandedRow>
                  )}
                </Fragment>
              ))}
            </TableBody>
          </Table>
        )}
      </div>
      {!loading && !error && (
        <Pagination
          sticky
          totalItems={total}
          page={page}
          pageSize={pageSize}
          pageSizes={[5, 10, 25, 50]}
          onChange={next => {
            setPage(next.pageSize === pageSize ? next.page : 1);
            setPageSize(next.pageSize);
            setSelectedId(undefined);
          }}
        />
      )}
    </div>
  );
}
