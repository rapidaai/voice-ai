import { useCallback, useContext, useEffect, useRef, useState } from 'react';
import type { CreateOrganizationResponse, ServiceError } from '@rapidaai/react';
import { ArrowRight } from '@carbon/icons-react';
import { useForm } from 'react-hook-form';
import { useNavigate } from 'react-router-dom';
import { Helmet } from '@/app/components/app-shell/helmet';
import { ErrorMessage } from '@/app/components/ui/feedback';
import {
  FluidForm,
  Form,
  ModalBody,
  ModalFooter,
  PrimaryButton,
  SecondaryButton,
  Text,
} from '@/app/components/ui/primitives';
import { createWorkspaceOrganization } from '@/clients';
import { AuthContext } from '@/context/auth-context';
import { useCurrentCredential } from '@/hooks/use-credential';
import { useRapidaStore } from '@/stores/app';
import {
  OrganizationFields,
  type OrganizationFormValues,
} from '@/app/components/domain/forms/organization-fields';

const ORGANIZATION_ERROR = "We couldn't create your organization. Try again.";

export function CreateOrganizationPage({
  isAdditionalOrganization = false,
  onCancel,
  onCreated,
}: {
  isAdditionalOrganization?: boolean;
  onCancel?: () => void;
  onCreated?: () => void;
}) {
  const navigate = useNavigate();
  const { loading, showLoader, hideLoader } = useRapidaStore();
  const { authorize, getOrganizations, setCurrentContext } =
    useContext(AuthContext);
  const { user, authId, token, organizationId } = useCurrentCredential();
  const generation = useRef(0);
  const pending = useRef(false);
  const profileName = user?.name?.trim();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<OrganizationFormValues>({
    mode: 'onSubmit',
    reValidateMode: 'onSubmit',
    defaultValues: {
      organizationName:
        !isAdditionalOrganization && profileName
          ? `${profileName}'s organization`
          : '',
      organizationSize: '',
      organizationIndustry: '',
    },
  });
  const [error, setError] = useState('');
  const [createdOrganizationId, setCreatedOrganizationId] = useState<string>();

  useEffect(() => {
    generation.current++;
    setError('');
    setCreatedOrganizationId(undefined);
    return () => {
      generation.current++;
      if (pending.current) {
        pending.current = false;
        hideLoader();
      }
    };
  }, [authId, token, organizationId, hideLoader]);

  const refreshOrganizations = useCallback(
    (createdId?: string) => {
      const request = generation.current;
      if (!authorize) {
        pending.current = false;
        hideLoader();
        setError("We couldn't refresh your workspace. Log in again.");
        return;
      }
      authorize(
        () => {
          if (generation.current !== request) return;
          pending.current = false;
          hideLoader();
          if (!isAdditionalOrganization) {
            navigate('/onboarding/project');
            return;
          }
          const created = getOrganizations?.().find(
            organization => organization.id === createdId,
          );
          if (!created || !setCurrentContext?.(created)) {
            setError(
              'Your organization was created, but we could not open it yet. Try refreshing your organizations.',
            );
            return;
          }
          navigate('/organization');
          onCreated?.();
        },
        () => {
          if (generation.current !== request) return;
          pending.current = false;
          hideLoader();
          setError(
            'Your organization was created. Refresh your organizations to continue.',
          );
        },
      );
    },
    [
      authorize,
      getOrganizations,
      hideLoader,
      isAdditionalOrganization,
      navigate,
      onCreated,
      setCurrentContext,
    ],
  );

  const afterCreateOrganization = useCallback(
    (err: ServiceError | null, org: CreateOrganizationResponse | null) => {
      if (err) {
        pending.current = false;
        hideLoader();
        setError(ORGANIZATION_ERROR);
        return;
      }

      if (!org?.getSuccess()) {
        pending.current = false;
        hideLoader();
        setError(org?.getError()?.getHumanmessage() || ORGANIZATION_ERROR);
        return;
      }

      const createdId = isAdditionalOrganization ? org.getData()?.getId() : '';
      setCreatedOrganizationId(createdId || '');
      refreshOrganizations(createdId);
    },
    [hideLoader, isAdditionalOrganization, refreshOrganizations],
  );

  const onCreateOrganization = (data: OrganizationFormValues) => {
    if (pending.current) return;
    const request = generation.current;
    setError('');
    pending.current = true;
    showLoader('overlay');
    if (createdOrganizationId !== undefined) {
      refreshOrganizations(createdOrganizationId);
      return;
    }
    createWorkspaceOrganization({
      name: data.organizationName,
      size: data.organizationSize,
      industry: data.organizationIndustry,
      auth: { token, userId: authId },
      callback: (failure, response) => {
        if (generation.current !== request) return;
        afterCreateOrganization(failure, response);
      },
    });
  };

  const fields = (
    <div
      onChange={() => {
        if (error) setError('');
      }}
    >
      <OrganizationFields
        register={register}
        errors={errors}
        fluid={!isAdditionalOrganization}
        disabled={loading || createdOrganizationId !== undefined}
      />
      {error && (
        <div className="mt-6">
          <ErrorMessage message={error} />
        </div>
      )}
    </div>
  );
  const submitAction = (
    <PrimaryButton
      size="lg"
      renderIcon={isAdditionalOrganization ? undefined : ArrowRight}
      type={createdOrganizationId === undefined ? 'submit' : 'button'}
      onClick={
        createdOrganizationId === undefined
          ? undefined
          : () => {
              if (pending.current) return;
              setError('');
              pending.current = true;
              showLoader('overlay');
              refreshOrganizations(createdOrganizationId);
            }
      }
      isLoading={loading}
      className={
        isAdditionalOrganization
          ? undefined
          : '!w-full !max-w-none !justify-between'
      }
    >
      {createdOrganizationId === undefined
        ? 'Create Organization'
        : 'Refresh organizations'}
    </PrimaryButton>
  );

  return (
    <>
      <Helmet
        title={
          isAdditionalOrganization
            ? 'Create Organization'
            : 'Onboarding: Create an organization'
        }
      />
      {!isAdditionalOrganization && (
        <div className="mb-10">
          <Text as="h1" variant="heading-05" className="m-0">
            Create your organization
          </Text>
          <Text as="p" variant="body-02" className="mt-2 text-muted">
            Tell us about your organization to set up your workspace.
          </Text>
        </div>
      )}

      {isAdditionalOrganization ? (
        <Form noValidate onSubmit={handleSubmit(onCreateOrganization)}>
          <ModalBody hasForm hasScrollingContent>
            {fields}
          </ModalBody>
          <ModalFooter>
            {onCancel && (
              <SecondaryButton
                size="lg"
                type="button"
                onClick={onCancel}
                disabled={loading}
              >
                Cancel
              </SecondaryButton>
            )}
            {submitAction}
          </ModalFooter>
        </Form>
      ) : (
        <FluidForm
          noValidate
          data-testid="organization-form"
          onSubmit={handleSubmit(onCreateOrganization)}
        >
          {fields}
          <div className="mt-12" data-testid="organization-actions">
            {submitAction}
          </div>
        </FluidForm>
      )}
    </>
  );
}
