import { useState } from 'react';
import { Helmet } from '@/app/components/app-shell/helmet';
import { useRapidaStore } from '@/stores/app';
import { CreateFullPageWithHeader } from '@/app/components/ui/composites';
import {
  PrimaryButton,
  SecondaryButton,
  typographyClassNames,
} from '@/app/components/ui/primitives';
import { ButtonSet } from '@/app/components/ui/primitives/carbon';
import {
  Assistant,
  CreateAssistantProviderRequest,
  CreateAssistantRequest,
} from '@rapidaai/react';
import type { GetAssistantResponse } from '@rapidaai/react';
import { useConfirmDialog } from '@/app/pages/assistant/actions/hooks/use-confirmation';
import { useGlobalNavigation } from '@/hooks/use-global-navigator';
import { useCurrentCredential } from '@/hooks/use-credential';
import { randomMeaningfullName } from '@/utils';
import { FieldSet } from '@/app/components/ui/primitives';
import { FormLabel } from '@/app/components/ui/primitives';
import { Input } from '@/app/components/ui/primitives';
import { Textarea } from '@/app/components/ui/primitives';
import { TagInput } from '@/app/components/ui/composites';
import { AssistantTag } from '@/app/components/domain/tags/assistant-tags';
import {
  ChevronRight,
  Code,
  Debug,
  Globe,
  Information,
  Launch,
  Phone,
} from '@carbon/icons-react';
import { YellowNoticeBlock } from '@/app/components/layout/container/message/notice-block';
import { APiParameter } from '@/app/components/domain/external-api/api-parameter';
import toast from 'react-hot-toast';
import { useDocumentationUrl } from '@/theme/documentation-url';
import { useTheme } from '@/theme/theme-provider';
import { createAssistantFromRequest } from '@/clients/assistant.client';

export function CreateWebsocket() {
  const { theme } = useTheme();
  const assistantDocsUrl = useDocumentationUrl('/assistants/overview');
  const { authId, token, projectId } = useCurrentCredential();
  const {
    goToAssistant,
    goToConfigureDebugger,
    goToConfigureWeb,
    goToConfigureCall,
    goToConfigureApi,
    goToCreateAssistantAnalysis,
    goToCreateAssistantWebhook,
  } = useGlobalNavigation();
  const [assistant, setAssistant] = useState<null | Assistant>(null);
  const [activeTab, setActiveTab] = useState<
    'configure-websocket' | 'define-assistant' | 'deployment'
  >('configure-websocket');
  const [errorMessage, setErrorMessage] = useState('');
  const [name, setName] = useState(randomMeaningfullName('assistant'));
  const [description, setDescription] = useState('');
  const [tags, setTags] = useState<string[]>([]);
  const onAddTag = (tag: string) => {
    setTags([...tags, tag]);
  };
  const onRemoveTag = (tag: string) => {
    setTags(tags.filter(t => t !== tag));
  };

  const [websocketUrl, setWebscoketUrl] = useState('');
  const [headers, setHeaders] = useState<{ key: string; value: string }[]>([]);
  const [parameters, setParameters] = useState<
    { key: string; value: string }[]
  >([]);

  const validateWebsocket = (): boolean => {
    setErrorMessage('');
    if (!websocketUrl.trim()) {
      setErrorMessage('Please provide a valid websocket url.');
      return false; // websocketUrl must not be empty or whitespace
    }

    const websocketPattern = /^wss?:\/\/[\w.-]+(:\d+)?(\/.*)?$/i;
    if (!websocketPattern.test(websocketUrl.trim())) {
      setErrorMessage(
        'Please provide a valid WebSocket URL (ws:// or wss://).',
      );
      return false; // websocketUrl must match websocket URL structure
    }

    // Validate headers: key and value must not be empty if the array isn't empty
    for (const header of headers) {
      if (!header.key.trim() || !header.value.trim()) {
        setErrorMessage(
          'Please provide valid values for headers key and value.',
        );
        return false;
      }
    }

    // Validate parameters: key and value must not be empty if the array isn't empty
    for (const param of parameters) {
      if (!param.key.trim() || !param.value.trim()) {
        setErrorMessage(
          'Please provide valid values for parameters key and value.',
        );
        return false;
      }
    }
    return true;
  };

  //
  const { showDialog, ConfirmDialogComponent } = useConfirmDialog({});
  const { loading, showLoader, hideLoader } = useRapidaStore();
  let navigator = useGlobalNavigation();

  const createAssistant = () => {
    showLoader('overlay');
    if (!name) {
      setErrorMessage('Please provide a valid name for assistant.');
      return false;
    }

    // Create assistant provider model
    const assistantProvider = new CreateAssistantProviderRequest();
    const assistantWebsocket =
      new CreateAssistantProviderRequest.CreateAssistantProviderWebsocket();
    assistantWebsocket.setWebsocketurl(websocketUrl);

    // adding header
    headers.forEach(p => {
      assistantWebsocket.getHeadersMap().set(p.key, p.value);
    });
    // connection parameters
    parameters.forEach(p => {
      assistantWebsocket.getConnectionparametersMap().set(p.key, p.value);
    });
    assistantProvider.setWebsocket(assistantWebsocket);
    const request = new CreateAssistantRequest();
    request.setAssistantprovider(assistantProvider);
    request.setName(name);
    request.setTagsList(tags);
    request.setDescription(description);
    createAssistantFromRequest({
      request,
      auth: { projectId, token, userId: authId },
    })
      .then((car: GetAssistantResponse) => {
        hideLoader();
        if (car?.getSuccess()) {
          let ast = car.getData();
          if (ast) {
            toast.success(
              'Assistant Created Successfully, Your AI assistant is ready to be deployed.',
            );
            setAssistant(ast);
            setActiveTab('deployment');
          }
        } else {
          const errorMessage =
            'Unable to create assistant. please try again later.';
          const error = car?.getError();
          if (error) {
            setErrorMessage(error.getHumanmessage());
            return;
          }
          setErrorMessage(errorMessage);
          return;
        }
      })
      .catch(er => {
        hideLoader();
        const errorMessage =
          'Unable to create assistant. please try again later.';
        setErrorMessage(errorMessage);
        return;
      });
  };

  return (
    <>
      <Helmet title="Create an assistant"></Helmet>
      <ConfirmDialogComponent />

      <CreateFullPageWithHeader
        title="Connect WebSocket"
        eyebrow="Assistant"
        description="Complete all steps to connect with a WebSocket."
        activeStep={activeTab}
        onChangeStep={() => {}}
        errorMessage={errorMessage}
        steps={[
          {
            name: 'Configuration',
            description: 'Configure and connect the agent using a websocket',
            code: 'configure-websocket',
            hideHeader: true,
            body: (
              <div className="">
                <YellowNoticeBlock className="flex items-center">
                  <Information className="shrink-0 w-4 h-4" />
                  <div className={`${typographyClassNames['heading-01']} ms-3`}>
                    Connect your external AI agent to {theme.brand.name} using a
                    WebSocket endpoint.
                  </div>
                  <a
                    target="_blank"
                    href={assistantDocsUrl}
                    className={`${typographyClassNames['heading-01']} ml-auto flex h-7 items-center text-foreground underline`}
                    rel="noreferrer"
                  >
                    Read documentation
                    <Launch className="shrink-0 w-4 h-4 ml-1.5" />
                  </a>
                </YellowNoticeBlock>
                <div className="space-y-6 p-8 max-w-4xl">
                  <FieldSet className="relative w-full">
                    <FormLabel>Websocket Endpoint</FormLabel>
                    <Input
                      placeholder="wss://your-agent-server.com/ws"
                      value={websocketUrl}
                      onChange={v => {
                        setWebscoketUrl(v.target.value);
                      }}
                    />
                  </FieldSet>
                  <FieldSet>
                    <FormLabel>Headers</FormLabel>
                    <APiParameter
                      initialValues={headers}
                      setParameterValue={h => {
                        setHeaders(h);
                      }}
                      actionButtonLabel="Add Header"
                      inputClass="bg-light-background bg-surface"
                    />
                  </FieldSet>
                  <FieldSet>
                    <FormLabel>Connection Parameters</FormLabel>
                    <APiParameter
                      initialValues={parameters}
                      setParameterValue={v => {
                        setParameters(v);
                      }}
                      actionButtonLabel="Add Parameter"
                      inputClass="bg-light-background bg-surface"
                    />
                  </FieldSet>
                </div>
              </div>
            ),
            actions: [
              <ButtonSet className="!w-full [&>button]:!flex-1 [&>button]:!max-w-none">
                <SecondaryButton
                  size="lg"
                  onClick={() => showDialog(navigator.goBack)}
                >
                  Cancel
                </SecondaryButton>
                <PrimaryButton
                  size="lg"
                  isLoading={loading}
                  onClick={() => {
                    if (validateWebsocket()) setActiveTab('define-assistant');
                  }}
                >
                  Continue
                </PrimaryButton>
              </ButtonSet>,
            ],
          },
          {
            code: 'define-assistant',
            name: 'Profile',
            hideHeader: true,
            description:
              'Provide the name, a brief description, and relevant tags for your assistant to help identify and categorize it.',
            actions: [
              <ButtonSet className="!w-full [&>button]:!flex-1 [&>button]:!max-w-none">
                <SecondaryButton
                  size="lg"
                  onClick={() => showDialog(navigator.goBack)}
                >
                  Cancel
                </SecondaryButton>
                <PrimaryButton
                  size="lg"
                  isLoading={loading}
                  onClick={createAssistant}
                >
                  Continue
                </PrimaryButton>
              </ButtonSet>,
            ],
            body: (
              <div className="space-y-6 px-8 py-8 max-w-4xl">
                <div className="h-fit pt-4 app-radius-surface space-y-4">
                  <FieldSet>
                    <FormLabel>Name</FormLabel>
                    <Input
                      name="agent_name"
                      onChange={e => {
                        setName(e.target.value);
                      }}
                      value={name}
                      className="form-input"
                      placeholder="eg: your emotion detector"
                    ></Input>
                  </FieldSet>

                  <FieldSet>
                    <FormLabel>Description</FormLabel>
                    <Textarea
                      row={5}
                      value={description}
                      placeholder={"What's the purpose of the assistant?"}
                      onChange={t => setDescription(t.target.value)}
                    />
                  </FieldSet>
                  <TagInput
                    tags={tags}
                    addTag={onAddTag}
                    removeTag={onRemoveTag}
                    allTags={AssistantTag}
                  />
                </div>
              </div>
            ),
          },
          {
            name: 'Deployment',
            description: 'Enable assistant to start engaging with user',
            code: 'deployment',
            hideHeader: true,
            actions: [
              <ButtonSet className="!w-full [&>button]:!flex-1 [&>button]:!max-w-none">
                <SecondaryButton
                  size="lg"
                  onClick={() => {
                    if (assistant) goToAssistant(assistant.getId());
                  }}
                >
                  Skip
                </SecondaryButton>
                <PrimaryButton
                  size="lg"
                  isLoading={loading}
                  onClick={() => {
                    if (assistant) goToAssistant(assistant.getId());
                  }}
                >
                  Complete deployment
                </PrimaryButton>
              </ButtonSet>,
            ],
            body: (
              <div className="">
                <YellowNoticeBlock className="flex items-center">
                  <Information className="shrink-0 w-4 h-4" />
                  <div className={`${typographyClassNames['heading-01']} ms-3`}>
                    Choose how you’d like to start engaging with users and add
                    advanced features to customize user's experience.
                  </div>
                  <a
                    target="_blank"
                    href={assistantDocsUrl}
                    className={`${typographyClassNames['heading-01']} ml-auto flex h-7 items-center text-foreground underline`}
                    rel="noreferrer"
                  >
                    Read documentation
                    <Launch className="shrink-0 w-4 h-4 ml-1.5" />
                  </a>
                </YellowNoticeBlock>
                <div className="border-border-subtle">
                  <div className="grid grid-cols-1 gap-10">
                    <div className="group">
                      <h3
                        className={`${typographyClassNames['heading-01']} px-4 py-2 sm:px-2 text-pretty text-muted`}
                      >
                        Deployments
                      </h3>
                      <dl className="bg-surface ">
                        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 divide-x">
                          <div className="border-y border-border-subtle grid grid-rows-[1fr_auto] max-md:border-t max-xl:last:hidden max-lg:nth-[3]:hidden last:border-r-0 max-xl:nth-[3]:border-r-0 max-lg:nth-[2]:border-r-0">
                            <div className="grid grid-cols-1 items-center">
                              <div className="px-4 py-2 sm:px-2">
                                <Phone className="w-6 h-6 opacity-70 mt-4" />
                                <div className="flex items-center gap-2 mt-4">
                                  <h3
                                    className={
                                      typographyClassNames['heading-02']
                                    }
                                  >
                                    Phone call
                                  </h3>
                                </div>
                                <p
                                  className={`${typographyClassNames['body-01']} text-muted md:max-w-2xs`}
                                >
                                  Enable voice conversations over phone call
                                </p>
                              </div>
                            </div>
                            <PrimaryButton
                              size="md"
                              onClick={() => {
                                if (assistant)
                                  goToConfigureCall(assistant.getId());
                              }}
                              className="w-full max-w-none! border-t border-border-subtle max-md:border-y"
                              renderIcon={ChevronRight}
                            >
                              Enable phone call
                            </PrimaryButton>
                          </div>
                          {/*  */}
                          <div className="border-y border-border-subtle grid grid-rows-[1fr_auto] max-md:border-t max-xl:last:hidden max-lg:nth-[3]:hidden last:border-r-0 max-xl:nth-[3]:border-r-0 max-lg:nth-[2]:border-r-0">
                            <div className="grid grid-cols-1 items-center">
                              <div className="px-4 py-2 sm:px-2">
                                <Code className="w-6 h-6 opacity-70 mt-4" />
                                <div className="flex items-center gap-2 mt-4">
                                  <h3
                                    className={
                                      typographyClassNames['heading-02']
                                    }
                                  >
                                    API
                                  </h3>
                                </div>
                                <p
                                  className={`${typographyClassNames['body-01']} text-muted md:max-w-2xs`}
                                >
                                  Integrate into your application using sdks
                                </p>
                              </div>
                            </div>
                            <PrimaryButton
                              size="md"
                              onClick={() => {
                                if (assistant)
                                  goToConfigureApi(assistant.getId());
                              }}
                              className="w-full max-w-none! border-t border-border-subtle max-md:border-y"
                              renderIcon={ChevronRight}
                            >
                              Enable Api
                            </PrimaryButton>
                          </div>

                          {/*  */}
                          <div className="border-y border-border-subtle grid grid-rows-[1fr_auto] max-md:border-t max-xl:last:hidden max-lg:nth-[3]:hidden last:border-r-0 max-xl:nth-[3]:border-r-0 max-lg:nth-[2]:border-r-0">
                            <div className="grid grid-cols-1 items-center">
                              <div className="px-4 py-2 sm:px-2">
                                <Globe className="w-6 h-6 opacity-70 mt-4" />
                                <div className="flex items-center gap-2 mt-4">
                                  <h3
                                    className={
                                      typographyClassNames['heading-02']
                                    }
                                  >
                                    Web Widget
                                  </h3>
                                </div>
                                <p
                                  className={`${typographyClassNames['body-01']} text-muted md:max-w-2xs`}
                                >
                                  Embed on your website to handle text and voice
                                  customer query.
                                </p>
                              </div>
                            </div>
                            <PrimaryButton
                              size="md"
                              onClick={() => {
                                if (assistant)
                                  goToConfigureWeb(assistant.getId());
                              }}
                              className="w-full max-w-none! border-t border-border-subtle max-md:border-y"
                              renderIcon={ChevronRight}
                            >
                              Deploy to Web Widget
                            </PrimaryButton>
                          </div>
                          {/* Web Widget */}

                          <div className="border-y border-border-subtle grid grid-rows-[1fr_auto] max-md:border-t max-xl:last:hidden max-lg:nth-[3]:hidden last:border-r-0 max-xl:nth-[3]:border-r-0 max-lg:nth-[2]:border-r-0">
                            <div className="grid grid-cols-1 items-center">
                              <div className="px-4 py-2 sm:px-2">
                                <Debug className="w-6 h-6 opacity-70 mt-4" />
                                <div className="flex items-center gap-2 mt-4">
                                  <h3
                                    className={
                                      typographyClassNames['heading-02']
                                    }
                                  >
                                    Debugger / Testing
                                  </h3>
                                </div>
                                <p
                                  className={`${typographyClassNames['body-01']} text-muted md:max-w-2xs`}
                                >
                                  Deploy the agent for testing and debugging.
                                </p>
                              </div>
                            </div>
                            <PrimaryButton
                              size="md"
                              onClick={() => {
                                if (assistant)
                                  goToConfigureDebugger(assistant.getId());
                              }}
                              className="w-full max-w-none! border-t border-border-subtle max-md:border-y"
                              renderIcon={ChevronRight}
                            >
                              Deploy to Debugger / Testing
                            </PrimaryButton>
                          </div>
                          {/* Debugger / Testing */}
                        </div>
                        {/*  */}
                      </dl>
                    </div>
                    <div className="group">
                      <h3
                        className={`${typographyClassNames['heading-01']} px-4 py-2 sm:px-2 text-pretty text-muted`}
                      >
                        Analysis
                      </h3>
                      <div
                        className="bg-surface "
                        onClick={() => {
                          if (assistant)
                            goToCreateAssistantAnalysis(assistant.getId());
                        }}
                      >
                        <div className="flex w-full cursor-pointer justify-between gap-4 select-none border-y px-4 py-3 sm:px-2">
                          <div
                            className={`${typographyClassNames['heading-01']} text-left text-pretty`}
                          >
                            Gain insights from every interaction eg: Automatic
                            conversation transcripts Quality, sentiment, and SOP
                            adherence analysis Custom reporting and dashboards
                          </div>
                          <ChevronRight className="w-5 h-5" />
                        </div>
                      </div>
                    </div>
                    <div className="group">
                      <h3
                        className={`${typographyClassNames['heading-01']} px-4 py-2 sm:px-2 text-pretty text-muted`}
                      >
                        Webhook & Integration
                      </h3>
                      <div
                        className="bg-surface "
                        onClick={() => {
                          if (assistant)
                            goToCreateAssistantWebhook(assistant.getId());
                        }}
                      >
                        <div className="flex w-full cursor-pointer justify-between gap-4 select-none border-y px-4 py-3 sm:px-2">
                          <div
                            className={`${typographyClassNames['heading-01']} text-left text-pretty`}
                          >
                            Keep your workflows connected by triggering events
                            when key actions happen: eg: Conversation started /
                            ended Escalation to a human agent Custom events for
                            analytics or CRM sync
                          </div>
                          <ChevronRight className="w-5 h-5" />
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            ),
          },
        ]}
      />
    </>
  );
}
