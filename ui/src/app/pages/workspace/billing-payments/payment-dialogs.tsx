import {
  Modal,
  ModalBody,
  ModalFooter,
  ModalHeader,
  PrimaryButton,
  SecondaryButton,
  Text,
} from '@/app/components/ui/primitives';
import { Notification } from '@/app/components/ui/feedback';

export function HostedBillingDialog({
  title,
  description,
  error,
  sessionUrl,
  busy,
  canContinue,
  onContinue,
  onClose,
}: {
  title: string;
  description: string;
  error?: string;
  sessionUrl?: string;
  busy: boolean;
  canContinue: boolean;
  onContinue: () => void;
  onClose: () => void;
}) {
  return (
    <Modal
      open
      size="sm"
      onClose={onClose}
      aria-label={title}
      preventCloseOnClickOutside
    >
      <ModalHeader title={title} onClose={onClose} />
      <ModalBody>
        <Text as="p" variant="body-01">
          {description}
        </Text>
        <Text as="p" variant="body-01" className="mt-4 text-muted">
          Continue to the secure billing page to review and confirm. Your plan
          and payment details update after confirmation.
        </Text>
        {error && (
          <Notification
            kind="error"
            title="Unable to Open Billing"
            subtitle={error}
            className="mt-4"
          />
        )}
      </ModalBody>
      <ModalFooter>
        <SecondaryButton size="lg" onClick={onClose}>
          Cancel
        </SecondaryButton>
        {sessionUrl && canContinue ? (
          <PrimaryButton size="lg" href={sessionUrl}>
            Open Billing Page
          </PrimaryButton>
        ) : (
          <PrimaryButton
            size="lg"
            disabled={!canContinue || busy}
            onClick={onContinue}
          >
            {busy ? 'Opening…' : error ? 'Try Again' : 'Continue'}
          </PrimaryButton>
        )}
      </ModalFooter>
    </Modal>
  );
}
