import { Modal, ModalHeader } from '@/app/components/ui/primitives';
import { CreateOrganizationPage } from '@/app/pages/user-onboarding/user-organization';
import { useRapidaStore } from '@/stores/app';

export function CreateOrganizationDialog({
  onClose,
  onCreated,
}: {
  onClose: () => void;
  onCreated: () => void;
}) {
  const { loading } = useRapidaStore();
  const closeDialog = () => {
    if (loading) return false;
    onClose();
  };

  return (
    <Modal
      open
      onClose={closeDialog}
      size="sm"
      preventCloseOnClickOutside
      selectorPrimaryFocus="#org-name"
      aria-label="Create Organization"
    >
      <ModalHeader title="Create Organization" onClose={closeDialog} />
      <CreateOrganizationPage
        isAdditionalOrganization
        onCancel={closeDialog}
        onCreated={() => {
          onCreated();
          onClose();
        }}
      />
    </Modal>
  );
}
