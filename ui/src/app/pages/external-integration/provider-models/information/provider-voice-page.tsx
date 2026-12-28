import { Helmet } from '@/app/components/app-shell/helmet';
import { CreateProviderCredentialDialog } from '@/app/components/dialogs/provider';
import { ViewProviderCredentialDialog } from '@/app/components/dialogs/provider';
import { PageHeader } from '@/app/components/layout/page-header';
import { pageContentBoundaryClassName } from '@/app/components/layout/page-content';
import {
  Divider,
  GhostButton,
  PrimaryButton,
  Tag,
} from '@/app/components/ui/primitives';
import {
  VoiceCatalog,
  VoiceCatalogItem,
} from '@/app/pages/external-integration/provider-models/information/voice-catalog';
import { useAllProviderCredentials } from '@/hooks/use-model';
import { RapidaProvider } from '@/providers';
import { Add, ModelAlt } from '@carbon/icons-react';
import { useMemo, useState } from 'react';
import { Access, ConsoleAccess } from '@/access';

function CreateProviderCredentialAction({
  provider,
}: {
  provider: RapidaProvider;
}) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      <PrimaryButton size="md" renderIcon={Add} onClick={() => setIsOpen(true)}>
        Add new credential
      </PrimaryButton>
      <CreateProviderCredentialDialog
        modalOpen={isOpen}
        setModalOpen={setIsOpen}
        currentProvider={provider.code}
      />
    </>
  );
}

function ManageProviderCredentialsAction({
  provider,
}: {
  provider: RapidaProvider;
}) {
  const [isViewOpen, setIsViewOpen] = useState(false);

  return (
    <>
      <GhostButton size="md" onClick={() => setIsViewOpen(true)}>
        Manage credentials
      </GhostButton>
      <ViewProviderCredentialDialog
        modalOpen={isViewOpen}
        setModalOpen={setIsViewOpen}
        currentProvider={provider}
      />
    </>
  );
}

export function ProviderVoicePage(props: {
  provider?: RapidaProvider;
  voices: VoiceCatalogItem[];
}) {
  const { provider, voices } = props;
  const { providerCredentials } = useAllProviderCredentials();
  const [imageFailed, setImageFailed] = useState(false);
  const connected = useMemo(
    () =>
      providerCredentials.some(
        credential => credential.getProvider() === provider?.code,
      ),
    [provider?.code, providerCredentials],
  );

  if (!provider) return null;

  return (
    <main
      data-page-scroll
      className="min-h-0 flex-1 overflow-auto bg-surface text-foreground"
    >
      <div className="flex min-h-full flex-col">
        <Helmet title={`${provider.name} voices`} />
        <PageHeader
          className="border-b-0"
          contentClassName={pageContentBoundaryClassName}
          title={provider.name}
          description={provider.description}
          titleStart={
            <div className="flex h-12 w-12 shrink-0 items-center justify-center border border-border-subtle bg-layer">
              {provider.image && !imageFailed ? (
                <img
                  src={provider.image}
                  alt={`${provider.name} logo`}
                  className="max-h-10 max-w-10 object-contain"
                  onError={() => setImageFailed(true)}
                />
              ) : (
                <ModelAlt
                  aria-label={`${provider.name} logo unavailable`}
                  data-testid="provider-logo-fallback"
                  size={24}
                />
              )}
            </div>
          }
          contextualActions={
            <Tag type={connected ? 'green' : 'gray'}>
              {connected ? 'Connected' : 'Setup required'}
            </Tag>
          }
          pageActions={
            <>
              {connected ? (
                <Access
                  requirements={[
                    ConsoleAccess.providerCredentials.readMetadata,
                  ]}
                >
                  <ManageProviderCredentialsAction provider={provider} />
                </Access>
              ) : null}
              <Access requirements={[ConsoleAccess.providerCredentials.create]}>
                <CreateProviderCredentialAction provider={provider} />
              </Access>
            </>
          }
        />
        <div className={`${pageContentBoundaryClassName} px-4 md:px-8`}>
          <Divider />
        </div>
        <div
          className={`${pageContentBoundaryClassName} flex min-w-0 flex-1 flex-col px-4 pt-4 md:px-8 md:pt-8`}
        >
          <VoiceCatalog voices={voices} />
        </div>
      </div>
    </main>
  );
}
