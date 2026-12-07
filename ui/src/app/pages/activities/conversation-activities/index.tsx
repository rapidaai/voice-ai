import { FC, useEffect, useState } from 'react';
import { useCredential } from '@/hooks/use-credential';
import { useRapidaStore } from '@/stores/app';
import toast from 'react-hot-toast/headless';
import { AssistantConversationMessage } from '@rapidaai/react';
import {
  formatNanoToReadableMilli,
  toDate,
  toHumanReadableDateTime,
} from '@/utils/date';
import {
  getMetricValueOrDefault,
  getMetadataValueOrDefault,
  getTimeTakenMetric,
} from '@/utils/metadata';
import { useConversationLogPageStore } from '@/stores/activity/conversation-log.store';
import { Helmet } from '@/app/components/app-shell/helmet';
import {
  PageHeader,
  PageHeaderStickyToolbar,
} from '@/app/components/layout/page-header';
import { CONFIG } from '@/configs';
import { CarbonStatusIndicator } from '@/app/components/ui/feedback';
import SourceIndicator from '@/app/components/domain/indicators/source';
import { ConversationLogDialog } from '@/app/components/dialogs/activity/conversation-log-modal';
import { useGlobalNavigation } from '@/hooks/use-global-navigator';

import {
  Table,
  TableHead,
  TableRow,
  TableHeader,
  TableBody,
  TableCell,
  TableToolbar,
  TableToolbarContent,
  Loading,
  Tag,
  Link,
} from '@/app/components/ui/primitives/carbon';
import {
  IconOnlyButton,
  Pagination,
  Text,
  typographyClassNames,
} from '@/app/components/ui/primitives';
import {
  Download,
  Renew,
  View,
  Launch,
  DataCheck,
  Bot,
  User as UserIcon,
  Chat,
} from '@carbon/icons-react';
import { EmptyState } from '@/app/components/ui/feedback';
import { ConversationLogQuerySearch } from './conversation-query-search';
import { Access, ConsoleAccess } from '@/access';

export const ListingPage: FC<{}> = () => {
  const [userId, token, projectId] = useCredential();
  const rapidaContext = useRapidaStore();
  const [downloading, setDownloading] = useState(false);
  const conversationLogAction = useConversationLogPageStore();
  const navigation = useGlobalNavigation();

  const [currentActivity, setCurrentActivity] =
    useState<AssistantConversationMessage | null>(null);
  const [showLogModal, setShowLogModal] = useState(false);

  const [querySearchValue, setQuerySearchValue] = useState('');

  useEffect(() => {
    conversationLogAction.clear();
  }, []);

  const get = () => {
    rapidaContext.showLoader();
    conversationLogAction.getMessages(
      projectId,
      token,
      userId,
      (err: string) => {
        rapidaContext.hideLoader();
        toast.error(err);
      },
      (data: AssistantConversationMessage[]) => {
        rapidaContext.hideLoader();
      },
    );
  };

  useEffect(() => {
    get();
  }, [
    projectId,
    conversationLogAction.page,
    conversationLogAction.pageSize,
    JSON.stringify(conversationLogAction.criteria),
  ]);

  const csvEscape = (str: string): string => {
    return `"${str.replace(/"/g, '""')}"`;
  };

  const formatMetricMilliseconds = (value: string): string => {
    const numericValue = Number(value);
    if (!Number.isFinite(numericValue)) return value;
    return `${Number.isInteger(numericValue) ? numericValue : numericValue.toFixed(2)} ms`;
  };

  const getMetricDisplayValue = (
    row: AssistantConversationMessage,
    metricName: string,
    formatter: (value: string) => string = value => value,
  ): string => {
    const value = getMetricValueOrDefault(row.getMetricsList(), metricName, '');
    return value ? formatter(value) : '--';
  };

  const getLanguageDisplayValue = (
    row: AssistantConversationMessage,
  ): string => {
    const language = getMetadataValueOrDefault(
      row.getMetadataList(),
      'language',
      '',
    );
    return language || '--';
  };

  const onDownloadAllTraces = () => {
    setDownloading(true);
    const csvContent = [
      conversationLogAction.columns
        .filter(column => column.visible)
        .map(column => column.name)
        .join(','),
      ...conversationLogAction.assistantMessages.map(
        (row: AssistantConversationMessage) =>
          conversationLogAction.columns
            .filter(column => column.visible)
            .map(column => {
              switch (column.key) {
                case 'id':
                  return row.getId();
                case 'session_id':
                case 'assistant_conversation_id':
                  return row.getAssistantconversationid();
                case 'assistant_id':
                  return row.getAssistantid();
                case 'source':
                  return row.getSource();
                case 'role':
                  return csvEscape(row.getRole());
                case 'message':
                  return csvEscape(row.getBody());
                case 'created_date':
                  return row.getCreateddate()
                    ? toDate(row.getCreateddate()!)
                    : '';
                case 'status':
                  return row.getStatus();
                case 'stt.latency_ms':
                  return getMetricDisplayValue(
                    row,
                    'stt.latency_ms',
                    formatMetricMilliseconds,
                  );
                case 'agent.latency_ms':
                  return getMetricDisplayValue(
                    row,
                    'agent.latency_ms',
                    formatMetricMilliseconds,
                  );
                case 'agent.ttft_ms':
                  return getMetricDisplayValue(
                    row,
                    'agent.ttft_ms',
                    formatMetricMilliseconds,
                  );
                case 'tts.latency_ms':
                  return getMetricDisplayValue(
                    row,
                    'tts.latency_ms',
                    formatMetricMilliseconds,
                  );
                case 'eos.latency_ms':
                  return getMetricDisplayValue(
                    row,
                    'eos.latency_ms',
                    formatMetricMilliseconds,
                  );
                case 'time_taken':
                  return `${getTimeTakenMetric(row.getMetricsList()) / 1000000}ms`;
                case 'total_token':
                  return getMetricDisplayValue(row, 'agent.total_token');
                case 'language':
                  return getLanguageDisplayValue(row);
                default:
                  return '';
              }
            })
            .join(','),
      ),
    ].join('\n');
    const url = URL.createObjectURL(
      new Blob([csvContent], { type: 'text/csv;charset=utf-8;' }),
    );

    const link = document.createElement('a');
    link.href = url;
    link.setAttribute('download', projectId + '-trace-messages.csv');
    document.body.appendChild(link);
    setDownloading(false);

    link.click();
    document.body.removeChild(link);
    URL.revokeObjectURL(url);
  };

  const visibleColumns = conversationLogAction.columns.filter(c => c.visible);

  return (
    <>
      {currentActivity && (
        <ConversationLogDialog
          modalOpen={showLogModal}
          setModalOpen={setShowLogModal}
          currentAssistantMessage={currentActivity}
        />
      )}
      <div
        data-page-scroll
        className="flex min-h-0 flex-1 flex-col overflow-y-auto overflow-x-hidden"
      >
        <Helmet title="Conversation Logs" />
        <PageHeader
          eyebrow={
            <Text variant="label-01" className="text-primary">
              Observability
            </Text>
          }
          title="Conversation Logs"
          description="Review conversation events and message-level activity across assistants and deployments."
          contextualActions={
            <Text variant="label-01" className="text-muted tabular-nums">
              {conversationLogAction.assistantMessages.length} of{' '}
              {conversationLogAction.totalCount}
            </Text>
          }
        />

        {/* ── Carbon Toolbar ── */}
        <PageHeaderStickyToolbar>
          <TableToolbar>
            <TableToolbarContent>
              <ConversationLogQuerySearch
                value={querySearchValue}
                onChange={setQuerySearchValue}
                onApply={conversationLogAction.setCriterias}
              />
              <Access
                requirements={[ConsoleAccess.project.observability.export]}
              >
                <IconOnlyButton
                  kind="ghost"
                  size="lg"
                  renderIcon={Download}
                  iconDescription="Export as CSV"
                  isLoading={downloading}
                  onClick={() => onDownloadAllTraces()}
                />
              </Access>
              <IconOnlyButton
                kind="ghost"
                size="lg"
                renderIcon={Renew}
                iconDescription="Refresh"
                onClick={() => get()}
              />
            </TableToolbarContent>
          </TableToolbar>
        </PageHeaderStickyToolbar>

        {/* ── Table ── */}
        {rapidaContext.loading ? (
          <div className="flex items-center justify-center py-16">
            <Loading withOverlay={false} small />
          </div>
        ) : conversationLogAction.assistantMessages.length > 0 ? (
          <div className="shrink-0 overflow-x-auto">
            <Table className="min-w-max">
              <TableHead>
                <TableRow>
                  {visibleColumns.map(col => (
                    <TableHeader key={col.key}>{col.name}</TableHeader>
                  ))}
                </TableRow>
              </TableHead>
              <TableBody>
                {conversationLogAction.assistantMessages.map((row, idx) => (
                  <TableRow key={idx}>
                    {conversationLogAction.visibleColumn('id') && (
                      <TableCell
                        className={`${typographyClassNames['code-02']}`}
                      >
                        {row.getMessageid().split('-').pop()}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('version') && (
                      <TableCell
                        className={`${typographyClassNames['body-01']}`}
                      >
                        vrsn_{row.getAssistantprovidermodelid()}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn(
                      'assistant_conversation_id',
                    ) && (
                      <TableCell
                        className={`${typographyClassNames['body-01']}`}
                      >
                        <Access
                          requirements={[
                            ConsoleAccess.project.resources.read,
                            ConsoleAccess.project.conversations.read,
                          ]}
                          fallback={row.getAssistantconversationid()}
                        >
                          <Link
                            href={`/deployment/assistant/${row.getAssistantid()}/sessions/${row.getAssistantconversationid()}`}
                            className={`${typographyClassNames['body-01']} inline-flex! items-center gap-1`}
                          >
                            <span>{row.getAssistantconversationid()}</span>
                            <Launch size={12} />
                          </Link>
                        </Access>
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('assistant_id') && (
                      <TableCell
                        className={`${typographyClassNames['body-01']}`}
                      >
                        <Access
                          requirements={[ConsoleAccess.project.resources.read]}
                          fallback={row.getAssistantid()}
                        >
                          <Link
                            href={`/deployment/assistant/${row.getAssistantid()}`}
                            className={`${typographyClassNames['body-01']} inline-flex! items-center gap-1`}
                          >
                            <span>{row.getAssistantid()}</span>
                            <Launch size={12} />
                          </Link>
                        </Access>
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('source') && (
                      <TableCell
                        className={`${typographyClassNames['body-01']}`}
                      >
                        <SourceIndicator source={row.getSource()} />
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('role') && (
                      <TableCell
                        className={`${typographyClassNames['body-01']}`}
                      >
                        {row.getRole() ? (
                          <Tag
                            size="md"
                            type={
                              row.getRole().toLowerCase() === 'assistant'
                                ? 'blue'
                                : 'cool-gray'
                            }
                          >
                            <span
                              className={`${typographyClassNames['body-01']} flex items-center gap-1.5`}
                            >
                              {row.getRole().toLowerCase() === 'assistant' ? (
                                <Bot size={16} />
                              ) : (
                                <UserIcon size={16} />
                              )}
                              {row.getRole().toLowerCase() === 'assistant'
                                ? 'Assistant'
                                : 'User'}
                            </span>
                          </Tag>
                        ) : (
                          <span
                            className={`${typographyClassNames['body-01']} text-muted`}
                          >
                            N/A
                          </span>
                        )}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('message') && (
                      <TableCell
                        className={`${typographyClassNames['body-01']} max-w-75`}
                      >
                        {row.getBody() ? (
                          <p
                            className={`${typographyClassNames['body-01']} line-clamp-2`}
                          >
                            {row.getBody()}
                          </p>
                        ) : (
                          <span
                            className={`${typographyClassNames['body-01']} text-muted`}
                          >
                            N/A
                          </span>
                        )}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('created_date') && (
                      <TableCell
                        className={`${typographyClassNames['body-01']} whitespace-nowrap`}
                      >
                        {row.getCreateddate() &&
                          toHumanReadableDateTime(row.getCreateddate()!)}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('action') && (
                      <TableCell
                        className={`${typographyClassNames['body-01']}`}
                      >
                        <div className="flex items-center gap-0">
                          <IconOnlyButton
                            kind="ghost"
                            size="md"
                            renderIcon={View}
                            iconDescription="View detail"
                            onClick={() => {
                              setCurrentActivity(row);
                              setShowLogModal(true);
                            }}
                          />
                          {CONFIG.workspace.features?.telemetry !== false && (
                            <IconOnlyButton
                              kind="ghost"
                              size="md"
                              renderIcon={DataCheck}
                              iconDescription="View telemetry"
                              onClick={() =>
                                navigation.goToMessageTelemetry(
                                  row.getMessageid(),
                                )
                              }
                            />
                          )}
                          <Access
                            requirements={[
                              ConsoleAccess.project.resources.read,
                              ConsoleAccess.project.conversations.read,
                            ]}
                          >
                            <IconOnlyButton
                              kind="ghost"
                              size="md"
                              renderIcon={Launch}
                              iconDescription="View conversation"
                              onClick={() => {
                                navigation.goToAssistantSession(
                                  row.getAssistantid(),
                                  row.getAssistantconversationid(),
                                );
                              }}
                            />
                          </Access>
                        </div>
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('status') && (
                      <TableCell
                        className={`${typographyClassNames['body-01']}`}
                      >
                        <CarbonStatusIndicator
                          state={
                            row.getRole()?.toLowerCase() === 'assistant'
                              ? getMetricValueOrDefault(
                                  row.getMetricsList(),
                                  'assistant_turn',
                                  row.getStatus(),
                                )
                              : row.getRole()?.toLowerCase() === 'user'
                                ? getMetricValueOrDefault(
                                    row.getMetricsList(),
                                    'user_turn',
                                    row.getStatus(),
                                  )
                                : row.getStatus()
                          }
                        />
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('time_taken') && (
                      <TableCell
                        className={`${typographyClassNames['code-02']}`}
                      >
                        {formatNanoToReadableMilli(
                          getTimeTakenMetric(row.getMetricsList()),
                        )}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('stt.latency_ms') && (
                      <TableCell
                        className={`${typographyClassNames['code-02']}`}
                      >
                        {getMetricDisplayValue(
                          row,
                          'stt.latency_ms',
                          formatMetricMilliseconds,
                        )}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn(
                      'agent.latency_ms',
                    ) && (
                      <TableCell
                        className={`${typographyClassNames['code-02']}`}
                      >
                        {getMetricDisplayValue(
                          row,
                          'agent.latency_ms',
                          formatMetricMilliseconds,
                        )}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('agent.ttft_ms') && (
                      <TableCell
                        className={`${typographyClassNames['code-02']}`}
                      >
                        {getMetricDisplayValue(
                          row,
                          'agent.ttft_ms',
                          formatMetricMilliseconds,
                        )}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('tts.latency_ms') && (
                      <TableCell
                        className={`${typographyClassNames['code-02']}`}
                      >
                        {getMetricDisplayValue(
                          row,
                          'tts.latency_ms',
                          formatMetricMilliseconds,
                        )}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('eos.latency_ms') && (
                      <TableCell
                        className={`${typographyClassNames['code-02']}`}
                      >
                        {getMetricDisplayValue(
                          row,
                          'eos.latency_ms',
                          formatMetricMilliseconds,
                        )}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('total_token') && (
                      <TableCell
                        className={`${typographyClassNames['body-01']} tabular-nums`}
                      >
                        {getMetricDisplayValue(row, 'agent.total_token')}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('language') && (
                      <TableCell
                        className={`${typographyClassNames['body-01']}`}
                      >
                        {getLanguageDisplayValue(row)}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn('user_feedback') && (
                      <TableCell
                        className={`${typographyClassNames['body-01']}`}
                      >
                        {getMetricValueOrDefault(
                          row.getMetricsList(),
                          'custom.feedback',
                          '__',
                        )}
                      </TableCell>
                    )}
                    {conversationLogAction.visibleColumn(
                      'user_text_feedback',
                    ) && (
                      <TableCell
                        className={`${typographyClassNames['body-01']}`}
                      >
                        {getMetricValueOrDefault(
                          row.getMetricsList(),
                          'custom.feedback_text',
                          '--',
                        )}
                      </TableCell>
                    )}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        ) : (
          <EmptyState
            icon={Chat}
            title="No conversation logs found"
            subtitle="Messages exchanged between users and your assistants will appear here as conversations take place."
          />
        )}

        {/* ── Pagination ── */}
        {conversationLogAction.assistantMessages.length > 0 && (
          <Pagination
            sticky
            totalItems={conversationLogAction.totalCount}
            page={conversationLogAction.page}
            pageSize={conversationLogAction.pageSize}
            pageSizes={[10, 20, 25, 50, 100]}
            onChange={({ page: p, pageSize: ps }) => {
              if (ps !== conversationLogAction.pageSize) {
                conversationLogAction.setPageSize(ps);
              } else {
                conversationLogAction.setPage(p);
              }
            }}
          />
        )}
      </div>
    </>
  );
};
