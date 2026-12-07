import { FC, useEffect, useMemo, useState } from 'react';
import { AssistantConfiguration } from '@rapidaai/react';
import {
  Button as CarbonButton,
  ModalBody,
  ModalFooter,
  ModalHeader,
  ComposedModal,
  DataTableSkeleton,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/app/components/ui/primitives/carbon';
import { Add } from '@carbon/icons-react';
import toast from 'react-hot-toast/headless';

import { useCurrentCredential } from '@/hooks/use-credential';
import { useGlobalNavigation } from '@/hooks/use-global-navigator';
import { UrlTableCell } from '@/app/components/ui/table';
import {
  ScrollableTableSection,
  TableSection,
} from '@/app/components/layout/sections/table-section';
import { EmptyState } from '@/app/components/ui/feedback';
import { RecordStatusIndicator } from '@/app/components/ui/feedback';
import { toHumanReadableDateTime } from '@/utils/date';

import {
  toOptionMap,
  AUTH_OPTION_ENDPOINT,
  AUTH_OPTION_METHOD,
} from './shared';
import {
  deleteAssistantConfigurationById,
  listAssistantConfigurations,
  updateAssistantConfigurationEnabled,
} from '@/clients/assistant.client';
import { AssistantSettingsShellHeader } from '@/app/pages/assistant/components/settings-shell-header';
import {
  OverflowMenu,
  OverflowMenuItem,
  typographyClassNames,
} from '@/app/components/ui/primitives';
import { Access, ConsoleAccess } from '@/access';

const authenticationConfigurationType = 'authentication';

const skeletonHeaders = [
  { key: 'provider', header: 'Provider Type' },
  { key: 'method', header: 'Method' },
  { key: 'url', header: 'URL' },
  { key: 'status', header: 'Status' },
  { key: 'date', header: 'Date' },
  { key: 'actions', header: 'Actions' },
];

type AuthenticationAction = 'enable' | 'disable' | 'delete';

interface ConfigureAuthenticationListProps {
  assistantId: string;
}

export const ConfigureAuthenticationList: FC<
  ConfigureAuthenticationListProps
> = ({ assistantId }) => {
  const navigator = useGlobalNavigation();
  const { authId, token, projectId } = useCurrentCredential();

  const [loading, setLoading] = useState(true);
  const [authentication, setAuthentication] =
    useState<AssistantConfiguration | null>(null);
  const [pendingAction, setPendingAction] =
    useState<AuthenticationAction | null>(null);
  const [submittingAction, setSubmittingAction] = useState(false);

  const configureRoute = `/deployment/assistant/${assistantId}/configure-authentication/${
    authentication ? 'edit' : 'create'
  }`;

  const load = () => {
    setLoading(true);
    listAssistantConfigurations({
      assistantId,
      configurationType: authenticationConfigurationType,
      page: 1,
      pageSize: 1,
      criteria: [],
      auth: { projectId, token, userId: authId },
    })
      .then(response => {
        if (!response?.getSuccess()) {
          setAuthentication(null);
          setLoading(false);
          return;
        }

        setAuthentication(response.getDataList()?.[0] || null);
        setLoading(false);
      })
      .catch(() => {
        setAuthentication(null);
        setLoading(false);
      });
  };

  useEffect(() => {
    load();
  }, [assistantId, authId, token, projectId]);

  const optionMap = useMemo(
    () => toOptionMap(authentication?.getOptionsList?.() || []),
    [authentication],
  );
  const authenticationEnabled = authentication?.getEnabled?.() ?? true;

  const closeActionModal = () => {
    if (submittingAction) return;
    setPendingAction(null);
  };

  const onDelete = () => {
    if (!authentication) return;

    setSubmittingAction(true);
    deleteAssistantConfigurationById({
      assistantId,
      configurationId: authentication.getId(),
      auth: { projectId, token, userId: authId },
    })
      .then(response => {
        if (response?.getSuccess()) {
          toast.success('Assistant authentication deleted successfully.');
          setPendingAction(null);
          load();
          return;
        }
        toast.error(
          response?.getError?.()?.getHumanmessage?.() ||
            'Unable to delete assistant authentication.',
        );
      })
      .catch(err => {
        toast.error(
          err?.message || 'Unable to delete assistant authentication.',
        );
      })
      .finally(() => setSubmittingAction(false));
  };

  const setAuthenticationEnabled = (enabled: boolean) => {
    if (!authentication) return;

    setSubmittingAction(true);
    updateAssistantConfigurationEnabled({
      assistantId,
      configurationType: authenticationConfigurationType,
      configuration: authentication,
      enabled,
      auth: { projectId, token, userId: authId },
    })
      .then(response => {
        if (response?.getSuccess()) {
          toast.success(
            `Assistant authentication ${enabled ? 'enabled' : 'disabled'} successfully.`,
          );
          setPendingAction(null);
          load();
          return;
        }
        toast.error(
          response?.getError?.()?.getHumanmessage?.() ||
            `Unable to ${enabled ? 'enable' : 'disable'} assistant authentication.`,
        );
      })
      .catch(err => {
        toast.error(
          err?.message ||
            `Unable to ${enabled ? 'enable' : 'disable'} assistant authentication.`,
        );
      })
      .finally(() => setSubmittingAction(false));
  };

  const confirmAction = () => {
    switch (pendingAction) {
      case 'enable':
        setAuthenticationEnabled(true);
        break;
      case 'disable':
        setAuthenticationEnabled(false);
        break;
      case 'delete':
        onDelete();
        break;
      default:
        break;
    }
  };

  const modalTitle =
    pendingAction === 'enable'
      ? 'Enable authentication?'
      : pendingAction === 'disable'
        ? 'Disable authentication?'
        : 'Delete authentication?';
  const modalContent =
    pendingAction === 'enable'
      ? 'Sessions will be verified before initialization.'
      : pendingAction === 'disable'
        ? 'Sessions will continue without authentication verification.'
        : 'Authentication configuration will be removed from this assistant.';
  const modalPrimaryLabel =
    pendingAction === 'enable'
      ? 'Enable'
      : pendingAction === 'disable'
        ? 'Disable'
        : 'Delete';

  return (
    <div className="flex h-full min-h-0 flex-1 flex-col bg-surface">
      <Access
        requirements={[
          pendingAction === 'delete'
            ? ConsoleAccess.project.resources.delete
            : ConsoleAccess.project.resources.update,
        ]}
      >
        <ComposedModal
          open={Boolean(pendingAction)}
          onClose={closeActionModal}
          size="sm"
          danger={pendingAction !== 'enable'}
        >
          <ModalHeader title={modalTitle} />
          <ModalBody>
            <p>{modalContent}</p>
          </ModalBody>
          <ModalFooter danger={pendingAction !== 'enable'}>
            <CarbonButton
              kind="secondary"
              size="md"
              disabled={submittingAction}
              onClick={closeActionModal}
            >
              Cancel
            </CarbonButton>
            <CarbonButton
              kind={pendingAction === 'enable' ? 'primary' : 'danger'}
              size="md"
              disabled={submittingAction}
              onClick={confirmAction}
            >
              {modalPrimaryLabel}
            </CarbonButton>
          </ModalFooter>
        </ComposedModal>
      </Access>
      <AssistantSettingsShellHeader
        title="Authentication"
        href={`/deployment/assistant/${assistantId}/configure-authentication`}
        onReload={load}
        reloadLabel="Reload authentication"
        primaryAction={{
          label: 'Configure authentication',
          onClick: () => navigator.goTo(configureRoute),
        }}
        primaryActionRequirements={[
          authentication
            ? ConsoleAccess.project.resources.update
            : ConsoleAccess.project.resources.create,
        ]}
      />

      {loading ? (
        <TableSection className="min-h-0 overflow-hidden bg-surface">
          <DataTableSkeleton
            headers={skeletonHeaders}
            columnCount={skeletonHeaders.length}
            rowCount={1}
            showHeader={false}
            showToolbar={false}
            size="lg"
            className="w-full"
          />
        </TableSection>
      ) : authentication ? (
        <TableSection className="min-h-0 bg-surface">
          <ScrollableTableSection>
            <Table className="min-w-max">
              <TableHead>
                <TableRow>
                  <TableHeader>Provider Type</TableHeader>
                  <TableHeader>Method</TableHeader>
                  <TableHeader>URL</TableHeader>
                  <TableHeader>Status</TableHeader>
                  <TableHeader>Date</TableHeader>
                  <TableHeader>Actions</TableHeader>
                </TableRow>
              </TableHead>
              <TableBody>
                <TableRow>
                  <TableCell
                    className={`${typographyClassNames['body-01']} whitespace-nowrap`}
                  >
                    {authentication.getProvider() || 'http'}
                  </TableCell>
                  <TableCell
                    className={`${typographyClassNames['body-01']} whitespace-nowrap`}
                  >
                    {optionMap[AUTH_OPTION_METHOD] || '-'}
                  </TableCell>
                  <UrlTableCell url={optionMap[AUTH_OPTION_ENDPOINT]} />
                  <TableCell
                    className={`${typographyClassNames['body-01']} whitespace-nowrap`}
                  >
                    <RecordStatusIndicator
                      state={authentication.getStatus()}
                      textSize={14}
                    />
                  </TableCell>
                  <TableCell
                    className={`${typographyClassNames['body-01']} whitespace-nowrap`}
                  >
                    {authentication.getCreateddate() &&
                      toHumanReadableDateTime(authentication.getCreateddate()!)}
                  </TableCell>
                  <TableCell
                    className={`${typographyClassNames['body-01']} whitespace-nowrap`}
                    onClick={e => e.stopPropagation()}
                  >
                    <OverflowMenu
                      size="sm"
                      flipped
                      aria-label="Authentication actions"
                    >
                      <Access
                        requirements={[ConsoleAccess.project.resources.update]}
                      >
                        <>
                          <OverflowMenuItem
                            itemText="Edit"
                            onClick={() => navigator.goTo(configureRoute)}
                          />
                          <OverflowMenuItem
                            itemText={
                              authenticationEnabled ? 'Disable' : 'Enable'
                            }
                            onClick={() =>
                              setPendingAction(
                                authenticationEnabled ? 'disable' : 'enable',
                              )
                            }
                          />
                        </>
                      </Access>
                      <Access
                        requirements={[ConsoleAccess.project.resources.delete]}
                      >
                        <OverflowMenuItem
                          itemText="Delete"
                          isDelete
                          onClick={() => setPendingAction('delete')}
                        />
                      </Access>
                    </OverflowMenu>
                  </TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </ScrollableTableSection>
        </TableSection>
      ) : (
        <div className="flex flex-1 items-center justify-center">
          <EmptyState
            icon={Add}
            title="No authentication configured"
            subtitle="Create authentication to verify sessions before initialization."
          />
        </div>
      )}
    </div>
  );
};
