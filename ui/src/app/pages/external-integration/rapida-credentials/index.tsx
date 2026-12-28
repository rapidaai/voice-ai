import { useState, useContext, useEffect, useRef } from 'react';
import { useCredential, useCurrentCredential } from '@/hooks/use-credential';
import {
  GetAllProjectCredentialResponse,
  ProjectCredential,
} from '@rapidaai/react';
import toast from 'react-hot-toast/headless';
import { Helmet } from '@/app/components/app-shell/helmet';
import { EmptyState } from '@/app/components/ui/feedback';
import { AuthContext } from '@/context/auth-context';
import { PageHeader } from '@/app/components/layout/page-header';
import { pageContentBoundaryClassName } from '@/app/components/layout/page-content';
import {
  ApiKey,
  Checkmark,
  Copy,
  Renew,
  View,
  ViewOff,
} from '@carbon/icons-react';
import {
  DataTable,
  DataTableSkeleton,
  Link,
  PasswordInput,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  TableToolbar,
  TableToolbarContent,
} from '@/app/components/ui/primitives/carbon';
import { toHumanReadableDateTime } from '@/utils/date';
import { useDocumentationUrl } from '@/theme/documentation-url';
import {
  Divider,
  IconOnlyButton,
  Pagination,
  Tag,
  Text,
  TextInput,
  typographyClassNames,
} from '@/app/components/ui/primitives';
import { TableSection } from '@/app/components/layout/sections/table-section';
import { listProjectCredentials } from '@/clients';
import {
  ProjectAPIKeyQuerySearch,
  type ProjectAPIKeySearchCriteria,
} from './project-api-key-query-search';
import { Access, ConsoleAccess } from '@/access';
import { ProjectCredentialRevokeAction } from './project-credential-revoke-action';
import { ProjectCredentialCreateAction } from './project-credential-create-action';

const projectAPIKeyHeaders = [
  { key: 'name', header: 'Name' },
  { key: 'apiKey', header: 'API key' },
  { key: 'role', header: 'Access role' },
  { key: 'created', header: 'Created' },
  { key: 'actions', header: 'Actions' },
];

export function ProjectCredentialPage() {
  const [credentials, setCredentials] = useState<ProjectCredential[]>([]);
  const [querySearchValue, setQuerySearchValue] = useState('');
  const [criteria, setCriteria] = useState<ProjectAPIKeySearchCriteria[]>([]);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(25);
  const [totalItems, setTotalItems] = useState(0);
  const [isLoading, setIsLoading] = useState(true);
  const [hasCompletedInitialLoad, setHasCompletedInitialLoad] = useState(false);
  const [error, setError] = useState('');
  const [refresh, setRefresh] = useState(0);
  const [visibleCredentialIds, setVisibleCredentialIds] = useState<Set<string>>(
    new Set(),
  );
  const [copiedCredentialId, setCopiedCredentialId] = useState<string | null>(
    null,
  );
  const requestSequence = useRef(0);
  const { getCurrentProject } = useContext(AuthContext);
  const currentProject = getCurrentProject?.();
  const [userId, token, , organizationId] = useCredential();

  useEffect(() => {
    if (!currentProject?.id) return;
    const requestId = ++requestSequence.current;
    setIsLoading(true);
    setError('');
    listProjectCredentials({
      projectId: currentProject.id,
      page,
      pageSize,
      criteria,
      auth: { organizationId, token, userId },
      callback: (
        requestError,
        response: GetAllProjectCredentialResponse | null,
      ) => {
        if (requestId !== requestSequence.current) return;
        setIsLoading(false);
        setHasCompletedInitialLoad(true);
        if (requestError || !response?.getSuccess()) {
          setError('Try again. No API keys were changed.');
          toast.error('API keys could not be refreshed. Try again.');
          return;
        }
        setCredentials(response.getDataList());
        setTotalItems(response.getPaginated()?.getTotalitem() || 0);
      },
    });
    return () => {
      requestSequence.current += 1;
    };
  }, [criteria, currentProject, page, pageSize, refresh, token, userId]);

  const rows = credentials.map(credential => ({
    id: credential.getId(),
    name: credential.getName(),
    apiKey: '',
    role: credential.getRolename(),
    created: credential.getCreateddate()
      ? toHumanReadableDateTime(credential.getCreateddate()!)
      : '-',
    actions: '',
  }));
  const showCreateEmptyState =
    !error && rows.length === 0 && criteria.length === 0;

  return (
    <main
      data-page-scroll
      className="min-h-0 flex-1 overflow-auto bg-surface text-foreground"
    >
      <div className="flex min-h-full flex-col">
        <Helmet title="Project API keys" />
        <PageHeader
          className="border-b-0"
          contentClassName={pageContentBoundaryClassName}
          title="Project API keys"
          description="Manage API keys used by applications and tools to access this project."
          contextualActions={
            <Text variant="label-01" className="text-muted tabular-nums">
              {credentials.length} of {totalItems}
            </Text>
          }
          pageActions={
            <Access requirements={[ConsoleAccess.projectAccessTokens.create]}>
              {currentProject?.id ? (
                <ProjectCredentialCreateAction
                  projectId={currentProject.id}
                  auth={{ organizationId, token, userId }}
                  variant="header"
                  onCreated={() => {
                    setPage(1);
                    setRefresh(value => value + 1);
                  }}
                />
              ) : null}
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
                headers={projectAPIKeyHeaders}
                columnCount={projectAPIKeyHeaders.length}
                rowCount={5}
                showHeader={false}
                showToolbar
                size="lg"
                className="w-full"
              />
            </TableSection>
          ) : (
            <TableSection className="min-h-0 min-w-0 bg-surface">
              <TableToolbar>
                <TableToolbarContent>
                  <ProjectAPIKeyQuerySearch
                    value={querySearchValue}
                    onChange={setQuerySearchValue}
                    onApply={nextCriteria => {
                      setPage(1);
                      setCriteria(nextCriteria);
                    }}
                  />
                  <IconOnlyButton
                    size="md"
                    renderIcon={Renew}
                    iconDescription="Refresh API keys"
                    kind="ghost"
                    tooltipPosition="bottom"
                    onClick={() => setRefresh(value => value + 1)}
                  />
                </TableToolbarContent>
              </TableToolbar>

              <Access
                requirements={[ConsoleAccess.projectAccessTokens.create]}
                fallback={
                  showCreateEmptyState ? (
                    <EmptyState
                      icon={ApiKey}
                      title="No project API keys"
                      subtitle="No API keys are available for this project."
                    />
                  ) : null
                }
              >
                {currentProject?.id ? (
                  <ProjectCredentialCreateAction
                    projectId={currentProject.id}
                    auth={{ organizationId, token, userId }}
                    variant="empty"
                    showTrigger={showCreateEmptyState}
                    onCreated={() => {
                      setPage(1);
                      setRefresh(value => value + 1);
                    }}
                  />
                ) : null}
              </Access>

              {error && credentials.length === 0 ? (
                <EmptyState
                  icon={ApiKey}
                  title="API keys could not be loaded"
                  subtitle={error}
                  action="Try again"
                  actionIcon={Renew}
                  onAction={() => setRefresh(value => value + 1)}
                />
              ) : rows.length === 0 && criteria.length > 0 ? (
                <EmptyState
                  icon={ApiKey}
                  title="No API keys match your search."
                />
              ) : rows.length === 0 ? null : (
                <>
                  <div className="min-w-0 shrink-0">
                    <DataTable rows={rows} headers={projectAPIKeyHeaders}>
                      {({
                        rows: tableRows,
                        headers,
                        getHeaderProps,
                        getRowProps,
                        getTableProps,
                      }) => (
                        <Table
                          {...getTableProps()}
                          aria-label="Project API keys"
                          tabIndex={0}
                          className="min-w-[60rem]"
                        >
                          <TableHead>
                            <TableRow>
                              {headers.map(header => (
                                <TableHeader
                                  {...getHeaderProps({ header })}
                                  key={header.key}
                                  className="whitespace-nowrap"
                                >
                                  {header.header}
                                </TableHeader>
                              ))}
                            </TableRow>
                          </TableHead>
                          <TableBody>
                            {tableRows.map(row => {
                              const credential = credentials.find(
                                current => current.getId() === row.id,
                              );
                              if (!credential) return null;
                              const isVisible = visibleCredentialIds.has(
                                row.id,
                              );
                              return (
                                <TableRow
                                  {...getRowProps({ row })}
                                  key={row.id}
                                >
                                  {row.cells.map(cell => (
                                    <TableCell
                                      key={cell.id}
                                      className={
                                        typographyClassNames['body-compact-01']
                                      }
                                    >
                                      {cell.info.header === 'name' ? (
                                        credential.getName()
                                      ) : cell.info.header === 'apiKey' ? (
                                        <div className="flex w-80 items-center gap-1">
                                          <Text
                                            as="code"
                                            variant="code-02"
                                            id={`project-api-key-${row.id}`}
                                            className="min-w-0 flex-1 truncate"
                                          >
                                            {isVisible
                                              ? credential.getKey()
                                              : `${credential.getKey().slice(0, 6)}${'•'.repeat(24)}`}
                                          </Text>
                                          <IconOnlyButton
                                            renderIcon={
                                              isVisible ? ViewOff : View
                                            }
                                            iconDescription={`${isVisible ? 'Hide' : 'Show'} ${credential.getName()} API key`}
                                            aria-expanded={isVisible}
                                            aria-controls={`project-api-key-${row.id}`}
                                            kind="ghost"
                                            size="sm"
                                            onClick={() =>
                                              setVisibleCredentialIds(
                                                current => {
                                                  const next = new Set(current);
                                                  if (next.has(row.id))
                                                    next.delete(row.id);
                                                  else next.add(row.id);
                                                  return next;
                                                },
                                              )
                                            }
                                          />
                                          <IconOnlyButton
                                            renderIcon={
                                              copiedCredentialId === row.id
                                                ? Checkmark
                                                : Copy
                                            }
                                            iconDescription={`Copy ${credential.getName()} API key`}
                                            kind="ghost"
                                            size="sm"
                                            onClick={async () => {
                                              try {
                                                await navigator.clipboard.writeText(
                                                  credential.getKey(),
                                                );
                                                setCopiedCredentialId(row.id);
                                                window.setTimeout(
                                                  () =>
                                                    setCopiedCredentialId(
                                                      current =>
                                                        current === row.id
                                                          ? null
                                                          : current,
                                                    ),
                                                  2000,
                                                );
                                                toast.success(
                                                  'API key copied.',
                                                );
                                              } catch {
                                                toast.error(
                                                  'API key could not be copied. Copy it manually after showing it.',
                                                );
                                              }
                                            }}
                                          />
                                        </div>
                                      ) : cell.info.header === 'role' ? (
                                        <Tag type="cool-gray">
                                          {credential.getRolename()}
                                        </Tag>
                                      ) : cell.info.header === 'actions' ? (
                                        <Access
                                          requirements={[
                                            ConsoleAccess.projectAccessTokens
                                              .revoke,
                                          ]}
                                        >
                                          {currentProject?.id ? (
                                            <ProjectCredentialRevokeAction
                                              credential={credential}
                                              projectId={currentProject.id}
                                              auth={{
                                                organizationId,
                                                token,
                                                userId,
                                              }}
                                              page={page}
                                              pageSize={pageSize}
                                              criteria={criteria}
                                              onRevoked={() => {
                                                if (
                                                  credentials.length === 1 &&
                                                  page > 1
                                                ) {
                                                  setPage(value => value - 1);
                                                } else {
                                                  setRefresh(
                                                    value => value + 1,
                                                  );
                                                }
                                              }}
                                              onInventoryConfirmed={(
                                                nextCredentials,
                                                nextTotalItems,
                                              ) => {
                                                setCredentials(nextCredentials);
                                                setTotalItems(nextTotalItems);
                                              }}
                                            />
                                          ) : null}
                                        </Access>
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
                  <nav
                    aria-label="API Key Pagination"
                    className="sticky bottom-0 z-10 mt-auto shrink-0 bg-surface"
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
    </main>
  );
}

export function PersonalCredentialPage() {
  const { token, authId, projectId } = useCurrentCredential();
  const documentationUrl = useDocumentationUrl(
    '/integrations/rapida-credentials',
  );

  const copyCredential = async (value: string, label: string) => {
    try {
      await navigator.clipboard.writeText(value);
      toast.success(`${label} copied.`);
    } catch {
      toast.error(
        `${label} could not be copied. Select the value and copy it manually.`,
      );
    }
  };

  return (
    <main
      data-page-scroll
      className="min-h-0 flex-1 overflow-auto bg-surface text-foreground"
    >
      <div className="flex min-h-full flex-col">
        <Helmet title="Personal Tokens" />
        <PageHeader
          className="border-b-0"
          contentClassName={pageContentBoundaryClassName}
          title="Personal Tokens"
          description="Use your account credentials to authenticate API requests."
        />
        <div className={`${pageContentBoundaryClassName} px-4 md:px-8`}>
          <Divider />
        </div>
        <div
          className={`${pageContentBoundaryClassName} flex min-w-0 flex-1 flex-col gap-8 p-4 md:px-8 md:py-8`}
        >
          <section
            aria-labelledby="personal-access-token-heading"
            className="grid w-full max-w-[60rem] gap-6 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]"
          >
            <header>
              <Text
                as="h2"
                id="personal-access-token-heading"
                variant="heading-02"
              >
                Access Token
              </Text>
              <Text as="p" variant="body-01" className="mt-2 text-muted">
                Authenticates requests with your account’s permissions.
              </Text>
              <div className="mt-4">
                <Link
                  href={documentationUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  Read Documentation
                </Link>
              </div>
            </header>
            <div className="min-w-0 space-y-2">
              <div className="flex min-w-0 items-end gap-2">
                <div className="min-w-0 flex-1">
                  <PasswordInput
                    id="personal-access-token"
                    labelText="Authorization"
                    value={token}
                    readOnly
                    size="md"
                    showPasswordLabel="Show Token"
                    hidePasswordLabel="Hide Token"
                    tooltipPosition="left"
                    autoComplete="off"
                    placeholder="Unavailable"
                    disabled={!token}
                  />
                </div>
                <IconOnlyButton
                  size="md"
                  kind="ghost"
                  renderIcon={Copy}
                  iconDescription="Copy Token"
                  tooltipPosition="left"
                  disabled={!token}
                  onClick={() => copyCredential(token, 'Token')}
                />
              </div>
              <Text as="p" variant="label-01" className="text-helper">
                Pass this value in the authorization header.
              </Text>
            </div>
          </section>
          <Divider />
          <section
            aria-labelledby="personal-request-context-heading"
            className="grid w-full max-w-[60rem] gap-6 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]"
          >
            <header>
              <Text
                as="h2"
                id="personal-request-context-heading"
                variant="heading-02"
              >
                Request Context
              </Text>
              <Text as="p" variant="body-01" className="mt-2 text-muted">
                Identifies your account and the selected project in API
                requests.
              </Text>
            </header>
            <div className="min-w-0 space-y-6">
              {[
                {
                  id: 'personal-user-id',
                  label: 'User ID',
                  header: 'x-auth-id',
                  value: authId,
                },
                {
                  id: 'personal-project-id',
                  label: 'Project ID',
                  header: 'x-project-id',
                  value: projectId,
                },
              ].map(field => (
                <div key={field.id} className="space-y-2">
                  <div className="flex min-w-0 items-end gap-2">
                    <div className="min-w-0 flex-1">
                      <TextInput
                        id={field.id}
                        labelText={field.label}
                        value={field.value}
                        readOnly
                        placeholder="Unavailable"
                      />
                    </div>
                    <IconOnlyButton
                      size="md"
                      kind="ghost"
                      renderIcon={Copy}
                      iconDescription={`Copy ${field.label}`}
                      tooltipPosition="left"
                      disabled={!field.value}
                      onClick={() => copyCredential(field.value, field.label)}
                    />
                  </div>
                  <Text as="p" variant="label-01" className="text-helper">
                    Request header: <code>{field.header}</code>
                  </Text>
                </div>
              ))}
            </div>
          </section>
          <Divider />
        </div>
      </div>
    </main>
  );
}
