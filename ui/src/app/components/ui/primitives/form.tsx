import type {
  ReactNode,
  ChangeEvent,
  ComponentPropsWithoutRef,
  FormEvent,
  ForwardRefExoticComponent,
  KeyboardEventHandler,
  MouseEvent,
  RefAttributes,
} from 'react';
import { forwardRef } from 'react';
import {
  Form as CarbonForm,
  FluidForm as CarbonFluidForm,
  Stack as CarbonStack,
  Checkbox as CarbonCheckbox,
  CheckboxSkeleton as CarbonCheckboxSkeleton,
  FormGroup as CarbonFormGroup,
  FluidSelect as CarbonFluidSelect,
  FluidTextArea as CarbonFluidTextArea,
  FluidTextInput as CarbonFluidTextInput,
  TextInput as CarbonTextInput,
  TextInputSkeleton as CarbonTextInputSkeleton,
  TextArea as CarbonTextArea,
  TextAreaSkeleton as CarbonTextAreaSkeleton,
} from '@carbon/react';
import { cn } from '@/utils';

type InputSize = NonNullable<
  ComponentPropsWithoutRef<typeof CarbonTextInput>['size']
>;
type StackOrientation = 'horizontal' | 'vertical';

export interface CarbonFormProps {
  children: ReactNode;
  className?: string;
  noValidate?: boolean;
  onSubmit?: (e: FormEvent<HTMLFormElement>) => void;
}

/** Carbon Form: standard form wrapper with Carbon spacing. */
export function Form({
  children,
  className,
  noValidate,
  onSubmit,
}: CarbonFormProps) {
  return (
    <CarbonForm
      className={cn(className)}
      noValidate={noValidate}
      onSubmit={onSubmit}
    >
      {children}
    </CarbonForm>
  );
}

export type CarbonFluidFormProps = ComponentPropsWithoutRef<'form'>;

/** Carbon FluidForm: applies the fluid field treatment to its form controls. */
export function FluidForm({ className, ...rest }: CarbonFluidFormProps) {
  return <CarbonFluidForm className={cn(className)} {...rest} />;
}

export interface CarbonStackProps {
  children: ReactNode;
  className?: string;
  gap: number;
  orientation?: StackOrientation;
}

/** Carbon Stack: layout utility for consistent spacing between elements. */
export function Stack({
  children,
  className,
  gap,
  orientation = 'vertical',
}: CarbonStackProps) {
  return (
    <CarbonStack className={cn(className)} gap={gap} orientation={orientation}>
      {children}
    </CarbonStack>
  );
}

export interface CarbonFormGroupProps {
  children: ReactNode;
  legendText: ReactNode;
  className?: string;
  disabled?: boolean;
  invalid?: boolean;
  message?: boolean;
  messageText?: string;
}

/** Carbon FormGroup: fieldset wrapper with a legend label. */
export function FormGroup({
  children,
  legendText,
  className,
  disabled = false,
  invalid = false,
  message = false,
  messageText,
}: CarbonFormGroupProps) {
  return (
    <CarbonFormGroup
      className={cn(className)}
      legendText={legendText}
      disabled={disabled}
      invalid={invalid}
      message={message}
      messageText={messageText}
    >
      {children}
    </CarbonFormGroup>
  );
}

export interface CarbonTextInputProps {
  id: string;
  labelText: ReactNode;
  className?: string;
  defaultValue?: string | number;
  decorator?: ReactNode;
  disabled?: boolean;
  helperText?: ReactNode;
  hideLabel?: boolean;
  inline?: boolean;
  invalid?: boolean;
  invalidText?: ReactNode;
  max?: number | string;
  min?: number | string;
  name?: string;
  onChange?: (e: ChangeEvent<HTMLInputElement>) => void;
  onClick?: (e: MouseEvent<HTMLElement>) => void;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement>;
  placeholder?: string;
  readOnly?: boolean;
  required?: boolean;
  size?: InputSize;
  step?: number | string;
  type?: string;
  value?: string | number;
  warn?: boolean;
  warnText?: ReactNode;
  enableCounter?: boolean;
  maxCount?: number;
  autoComplete?: string;
  'aria-describedby'?: string;
  'data-testid'?: string;
}

/** Carbon TextInput: single-line text field with label, helper, and validation. */
export const TextInput = forwardRef<HTMLInputElement, CarbonTextInputProps>(
  ({ id, labelText, className, size = 'md', ...rest }, ref) => {
    // Keep errors readable without relying on aria-errormessage support.
    return (
      <CarbonTextInput
        ref={ref}
        id={id}
        labelText={labelText}
        className={cn(className)}
        size={size}
        {...rest}
        {...(rest.invalid && !rest.disabled && !rest.readOnly
          ? {
              'aria-describedby': [rest['aria-describedby'], `${id}-error-msg`]
                .filter(Boolean)
                .join(' '),
            }
          : {})}
      />
    );
  },
);

export type CarbonFluidTextInputProps = Omit<
  CarbonTextInputProps,
  'helperText' | 'hideLabel' | 'inline' | 'size'
>;

type FluidTextInputComponent = ForwardRefExoticComponent<
  CarbonFluidTextInputProps & {
    isPassword?: boolean;
  } & RefAttributes<HTMLInputElement>
>;

const TypedCarbonFluidTextInput =
  CarbonFluidTextInput as FluidTextInputComponent;

/** Carbon FluidTextInput: full-width field row for fluid forms and panels. */
export const FluidTextInput = forwardRef<
  HTMLInputElement,
  CarbonFluidTextInputProps
>(({ className, ...rest }, ref) => (
  <TypedCarbonFluidTextInput ref={ref} className={cn(className)} {...rest} />
));

/** Carbon FluidPasswordInput: fluid field row with password visibility control. */
export const FluidPasswordInput = forwardRef<
  HTMLInputElement,
  CarbonFluidTextInputProps
>(({ className, ...rest }, ref) => (
  <TypedCarbonFluidTextInput
    ref={ref}
    className={cn(className)}
    isPassword
    {...rest}
  />
));

export type CarbonFluidSelectProps = ComponentPropsWithoutRef<
  typeof CarbonFluidSelect
> &
  Pick<
    ComponentPropsWithoutRef<'select'>,
    'name' | 'onBlur' | 'required' | 'value'
  >;

type FluidSelectComponent = ForwardRefExoticComponent<
  CarbonFluidSelectProps & RefAttributes<HTMLSelectElement>
>;

const TypedCarbonFluidSelect = CarbonFluidSelect as FluidSelectComponent;

/** Carbon FluidSelect: full-width select row for fluid forms and panels. */
export const FluidSelect = forwardRef<
  HTMLSelectElement,
  CarbonFluidSelectProps
>(({ className, ...rest }, ref) => (
  <TypedCarbonFluidSelect ref={ref} className={cn(className)} {...rest} />
));

export type CarbonFluidTextAreaProps = ComponentPropsWithoutRef<
  typeof CarbonFluidTextArea
> &
  Pick<ComponentPropsWithoutRef<'textarea'>, 'name' | 'onBlur' | 'required'> & {
    isCode?: boolean;
  };

/** Carbon FluidTextArea: full-width multiline row for fluid forms and panels. */
export function FluidTextArea({
  className,
  isCode = false,
  ...rest
}: CarbonFluidTextAreaProps) {
  return (
    <CarbonFluidTextArea
      className={cn(isCode && '[&_textarea]:font-mono', className)}
      {...rest}
    />
  );
}

/** Carbon TextInputSkeleton: loading placeholder for TextInput. */
export function TextInputSkeleton({
  className,
  hideLabel = false,
}: {
  className?: string;
  hideLabel?: boolean;
}) {
  return (
    <CarbonTextInputSkeleton className={cn(className)} hideLabel={hideLabel} />
  );
}

export interface CarbonTextAreaProps {
  labelText: ReactNode;
  className?: string;
  cols?: number;
  defaultValue?: string | number;
  decorator?: ReactNode;
  disabled?: boolean;
  helperText?: ReactNode;
  hideLabel?: boolean;
  id?: string;
  invalid?: boolean;
  invalidText?: ReactNode;
  name?: string;
  isCode?: boolean;
  onBlur?: (e: ChangeEvent<HTMLTextAreaElement>) => void;
  onChange?: (e: ChangeEvent<HTMLTextAreaElement>) => void;
  placeholder?: string;
  readOnly?: boolean;
  required?: boolean;
  rows?: number;
  value?: string | number;
  warn?: boolean;
  warnText?: ReactNode;
  enableCounter?: boolean;
  maxCount?: number;
}

/** Carbon TextArea: multi-line text field with label, helper, and validation. */
export const TextArea = forwardRef<HTMLTextAreaElement, CarbonTextAreaProps>(
  ({ labelText, className, isCode = false, rows = 4, ...rest }, ref) => (
    <CarbonTextArea
      ref={ref}
      labelText={labelText}
      className={cn(isCode && '[&_textarea]:font-mono', className)}
      rows={rows}
      {...rest}
    />
  ),
);

/** Carbon TextAreaSkeleton: loading placeholder for TextArea. */
export function TextAreaSkeleton({
  className,
  hideLabel = false,
}: {
  className?: string;
  hideLabel?: boolean;
}) {
  return (
    <CarbonTextAreaSkeleton className={cn(className)} hideLabel={hideLabel} />
  );
}

export interface CarbonCheckboxProps {
  id: string;
  labelText: string;
  className?: string;
  checked?: boolean;
  defaultChecked?: boolean;
  disabled?: boolean;
  helperText?: ReactNode;
  hideLabel?: boolean;
  indeterminate?: boolean;
  invalid?: boolean;
  invalidText?: ReactNode;
  name?: string;
  onChange?: (
    e: ChangeEvent<HTMLInputElement>,
    data: { checked: boolean; id: string },
  ) => void;
  onClick?: (e: MouseEvent<HTMLInputElement>) => void;
  warn?: boolean;
  warnText?: ReactNode;
}

/** Carbon Checkbox: single checkbox with label and validation support. */
export function Checkbox({
  id,
  labelText,
  className,
  ...rest
}: CarbonCheckboxProps) {
  return (
    <CarbonCheckbox
      id={id}
      labelText={labelText}
      className={cn(className)}
      {...rest}
    />
  );
}

/** Carbon CheckboxSkeleton: loading placeholder for Checkbox. */
export function CheckboxSkeleton({ className }: { className?: string }) {
  return <CarbonCheckboxSkeleton className={cn(className)} />;
}
