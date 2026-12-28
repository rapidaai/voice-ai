import { useEffect, useRef, useState } from 'react';
import { useForm } from 'react-hook-form';
import {
  getWorkspaceOrganization,
  updateWorkspaceOrganization,
} from '@/clients';
import { useCurrentCredential } from '@/hooks/use-credential';
import { ErrorMessage } from '@/app/components/ui/feedback';
import {
  Form,
  Modal,
  ModalBody,
  ModalFooter,
  ModalHeader,
  PrimaryButton,
  SecondaryButton,
  Stack,
  TextInput,
  Text,
} from '@/app/components/ui/primitives';

export type ContactPersonValues = {
  name: string;
  email: string;
  phone: string;
};

export function EditContactPersonDialog({
  organizationName,
  organizationId,
  onClose,
}: {
  organizationName: string;
  organizationId: string;
  onClose: () => void;
}) {
  const { authId, token } = useCurrentCredential();
  const [loading, setLoading] = useState(true);
  const [loaded, setLoaded] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [revision, setRevision] = useState(0);
  const generation = useRef(0);
  const {
    reset,
    setFocus,
    register,
    handleSubmit,
    formState: { errors, isDirty },
  } = useForm<ContactPersonValues>({
    mode: 'onSubmit',
    reValidateMode: 'onSubmit',
    defaultValues: { name: '', email: '', phone: '' },
  });

  useEffect(() => {
    const request = ++generation.current;
    setLoading(true);
    setLoaded(false);
    setSaving(false);
    setError('');
    reset({ name: '', email: '', phone: '' });
    getWorkspaceOrganization({
      auth: { organizationId, token, userId: authId },
      callback: (failure, response) => {
        if (generation.current !== request) return;
        setLoading(false);
        const organization = response?.getData();
        if (
          failure ||
          !response?.getSuccess() ||
          !organization ||
          organization.getId() !== organizationId
        ) {
          setError(
            response?.getError()?.getHumanmessage() ||
              'Unable to load contact details. Try again.',
          );
          return;
        }
        reset({
          name: organization.getContactname(),
          email: organization.getContact(),
          phone: organization.getContactphone(),
        });
        setLoaded(true);
      },
    });
    return () => {
      generation.current++;
    };
  }, [organizationId, authId, token, revision, reset]);

  useEffect(() => {
    if (loaded) setFocus('name');
  }, [loaded, setFocus]);
  const save = (values: ContactPersonValues) => {
    if (saving || !loaded) return;
    const request = generation.current;
    setSaving(true);
    setError('');
    updateWorkspaceOrganization({
      organizationId,
      contact: values.email,
      contactName: values.name,
      contactPhone: values.phone,
      auth: { organizationId, token, userId: authId },
      callback: (failure, response) => {
        if (generation.current !== request) return;
        setSaving(false);
        if (failure || !response?.getSuccess()) {
          setError(
            response?.getError()?.getHumanmessage() ||
              'Unable to save contact details. Try again.',
          );
          return;
        }
        onClose();
      },
    });
  };
  const close = () => {
    if (!saving) onClose();
  };

  return (
    <Modal
      open
      onClose={close}
      size="sm"
      preventCloseOnClickOutside
      selectorPrimaryFocus="#org-contact-name"
      aria-label="Edit Contact Person"
    >
      <ModalHeader
        label={organizationName}
        title="Edit Contact Person"
        onClose={close}
      />
      <Form noValidate onSubmit={handleSubmit(save)}>
        <ModalBody hasForm hasScrollingContent>
          {loading && <Text role="status">Loading contact details…</Text>}
          <fieldset disabled={loading || !loaded || saving}>
            <Stack gap={6}>
              <TextInput
                id="org-contact-name"
                labelText="Full Name"
                placeholder="e.g., Jane Smith"
                autoComplete="name"
                required
                invalid={Boolean(errors.name)}
                invalidText={errors.name?.message}
                {...register('name', {
                  required: 'Enter a contact name.',
                  setValueAs: value => value.trim(),
                })}
              />
              <TextInput
                id="org-contact-email"
                labelText="Email Address"
                placeholder="jane@company.com"
                type="email"
                autoComplete="email"
                required
                invalid={Boolean(errors.email)}
                invalidText={errors.email?.message}
                {...register('email', {
                  required: 'Enter an email address.',
                  setValueAs: value => value.trim(),
                  pattern: {
                    value: /^[^\s@]+@[^\s@]+\.[^\s@]+$/,
                    message: 'Enter a valid email address.',
                  },
                })}
              />
              <TextInput
                id="org-contact-phone"
                labelText="Phone Number (Optional)"
                placeholder="e.g., +1 415 555 0123"
                type="tel"
                autoComplete="tel"
                {...register('phone', {
                  setValueAs: value => value.trim(),
                })}
              />
            </Stack>
          </fieldset>
          {error && (
            <div className="mt-6">
              <ErrorMessage message={error} />
            </div>
          )}
        </ModalBody>
        <ModalFooter>
          <SecondaryButton
            size="lg"
            type="button"
            onClick={close}
            disabled={saving}
          >
            Cancel
          </SecondaryButton>
          {!loaded && !loading ? (
            <PrimaryButton
              size="lg"
              type="button"
              onClick={() => setRevision(value => value + 1)}
            >
              Retry
            </PrimaryButton>
          ) : (
            <PrimaryButton
              size="lg"
              type="submit"
              disabled={!isDirty || loading || !loaded || saving}
              isLoading={saving}
            >
              Save changes
            </PrimaryButton>
          )}
        </ModalFooter>
      </Form>
    </Modal>
  );
}
