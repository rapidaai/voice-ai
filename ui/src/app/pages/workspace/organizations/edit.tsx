import { useContext, useEffect, useRef, useState } from 'react';
import { useForm } from 'react-hook-form';
import {
  OrganizationFields,
  type OrganizationFormValues,
} from '@/app/components/domain/forms/organization-fields';
import {
  Form,
  Modal,
  ModalBody,
  ModalFooter,
  ModalHeader,
  PrimaryButton,
  SecondaryButton,
  Text,
} from '@/app/components/ui/primitives';
import { ErrorMessage } from '@/app/components/ui/feedback';
import {
  getWorkspaceOrganization,
  updateWorkspaceOrganization,
} from '@/clients';
import { AuthContext } from '@/context/auth-context';
import { useCurrentCredential } from '@/hooks/use-credential';

export function EditOrganizationDialog({
  organizationId,
  onSaved,
  onClose,
}: {
  organizationId: string;
  onSaved: () => void;
  onClose: () => void;
}) {
  const { authId, token } = useCurrentCredential();
  const { authorize } = useContext(AuthContext);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState('');
  const [revision, setRevision] = useState(0);
  const generation = useRef(0);
  const {
    register,
    handleSubmit,
    reset,
    setFocus,
    formState: { errors, isDirty },
  } = useForm<OrganizationFormValues>({
    mode: 'onSubmit',
    reValidateMode: 'onSubmit',
    defaultValues: {
      organizationName: '',
      organizationSize: '',
      organizationIndustry: '',
    },
  });

  useEffect(() => {
    const request = ++generation.current;
    setLoading(true);
    setLoaded(false);
    setSaved(false);
    setSaving(false);
    setError('');
    reset({
      organizationName: '',
      organizationSize: '',
      organizationIndustry: '',
    });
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
              'Unable to load organization details. Try again.',
          );
          return;
        }
        reset({
          organizationName: organization.getName(),
          organizationSize: organization.getSize(),
          organizationIndustry: organization.getIndustry(),
        });
        setLoaded(true);
      },
    });
    return () => {
      generation.current++;
    };
  }, [organizationId, authId, token, revision, reset]);

  useEffect(() => {
    if (loaded) setFocus('organizationName');
  }, [loaded, setFocus]);

  // A completed update is only retried through authorization refresh, never resubmitted.
  const refreshOrganizations = () => {
    const request = generation.current;
    setSaving(true);
    setError('');
    if (!authorize) {
      setSaving(false);
      setError('Changes saved. Refresh your organizations to continue.');
      return;
    }
    authorize(
      () => {
        if (generation.current !== request) return;
        setSaving(false);
        onSaved();
        onClose();
      },
      () => {
        if (generation.current !== request) return;
        setSaving(false);
        setError('Changes saved. Refresh your organizations to continue.');
      },
    );
  };
  const save = (values: OrganizationFormValues) => {
    if (saving || !loaded || saved) return;
    const request = generation.current;
    setSaving(true);
    setError('');
    updateWorkspaceOrganization({
      organizationId,
      name: values.organizationName,
      size: values.organizationSize,
      industry: values.organizationIndustry,
      auth: { organizationId, token, userId: authId },
      callback: (failure, response) => {
        if (generation.current !== request) return;
        if (failure || !response?.getSuccess()) {
          setSaving(false);
          setError(
            response?.getError()?.getHumanmessage() ||
              'Unable to save organization changes. Try again.',
          );
          return;
        }
        setSaved(true);
        refreshOrganizations();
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
      selectorPrimaryFocus="#org-name"
      aria-label="Edit Organization"
    >
      <ModalHeader title="Edit Organization" onClose={close} />
      <Form noValidate onSubmit={handleSubmit(save)}>
        <ModalBody hasForm hasScrollingContent>
          {loading && <Text role="status">Loading organization details…</Text>}
          <OrganizationFields
            register={register}
            errors={errors}
            disabled={loading || !loaded || saving || saved}
          />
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
          {saved ? (
            <PrimaryButton
              size="lg"
              type="button"
              onClick={refreshOrganizations}
              isLoading={saving}
            >
              Refresh organizations
            </PrimaryButton>
          ) : !loaded && !loading ? (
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
