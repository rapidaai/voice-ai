import { useEffect, useId, useMemo, useState } from 'react';
import {
  Close,
  Headset,
  Microphone,
  MicrophoneOff,
  StopFilledAlt,
  VolumeUp,
} from '@carbon/icons-react';
import {
  MultibandAudioVisualizerComponent,
  VoiceAgent,
  useMultiband3DSpeakerTrackVolume,
  useMultibandMicrophoneTrackVolume,
  useSelectInputDeviceAgent,
} from '@rapidaai/react';
import {
  DangerGhostButton,
  GhostButton,
  IconOnlyButton,
  Popover,
  PopoverContent,
  typographyClassNames,
} from '@/app/components/ui/primitives';
import {
  StructuredListBody,
  StructuredListCell,
  StructuredListInput,
  StructuredListRow,
  StructuredListWrapper,
} from '@/app/components/ui/primitives/carbon';
import { cn } from '@/utils';

export type VoicePhase = 'idle' | 'connecting' | 'listening';

type AudioDeviceOption = {
  id: string;
  label: string;
};

const VISUALIZER_BANDS = 7;
const VOICE_ACTION_BUTTON_CLASS_NAME =
  'shrink-0 border-t-2! focus-visible:border-t-primary!';

function VoiceDeviceSelector({
  voiceAgent,
  onError,
}: {
  voiceAgent: VoiceAgent;
  onError: (error: Error) => void;
}) {
  const [isOpen, setIsOpen] = useState(false);
  const [speakerOptions, setSpeakerOptions] = useState<AudioDeviceOption[]>([]);
  const [selectedSpeakerId, setSelectedSpeakerId] = useState<string>();
  const popoverId = useId();
  const triggerId = `${popoverId}-trigger`;
  const dropdownId = popoverId.replace(/:/g, '');
  const { devices, activeDeviceId, setActiveMediaDevice } =
    useSelectInputDeviceAgent({
      voiceAgent,
      requestPermissions: true,
      onError,
    });
  const microphoneOptions = useMemo(
    () =>
      devices.map((device, index) => ({
        id: device.deviceId,
        label: device.label || `Microphone ${index + 1}`,
      })),
    [devices],
  );
  const selectedMicrophoneLabel =
    microphoneOptions.find(option => option.id === activeDeviceId)?.label ??
    'Microphone';
  const selectedSpeakerLabel =
    speakerOptions.find(option => option.id === selectedSpeakerId)?.label ??
    'Speaker';
  const deviceDescription = `Microphone: ${selectedMicrophoneLabel}. Speaker: ${selectedSpeakerLabel}`;

  useEffect(() => {
    let isActive = true;
    void VoiceAgent.getLocalDevices('audiooutput', false)
      .then(outputDevices => {
        if (!isActive) return;
        const options = outputDevices.map((device, index) => ({
          id: device.deviceId,
          label: device.label || `Speaker ${index + 1}`,
        }));
        setSpeakerOptions(options);
        setSelectedSpeakerId(current =>
          current && options.some(option => option.id === current)
            ? current
            : options.find(
                option =>
                  option.id ===
                  voiceAgent.agentConfiguration.outputOptions.device,
              )?.id ??
              options.find(option => option.id === 'default')?.id ??
              options[0]?.id,
        );
      })
      .catch(error => {
        if (isActive) {
          onError(error instanceof Error ? error : new Error(String(error)));
        }
      });
    return () => {
      isActive = false;
    };
  }, [onError, voiceAgent]);

  const closeAndFocusTrigger = () => {
    setIsOpen(false);
    window.requestAnimationFrame(() =>
      document.getElementById(triggerId)?.focus(),
    );
  };

  const selectSpeaker = async (deviceId: string) => {
    try {
      await voiceAgent.setOutputMediaDevice(deviceId);
      setSelectedSpeakerId(deviceId);
    } catch (error) {
      onError(error instanceof Error ? error : new Error(String(error)));
    }
  };

  const selectMicrophone = async (deviceId: string) => {
    try {
      await setActiveMediaDevice(deviceId);
    } catch (error) {
      onError(error instanceof Error ? error : new Error(String(error)));
    }
  };

  return (
    <Popover
      align="top-end"
      autoAlign
      open={isOpen}
      onRequestClose={() => setIsOpen(false)}
    >
      <span className="inline-flex shrink-0">
        <IconOnlyButton
          id={triggerId}
          className={cn(
            VOICE_ACTION_BUTTON_CLASS_NAME,
            'hover:bg-layer-selected!',
            isOpen
              ? 'cds--btn--selected border-t-primary!'
              : 'border-t-transparent!',
          )}
          kind="ghost"
          size="sm"
          aria-controls={popoverId}
          aria-description={deviceDescription}
          aria-expanded={isOpen}
          aria-haspopup="dialog"
          aria-label="Audio devices"
          renderIcon={Headset}
          iconDescription="Audio devices"
          tooltipPosition="top"
          onClick={() => setIsOpen(open => !open)}
        />
      </span>
      {isOpen ? (
        <PopoverContent
          id={popoverId}
          aria-label="Audio devices"
          className="w-[min(20rem,calc(100vw-2rem))] overflow-hidden p-0"
          role="dialog"
          onKeyDown={event => {
            if (event.key === 'Escape') {
              event.preventDefault();
              event.stopPropagation();
              closeAndFocusTrigger();
            }
          }}
        >
          <section aria-labelledby={`${dropdownId}-speakers-title`}>
            <header className="flex h-10 items-center gap-2 px-4">
              <VolumeUp
                aria-hidden="true"
                className="shrink-0 text-icon-secondary"
                size={16}
              />
              <h3
                id={`${dropdownId}-speakers-title`}
                className={`${typographyClassNames['heading-compact-01']} text-foreground`}
              >
                Speakers
              </h3>
            </header>
            <StructuredListWrapper
              key={selectedSpeakerId}
              aria-label="Speaker devices"
              className="!mb-0 !w-full"
              isCondensed
              selectedInitialRow={
                selectedSpeakerId
                  ? `${dropdownId}-speaker-${selectedSpeakerId}`
                  : undefined
              }
              selection
            >
              <StructuredListBody>
                {speakerOptions.map(option => (
                  <StructuredListRow
                    key={option.id}
                    id={`${dropdownId}-speaker-${option.id}`}
                    selection
                    onClick={() => void selectSpeaker(option.id)}
                  >
                    <StructuredListCell>{option.label}</StructuredListCell>
                    <StructuredListInput
                      aria-label={option.label}
                      name={`${dropdownId}-speaker`}
                      title={option.label}
                    />
                  </StructuredListRow>
                ))}
              </StructuredListBody>
            </StructuredListWrapper>
          </section>
          <section
            aria-labelledby={`${dropdownId}-microphones-title`}
            className="border-t border-border-subtle"
          >
            <header className="flex h-10 items-center gap-2 px-4">
              <Microphone
                aria-hidden="true"
                className="shrink-0 text-icon-secondary"
                size={16}
              />
              <h3
                id={`${dropdownId}-microphones-title`}
                className={`${typographyClassNames['heading-compact-01']} text-foreground`}
              >
                Microphones
              </h3>
            </header>
            <StructuredListWrapper
              key={activeDeviceId}
              aria-label="Microphone devices"
              className="!mb-0 !w-full"
              isCondensed
              selectedInitialRow={
                activeDeviceId
                  ? `${dropdownId}-microphone-${activeDeviceId}`
                  : undefined
              }
              selection
            >
              <StructuredListBody>
                {microphoneOptions.map(option => (
                  <StructuredListRow
                    key={option.id}
                    id={`${dropdownId}-microphone-${option.id}`}
                    selection
                    onClick={() => void selectMicrophone(option.id)}
                  >
                    <StructuredListCell>{option.label}</StructuredListCell>
                    <StructuredListInput
                      aria-label={option.label}
                      name={`${dropdownId}-microphone`}
                      title={option.label}
                    />
                  </StructuredListRow>
                ))}
              </StructuredListBody>
            </StructuredListWrapper>
          </section>
        </PopoverContent>
      ) : null}
    </Popover>
  );
}

function ActiveVoiceStatus({
  isMuted,
  voiceAgent,
}: {
  isMuted: boolean;
  voiceAgent: VoiceAgent;
}) {
  const microphoneFrequencies = useMultibandMicrophoneTrackVolume(
    voiceAgent,
    VISUALIZER_BANDS,
  );
  const { frequencyBands: speakerFrequencies } =
    useMultiband3DSpeakerTrackVolume(voiceAgent, VISUALIZER_BANDS);
  const silentFrequencies = useMemo(
    () => Array.from({ length: VISUALIZER_BANDS }, () => [0]),
    [],
  );
  const isSpeaking = useMemo(
    () =>
      speakerFrequencies.some(band => band.some(frequency => frequency > 0.05)),
    [speakerFrequencies],
  );

  const visualizerState = isMuted
    ? 'disconnected'
    : isSpeaking
      ? 'speaking'
      : 'listening';
  const visualizerFrequencies = isMuted
    ? silentFrequencies
    : isSpeaking
      ? speakerFrequencies
      : microphoneFrequencies;

  const statusLabel = isMuted
    ? 'Muted'
    : isSpeaking
      ? 'Bot speaking'
      : 'Listening';

  return (
    <div
      aria-label={statusLabel}
      className="flex h-6 shrink-0 items-center gap-2"
      role="img"
    >
      <span className="flex h-6 w-14 items-center">
        <MultibandAudioVisualizerComponent
          barColor={
            isMuted
              ? 'bg-icon-disabled'
              : isSpeaking
                ? 'bg-icon-primary'
                : 'bg-link'
          }
          barWidth={3}
          classNames="gap-1"
          frequencies={visualizerFrequencies}
          maxBarHeight={20}
          minBarHeight={4}
          state={visualizerState}
        />
      </span>
      <span
        aria-hidden="true"
        className={`${typographyClassNames['label-01']} hidden whitespace-nowrap text-muted min-[672px]:inline`}
      >
        {statusLabel}
      </span>
    </div>
  );
}

export function VoiceComposerActions({
  phase,
  isMuted,
  voiceAgent,
}: {
  phase: Exclude<VoicePhase, 'idle'>;
  isMuted: boolean;
  voiceAgent: VoiceAgent;
}) {
  if (phase === 'connecting') {
    return (
      <div
        data-testid="voice-connecting-actions"
        className="flex h-8 items-center"
      >
        <span className="sr-only">Connecting voice…</span>
        <IconOnlyButton
          disabled
          kind="ghost"
          size="sm"
          renderIcon={Microphone}
          iconDescription="Microphone unavailable while connecting"
          tooltipPosition="top"
        />
      </div>
    );
  }

  return (
    <div
      data-testid="voice-session-actions"
      className="flex h-8 min-w-0 items-center gap-1"
    >
      <ActiveVoiceStatus isMuted={isMuted} voiceAgent={voiceAgent} />
    </div>
  );
}

export function VoiceComposerControls({
  phase,
  isMuted,
  voiceAgent,
  onError,
  onCancelConnection,
  onToggleMute,
  onEnd,
}: {
  phase: Exclude<VoicePhase, 'idle'>;
  isMuted: boolean;
  voiceAgent: VoiceAgent;
  onError: (error: Error) => void;
  onCancelConnection: () => void;
  onToggleMute: () => void;
  onEnd: () => void;
}) {
  if (phase === 'connecting') {
    return (
      <div data-testid="voice-connecting-row" className="flex h-8 items-center">
        <GhostButton
          aria-label="Cancel voice connection"
          renderIcon={Close}
          size="sm"
          onClick={onCancelConnection}
        >
          Cancel
        </GhostButton>
      </div>
    );
  }

  return (
    <div
      data-testid="voice-session-row"
      role="group"
      aria-label="Voice conversation controls"
      className="flex h-8 items-center gap-1"
    >
      <VoiceDeviceSelector voiceAgent={voiceAgent} onError={onError} />
      <IconOnlyButton
        aria-label={isMuted ? 'Unmute microphone' : 'Mute microphone'}
        aria-pressed={isMuted}
        className={cn(
          VOICE_ACTION_BUTTON_CLASS_NAME,
          'hover:bg-layer-selected!',
          isMuted
            ? 'cds--btn--selected border-t-primary!'
            : 'border-t-transparent!',
        )}
        kind="ghost"
        iconDescription={isMuted ? 'Unmute microphone' : 'Mute microphone'}
        renderIcon={isMuted ? MicrophoneOff : Microphone}
        size="sm"
        tooltipPosition="top"
        onClick={onToggleMute}
      />
      <DangerGhostButton
        aria-label="End session"
        className={cn(VOICE_ACTION_BUTTON_CLASS_NAME, 'border-t-transparent!')}
        hasIconOnly
        iconDescription="End session"
        renderIcon={StopFilledAlt}
        size="sm"
        onClick={onEnd}
      />
    </div>
  );
}
