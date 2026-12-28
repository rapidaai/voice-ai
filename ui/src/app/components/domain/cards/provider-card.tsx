import { CatalogCard } from '@/app/components/ui/composites/catalog-card';
import { useAllProviderCredentials } from '@/hooks/use-model';
import type { HTMLAttributes } from 'react';
import { memo, useMemo, useState } from 'react';
import { CreateProviderCredentialDialog } from '@/app/components/dialogs/provider';
import { ViewProviderCredentialDialog } from '@/app/components/dialogs/provider';
import { IntegrationProvider } from '@/providers';
import { Launch, Plug } from '@carbon/icons-react';
import { useGlobalNavigation } from '@/hooks/use-global-navigator';
import { OverflowMenu, OverflowMenuItem } from '@/app/components/ui/primitives';
import { PrimaryButton, GhostButton } from '@/app/components/ui/primitives';
import IconIndicator from '@carbon/react/es/components/IconIndicator';
import { Access, ConsoleAccess } from '@/access';

interface ProviderCardProps extends HTMLAttributes<HTMLDivElement> {
  provider: IntegrationProvider;
}

interface ProviderCredentialActionProps {
  provider: IntegrationProvider;
}

function CreateProviderCredentialMenuAction({
  provider,
}: ProviderCredentialActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      <OverflowMenuItem
        itemText="Create a credential"
        onClick={() => setIsOpen(true)}
      />
      <CreateProviderCredentialDialog
        modalOpen={isOpen}
        setModalOpen={setIsOpen}
        currentProvider={provider.code}
      />
    </>
  );
}

function ViewProviderCredentialMenuAction({
  provider,
}: ProviderCredentialActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      <OverflowMenuItem
        itemText="View credential"
        onClick={() => setIsOpen(true)}
      />
      <ViewProviderCredentialDialog
        modalOpen={isOpen}
        setModalOpen={setIsOpen}
        currentProvider={provider}
      />
    </>
  );
}

function ProviderCredentialActionsMenu({
  provider,
}: ProviderCredentialActionProps) {
  return (
    <Access
      requirements={[
        ConsoleAccess.providerCredentials.create,
        ConsoleAccess.providerCredentials.readMetadata,
      ]}
      match="any"
    >
      <OverflowMenu size="sm" flipped iconDescription="Actions">
        <Access requirements={[ConsoleAccess.providerCredentials.create]}>
          <CreateProviderCredentialMenuAction provider={provider} />
        </Access>
        <Access requirements={[ConsoleAccess.providerCredentials.readMetadata]}>
          <ViewProviderCredentialMenuAction provider={provider} />
        </Access>
      </OverflowMenu>
    </Access>
  );
}

function SetupProviderCredentialAction({
  provider,
}: ProviderCredentialActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      <PrimaryButton
        size="sm"
        className="invisible group-hover:visible"
        onClick={() => setIsOpen(true)}
      >
        Set Up
      </PrimaryButton>
      <CreateProviderCredentialDialog
        modalOpen={isOpen}
        setModalOpen={setIsOpen}
        currentProvider={provider.code}
      />
    </>
  );
}

function ProviderCardComponent({ provider, className }: ProviderCardProps) {
  const { goTo } = useGlobalNavigation();
  const { providerCredentials } = useAllProviderCredentials();
  const [failedImage, setFailedImage] = useState<string>();

  const isConnected = useMemo(
    () =>
      providerCredentials.some(
        credential => credential.getProvider() === provider.code,
      ),
    [provider.code, providerCredentials],
  );

  return (
    <CatalogCard
      className={className}
      data-id={provider.code}
      title={provider.name}
      description={provider.description}
      icon={
        !provider.image || failedImage === provider.image ? (
          <Plug size={24} aria-hidden="true" />
        ) : (
          <img
            src={provider.image}
            alt={provider.name}
            className="h-8 w-8 object-contain"
            onError={() => setFailedImage(provider.image)}
          />
        )
      }
      headerActions={<ProviderCredentialActionsMenu provider={provider} />}
      status={
        isConnected && (
          <IconIndicator kind="succeeded" label="Connected" size={16} />
        )
      }
      actions={
        <>
          {!isConnected && (
            <Access requirements={[ConsoleAccess.providerCredentials.create]}>
              <SetupProviderCredentialAction provider={provider} />
            </Access>
          )}
          {provider.url && (
            <GhostButton
              size="sm"
              hasIconOnly
              renderIcon={Launch}
              iconDescription="Open provider"
              onClick={() => goTo(provider.url!)}
            />
          )}
        </>
      }
    />
  );
}

export const ProviderCard = memo(ProviderCardComponent);
