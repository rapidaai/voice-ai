import type { FieldErrors, UseFormRegister } from 'react-hook-form';
import {
  FieldSet,
  FluidSelect,
  FluidTextInput,
  FormLabel,
  Select,
  Stack,
  TextInput,
} from '@/app/components/ui/primitives';
import { HelpToggletip } from '@/app/components/ui/composites/help-toggletip';
import { SelectItem } from '@/app/components/ui/primitives/carbon';

export type OrganizationFormValues = {
  organizationName: string;
  organizationSize: string;
  organizationIndustry: string;
};

export const organizationTypes = [
  { value: 'agency', name: 'Agency or system integrator' },
  { value: 'in-house', name: 'In-house product team' },
  { value: 'enterprise', name: 'Enterprise with multiple teams' },
];

export function OrganizationFields({
  register,
  errors,
  disabled = false,
  fluid = false,
}: {
  register: UseFormRegister<OrganizationFormValues>;
  errors: FieldErrors<OrganizationFormValues>;
  disabled?: boolean;
  fluid?: boolean;
}) {
  const nameField = {
    required: true,
    invalid: Boolean(errors.organizationName),
    invalidText: errors.organizationName?.message,
    ...register('organizationName', {
      required: 'Enter an organization name.',
      setValueAs: value => value.trim(),
    }),
  };
  const typeField = {
    required: true,
    invalid: Boolean(errors.organizationSize),
    invalidText: errors.organizationSize?.message,
    ...register('organizationSize', {
      required: 'Select an organization type.',
    }),
  };
  const industryField = {
    required: true,
    invalid: Boolean(errors.organizationIndustry),
    invalidText: errors.organizationIndustry?.message,
    ...register('organizationIndustry', {
      required: 'Enter an industry.',
      setValueAs: value => value.trim(),
    }),
  };

  return (
    <fieldset disabled={disabled} data-testid="organization-fields">
      <Stack
        gap={fluid ? 0 : 6}
        className={fluid ? 'app-fluid-input-group' : undefined}
      >
        {fluid ? (
          <>
            <FluidTextInput
              id="org-name"
              labelText="Organization name"
              type="text"
              {...nameField}
            />
            <FluidSelect
              id="org-size"
              labelText="Organization type"
              {...typeField}
            >
              <SelectItem value="" text="Select an organization type" />
              {organizationTypes.map(option => (
                <SelectItem
                  key={option.value}
                  value={option.value}
                  text={option.name}
                />
              ))}
            </FluidSelect>
            <FluidTextInput
              id="org-industry"
              labelText="Industry"
              type="text"
              {...industryField}
            />
          </>
        ) : (
          <>
            <FieldSet>
              <div className="flex items-center gap-1">
                <FormLabel id="org-name-label" htmlFor="org-name">
                  Organization Name
                </FormLabel>
                <HelpToggletip
                  label="Organization Name"
                  helpText="Use a name your team will recognize across the workspace."
                />
              </div>
              <TextInput
                id="org-name"
                labelText="Organization Name"
                hideLabel
                aria-labelledby="org-name-label"
                placeholder="e.g., Acme"
                type="text"
                {...nameField}
              />
            </FieldSet>
            <FieldSet>
              <div className="flex items-center gap-1">
                <FormLabel id="org-size-label" htmlFor="org-size">
                  Organization Type
                </FormLabel>
                <HelpToggletip
                  label="Organization Type"
                  helpText="Choose the option that best describes your organization: agency, in-house team, or enterprise."
                />
              </div>
              <Select
                id="org-size"
                labelText="Organization Type"
                hideLabel
                aria-labelledby="org-size-label"
                placeholder="Select an organization type"
                options={organizationTypes}
                {...typeField}
              />
            </FieldSet>
            <FieldSet>
              <div className="flex items-center gap-1">
                <FormLabel id="org-industry-label" htmlFor="org-industry">
                  Industry
                </FormLabel>
                <HelpToggletip
                  label="Industry"
                  helpText="Enter the primary industry your organization operates in."
                />
              </div>
              <TextInput
                id="org-industry"
                labelText="Industry"
                hideLabel
                aria-labelledby="org-industry-label"
                placeholder="e.g., Healthcare, finance, or retail"
                type="text"
                {...industryField}
              />
            </FieldSet>
          </>
        )}
      </Stack>
    </fieldset>
  );
}
