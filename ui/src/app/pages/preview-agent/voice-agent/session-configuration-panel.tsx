import type {
  ChangeEvent as ReactChangeEvent,
  ElementType,
  KeyboardEvent as ReactKeyboardEvent,
  RefObject,
} from 'react';
import {
  Close,
  Model,
  ValueVariable,
  VoiceActivate,
  VolumeUp,
} from '@carbon/icons-react';
import type { Assistant } from '@rapidaai/react';
import {
  Accordion,
  AccordionItem,
  FluidForm,
  FluidNumberInput,
  FluidTextInput,
  InlineNotification,
  Layer,
  StructuredListBody,
  StructuredListCell,
  StructuredListRow,
  StructuredListWrapper,
} from '@/app/components/ui/primitives/carbon';
import {
  CopyButton,
  FluidTextArea,
  IconOnlyButton,
  typographyClassNames,
} from '@/app/components/ui/primitives';
import { InputVarType } from '@/models/common';
import { isVisibleConfigurationKey } from './configuration-visibility';

export type PromptVariable = {
  name: string;
  type: string;
  value: string;
};

type ConfigurationOption = {
  id: string;
  label: string;
  key: string;
  value: string;
};

export type ConfigurationSection = {
  id: string;
  icon: ElementType;
  label: string;
  configuration: ConfigurationOption[];
};

const EDITABLE_ARGUMENT_TYPES = new Set<string>([
  InputVarType.stringInput,
  InputVarType.textInput,
  InputVarType.paragraph,
  InputVarType.number,
  InputVarType.json,
  InputVarType.url,
]);

const MULTILINE_ARGUMENT_TYPES = new Set<string>([
  InputVarType.textInput,
  InputVarType.paragraph,
  InputVarType.json,
]);

function formatArgumentType(type: string) {
  if (type === InputVarType.json) return 'JSON';
  return type.charAt(0).toUpperCase() + type.slice(1);
}

function formatConfigurationLabel(key: string) {
  if (key.includes('voice')) return 'Voice';
  if (key.endsWith('model') || key === 'model.name') return 'Model';
  if (key.endsWith('top_p')) return 'Top P';

  const name = key.split('.').at(-1)?.replaceAll('_', ' ') || key;
  return name.charAt(0).toUpperCase() + name.slice(1);
}

function isCopyableConfigurationKey(key: string) {
  const configurationKey = key.toLowerCase();
  return (
    configurationKey === 'model.name' ||
    configurationKey.endsWith('.model') ||
    configurationKey.endsWith('.url') ||
    configurationKey.endsWith('_url') ||
    configurationKey.endsWith('.id') ||
    configurationKey.endsWith('_id')
  );
}

export function buildSessionConfigurationSections(
  assistant: Assistant | null,
): ConfigurationSection[] {
  const model = assistant?.getAssistantprovidermodel();
  const deployment = assistant?.getDebuggerdeployment();
  const speechToText = deployment?.getInputaudio();
  const textToSpeech = deployment?.getOutputaudio();
  const unavailableConfiguration: ConfigurationOption[] = [
    {
      id: 'status',
      label: 'Status',
      key: 'status',
      value: assistant ? 'Not configured' : 'Loading',
    },
  ];

  return [
    {
      id: 'language-model',
      icon: Model,
      label: 'Language model',
      configuration: model
        ? [
            {
              id: 'model-provider',
              label: 'Provider',
              key: 'provider',
              value: model.getModelprovidername(),
            },
            ...model
              .getAssistantmodeloptionsList()
              .filter(option => isVisibleConfigurationKey(option.getKey()))
              .map(option => ({
                id: `model-${option.getKey()}`,
                label: formatConfigurationLabel(option.getKey()),
                key: option.getKey(),
                value: option.getValue(),
              })),
          ]
        : unavailableConfiguration,
    },
    {
      id: 'speech-to-text',
      icon: VoiceActivate,
      label: 'Speech to text',
      configuration: speechToText
        ? [
            {
              id: 'stt-provider',
              label: 'Provider',
              key: 'provider',
              value: speechToText.getAudioprovider(),
            },
            ...speechToText
              .getAudiooptionsList()
              .filter(option => isVisibleConfigurationKey(option.getKey()))
              .map(option => ({
                id: `stt-${option.getKey()}`,
                label: formatConfigurationLabel(option.getKey()),
                key: option.getKey(),
                value: option.getValue(),
              })),
          ]
        : unavailableConfiguration,
    },
    {
      id: 'text-to-speech',
      icon: VolumeUp,
      label: 'Text to speech',
      configuration: textToSpeech
        ? [
            {
              id: 'tts-provider',
              label: 'Provider',
              key: 'provider',
              value: textToSpeech.getAudioprovider(),
            },
            ...textToSpeech
              .getAudiooptionsList()
              .filter(option => isVisibleConfigurationKey(option.getKey()))
              .map(option => ({
                id: `tts-${option.getKey()}`,
                label: formatConfigurationLabel(option.getKey()),
                key: option.getKey(),
                value: option.getValue(),
              })),
          ]
        : unavailableConfiguration,
    },
  ];
}

export function SessionConfigurationPanel({
  isOverlayPanel,
  panelRef,
  sections,
  promptVariables,
  onClose,
  onKeyDown,
  onPromptVariableChange,
}: {
  isOverlayPanel: boolean;
  panelRef: RefObject<HTMLElement>;
  sections: ConfigurationSection[];
  promptVariables: PromptVariable[];
  onClose: () => void;
  onKeyDown: (event: ReactKeyboardEvent<HTMLElement>) => void;
  onPromptVariableChange: (
    index: number,
    variable: PromptVariable,
    value: string,
  ) => void;
}) {
  return (
    <aside
      ref={panelRef}
      id="debugger-details-panel"
      role={isOverlayPanel ? 'dialog' : undefined}
      aria-modal={isOverlayPanel ? true : undefined}
      aria-labelledby="debugger-details-title"
      aria-label="Session Configuration"
      className="absolute inset-y-0 right-0 z-20 flex w-full shrink-0 flex-col border-l border-border-subtle bg-surface shadow-2xl sm:w-96 min-[1056px]:static min-[1056px]:z-auto min-[1056px]:shadow-none"
      onKeyDown={onKeyDown}
    >
      <Layer level={1} className="flex min-h-0 flex-1 flex-col">
        <header className="flex h-12 shrink-0 items-center justify-between gap-4 border-b border-border-subtle bg-layer pl-4">
          <h2
            id="debugger-details-title"
            className={`${typographyClassNames['heading-01']} min-w-0 truncate text-foreground`}
          >
            Session Configuration
          </h2>
          <IconOnlyButton
            kind="ghost"
            size="md"
            renderIcon={Close}
            iconDescription="Close session configuration"
            className="!h-12 !w-12"
            onClick={onClose}
          />
        </header>

        <div className="min-h-0 flex-1 overflow-y-auto bg-layer">
          <section aria-label="Session settings">
            <Accordion
              aria-label="Session configuration sections"
              align="start"
              className="debugger-configuration-accordion"
              size="md"
            >
              {sections.map((item, index) => {
                const summaryValues = item.configuration
                  .slice(0, 2)
                  .map(option => option.value);
                const summary = summaryValues.join(' · ');
                const ItemIcon = item.icon;

                return (
                  <AccordionItem
                    key={item.id}
                    aria-label={`${item.label}, ${summaryValues.join(', ')}`}
                    open={index === 0}
                    title={
                      <span className="flex min-w-0 items-center gap-2">
                        <ItemIcon
                          size={16}
                          className="shrink-0 text-icon-secondary"
                        />
                        <span
                          className={`${typographyClassNames['heading-01']} min-w-0 flex-1 truncate text-foreground`}
                        >
                          {item.label}
                        </span>
                        <span
                          className={`${typographyClassNames['label-01']} max-w-36 shrink truncate text-muted`}
                        >
                          {summary}
                        </span>
                      </span>
                    }
                  >
                    <StructuredListWrapper
                      aria-label={`${item.label} configuration`}
                      className="!mb-0 !w-full"
                      isCondensed
                      selection={false}
                    >
                      <StructuredListBody>
                        {item.configuration.map(option => (
                          <StructuredListRow key={option.id}>
                            <StructuredListCell className="!w-[48%] !py-2 !pl-4 !pr-2 align-top">
                              <span
                                className={`${typographyClassNames['body-01']} block text-foreground`}
                              >
                                {option.label}
                              </span>
                              <span
                                className={`${typographyClassNames['code-01']} block break-all text-helper`}
                              >
                                {option.key}
                              </span>
                            </StructuredListCell>
                            <StructuredListCell className="min-w-0 !py-2 !pl-2 !pr-4 align-top">
                              <div className="flex min-w-0 items-start justify-end gap-1 text-right">
                                <span
                                  className={`${typographyClassNames['body-01']} min-w-0 break-all pt-1.5 text-foreground`}
                                >
                                  {option.value}
                                </span>
                                {isCopyableConfigurationKey(option.key) ? (
                                  <CopyButton
                                    className="shrink-0"
                                    copyDescription={`Copy ${option.label}`}
                                    copiedDescription={`${option.label} copied`}
                                  >
                                    {option.value}
                                  </CopyButton>
                                ) : null}
                              </div>
                            </StructuredListCell>
                          </StructuredListRow>
                        ))}
                      </StructuredListBody>
                    </StructuredListWrapper>
                  </AccordionItem>
                );
              })}
              <AccordionItem
                aria-label={`Arguments, ${promptVariables.length} variables`}
                title={
                  <span className="flex min-w-0 items-center gap-2">
                    <ValueVariable
                      size={16}
                      className="shrink-0 text-icon-secondary"
                    />
                    <span
                      className={`${typographyClassNames['heading-01']} min-w-0 flex-1 truncate text-foreground`}
                    >
                      Arguments
                    </span>
                    <span
                      className={`${typographyClassNames['label-01']} max-w-36 shrink truncate text-muted`}
                    >
                      {promptVariables.length} variables
                    </span>
                  </span>
                }
              >
                <div
                  data-testid="arguments-accordion-content"
                  className="px-4 pb-4 pt-2"
                >
                  {promptVariables.length === 0 ? (
                    <div className="flex min-h-32 items-center justify-center px-4 text-center">
                      <div>
                        <p
                          className={`${typographyClassNames['heading-01']} text-foreground`}
                        >
                          No arguments defined
                        </p>
                        <p
                          className={`${typographyClassNames['body-01']} mt-1 text-muted`}
                        >
                          This assistant does not expose prompt variables.
                        </p>
                      </div>
                    </div>
                  ) : (
                    <FluidForm
                      aria-label="Arguments"
                      onSubmit={event => event.preventDefault()}
                    >
                      {promptVariables.map((variable, index) => {
                        const id = `prompt-variable-${variable.name}`;
                        const label = `{{${variable.name}}}`;
                        const helperText = formatArgumentType(variable.type);
                        const labelContent = (
                          <span className="flex items-center justify-between gap-3">
                            <span
                              className={`${typographyClassNames['code-02']} truncate`}
                            >
                              {label}
                            </span>
                            <span
                              aria-hidden="true"
                              className={`${typographyClassNames['label-01']} text-helper`}
                            >
                              {helperText}
                            </span>
                          </span>
                        );
                        const onChange = (
                          event: ReactChangeEvent<
                            HTMLInputElement | HTMLTextAreaElement
                          >,
                        ) =>
                          onPromptVariableChange(
                            index,
                            variable,
                            event.target.value,
                          );

                        if (!EDITABLE_ARGUMENT_TYPES.has(variable.type)) {
                          return (
                            <div
                              key={variable.name}
                              className="border-b border-border-subtle bg-field px-4 py-3 last:border-b-0"
                            >
                              <p
                                className={`${typographyClassNames['code-02']} mb-2 text-foreground`}
                              >
                                {label}
                              </p>
                              <InlineNotification
                                kind="warning"
                                lowContrast
                                hideCloseButton
                                title="Not editable in debugger"
                                subtitle={`${helperText} arguments cannot be edited in this debugger.`}
                                className="!m-0 !max-w-full"
                              />
                            </div>
                          );
                        }

                        if (MULTILINE_ARGUMENT_TYPES.has(variable.type)) {
                          return (
                            <FluidTextArea
                              key={variable.name}
                              id={id}
                              labelText={labelContent}
                              rows={variable.type === InputVarType.json ? 6 : 4}
                              value={variable.value}
                              isCode={variable.type === InputVarType.json}
                              onChange={onChange}
                            />
                          );
                        }

                        if (variable.type === InputVarType.number) {
                          return (
                            <FluidNumberInput
                              key={variable.name}
                              id={id}
                              label={labelContent}
                              type="number"
                              allowEmpty
                              value={variable.value}
                              onChange={(_event, { value }) =>
                                onPromptVariableChange(
                                  index,
                                  variable,
                                  String(value),
                                )
                              }
                            />
                          );
                        }

                        return (
                          <FluidTextInput
                            key={variable.name}
                            id={id}
                            labelText={labelContent}
                            value={variable.value}
                            onChange={onChange}
                          />
                        );
                      })}
                    </FluidForm>
                  )}
                </div>
              </AccordionItem>
            </Accordion>
          </section>
        </div>
      </Layer>
    </aside>
  );
}
