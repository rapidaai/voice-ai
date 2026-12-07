import { useCredential } from '@/hooks/use-credential';
import {
  AssistantConversation,
  AssistantConversationMessage,
} from '@rapidaai/react';
import { FC, useCallback, useContext, useEffect, useRef } from 'react';
import { AssistantChatContext } from '@/stores/assistant/assistant-chat.store';
import { useBoolean } from 'ahooks';
import { SectionLoader } from '@/app/components/ui/feedback';
import { Renew, Download, Chat } from '@carbon/icons-react';
import {
  GhostButton,
  typographyClassNames,
} from '@/app/components/ui/primitives';
import { Tag, DefinitionTooltip } from '@/app/components/ui/primitives/carbon';
import { Access, ConsoleAccess } from '@/access';
import { getStatusMetric } from '@/utils/metadata';
import { CarbonStatusIndicator } from '@/app/components/ui/feedback';
import { toHumanReadableDateTime } from '@/utils/date';
import { AudioPlayer } from '@/app/components/ui/composites/audio-player';
import { RichTextContent } from '@/app/components/ui/composites';
import { getRoleVisual } from '@/app/pages/assistant/view/conversations/conversation-messages.helpers';
import { SessionEmptyState } from './session-empty-state';

export const ConversationMessages: FC<{
  conversation: AssistantConversation;
  assistantId: string;
  conversationId: string;
}> = ({ conversation, conversationId, assistantId }) => {
  const [userId, token, projectId] = useCredential();
  const [loading, { setTrue: showLoader, setFalse: hideLoader }] =
    useBoolean(false);

  const {
    conversations,
    onGetConversationMessages,
    onChangeConversationMessages,
  } = useContext(AssistantChatContext);

  const ctrRef = useRef<HTMLDivElement>(null);

  const get = () => {
    showLoader();
    onGetConversationMessages(
      assistantId,
      conversationId,
      projectId,
      token,
      userId,
      () => hideLoader(),
      callbackOnGetConversationMessages,
    );
  };

  useEffect(() => {
    get();
  }, [assistantId, conversationId]);

  const callbackOnGetConversationMessages = useCallback(
    (msgs: Array<AssistantConversationMessage>) => {
      onChangeConversationMessages(msgs);
      scrollTo(ctrRef);
      hideLoader();
    },
    [],
  );

  const scrollTo = ref => {
    setTimeout(
      () =>
        ref.current?.scrollIntoView({ inline: 'center', behavior: 'smooth' }),
      777,
    );
  };

  function csvEscape(str: string): string {
    return `"${str.replace(/"/g, '""')}"`;
  }

  const downloadAllMessages = () => {
    const csvContent = [
      'role,message',
      ...conversations.flatMap((row: AssistantConversationMessage) => [
        `${row.getRole()},${csvEscape(row.getBody())}`,
      ]),
    ].join('\n');
    const url = URL.createObjectURL(
      new Blob([csvContent], { type: 'text/csv;charset=utf-8;' }),
    );
    const link = document.createElement('a');
    link.href = url;
    link.setAttribute('download', conversationId + '-messages.csv');
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    URL.revokeObjectURL(url);
  };

  if (loading) {
    return (
      <div className="h-full flex flex-col items-center justify-center">
        <SectionLoader />
      </div>
    );
  }

  return (
    <div className="flex-1 flex flex-col h-full relative" ref={ctrRef}>
      {/* Recordings */}
      {conversation.getRecordingsList().map((x, idx) => (
        <div key={idx}>
          <div className="flex items-center h-8 px-4 border-b border-border-subtle bg-layer shrink-0">
            <p
              className={`${typographyClassNames['label-01']} uppercase text-muted`}
            >
              Recording {idx + 1}
            </p>
          </div>
          <AudioPlayer recording={x} />
        </div>
      ))}

      <div className="flex items-center justify-between h-10 px-4 border-b border-border-subtle sticky top-0 z-[2] shrink-0 bg-surface ">
        <span
          className={`${typographyClassNames['label-01']} uppercase text-muted`}
        >
          {conversations.length}{' '}
          {conversations.length === 1 ? 'message' : 'messages'}
        </span>
        <div className="flex items-center gap-2">
          <CarbonStatusIndicator
            state={getStatusMetric(conversation.getMetricsList())}
          />
          <div className="w-px h-4 bg-layer " />
          <GhostButton
            size="sm"
            hasIconOnly
            renderIcon={Renew}
            iconDescription="Refresh"
            onClick={get}
          />
          <div className="w-px h-4 bg-layer " />
          <Access requirements={[ConsoleAccess.project.conversations.export]}>
            <GhostButton
              size="sm"
              hasIconOnly
              renderIcon={Download}
              iconDescription="Export CSV"
              onClick={downloadAllMessages}
            />
          </Access>
        </div>
      </div>

      {/* ── Empty state ── */}
      {conversations.length === 0 && (
        <SessionEmptyState
          icon={Chat}
          title="No messages available"
          description="This session does not contain any messages."
        />
      )}

      <ul className="divide-y divide-border-subtle ">
        {conversations.map((x, idx) => {
          const visual = getRoleVisual(x.getRole());

          return (
            <li key={idx} className="bg-surface ">
              <div className="w-full">
                <div className="bg-surface ">
                  <div className="px-4 py-2 flex items-center gap-2">
                    <p
                      className={`${typographyClassNames['label-01']} uppercase text-muted`}
                    >
                      {visual.label}
                    </p>
                    <p
                      className={`${typographyClassNames['label-01']} ml-auto text-muted`}
                    >
                      {toHumanReadableDateTime(x.getCreateddate()!)}
                    </p>
                  </div>

                  <RichTextContent className="px-4 pb-3">
                    {x.getBody() || '-'}
                  </RichTextContent>
                  <div className="px-4 py-2 flex flex-wrap items-center gap-1.5">
                    {x
                      .getMetricsList()
                      ?.filter(m => m?.getName)
                      .map((m, mi) => {
                        const key = m.getName?.() || m.getName?.() || '';
                        const val = m.getValue?.() || '';
                        const displayVal = key.includes('latency')
                          ? `${val} ms`
                          : val;
                        return (
                          <DefinitionTooltip
                            key={mi}
                            definition={`${key}: ${val}`}
                            openOnHover
                          >
                            <Tag size="sm" type="gray" className="!cursor-help">
                              {key}: {displayVal}
                            </Tag>
                          </DefinitionTooltip>
                        );
                      })}
                    {x
                      .getMetadataList()
                      ?.filter(m => m?.getKey)
                      .map((m, mi) => {
                        const key = m.getKey();
                        const val = m.getValue();
                        const tagType =
                          key === 'language' || key === 'language_code'
                            ? 'warm-gray'
                            : 'cool-gray';
                        return (
                          <DefinitionTooltip
                            key={`md-${mi}`}
                            definition={`${key}: ${val}`}
                            openOnHover
                          >
                            <Tag
                              size="sm"
                              type={tagType}
                              className="!cursor-help"
                            >
                              {key}: {val}
                            </Tag>
                          </DefinitionTooltip>
                        );
                      })}
                  </div>
                </div>
              </div>
            </li>
          );
        })}
      </ul>
    </div>
  );
};
