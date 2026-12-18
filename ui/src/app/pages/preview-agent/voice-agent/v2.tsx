import {
  type KeyboardEvent as ReactKeyboardEvent,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import { Navigate, useNavigate, useParams } from 'react-router-dom';
import {
  ArrowLeft,
  Model,
  StopFilledAlt,
  VoiceMode,
} from '@carbon/icons-react';
import {
  CarbonTheme,
  ChatCustomElement,
  CornersType,
  MessageInputType,
  MessageResponseTypes,
  type ChatInstance,
  type CustomSendMessageOptions,
  type HistoryItem,
  type MessageRequest,
  WriteableElementName,
} from '@carbon/ai-chat';
import {
  AgentConfig,
  type Assistant,
  Channel,
  InputOptions,
  StringToAny,
  VoiceAgent,
} from '@rapidaai/react';
import {
  HeaderGlobalAction,
  HeaderGlobalBar,
  HeaderName,
  InlineNotification,
  Toggletip as CarbonToggletip,
  ToggletipActions,
  ToggletipButton,
  ToggletipContent,
} from '@/app/components/ui/primitives/carbon';
import {
  DangerGhostButton,
  IconOnlyButton,
  PrimaryButton,
  Text,
  typographyClassNames,
} from '@/app/components/ui/primitives';
import { CompactPageHeader } from '@/app/components/layout/compact-page-header';
import { ConfirmDialog } from '@/app/components/dialogs/shared';
import { createVoiceAgentDebuggerConnection } from '@/clients/runtime.client';
import { useCurrentCredential } from '@/hooks/use-credential';
import { useTheme } from '@/theme/theme-provider';
import { InputVarType } from '@/models/common';
import { cn } from '@/utils';
import { PreviewAgentHeader } from './preview-agent-header';
import {
  buildSessionConfigurationSections,
  SessionConfigurationPanel,
  type PromptVariable,
} from './session-configuration-panel';
import {
  VoiceComposerActions,
  VoiceComposerControls,
  type VoicePhase,
} from './voice-session-controls';

const Toggletip =
  (CarbonToggletip as unknown as { default?: typeof CarbonToggletip })
    .default ?? CarbonToggletip;

const CHAT_BOT_NAME = 'Bot';

type ActiveAssistantStream = {
  responseId: string;
  itemId: string;
  requestId?: string;
  text: string;
};

export function PreviewVoiceAgentV2({
  embedded = false,
}: {
  embedded?: boolean;
}) {
  const { assistantId } = useParams();
  const { user, authId, token, projectId } = useCurrentCredential();

  if (!assistantId || !user?.name) {
    return <Navigate to="/404" replace />;
  }

  return (
    <PreviewVoiceAgentV2Workspace
      assistantId={assistantId}
      userName={user.name}
      authId={authId}
      token={token}
      projectId={projectId}
      embedded={embedded}
    />
  );
}

function PreviewVoiceAgentV2Workspace({
  assistantId,
  userName,
  authId,
  token,
  projectId,
  embedded,
}: {
  assistantId: string;
  userName: string;
  authId: string;
  token: string;
  projectId: string;
  embedded: boolean;
}) {
  const navigate = useNavigate();
  const { resolvedMode } = useTheme();
  const chatBackgroundColor = 'var(--color-surface)';
  const chatContainerRef = useRef<HTMLDivElement>(null);
  const conversationRef = useRef<HTMLElement>(null);
  const panelRef = useRef<HTMLElement>(null);
  const panelTriggerRef = useRef<HTMLButtonElement | null>(null);
  const chatInstanceRef = useRef<ChatInstance | null>(null);
  const pendingRequestIdsRef = useRef<string[]>([]);
  const assistantRequestIdsRef = useRef<Map<string, string | undefined>>(
    new Map(),
  );
  const activeAssistantStreamsRef = useRef<Map<string, ActiveAssistantStream>>(
    new Map(),
  );
  const pendingVoiceTranscriptsRef = useRef<Map<string, string>>(new Map());
  const displayedVoiceTranscriptIdsRef = useRef<Set<string>>(new Set());
  const pendingVoiceConnectionRef = useRef<Promise<void> | null>(null);
  const pendingTextTransitionRef = useRef<Promise<void> | null>(null);
  const runtimeResetRef = useRef<Promise<void> | null>(null);
  const isRuntimeResettingRef = useRef(false);
  const isVoiceRequestedRef = useRef(false);
  const argumentsRequireReconnectRef = useRef(false);
  const sessionGenerationRef = useRef(0);
  const responseSequence = useRef(0);
  const voiceAgent = useMemo(
    () =>
      new VoiceAgent(
        createVoiceAgentDebuggerConnection({
          token,
          userId: authId,
          projectId,
        }),
        new AgentConfig(
          assistantId,
          new InputOptions([Channel.Audio, Channel.Text], Channel.Text),
        )
          .setUserIdentifier(authId, userName)
          .addKeywords([userName])
          .addMetadata('authId', StringToAny(authId))
          .addMetadata('projectId', StringToAny(projectId)),
      ),
    [assistantId, authId, projectId, token, userName],
  );
  const [assistant, setAssistant] = useState<Assistant | null>(null);
  const [isOverlayPanel, setIsOverlayPanel] = useState(
    () =>
      typeof window !== 'undefined' &&
      window.matchMedia('(max-width: 1055px)').matches,
  );
  const [isConfigurationOpen, setIsConfigurationOpen] = useState(
    () => !isOverlayPanel,
  );
  const [isSessionConnected, setIsSessionConnected] = useState(false);
  const [voicePhase, setVoicePhase] = useState<VoicePhase>('idle');
  const [isVoiceMuted, setIsVoiceMuted] = useState(false);
  const [isEndConfirmationOpen, setIsEndConfirmationOpen] = useState(false);
  const [runtimeError, setRuntimeError] = useState('');
  const [promptVariables, setPromptVariables] = useState<PromptVariable[]>([]);

  const configurationSections = useMemo(
    () => buildSessionConfigurationSections(assistant),
    [assistant],
  );

  const handleRuntimeError = useCallback((error: unknown) => {
    setRuntimeError(
      error instanceof Error && error.message
        ? error.message
        : 'The voice session could not complete this action.',
    );
  }, []);

  const clearPendingResponseTracking = useCallback(() => {
    pendingRequestIdsRef.current = [];
    assistantRequestIdsRef.current.clear();
  }, []);

  const clearConversationTracking = useCallback(() => {
    clearPendingResponseTracking();
    pendingVoiceTranscriptsRef.current.clear();
    displayedVoiceTranscriptIdsRef.current.clear();
  }, [clearPendingResponseTracking]);

  const resetRuntime = useCallback(() => {
    if (runtimeResetRef.current) return runtimeResetRef.current;

    const pendingVoiceConnection = pendingVoiceConnectionRef.current;
    isRuntimeResettingRef.current = true;
    const reset = (async () => {
      try {
        try {
          await voiceAgent.disconnect();
        } finally {
          if (pendingVoiceConnection) {
            await pendingVoiceConnection.catch(() => undefined);
            await voiceAgent.disconnect();
          }
        }
      } finally {
        voiceAgent.unmute();
        voiceAgent.agentConfiguration.inputOptions.channel = Channel.Text;
        voiceAgent.agentConfiguration.outputOptions.channel = Channel.Text;
      }
    })();
    runtimeResetRef.current = reset;
    const clearReset = () => {
      if (runtimeResetRef.current === reset) {
        runtimeResetRef.current = null;
        isRuntimeResettingRef.current = false;
      }
    };
    reset.then(clearReset, clearReset);
    return reset;
  }, [voiceAgent]);

  const applyPendingArguments = useCallback(async () => {
    const activeReset = runtimeResetRef.current;
    if (activeReset) await activeReset;
    if (!argumentsRequireReconnectRef.current) return;
    if (voiceAgent.isConnected || pendingVoiceConnectionRef.current) {
      await resetRuntime();
    }
    argumentsRequireReconnectRef.current = false;
  }, [resetRuntime, voiceAgent]);

  const switchToTextInput = useCallback(() => {
    if (pendingTextTransitionRef.current) {
      return pendingTextTransitionRef.current;
    }
    if (voiceAgent.agentConfiguration.inputOptions.channel !== Channel.Audio) {
      return Promise.resolve();
    }

    isVoiceRequestedRef.current = false;
    pendingVoiceTranscriptsRef.current.clear();
    const transition = (async () => {
      try {
        await voiceAgent.setInputChannel(Channel.Text);
        setVoicePhase('idle');
        setIsVoiceMuted(false);
      } catch (error) {
        let transitionError = error;
        try {
          await resetRuntime();
        } catch (resetError) {
          transitionError = resetError;
        }
        setIsSessionConnected(false);
        setVoicePhase('idle');
        setIsVoiceMuted(false);
        handleRuntimeError(transitionError);
        throw transitionError;
      }
    })();
    pendingTextTransitionRef.current = transition;
    const clearTransition = () => {
      if (pendingTextTransitionRef.current === transition) {
        pendingTextTransitionRef.current = null;
      }
    };
    transition.then(clearTransition, clearTransition);
    return transition;
  }, [handleRuntimeError, resetRuntime, voiceAgent]);

  const loadConversationHistory = useCallback(
    async (instance: ChatInstance): Promise<HistoryItem[]> => {
      chatInstanceRef.current = instance;
      return [];
    },
    [],
  );

  const makeTranscriptFocusable = useCallback(() => {
    const chatElement =
      chatContainerRef.current?.querySelector<HTMLElement>('cds-aichat-react');
    const transcript = chatElement?.shadowRoot?.querySelector<HTMLElement>(
      '.cds-aichat--messages__wrapper',
    );
    transcript?.setAttribute('tabindex', '0');
  }, []);

  const stopAssistantStreams = useCallback(async () => {
    const instance = chatInstanceRef.current;
    const streams = Array.from(activeAssistantStreamsRef.current.entries());
    activeAssistantStreamsRef.current.clear();
    if (!instance) return;

    await Promise.all(
      streams.map(([, stream]) =>
        instance.messaging.addMessageChunk({
          streaming_metadata: { response_id: stream.responseId },
          final_response: {
            id: stream.responseId,
            request_id: stream.requestId,
            output: {
              generic: [
                {
                  response_type: MessageResponseTypes.TEXT,
                  text: stream.text,
                  streaming_metadata: {
                    id: stream.itemId,
                    stream_stopped: true,
                  },
                },
              ],
            },
          },
        }),
      ),
    );
  }, []);

  useEffect(() => {
    const panelMediaQuery = window.matchMedia('(max-width: 1055px)');
    const updatePanelMode = () => setIsOverlayPanel(panelMediaQuery.matches);
    updatePanelMode();
    panelMediaQuery.addEventListener('change', updatePanelMode);

    return () => {
      panelMediaQuery.removeEventListener('change', updatePanelMode);
    };
  }, []);

  useEffect(() => {
    let isActive = true;
    setAssistant(null);
    setPromptVariables([]);
    setRuntimeError('');

    voiceAgent
      .getAssistant()
      .then(response => {
        if (!isActive) return;
        const loadedAssistant = response.getSuccess()
          ? response.getData()
          : null;
        if (!loadedAssistant) {
          setRuntimeError('Unable to load assistant configuration.');
          return;
        }

        setAssistant(loadedAssistant);
        const variables =
          loadedAssistant
            .getAssistantprovidermodel()
            ?.getTemplate()
            ?.getPromptvariablesList() ?? [];
        setPromptVariables(
          variables.map(variable => ({
            name: variable.getName(),
            type: variable.getType() || InputVarType.stringInput,
            value: variable.getDefaultvalue(),
          })),
        );
        variables.forEach(variable => {
          if (variable.getDefaultvalue()) {
            voiceAgent.agentConfiguration.addArgument(
              variable.getName(),
              variable.getDefaultvalue(),
            );
          }
        });
      })
      .catch(() => {
        if (isActive) {
          setRuntimeError('Unable to load assistant configuration.');
        }
      });

    return () => {
      isActive = false;
    };
  }, [voiceAgent]);

  useEffect(() => {
    let isActive = true;
    const handleConnectionState = (state: string) => {
      if (!isActive) return;
      const isVoiceConnection =
        isVoiceRequestedRef.current &&
        voiceAgent.agentConfiguration.inputOptions.channel === Channel.Audio;
      if (state === 'connecting' && isVoiceConnection) {
        setVoicePhase('connecting');
      } else if (state === 'connected' && isVoiceConnection) {
        setVoicePhase('listening');
      }
      if (state === 'connected') {
        setIsSessionConnected(true);
      } else if (state === 'disconnected') {
        if (!isRuntimeResettingRef.current) {
          isVoiceRequestedRef.current = false;
        }
        clearConversationTracking();
        setIsSessionConnected(false);
        if (!pendingTextTransitionRef.current) {
          setVoicePhase('idle');
          setIsVoiceMuted(false);
        }
        void stopAssistantStreams().catch(handleRuntimeError);
      }
    };
    const handleAgentError = (_type: string, error: string) => {
      if (!isActive) return;
      if (voiceAgent.isConnected) {
        clearPendingResponseTracking();
        if (
          voiceAgent.agentConfiguration.inputOptions.channel === Channel.Text
        ) {
          isVoiceRequestedRef.current = false;
          setVoicePhase('idle');
        }
        setRuntimeError(error || 'The current action could not be completed.');
        return;
      }
      isVoiceRequestedRef.current = false;
      clearConversationTracking();
      setIsSessionConnected(false);
      voiceAgent.agentConfiguration.inputOptions.channel = Channel.Text;
      voiceAgent.agentConfiguration.outputOptions.channel = Channel.Text;
      setVoicePhase('idle');
      setIsVoiceMuted(false);
      setRuntimeError(error || 'Voice session failed.');
      void stopAssistantStreams().catch(handleRuntimeError);
    };
    const handleInputChannelChange = (channel: string) => {
      if (!isActive) return;
      if (
        channel === Channel.Audio &&
        voiceAgent.isConnected &&
        isVoiceRequestedRef.current
      ) {
        setVoicePhase('listening');
        return;
      }
      if (channel === Channel.Text) {
        const didVoiceDrop =
          isVoiceRequestedRef.current && voiceAgent.isConnected;
        isVoiceRequestedRef.current = false;
        setVoicePhase('idle');
        if (didVoiceDrop) {
          setRuntimeError(
            'Voice disconnected. You can keep chatting by text or try voice again.',
          );
        }
      }
    };
    const handleMuteState = (isMuted: boolean) => {
      if (isActive) setIsVoiceMuted(isMuted);
    };

    voiceAgent.on('onConnectionStateEvent', handleConnectionState);
    voiceAgent.on('onErrorEvent', handleAgentError);
    voiceAgent.on('onInputChannelChangeEvent', handleInputChannelChange);
    voiceAgent.on('onMuteStateEvent', handleMuteState);

    const displayVoiceTranscript = (
      instance: ChatInstance,
      transcriptId: string,
      text: string,
    ) => {
      pendingVoiceTranscriptsRef.current.delete(transcriptId);
      if (displayedVoiceTranscriptIdsRef.current.has(transcriptId)) return;

      displayedVoiceTranscriptIdsRef.current.add(transcriptId);
      pendingRequestIdsRef.current.push(transcriptId);
      void instance
        .send({
          id: transcriptId,
          input: {
            message_type: MessageInputType.TEXT,
            text,
          },
        })
        .catch(error => {
          pendingRequestIdsRef.current = pendingRequestIdsRef.current.filter(
            requestId => requestId !== transcriptId,
          );
          handleRuntimeError(error);
        });
    };

    voiceAgent.registerCallback({
      onAssistantMessage: message => {
        if (!isActive || !message) return;
        const instance = chatInstanceRef.current;
        if (!instance) return;

        pendingVoiceTranscriptsRef.current.forEach((text, transcriptId) => {
          displayVoiceTranscript(instance, transcriptId, text);
        });

        const runtimeResponseId =
          message.id || `runtime-response-${++responseSequence.current}`;
        const getRequestId = () => {
          if (!assistantRequestIdsRef.current.has(runtimeResponseId)) {
            assistantRequestIdsRef.current.set(
              runtimeResponseId,
              pendingRequestIdsRef.current.shift(),
            );
          }
          return assistantRequestIdsRef.current.get(runtimeResponseId);
        };
        if (message.completed === false) {
          const chunkText = message.messageText || '';
          if (!chunkText) return;

          let stream = activeAssistantStreamsRef.current.get(runtimeResponseId);
          if (!stream) {
            const responseId = `assistant-response-${++responseSequence.current}`;
            stream = {
              responseId,
              itemId: `${responseId}-text`,
              requestId: getRequestId(),
              text: '',
            };
            activeAssistantStreamsRef.current.set(runtimeResponseId, stream);
          }
          stream.text += chunkText;
          void instance.messaging
            .addMessageChunk({
              streaming_metadata: { response_id: stream.responseId },
              partial_item: {
                response_type: MessageResponseTypes.TEXT,
                text: chunkText,
                streaming_metadata: { id: stream.itemId },
              },
            })
            .catch(handleRuntimeError);
          return;
        }

        const storedMessage = [...voiceAgent.messages]
          .reverse()
          .find(
            current => current.id === message.id && current.role === 'system',
          );
        const stream = activeAssistantStreamsRef.current.get(runtimeResponseId);
        const completedText = message.messageText?.trim() || '';
        const storedText = storedMessage?.messages.join('') || '';
        const text = stream
          ? !completedText
            ? storedText || stream.text
            : completedText.startsWith(stream.text)
              ? completedText
              : stream.text.endsWith(completedText)
                ? stream.text
                : `${stream.text}${completedText}`
          : completedText || storedText;
        if (!text) return;

        const requestId = stream?.requestId ?? getRequestId();
        if (stream) {
          activeAssistantStreamsRef.current.delete(runtimeResponseId);
          void instance.messaging
            .addMessageChunk({
              streaming_metadata: { response_id: stream.responseId },
              final_response: {
                id: stream.responseId,
                request_id: requestId,
                output: {
                  generic: [
                    {
                      response_type: MessageResponseTypes.TEXT,
                      text,
                      streaming_metadata: { id: stream.itemId },
                    },
                  ],
                },
              },
            })
            .catch(handleRuntimeError);
          return;
        }

        const responseId = `assistant-response-${++responseSequence.current}`;
        void instance.messaging
          .addMessage({
            id: responseId,
            request_id: requestId,
            output: {
              generic: [
                {
                  response_type: MessageResponseTypes.TEXT,
                  text,
                },
              ],
            },
          })
          .catch(handleRuntimeError);
      },
      onUserMessage: message => {
        if (
          !isActive ||
          !message ||
          !message.messageText?.trim() ||
          voiceAgent.agentConfiguration.inputOptions.channel !== Channel.Audio
        ) {
          return;
        }
        const instance = chatInstanceRef.current;
        if (!instance) return;

        const transcriptId = message.id;
        if (displayedVoiceTranscriptIdsRef.current.has(transcriptId)) return;

        const text = message.messageText.trim();
        pendingVoiceTranscriptsRef.current.set(transcriptId, text);
        if (message.completed === false) return;

        displayVoiceTranscript(instance, transcriptId, text);
      },
      onConversationError: error => {
        if (!isActive) return;
        setRuntimeError(
          error.message || 'The current action could not be completed.',
        );
      },
    });

    return () => {
      isActive = false;
      voiceAgent.off('onConnectionStateEvent', handleConnectionState);
      voiceAgent.off('onErrorEvent', handleAgentError);
      voiceAgent.off('onInputChannelChangeEvent', handleInputChannelChange);
      voiceAgent.off('onMuteStateEvent', handleMuteState);
    };
  }, [
    clearConversationTracking,
    clearPendingResponseTracking,
    handleRuntimeError,
    stopAssistantStreams,
    voiceAgent,
  ]);

  useEffect(
    () => () => {
      chatInstanceRef.current = null;
      sessionGenerationRef.current += 1;
      isVoiceRequestedRef.current = false;
      clearConversationTracking();
      voiceAgent.agentConfiguration.inputOptions.channel = Channel.Text;
      voiceAgent.agentConfiguration.outputOptions.channel = Channel.Text;
      void resetRuntime();
    },
    [clearConversationTracking, resetRuntime, voiceAgent],
  );

  useEffect(() => {
    const conversation = conversationRef.current;
    if (!conversation) return;

    if (isConfigurationOpen && isOverlayPanel) {
      conversation.setAttribute('inert', '');
      window.requestAnimationFrame(() => {
        panelRef.current?.querySelector<HTMLButtonElement>('button')?.focus();
      });
      return () => conversation.removeAttribute('inert');
    }

    conversation.removeAttribute('inert');
  }, [isConfigurationOpen, isOverlayPanel]);

  const sendRuntimeMessage = useCallback(
    async (
      request: MessageRequest,
      options: CustomSendMessageOptions,
      instance: ChatInstance,
    ) => {
      if (options.signal.aborted) return;

      chatInstanceRef.current = instance;
      if (request.history?.is_welcome_request) {
        await instance.messaging.addMessage({
          id: request.id ? `welcome-${request.id}` : 'debugger-welcome',
          request_id: request.id,
          output: {
            generic: [
              {
                response_type: MessageResponseTypes.TEXT,
                text: 'Hello! How can I help you today?',
              },
            ],
          },
        });
        return;
      }

      const message = request.input.text?.trim();
      if (!message) return;

      if (request.id && displayedVoiceTranscriptIdsRef.current.has(request.id))
        return;

      const sessionGeneration = sessionGenerationRef.current;
      setRuntimeError('');
      try {
        await applyPendingArguments();
        if (
          options.signal.aborted ||
          sessionGeneration !== sessionGenerationRef.current
        )
          return;
        await switchToTextInput();
        if (
          options.signal.aborted ||
          sessionGeneration !== sessionGenerationRef.current
        )
          return;
        if (request.id) pendingRequestIdsRef.current.push(request.id);
        await voiceAgent.onSendText(message);
      } catch (error) {
        pendingRequestIdsRef.current = pendingRequestIdsRef.current.filter(
          requestId => requestId !== request.id,
        );
        throw error;
      }
    },
    [applyPendingArguments, switchToTextInput, voiceAgent],
  );

  const closePanel = useCallback(() => {
    setIsConfigurationOpen(false);
    window.requestAnimationFrame(() => panelTriggerRef.current?.focus());
  }, []);

  const toggleConfiguration = useCallback(() => {
    if (isConfigurationOpen) {
      closePanel();
      return;
    }
    setIsConfigurationOpen(true);
  }, [closePanel, isConfigurationOpen]);

  useEffect(() => {
    if (!isConfigurationOpen || !isOverlayPanel) return;

    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      event.preventDefault();
      closePanel();
    };
    document.addEventListener('keydown', closeOnEscape, true);
    return () => document.removeEventListener('keydown', closeOnEscape, true);
  }, [closePanel, isConfigurationOpen, isOverlayPanel]);

  const focusTextComposer = useCallback(() => {
    window.requestAnimationFrame(() => {
      const chatElement =
        chatContainerRef.current?.querySelector<HTMLElement>(
          'cds-aichat-react',
        );
      chatElement?.shadowRoot
        ?.querySelector<HTMLElement>('[contenteditable="true"]')
        ?.focus();
    });
  }, []);

  const startVoiceSession = useCallback(async () => {
    if (!assistant?.getDebuggerdeployment()?.getInputaudio()) return;

    if (pendingTextTransitionRef.current) {
      try {
        await pendingTextTransitionRef.current;
      } catch {
        return;
      }
    }

    isVoiceRequestedRef.current = true;
    setRuntimeError('');
    setVoicePhase('connecting');
    let pendingConnection: Promise<void> | null = null;
    try {
      await applyPendingArguments();
      if (!isVoiceRequestedRef.current) return;
      pendingConnection = voiceAgent.setInputChannel(Channel.Audio);
      pendingVoiceConnectionRef.current = pendingConnection;
      await pendingConnection;
      if (
        isVoiceRequestedRef.current &&
        voiceAgent.agentConfiguration.inputOptions.channel === Channel.Audio
      ) {
        setIsSessionConnected(true);
        setIsVoiceMuted(voiceAgent.isMuted);
        setVoicePhase('listening');
      }
    } catch (error) {
      if (isVoiceRequestedRef.current) {
        isVoiceRequestedRef.current = false;
        voiceAgent.agentConfiguration.inputOptions.channel = Channel.Text;
        voiceAgent.agentConfiguration.outputOptions.channel = Channel.Text;
        setVoicePhase('idle');
        handleRuntimeError(error);
      }
    } finally {
      if (pendingVoiceConnectionRef.current === pendingConnection) {
        pendingVoiceConnectionRef.current = null;
      }
    }
  }, [applyPendingArguments, assistant, handleRuntimeError, voiceAgent]);

  const endVoiceSession = useCallback(
    async (shouldFocusText = false) => {
      sessionGenerationRef.current += 1;
      isVoiceRequestedRef.current = false;
      voiceAgent.agentConfiguration.inputOptions.channel = Channel.Text;
      voiceAgent.agentConfiguration.outputOptions.channel = Channel.Text;
      setIsSessionConnected(false);
      setVoicePhase('idle');
      setIsEndConfirmationOpen(false);
      setRuntimeError('');
      clearConversationTracking();
      try {
        await stopAssistantStreams();
        await resetRuntime();
      } catch (error) {
        handleRuntimeError(error);
      }
      if (shouldFocusText) focusTextComposer();
    },
    [
      focusTextComposer,
      clearConversationTracking,
      handleRuntimeError,
      resetRuntime,
      stopAssistantStreams,
      voiceAgent,
    ],
  );

  const toggleMute = useCallback(() => {
    voiceAgent.toggleMute();
  }, [voiceAgent]);

  const assistantName = assistant?.getName() || 'Voice assistant';
  const isVoiceAvailable = Boolean(
    assistant?.getDebuggerdeployment()?.getInputaudio(),
  );

  const updatePromptVariable = (
    index: number,
    variable: PromptVariable,
    value: string,
  ) => {
    setPromptVariables(current =>
      current.map((item, itemIndex) =>
        itemIndex === index ? { ...item, value } : item,
      ),
    );
    voiceAgent.agentConfiguration.addArgument(variable.name, value);
    argumentsRequireReconnectRef.current = true;
    if (voicePhase === 'idle') return;

    sessionGenerationRef.current += 1;
    isVoiceRequestedRef.current = false;
    voiceAgent.agentConfiguration.inputOptions.channel = Channel.Text;
    voiceAgent.agentConfiguration.outputOptions.channel = Channel.Text;
    setVoicePhase('idle');
    setIsVoiceMuted(false);
    void resetRuntime()
      .then(() => {
        argumentsRequireReconnectRef.current = false;
      })
      .catch(handleRuntimeError);
  };

  const conversationToolbar = (
    <CompactPageHeader
      role="toolbar"
      aria-label="Conversation toolbar"
      className="w-full"
    >
      {!embedded ? (
        <HeaderGlobalAction
          aria-label="Back to assistant"
          tooltipAlignment="start"
          onClick={() =>
            navigate(`/deployment/assistant/${assistantId}/overview`)
          }
        >
          <ArrowLeft size={16} />
        </HeaderGlobalAction>
      ) : null}
      <HeaderName
        href={
          embedded
            ? `/deployment/assistant/${assistantId}/playground/chat`
            : `/preview/v2/chat/${assistantId}`
        }
        prefix=""
        className="h-full min-w-0 px-0!"
      >
        <span role="heading" aria-level={1} className="block min-w-0 truncate">
          <Text as="span" variant="heading-compact-01">
            {embedded ? 'Chat' : assistantName}
          </Text>
        </span>
      </HeaderName>
      <HeaderGlobalBar
        aria-label="Chat debugger header actions"
        className="h-full items-center"
      >
        <HeaderGlobalAction
          ref={panelTriggerRef}
          aria-label="Configuration"
          tooltipAlignment="end"
          aria-controls="debugger-details-panel"
          aria-expanded={isConfigurationOpen}
          aria-pressed={isConfigurationOpen}
          className={cn(
            'h-12! w-12! shrink-0 border-b-2! border-b-transparent!',
            isConfigurationOpen && 'border-b-primary! bg-layer-selected!',
          )}
          onClick={toggleConfiguration}
        >
          <Model size={16} />
        </HeaderGlobalAction>
      </HeaderGlobalBar>
    </CompactPageHeader>
  );

  const chatSlots = useMemo(
    () => ({
      [WriteableElementName.BEFORE_INPUT_ELEMENT]: null,
      [WriteableElementName.PROMPT_LINE_ACTIONS_END]:
        voicePhase !== 'idle' ? (
          <VoiceComposerActions
            phase={voicePhase}
            isMuted={isVoiceMuted}
            voiceAgent={voiceAgent}
          />
        ) : null,
      [WriteableElementName.PROMPT_LINE_SEND_BUTTON_START]:
        voicePhase !== 'idle' ? (
          <VoiceComposerControls
            phase={voicePhase}
            isMuted={isVoiceMuted}
            voiceAgent={voiceAgent}
            onError={handleRuntimeError}
            onCancelConnection={() => void endVoiceSession()}
            onToggleMute={toggleMute}
            onEnd={() => setIsEndConfirmationOpen(true)}
          />
        ) : (
          <div
            role="group"
            aria-label="Chat input controls"
            className="flex h-8 items-center gap-1"
          >
            {isVoiceAvailable ? (
              <IconOnlyButton
                kind="ghost"
                size="sm"
                renderIcon={VoiceMode}
                iconDescription="Start voice conversation"
                tooltipPosition="top"
                onClick={() => void startVoiceSession()}
              />
            ) : (
              <Toggletip align="top-end" autoAlign>
                <ToggletipButton
                  label="Voice is not configured"
                  className="flex h-8 w-8 items-center justify-center text-link hover:bg-layer-hover"
                >
                  <VoiceMode size={16} />
                </ToggletipButton>
                <ToggletipContent>
                  <p>Configure speech to text to start a voice conversation.</p>
                  <ToggletipActions>
                    <PrimaryButton
                      size="sm"
                      onClick={() =>
                        navigate(
                          `/deployment/assistant/${assistantId}/deployment/debugger`,
                        )
                      }
                    >
                      Configure voice
                    </PrimaryButton>
                  </ToggletipActions>
                </ToggletipContent>
              </Toggletip>
            )}
            {isSessionConnected ? (
              <DangerGhostButton
                aria-label="End session"
                hasIconOnly
                iconDescription="End session"
                renderIcon={StopFilledAlt}
                size="sm"
                onClick={() => setIsEndConfirmationOpen(true)}
              />
            ) : null}
          </div>
        ),
    }),
    [
      assistantId,
      endVoiceSession,
      handleRuntimeError,
      isSessionConnected,
      isVoiceMuted,
      isVoiceAvailable,
      navigate,
      startVoiceSession,
      toggleMute,
      voiceAgent,
      voicePhase,
    ],
  );

  const handlePanelKeyDown = (event: ReactKeyboardEvent<HTMLElement>) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      closePanel();
      return;
    }
    if (event.key !== 'Tab' || !isOverlayPanel) return;

    const focusableElements = Array.from(
      event.currentTarget.querySelectorAll<HTMLElement>(
        'button:not([disabled]), input:not([disabled]), textarea:not([disabled]), [href], [tabindex]:not([tabindex="-1"])',
      ),
    ).filter(element => {
      if (element.closest('[hidden], [aria-hidden="true"]')) return false;

      const accordionWrapper = element.closest('.cds--accordion__wrapper');
      return (
        !accordionWrapper ||
        accordionWrapper.previousElementSibling?.getAttribute(
          'aria-expanded',
        ) === 'true'
      );
    });
    if (focusableElements.length === 0) return;

    const firstElement = focusableElements[0];
    const lastElement = focusableElements[focusableElements.length - 1];
    if (event.shiftKey && document.activeElement === firstElement) {
      event.preventDefault();
      lastElement.focus();
    } else if (!event.shiftKey && document.activeElement === lastElement) {
      event.preventDefault();
      firstElement.focus();
    }
  };

  return (
    <div
      className={cn(
        `${typographyClassNames['body-01']} flex min-h-0 flex-col bg-surface`,
        embedded ? 'h-full' : 'h-dvh',
      )}
    >
      <span
        aria-atomic="true"
        aria-live="polite"
        className="sr-only"
        role="status"
      >
        {voicePhase === 'listening'
          ? isVoiceMuted
            ? 'Voice controls: microphone muted'
            : 'Voice is listening'
          : ''}
      </span>
      {!embedded ? <PreviewAgentHeader /> : null}

      <div className="flex min-h-0 flex-1">
        <main className="relative flex min-h-0 min-w-0 flex-1 overflow-hidden bg-surface">
          <section
            ref={conversationRef}
            aria-label="Conversation"
            className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-surface"
          >
            {runtimeError ? (
              <InlineNotification
                kind="error"
                title="Debugger Error"
                subtitle={runtimeError}
                lowContrast
                onClose={() => setRuntimeError('')}
                className="!m-0 !max-w-none shrink-0"
              />
            ) : null}
            {conversationToolbar}
            <div ref={chatContainerRef} className="min-h-0 flex-1">
              <ChatCustomElement
                className="block h-full min-h-0 w-full"
                onAfterRender={makeTranscriptFocusable}
                openChatByDefault
                shouldTakeFocusIfOpensAutomatically={false}
                disableCustomElementMobileEnhancements
                injectCarbonTheme={
                  resolvedMode === 'dark' ? CarbonTheme.G100 : CarbonTheme.WHITE
                }
                assistantName={CHAT_BOT_NAME}
                aiEnabled={false}
                header={{ isOn: false }}
                history={{ isOn: false }}
                homescreen={{ isOn: false }}
                input={{
                  expanded: true,
                  isDisabled: voicePhase === 'connecting',
                  isVisible: true,
                  isSendDisabled: voicePhase === 'connecting',
                }}
                renderWriteableElements={chatSlots}
                layout={{
                  showFrame: false,
                  hasContentMaxWidth: false,
                  corners: CornersType.SQUARE,
                  customProperties: {
                    'messages-max-width': '45rem',
                    '$chat-shell-background': chatBackgroundColor,
                  },
                }}
                messaging={{
                  skipWelcome: false,
                  customLoadHistory: loadConversationHistory,
                  customSendMessage: sendRuntimeMessage,
                }}
                strings={{
                  input_placeholder:
                    voicePhase === 'connecting'
                      ? 'Connecting voice…'
                      : 'Type a message…',
                }}
              />
            </div>
          </section>

          {isConfigurationOpen && isOverlayPanel ? (
            <button
              type="button"
              tabIndex={-1}
              aria-label="Close details panel"
              className="absolute inset-0 z-10 bg-surface-inverse/40 min-[1056px]:hidden"
              onClick={closePanel}
            />
          ) : null}

          {isConfigurationOpen ? (
            <SessionConfigurationPanel
              isOverlayPanel={isOverlayPanel}
              panelRef={panelRef}
              sections={configurationSections}
              promptVariables={promptVariables}
              onClose={closePanel}
              onKeyDown={handlePanelKeyDown}
              onPromptVariableChange={updatePromptVariable}
            />
          ) : null}
        </main>
      </div>

      <ConfirmDialog
        showing={isEndConfirmationOpen}
        type="warning"
        title="End session?"
        content="The assistant will lose this conversation's context. The transcript will remain visible."
        confirmText="End session"
        onConfirm={() => void endVoiceSession(true)}
        onCancel={() => setIsEndConfirmationOpen(false)}
        onClose={() => setIsEndConfirmationOpen(false)}
      />
    </div>
  );
}
