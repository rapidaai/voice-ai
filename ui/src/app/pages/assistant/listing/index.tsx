import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Helmet } from '@/app/components/app-shell/helmet';
import { useCredential } from '@/hooks/use-credential';
import { useRapidaStore } from '@/stores/app';
import { useNavigate, useSearchParams } from 'react-router-dom';
import toast from 'react-hot-toast/headless';
import SingleAssistant from './single-assistant';
import { useAssistantPageStore } from '@/stores/assistant/assistant.store';
import { Assistant } from '@rapidaai/react';
import { EmptyState } from '@/app/components/ui/feedback';
import {
  Pagination,
  typographyClassNames,
} from '@/app/components/ui/primitives';
import {
  Add,
  Bot,
  PromptTemplate,
  Renew,
  ArrowRight,
} from '@carbon/icons-react';
import {
  Table,
  TableHead,
  TableRow,
  TableHeader,
  TableCell,
  TableBody,
  TableToolbar,
  TableToolbarContent,
  Button,
  ClickableTile,
  SkeletonPlaceholder,
  SkeletonText,
} from '@/app/components/ui/primitives/carbon';
import { PrimaryButton, Text } from '@/app/components/ui/primitives';
import {
  PageHeader,
  PageHeaderStickyToolbar,
} from '@/app/components/layout/page-header';
import { Modal, ModalBody, ModalHeader } from '@/app/components/ui/primitives';
import {
  AssistantQuerySearch,
  getAssistantSearchCriteria,
} from './assistant-query-search';
import { Coachmark } from '@/app/components/ui/composites/coachmark';
import {
  type AssistantInterfaceTour,
  useAssistantInterfaceTour,
} from './assistant-interface-tour';
import { Access, ConsoleAccess } from '@/access';

const CREATE_ASSISTANT_LABEL = 'Create new assistant';

const assistantColumnClassName: Record<string, string> = {
  name: 'min-w-56 whitespace-nowrap',
  id: 'min-w-64 whitespace-nowrap',
  provider: 'min-w-36 whitespace-nowrap',
  version: 'min-w-44 whitespace-nowrap',
  status: 'min-w-28 whitespace-nowrap',
  deployments: 'min-w-48 whitespace-nowrap',
  actions: 'w-28 min-w-28 whitespace-nowrap',
  tags: 'min-w-40 whitespace-nowrap',
  updated: 'min-w-36 whitespace-nowrap',
};

const assistantColumns = [
  { name: 'Assistant', key: 'name' },
  { name: 'Assistant ID', key: 'id' },
  { name: 'Provider', key: 'provider' },
  { name: 'Version', key: 'version' },
  { name: 'Status', key: 'status' },
  { name: 'Deployments', key: 'deployments' },
  { name: 'Actions', key: 'actions' },
  { name: 'Tags', key: 'tags' },
  { name: 'Updated', key: 'updated' },
];

const assistantSkeletonCellWidth: Record<string, string> = {
  name: '72%',
  id: '170px',
  provider: '84px',
  version: '132px',
  status: '92px',
  deployments: '120px',
  actions: '96px',
  tags: '116px',
  updated: '128px',
};

const formatQuerySearchValue = (key: string, value: string): string =>
  /\s/.test(value)
    ? `${key}:"${value.replace(/"/g, '\\"')}"`
    : `${key}:${value}`;

export function AssistantPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const [userId, token, projectId] = useCredential();
  const assistantAction = useAssistantPageStore();
  const { loading, showLoader, hideLoader } = useRapidaStore();
  const [createAssistantModalOpen, setCreateAssistantModalOpen] =
    useState(false);
  const [querySearchValue, setQuerySearchValue] = useState('');
  const createAssistantButtonRef = useRef<HTMLButtonElement>(null);
  const interfaceTour = useAssistantInterfaceTour(userId);

  const openCreateAssistantDialog = useCallback(() => {
    setCreateAssistantModalOpen(true);
    interfaceTour.showTypes();
  }, [interfaceTour.showTypes]);

  const closeCreateAssistantDialog = () => {
    setCreateAssistantModalOpen(false);
    if (interfaceTour.step === 'types') interfaceTour.dismiss();
  };

  useEffect(() => {
    if (searchParams) {
      const searchParamMap = Object.fromEntries(searchParams.entries());
      const nextQuerySearchValue = Object.entries(searchParamMap)
        .filter(([, value]) => value)
        .map(([key, value]) => formatQuerySearchValue(key, value))
        .join(' ');

      setQuerySearchValue(nextQuerySearchValue);
      assistantAction.setCriterias(
        getAssistantSearchCriteria(nextQuerySearchValue),
      );
    }
  }, [searchParams]);

  const onError = useCallback((err: string) => {
    hideLoader();
    toast.error(err);
  }, []);

  const onSuccess = useCallback((data: Assistant[]) => {
    hideLoader();
  }, []);

  const getAssistants = useCallback((projectId, token, userId) => {
    showLoader();
    assistantAction.onGetAllAssistant(
      projectId,
      token,
      userId,
      onError,
      onSuccess,
    );
  }, []);

  useEffect(() => {
    getAssistants(projectId, token, userId);
  }, [
    projectId,
    assistantAction.page,
    assistantAction.pageSize,
    assistantAction.criteria,
  ]);

  return (
    <div
      data-assistant-list-page
      className="flex h-full flex-col overflow-x-hidden overflow-y-auto"
    >
      <Helmet title="Assistant" />
      <PageHeader
        eyebrow={
          <Text variant="label-01" className="text-primary">
            Deployment
          </Text>
        }
        title="Assistants"
        description="Create and manage assistants, versions, deployments, and connected experiences across your workspace."
        contextualActions={
          <Text variant="label-01" className="text-muted tabular-nums">
            {assistantAction.assistants.length} of {assistantAction.totalCount}
          </Text>
        }
        pageActions={
          <Access requirements={[ConsoleAccess.project.resources.create]}>
            <Coachmark
              actionLabel="Show assistant types"
              align="bottom-end"
              description="Start here to choose the kind of assistant you want to build or connect."
              launcherButtonRef={createAssistantButtonRef}
              onAction={openCreateAssistantDialog}
              onClose={interfaceTour.dismiss}
              open={interfaceTour.step === 'create'}
              targetClassName="inline-flex w-full md:w-auto"
              title="Create an assistant"
            >
              <PrimaryButton
                ref={createAssistantButtonRef}
                className="w-full md:w-auto"
                size="md"
                renderIcon={Add}
                onClick={openCreateAssistantDialog}
              >
                {CREATE_ASSISTANT_LABEL}
              </PrimaryButton>
            </Coachmark>
          </Access>
        }
      />
      <PageHeaderStickyToolbar>
        <TableToolbar>
          <TableToolbarContent>
            <AssistantQuerySearch
              value={querySearchValue}
              onChange={setQuerySearchValue}
              onApply={criteria => assistantAction.setCriterias(criteria)}
            />
            <Button
              hasIconOnly
              renderIcon={Renew}
              iconDescription="Refresh"
              kind="ghost"
              onClick={() => getAssistants(projectId, token, userId)}
              tooltipPosition="bottom"
            />
          </TableToolbarContent>
        </TableToolbar>
      </PageHeaderStickyToolbar>

      {/* Content */}
      {loading ? (
        <AssistantTableSkeleton
          rowCount={Math.min(assistantAction.pageSize, 10)}
        />
      ) : assistantAction.assistants &&
        assistantAction.assistants.length > 0 ? (
        <div className="flex-1">
          <div className="no-scrollbar overflow-x-auto">
            <Table>
              <TableHead>
                <TableRow>
                  {assistantColumns.map(col => (
                    <TableHeader
                      key={col.key}
                      className={assistantColumnClassName[col.key]}
                    >
                      {col.name}
                    </TableHeader>
                  ))}
                </TableRow>
              </TableHead>
              <TableBody>
                {assistantAction.assistants.map(ast => (
                  <SingleAssistant
                    key={`assistant_row_${ast.getId()}`}
                    assistant={ast}
                  />
                ))}
              </TableBody>
            </Table>
          </div>
        </div>
      ) : assistantAction.criteria.length > 0 ? (
        <div className="h-full flex justify-center items-center">
          <Access
            requirements={[ConsoleAccess.project.resources.create]}
            fallback={
              <EmptyState
                icon={Bot}
                title="No assistants found"
                subtitle="No assistants match your current filters."
              />
            }
          >
            <EmptyState
              icon={Bot}
              title="No assistants found"
              subtitle="No assistants match your current filters."
              action={CREATE_ASSISTANT_LABEL}
              actionIcon={Add}
              onAction={openCreateAssistantDialog}
            />
          </Access>
        </div>
      ) : (
        <div className="h-full flex justify-center items-center">
          <Access
            requirements={[ConsoleAccess.project.resources.create]}
            fallback={
              <EmptyState
                icon={Bot}
                title="No assistants"
                subtitle="No assistants are available in this project."
              />
            }
          >
            <EmptyState
              icon={Bot}
              title="No assistants"
              subtitle="Create assistants for each client, brand, or business unit from one controlled platform."
              action={CREATE_ASSISTANT_LABEL}
              actionIcon={Add}
              onAction={openCreateAssistantDialog}
            />
          </Access>
        </div>
      )}

      {/* Pagination */}
      {!loading &&
        assistantAction.assistants &&
        assistantAction.assistants.length > 0 && (
          <Pagination
            sticky
            totalItems={assistantAction.totalCount}
            page={assistantAction.page}
            pageSize={assistantAction.pageSize}
            pageSizes={[10, 20, 50]}
            onChange={({ page, pageSize }) => {
              if (pageSize !== assistantAction.pageSize) {
                assistantAction.setPageSize(pageSize);
              } else {
                assistantAction.setPage(page);
              }
            }}
          />
        )}

      <Access requirements={[ConsoleAccess.project.resources.create]}>
        <CreateAssistantDialog
          open={createAssistantModalOpen}
          interfaceTour={interfaceTour}
          onClose={closeCreateAssistantDialog}
          onSelect={path => {
            setCreateAssistantModalOpen(false);
            if (interfaceTour.step === 'types') interfaceTour.dismiss();
            navigate(path);
          }}
        />
      </Access>
    </div>
  );
}

function AssistantTableSkeleton({ rowCount }: { rowCount: number }) {
  const rows = Array.from({ length: rowCount }, (_, index) => index);

  return (
    <div
      className="no-scrollbar overflow-auto flex-1"
      aria-label="Loading assistants"
    >
      <Table>
        <TableHead>
          <TableRow>
            {assistantColumns.map(col => (
              <TableHeader
                key={col.key}
                className={assistantColumnClassName[col.key]}
              >
                {col.name}
              </TableHeader>
            ))}
          </TableRow>
        </TableHead>
        <TableBody>
          {rows.map(rowIndex => (
            <TableRow key={`assistant_skeleton_row_${rowIndex}`}>
              {assistantColumns.map(col => (
                <TableCell
                  key={`${col.key}_${rowIndex}`}
                  className={assistantColumnClassName[col.key]}
                >
                  <AssistantSkeletonCell columnKey={col.key} />
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}

function AssistantSkeletonCell({ columnKey }: { columnKey: string }) {
  if (columnKey === 'actions') {
    return (
      <div className="flex items-center gap-1">
        {[0, 1, 2].map(index => (
          <SkeletonPlaceholder key={index} className="!h-8 !w-8 shrink-0" />
        ))}
      </div>
    );
  }

  if (columnKey === 'deployments') {
    return (
      <div className="flex items-center gap-1">
        {[0, 1, 2, 3].map(index => (
          <SkeletonPlaceholder key={index} className="!h-5 !w-5 shrink-0" />
        ))}
      </div>
    );
  }

  if (columnKey === 'tags') {
    return (
      <div className="flex items-center gap-1">
        <SkeletonPlaceholder className="!h-6 !w-16 shrink-0" />
        <SkeletonPlaceholder className="!h-6 !w-14 shrink-0" />
      </div>
    );
  }

  if (columnKey === 'id') {
    return (
      <div className="flex min-w-0 items-center gap-1">
        <SkeletonText width={assistantSkeletonCellWidth.id} className="!mb-0" />
        <SkeletonPlaceholder className="!h-6 !w-6 shrink-0" />
      </div>
    );
  }

  return (
    <SkeletonText
      width={assistantSkeletonCellWidth[columnKey] ?? '70%'}
      className="!mb-0"
    />
  );
}

const createAssistantOptions = [
  {
    title: 'From Prompt',
    eyebrow: 'Prompting',
    description:
      'Create a voice assistant from instructions, model configuration, tools, and deployment settings.',
    icon: PromptTemplate,
    path: '/deployment/assistant/create-assistant',
  },
  {
    title: 'AgentKit',
    eyebrow: 'Agents',
    description:
      'Connect an AgentKit assistant and manage it alongside your voice deployments and integrations.',
    icon: Bot,
    path: '/deployment/assistant/connect-agentkit',
  },
  {
    title: 'Agentflow',
    eyebrow: 'Workflow',
    description:
      'Design a node-based assistant workflow with prompt, condition, tool, and state steps.',
    icon: PromptTemplate,
    path: '/deployment/assistant/create-agentflow',
  },
];

function CreateAssistantDialog({
  interfaceTour,
  open,
  onClose,
  onSelect,
}: {
  interfaceTour: AssistantInterfaceTour;
  open: boolean;
  onClose: () => void;
  onSelect: (path: string) => void;
}) {
  const assistantTypesLauncherRef = useRef<HTMLAnchorElement>(null);

  return (
    <Modal
      open={open}
      onClose={onClose}
      size="lg"
      containerClassName="!max-w-[960px]"
    >
      <ModalHeader
        label="Assistant"
        title="Create an assistant"
        onClose={onClose}
      />
      <ModalBody
        className={
          interfaceTour.step === 'types' ? 'md:!overflow-visible' : undefined
        }
      >
        <Coachmark
          actionLabel="Got it"
          align="bottom"
          description="Select From Prompt, AgentKit, or Agentflow based on how you want to build and manage the assistant."
          launcherButtonRef={assistantTypesLauncherRef}
          onAction={interfaceTour.dismiss}
          onClose={interfaceTour.dismiss}
          open={interfaceTour.step === 'types'}
          targetClassName="block w-full"
          title="Choose an assistant type"
        >
          <div
            data-coachmark-target="assistant-types"
            className="grid grid-cols-1 gap-4 md:grid-cols-3"
          >
            {createAssistantOptions.map((option, index) => {
              const Icon = option.icon;
              return (
                <ClickableTile
                  key={option.title}
                  ref={index === 0 ? assistantTypesLauncherRef : undefined}
                  role="button"
                  onClick={() => onSelect(option.path)}
                  className="group !flex !min-h-[220px] !flex-col !rounded-none !border !border-border-subtle !bg-layer !p-0 transition-colors hover:!border-primary "
                >
                  <div className="flex flex-1 flex-col p-5">
                    <div className="flex items-start justify-between gap-4">
                      <div className="flex h-12 w-12 shrink-0 items-center justify-center bg-primary/10 text-primary ">
                        <Icon size={24} />
                      </div>
                      <ArrowRight
                        size={20}
                        className="mt-1 shrink-0 text-muted transition-transform group-hover:translate-x-1 group-hover:text-primary "
                      />
                    </div>
                    <p
                      className={`${typographyClassNames['label-01']} mt-5 uppercase text-muted`}
                    >
                      {option.eyebrow}
                    </p>
                    <h2
                      className={`${typographyClassNames['heading-03']} mt-2 text-foreground`}
                    >
                      {option.title}
                    </h2>
                    <p
                      className={`${typographyClassNames['body-01']} mt-3 flex-1 text-muted`}
                    >
                      {option.description}
                    </p>
                    <span
                      className={`${typographyClassNames['heading-01']} mt-6 inline-flex items-center gap-1 text-primary`}
                    >
                      Select option
                      <ArrowRight size={14} />
                    </span>
                  </div>
                </ClickableTile>
              );
            })}
          </div>
        </Coachmark>
      </ModalBody>
    </Modal>
  );
}
