import { OrganizationAuditLog } from '@/app/components/domain/organization-audit-log';
import { Modal, ModalBody, ModalHeader } from '@/app/components/ui/primitives';

export function OrganizationActivitiesDialog({
  organizationName,
  organizationId,
  onClose,
}: {
  organizationName: string;
  organizationId: string;
  onClose: () => void;
}) {
  return (
    <Modal
      open
      size="lg"
      onClose={onClose}
      aria-label="Activities & Audit"
      selectorPrimaryFocus='[aria-label="Organization Audit Table"]'
    >
      <ModalHeader
        label={organizationName}
        title="Activities & Audit"
        onClose={onClose}
      />
      <ModalBody>
        <div className="flex h-[60vh] min-h-0 flex-col">
          <OrganizationAuditLog organizationId={organizationId} />
        </div>
      </ModalBody>
    </Modal>
  );
}
