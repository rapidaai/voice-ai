import { useContext, useEffect, useRef, useState } from 'react';
import type { OrganizationSummary } from '@rapidaai/react';
import { Permission } from '@/access';
import { listWorkspaceOrganizations } from '@/clients';
import { useCurrentCredential } from '@/hooks/use-credential';
import {
  Add,
  Switcher,
  Enterprise,
  Search as SearchIcon,
} from '@carbon/icons-react';
import { Helmet } from '@/app/components/app-shell/helmet';
import { PageHeader } from '@/app/components/layout/page-header';
import { pageContentBoundaryClassName } from '@/app/components/layout/page-content';
import {
  Divider,
  GhostButton,
  PrimaryButton,
  Pagination,
  OverflowMenu,
  OverflowMenuItem,
  Text,
} from '@/app/components/ui/primitives';
import { organizationTypes } from '@/app/components/domain/forms/organization-fields';
import { CatalogCard } from '@/app/components/ui/composites/catalog-card';
import {
  IconIndicator,
  TableToolbar,
  TableToolbarContent,
  TableToolbarSearch,
} from '@/app/components/ui/primitives/carbon';
import { EmptyState, Notification } from '@/app/components/ui/feedback';
import { AuthContext } from '@/context/auth-context';
import { CreateOrganizationDialog } from './create';
import { EditOrganizationDialog } from './edit';
import { OrganizationActivitiesDialog } from './activities';
import { EditContactPersonDialog } from './edit-contact';

export function OrganizationsPage() {
  const { authId, token, organizationId } = useCurrentCredential();
  return <OrganizationsContent key={`${authId}:${token}:${organizationId}`} />;
}

function OrganizationsContent() {
  const { getOrganizations, getCurrentOrganization, setCurrentContext } =
    useContext(AuthContext);
  const { authId, token } = useCurrentCredential();
  const memberships = getOrganizations?.() || [];
  const currentOrganization = getCurrentOrganization?.();
  const [search, setSearch] = useState('');
  const [error, setError] = useState('');
  const [listError, setListError] = useState('');
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [total, setTotal] = useState(0);
  const [organizations, setOrganizations] = useState<
    OrganizationSummary.AsObject[]
  >([]);
  const [revision, setRevision] = useState(0);
  const [isCreateOpen, setIsCreateOpen] = useState(false);
  const [dialogTarget, setDialogTarget] = useState<{
    organizationId: string;
    organizationName: string;
    section: 'profile' | 'contact' | 'audit';
  }>();
  const createButtonRef = useRef<HTMLButtonElement>(null);
  const optionsRefs = useRef<Record<string, HTMLDivElement | null>>({});
  useEffect(() => {
    let active = true;
    setLoading(true);
    setListError('');
    setOrganizations([]);
    listWorkspaceOrganizations({
      page,
      pageSize,
      name: search,
      auth: { token, userId: authId },
    })
      .then(response => {
        if (!active) return;
        const paginated = response.getPaginated();
        if (!response.getSuccess() || !paginated) {
          setListError(
            response.getError()?.getHumanmessage() ||
              'Unable to load organizations. Try again.',
          );
          return;
        }
        setOrganizations(response.getDataList().map(item => item.toObject()));
        setTotal(paginated.getTotalitem());
      })
      .catch(() => {
        if (active) setListError('Unable to load organizations. Try again.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [authId, token, page, pageSize, search, revision]);
  const closeOrganizationDialog = () => {
    setDialogTarget(undefined);
    requestAnimationFrame(() => {
      const trigger = dialogTarget
        ? optionsRefs.current[
            dialogTarget.organizationId
          ]?.querySelector<HTMLButtonElement>('button')
        : undefined;
      (trigger || createButtonRef.current)?.focus();
    });
  };

  return (
    <main
      data-organizations-page
      className="min-h-0 flex-1 overflow-auto bg-surface text-foreground"
    >
      <div className="flex min-h-full flex-col">
        <Helmet title="Organizations" />
        <PageHeader
          className="border-b-0"
          contentClassName={pageContentBoundaryClassName}
          title="Organizations"
          description="Keep teams, projects, and access separate. Choose an organization to manage its workspace."
          contextualActions={
            <Text variant="label-01" className="text-muted tabular-nums">
              {loading
                ? 'Loading organizations…'
                : listError
                  ? 'Unavailable'
                  : `${organizations.length} of ${total}`}
            </Text>
          }
          pageActions={
            <PrimaryButton
              ref={createButtonRef}
              onClick={() => setIsCreateOpen(true)}
              size="md"
              renderIcon={Add}
            >
              Create Organization
            </PrimaryButton>
          }
        />
        <div className={`${pageContentBoundaryClassName} px-4 md:px-8`}>
          <Divider />
        </div>
        <div
          className={`${pageContentBoundaryClassName} flex min-w-0 flex-1 flex-col gap-4 p-4 md:px-8 md:py-8`}
        >
          <TableToolbar aria-label="Organization Toolbar">
            <TableToolbarContent>
              <TableToolbarSearch
                id="organization-search"
                persistent
                labelText="Search organizations"
                placeholder="Search organizations..."
                closeButtonLabelText="Clear search"
                value={search}
                onChange={event => {
                  setPage(1);
                  setSearch(
                    typeof event === 'string' ? event : event.target.value,
                  );
                }}
              />
            </TableToolbarContent>
          </TableToolbar>
          {error && (
            <Notification
              kind="error"
              title="Unable to switch organization"
              subtitle={error}
            />
          )}
          {loading ? (
            <Text role="status">Loading organizations…</Text>
          ) : listError ? (
            <div className="space-y-4">
              <Notification
                kind="error"
                title="Unable to load organizations"
                subtitle={listError}
              />
              <GhostButton
                size="sm"
                onClick={() => setRevision(value => value + 1)}
              >
                Retry
              </GhostButton>
            </div>
          ) : organizations.length ? (
            <ul className="grid min-w-0 content-start grid-cols-[repeat(auto-fill,min(100%,20rem))] gap-4">
              {organizations.map(organization => {
                const membership = memberships.find(
                  item => item.id === organization.id,
                );
                const permissions = new Set(
                  membership?.rolesList.flatMap(role =>
                    role.permissionsList.map(permission => permission.key),
                  ) || [],
                );
                const canEdit =
                  permissions.has(Permission.OrganizationRead) &&
                  permissions.has(Permission.OrganizationUpdate);
                const canReadAudit = permissions.has(
                  Permission.OrganizationAuditRead,
                );
                const typeLabel =
                  organizationTypes.find(
                    option => option.value === organization.size,
                  )?.name || 'Not set';
                return (
                  <li key={organization.id} className="min-w-0">
                    <CatalogCard
                      title={organization.name}
                      icon={<Enterprise size={24} />}
                      description={
                        <>
                          <span className="block truncate" title={typeLabel}>
                            Type: {typeLabel}
                          </span>
                          <span
                            className="block truncate"
                            title={organization.industry || 'Not set'}
                          >
                            Industry: {organization.industry || 'Not set'}
                          </span>
                        </>
                      }
                      headerActions={
                        (canEdit || canReadAudit) && (
                          <div
                            ref={node => {
                              optionsRefs.current[organization.id] = node;
                            }}
                          >
                            <OverflowMenu
                              size="sm"
                              flipped
                              iconDescription="Actions"
                            >
                              <OverflowMenuItem
                                itemText="Edit Organization"
                                disabled={!canEdit}
                                onClick={() =>
                                  setDialogTarget({
                                    organizationId: organization.id,
                                    organizationName: organization.name,
                                    section: 'profile',
                                  })
                                }
                              />
                              <OverflowMenuItem
                                itemText="Edit Contact Person"
                                disabled={!canEdit}
                                onClick={() =>
                                  setDialogTarget({
                                    organizationId: organization.id,
                                    organizationName: organization.name,
                                    section: 'contact',
                                  })
                                }
                              />
                              <OverflowMenuItem
                                itemText="Activities & Audit"
                                disabled={!canReadAudit}
                                onClick={() =>
                                  setDialogTarget({
                                    organizationId: organization.id,
                                    organizationName: organization.name,
                                    section: 'audit',
                                  })
                                }
                              />
                            </OverflowMenu>
                          </div>
                        )
                      }
                      status={
                        organization.id === currentOrganization?.id && (
                          <IconIndicator
                            kind="succeeded"
                            label="Active"
                            size={16}
                          />
                        )
                      }
                      actions={
                        <GhostButton
                          size="sm"
                          hasIconOnly
                          renderIcon={Switcher}
                          iconDescription={`Switch to ${organization.name}`}
                          disabled={
                            !membership ||
                            organization.id === currentOrganization?.id
                          }
                          onClick={() => {
                            setError('');
                            if (!membership || !setCurrentContext?.(membership))
                              setError(
                                'Your access may have changed. Refresh the page and try again.',
                              );
                          }}
                        />
                      }
                    />
                  </li>
                );
              })}
            </ul>
          ) : (
            <div className="flex flex-1">
              <EmptyState
                icon={search ? SearchIcon : Enterprise}
                title={
                  search ? 'No matching organizations' : 'No organizations yet'
                }
                subtitle={
                  search
                    ? 'Try another name or clear your search.'
                    : 'Create an organization to start building your voice workspace.'
                }
                action={search ? 'Clear search' : 'Create Organization'}
                onAction={() =>
                  search ? setSearch('') : setIsCreateOpen(true)
                }
              />
            </div>
          )}
          {!loading && !listError && total > 0 && (
            <Pagination
              totalItems={total}
              page={page}
              pageSize={pageSize}
              pageSizes={[10, 25, 50]}
              onChange={next => {
                setPage(next.pageSize === pageSize ? next.page : 1);
                setPageSize(next.pageSize);
              }}
            />
          )}
        </div>
      </div>
      {isCreateOpen && (
        <CreateOrganizationDialog
          onCreated={() => {
            setPage(1);
            setRevision(value => value + 1);
          }}
          onClose={() => {
            setIsCreateOpen(false);
            createButtonRef.current?.focus();
          }}
        />
      )}
      {dialogTarget?.section === 'profile' && (
        <EditOrganizationDialog
          key={dialogTarget.organizationId}
          organizationId={dialogTarget.organizationId}
          onClose={closeOrganizationDialog}
          onSaved={() => setRevision(value => value + 1)}
        />
      )}
      {dialogTarget?.section === 'contact' && (
        <EditContactPersonDialog
          key={dialogTarget.organizationId}
          organizationId={dialogTarget.organizationId}
          organizationName={dialogTarget.organizationName}
          onClose={closeOrganizationDialog}
        />
      )}
      {dialogTarget?.section === 'audit' && (
        <OrganizationActivitiesDialog
          key={dialogTarget.organizationId}
          organizationId={dialogTarget.organizationId}
          organizationName={dialogTarget.organizationName}
          onClose={closeOrganizationDialog}
        />
      )}
    </main>
  );
}
