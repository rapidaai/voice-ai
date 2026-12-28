import React from 'react';
import { act, render, screen, waitFor } from '@testing-library/react';
import '@testing-library/jest-dom';
import userEvent from '@testing-library/user-event';

import { CreateOrganizationPage } from '@/app/pages/user-onboarding/user-organization';
import { AuthContext } from '@/context/auth-context';
import { CreateOrganization } from '@rapidaai/react';

const mockNavigate = jest.fn();
const mockShowLoader = jest.fn();
const mockHideLoader = jest.fn();

let mockCredential = {
  user: { name: 'John' },
  authId: 'auth-1',
  token: 'token-1',
};

jest.mock('@rapidaai/react', () => ({
  ConnectionConfig: class ConnectionConfig {},
  CreateOrganization: jest.fn(),
}));

jest.mock('react-router-dom', () => ({
  ...jest.requireActual('react-router-dom'),
  useNavigate: () => mockNavigate,
}));

jest.mock('@/stores/app', () => ({
  useRapidaStore: () => ({
    loading: false,
    showLoader: mockShowLoader,
    hideLoader: mockHideLoader,
  }),
}));

jest.mock('@/hooks/use-credential', () => ({
  useCurrentCredential: () => mockCredential,
}));

jest.mock('@/app/components/app-shell/helmet', () => ({
  Helmet: () => null,
}));

jest.mock('@/app/components/ui/composites/help-toggletip', () => ({
  HelpToggletip: ({ label }: { label: string }) => (
    <button type="button" aria-label={`${label} information`} />
  ),
}));

jest.mock('@/app/components/ui/primitives/form', () => ({
  Form: ({ children, ...props }: any) => <form {...props}>{children}</form>,
  Stack: ({ children }: any) => <div>{children}</div>,
  TextInput: require('react').forwardRef(
    (
      { labelText, helperText, hideLabel, invalid, invalidText, ...props }: any,
      ref: any,
    ) => (
      <label>
        {labelText}
        <input ref={ref} aria-invalid={invalid} {...props} />
        {invalid ? <span>{invalidText}</span> : null}
      </label>
    ),
  ),
  FluidForm: ({ children, ...props }: any) => (
    <form data-fluid-form="true" {...props}>
      {children}
    </form>
  ),
  FluidTextInput: require('react').forwardRef(
    (
      { labelText, helperText, invalid, invalidText, ...props }: any,
      ref: any,
    ) => (
      <label>
        {labelText}
        <input ref={ref} aria-invalid={invalid} {...props} />
        {invalid ? <span>{invalidText}</span> : null}
      </label>
    ),
  ),
  FluidSelect: require('react').forwardRef(
    (
      { labelText, helperText, children, invalid, invalidText, ...props }: any,
      ref: any,
    ) => (
      <label>
        {labelText}
        <select ref={ref} aria-invalid={invalid} {...props}>
          {children}
        </select>
        {invalid ? <span>{invalidText}</span> : null}
      </label>
    ),
  ),
}));

jest.mock('@/app/components/ui/primitives/button', () => ({
  SecondaryButton: ({ children, ...props }: any) => (
    <button {...props}>{children}</button>
  ),
  PrimaryButton: ({ children, isLoading, renderIcon, ...props }: any) => (
    <button {...props}>{children}</button>
  ),
}));

jest.mock('@/app/components/ui/feedback/notification', () => ({
  Notification: ({ title, subtitle }: any) => (
    <div role="alert">
      <span>{title}</span>
      <span>{subtitle}</span>
    </div>
  ),
}));

jest.mock('@carbon/react', () => ({
  Select: require('react').forwardRef(
    (
      { labelText, hideLabel, children, invalid, invalidText, ...props }: any,
      ref: any,
    ) => (
      <label>
        {labelText}
        <select ref={ref} aria-invalid={invalid} {...props}>
          {children}
        </select>
        {invalid ? <span>{invalidText}</span> : null}
      </label>
    ),
  ),
  SelectItem: ({ value, text }: any) => <option value={value}>{text}</option>,
  ModalBody: ({ children }: any) => <div>{children}</div>,
  ModalFooter: ({ children }: any) => <div>{children}</div>,
}));

const renderWithAuth = (authorize = jest.fn()) =>
  render(
    <AuthContext.Provider value={{ authorize } as any}>
      <CreateOrganizationPage />
    </AuthContext.Provider>,
  );

describe('CreateOrganizationPage', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    mockCredential = {
      user: { name: 'John' },
      authId: 'auth-1',
      token: 'token-1',
    };
  });

  it('blocks submission when the required industry is missing', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    renderWithAuth();

    const industry = screen.getByLabelText('Industry');
    await user.clear(screen.getByLabelText('Organization name'));
    await user.type(screen.getByLabelText('Organization name'), '   ');
    await user.type(industry, '   ');
    await user.click(
      screen.getByRole('button', { name: 'Create Organization' }),
    );

    expect(
      await screen.findByText('Enter an organization name.'),
    ).toBeInTheDocument();
    expect(industry).toBeInvalid();
    expect(await screen.findByText('Enter an industry.')).toBeInTheDocument();
    expect(CreateOrganization).not.toHaveBeenCalled();
  });

  it('requires an organization type before submission', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    renderWithAuth();

    await user.type(screen.getByLabelText('Industry'), 'Software');
    await user.click(
      screen.getByRole('button', { name: 'Create Organization' }),
    );

    expect(
      await screen.findByText('Select an organization type.'),
    ).toBeInTheDocument();
    expect(CreateOrganization).not.toHaveBeenCalled();
  });

  it('leaves the organization name empty when the profile has no name', () => {
    mockCredential = {
      user: {} as any,
      authId: 'auth-1',
      token: 'token-1',
    };

    renderWithAuth();

    expect(screen.getByLabelText('Organization name')).toHaveValue('');
  });

  it('uses sign-in typography and a hint-free Carbon fluid form', () => {
    renderWithAuth();

    expect(
      screen.getByRole('heading', {
        level: 1,
        name: 'Create your organization',
      }),
    ).toHaveClass(
      'text-[2rem]',
      'leading-[2.5rem]',
      'font-normal',
      'tracking-[0]',
      'm-0',
    );
    expect(
      screen.getByText(
        'Tell us about your organization to set up your workspace.',
      ),
    ).toHaveClass('text-[1rem]', 'leading-[1.5rem]', 'tracking-[0]');
    expect(screen.getByTestId('organization-form')).toHaveAttribute(
      'data-fluid-form',
      'true',
    );
    expect(screen.getByTestId('organization-fields')).not.toHaveClass('gap-8');
    expect(screen.getByLabelText('Organization name')).not.toHaveAttribute(
      'placeholder',
    );
    expect(screen.getByLabelText('Industry')).not.toHaveAttribute(
      'placeholder',
    );
    expect(
      screen.queryByText('Use your agency, brand, or operating company name.'),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByText('This helps tailor setup guidance for your team.'),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByText(
        'Used to suggest relevant integrations and templates.',
      ),
    ).not.toBeInTheDocument();
    expect(screen.getByTestId('organization-actions')).toHaveClass('mt-12');
    expect(
      screen.queryByRole('button', { name: / information$/ }),
    ).not.toBeInTheDocument();
  });

  it('submits and navigates to onboarding project on success', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    let finishAuthorization: (() => void) | undefined;
    const authorize = jest.fn(success => {
      finishAuthorization = success;
    });
    (CreateOrganization as jest.Mock).mockImplementation(
      (_cfg, _name, _size, _industry, _headers, callback) => {
        callback(null, { getSuccess: () => true });
      },
    );

    renderWithAuth(authorize);

    const organizationName = screen.getByLabelText('Organization name');
    await user.click(organizationName);
    await user.keyboard('{Control>}a{/Control}');
    await user.paste('My Org');
    await user.type(screen.getByLabelText('Industry'), 'Software');
    await user.selectOptions(screen.getByRole('combobox'), 'agency');
    await user.click(
      screen.getByRole('button', { name: 'Create Organization' }),
    );

    await waitFor(() => {
      expect(CreateOrganization).toHaveBeenCalled();
    });

    expect(mockShowLoader).toHaveBeenCalledWith('overlay');
    expect(authorize).toHaveBeenCalled();
    expect(mockHideLoader).not.toHaveBeenCalled();

    act(() => finishAuthorization?.());

    expect(mockHideLoader).toHaveBeenCalled();
    expect(mockNavigate).toHaveBeenCalledWith('/onboarding/project');
  });

  it('shows generic error when API returns service error', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    (CreateOrganization as jest.Mock).mockImplementation(
      (_cfg, _name, _size, _industry, _headers, callback) => {
        callback(new Error('boom'), null);
      },
    );

    renderWithAuth();

    await user.type(screen.getByLabelText('Industry'), 'Software');
    await user.selectOptions(screen.getByRole('combobox'), 'agency');
    await user.click(
      screen.getByRole('button', { name: 'Create Organization' }),
    );

    expect(
      await screen.findByText(
        "We couldn't create your organization. Try again.",
      ),
    ).toBeInTheDocument();

    await user.type(screen.getByLabelText('Organization name'), ' updated');
    expect(
      screen.queryByText("We couldn't create your organization. Try again."),
    ).not.toBeInTheDocument();
  });

  it.each([false, true])(
    'shows the shared error message for failed creation (additional: %s)',
    async isAdditionalOrganization => {
      const user = userEvent.setup({ writeToClipboard: false });
      (CreateOrganization as jest.Mock).mockImplementation(
        (_cfg, _name, _size, _industry, _headers, callback) => {
          callback(null, {
            getSuccess: () => false,
            getError: () => ({
              getHumanmessage: () => 'An organization with this name exists.',
            }),
          });
        },
      );

      render(
        <AuthContext.Provider value={{ authorize: jest.fn() }}>
          <CreateOrganizationPage
            isAdditionalOrganization={isAdditionalOrganization}
          />
        </AuthContext.Provider>,
      );
      const name = screen.getByLabelText(
        isAdditionalOrganization ? 'Organization Name' : 'Organization name',
      );
      await user.clear(name);
      await user.type(name, 'Acme');

      await user.type(screen.getByLabelText('Industry'), 'Software');
      await user.selectOptions(screen.getByRole('combobox'), 'agency');
      await user.click(
        screen.getByRole('button', { name: 'Create Organization' }),
      );

      expect(
        await screen.findByText('An organization with this name exists.'),
      ).toBeInTheDocument();
      expect(screen.getByRole('alert')).toHaveTextContent('Error');
      expect(name).toHaveValue('Acme');
    },
  );
  it('selects the created organization and completes the dialog after refreshing memberships', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    const created = {
      id: 'new-org',
      name: 'Northwind',
      projectsList: [],
      rolesList: [],
    };
    const setCurrentContext = jest.fn(() => true);
    const authorize = jest.fn(success => success());
    const onCreated = jest.fn();
    (CreateOrganization as jest.Mock).mockImplementation(
      (_cfg, _name, _size, _industry, _headers, callback) =>
        callback(null, {
          getSuccess: () => true,
          getData: () => ({ getId: () => 'new-org' }),
        }),
    );
    render(
      <AuthContext.Provider
        value={
          {
            authorize,
            getOrganizations: () => [created],
            setCurrentContext,
          } as never
        }
      >
        <CreateOrganizationPage
          isAdditionalOrganization
          onCreated={onCreated}
        />
      </AuthContext.Provider>,
    );
    expect(screen.getByLabelText('Organization Name')).toHaveValue('');
    await user.type(screen.getByLabelText('Organization Name'), 'Northwind');
    await user.type(screen.getByLabelText('Industry'), 'Software');
    await user.selectOptions(screen.getByRole('combobox'), 'agency');
    await user.click(
      screen.getByRole('button', { name: 'Create Organization' }),
    );
    await waitFor(() =>
      expect(setCurrentContext).toHaveBeenCalledWith(created),
    );
    expect(mockNavigate).toHaveBeenCalledWith('/organization');
    expect(onCreated).toHaveBeenCalledTimes(1);
    expect(CreateOrganization).toHaveBeenCalledWith(
      expect.anything(),
      'Northwind',
      'agency',
      'Software',
      { authorization: 'token-1', 'x-auth-id': 'auth-1' },
      expect.any(Function),
    );
  });

  it('retries membership refresh without creating a duplicate organization', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    const authorize = jest.fn((_success, failure) => failure('offline'));
    const onCreated = jest.fn();
    (CreateOrganization as jest.Mock).mockImplementation(
      (_cfg, _name, _size, _industry, _headers, callback) =>
        callback(null, {
          getSuccess: () => true,
          getData: () => ({ getId: () => 'new-org' }),
        }),
    );
    render(
      <AuthContext.Provider value={{ authorize }}>
        <CreateOrganizationPage
          isAdditionalOrganization
          onCreated={onCreated}
        />
      </AuthContext.Provider>,
    );
    await user.type(screen.getByLabelText('Organization Name'), 'Northwind');
    await user.type(screen.getByLabelText('Industry'), 'Software');
    await user.selectOptions(screen.getByRole('combobox'), 'agency');
    await user.click(
      screen.getByRole('button', { name: 'Create Organization' }),
    );
    expect(
      await screen.findByRole('button', { name: 'Refresh organizations' }),
    ).toBeInTheDocument();
    await user.click(
      screen.getByRole('button', { name: 'Refresh organizations' }),
    );
    expect(authorize).toHaveBeenCalledTimes(2);
    expect(CreateOrganization).toHaveBeenCalledTimes(1);
    expect(onCreated).not.toHaveBeenCalled();
  });
  it.each(['unmount', 'credentials'])(
    'ignores creation after %s and releases its loader',
    async transition => {
      const user = userEvent.setup({ writeToClipboard: false });
      let complete: (failure: unknown, response: unknown) => void = () =>
        undefined;
      (CreateOrganization as jest.Mock).mockImplementation(
        (_cfg, _name, _size, _industry, _headers, callback) => {
          complete = callback;
        },
      );
      const authorize = jest.fn();
      const view = renderWithAuth(authorize);
      await user.type(screen.getByLabelText('Industry'), 'Software');
      await user.selectOptions(screen.getByRole('combobox'), 'agency');
      await user.click(
        screen.getByRole('button', { name: 'Create Organization' }),
      );
      expect(CreateOrganization).toHaveBeenCalledTimes(1);
      if (transition === 'unmount') view.unmount();
      else {
        mockCredential = {
          ...mockCredential,
          authId: 'other-user',
          token: 'other-token',
        };
        view.rerender(
          <AuthContext.Provider value={{ authorize } as never}>
            <CreateOrganizationPage />
          </AuthContext.Provider>,
        );
      }
      act(() => complete(null, { getSuccess: () => true }));
      expect(authorize).not.toHaveBeenCalled();
      expect(mockNavigate).not.toHaveBeenCalled();
      expect(mockHideLoader).toHaveBeenCalledTimes(1);
    },
  );

  it('ignores authorization completion after creation unmounts', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    let finish: () => void = () => undefined;
    const authorize = jest.fn(success => {
      finish = success;
    });
    (CreateOrganization as jest.Mock).mockImplementation(
      (_cfg, _name, _size, _industry, _headers, callback) =>
        callback(null, { getSuccess: () => true }),
    );
    const view = renderWithAuth(authorize);
    await user.type(screen.getByLabelText('Industry'), 'Software');
    await user.selectOptions(screen.getByRole('combobox'), 'agency');
    await user.click(
      screen.getByRole('button', { name: 'Create Organization' }),
    );
    expect(authorize).toHaveBeenCalledTimes(1);
    view.unmount();
    act(() => finish());
    expect(mockNavigate).not.toHaveBeenCalled();
    expect(mockHideLoader).toHaveBeenCalledTimes(1);
  });
});
