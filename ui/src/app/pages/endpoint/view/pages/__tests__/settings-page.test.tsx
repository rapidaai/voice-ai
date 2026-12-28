import React from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import '@testing-library/jest-dom';

import { EndpointSettingsPage } from '../settings-page';
import { Permission, type PermissionKey } from '@/access';
import { AuthContext } from '@/context/auth-context';

const mockHideLoader = jest.fn();
const mockOnShowEditTagVisible = jest.fn();
const mockOnUpdateEndpointDetail = jest.fn();
const mockShowLoader = jest.fn();
const mockToastSuccess = jest.fn();

jest.mock('@/hooks/use-credential', () => ({
  useCredential: () => ['user-1', 'token-1', 'project-1'],
}));

jest.mock('@/stores/app', () => ({
  useRapidaStore: () => ({
    loading: false,
    showLoader: mockShowLoader,
    hideLoader: mockHideLoader,
  }),
}));

jest.mock('@/stores/endpoint', () => ({
  useEndpointPageStore: () => ({
    onShowEditTagVisible: mockOnShowEditTagVisible,
    onUpdateEndpointDetail: mockOnUpdateEndpointDetail,
  }),
}));

jest.mock('react-hot-toast/headless', () => ({
  success: (...args: unknown[]) => mockToastSuccess(...args),
}));

const currentEndpoint = {
  getId: () => 'endpoint-1',
  getName: () => 'Customer support analysis',
  getDescription: () => 'Summarizes support conversations.',
  getEndpointtag: () => ({ getTagList: () => ['support', 'production'] }),
} as any;

const renderSettings = (
  permissions: PermissionKey[] = [Permission.ProjectResourcesUpdate],
) =>
  render(
    <AuthContext.Provider
      value={
        {
          getCurrentOrganization: () => ({ rolesList: [] }),
          getCurrentProject: () => ({
            rolesList: [{ permissionsList: permissions.map(key => ({ key })) }],
          }),
        } as never
      }
    >
      <EndpointSettingsPage currentEndpoint={currentEndpoint} />
    </AuthContext.Provider>,
  );

describe('EndpointSettingsPage', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    mockOnUpdateEndpointDetail.mockImplementation(
      (
        _endpointId,
        _name,
        _description,
        _projectId,
        _token,
        _userId,
        _onError,
        onSuccess,
      ) => onSuccess(currentEndpoint),
    );
  });

  it('matches the Assistant general settings hierarchy and saves details', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    renderSettings();

    expect(
      screen.getByRole('heading', { name: 'General Settings' }),
    ).toBeInTheDocument();
    expect(screen.getByText('Identity')).toBeInTheDocument();
    expect(screen.getByText('General Information')).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Endpoint ID information' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Name information' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Description information' }),
    ).toBeInTheDocument();

    await user.click(screen.getByDisplayValue('Customer support analysis'));
    await user.keyboard('{Control>}a{/Control}');
    await user.paste(String('Updated endpoint'));
    await user.click(
      screen.getByDisplayValue('Summarizes support conversations.'),
    );
    await user.keyboard('{Control>}a{/Control}');
    await user.paste(String('Updated description'));
    await user.click(screen.getByRole('button', { name: 'Save changes' }));

    expect(mockShowLoader).toHaveBeenCalledWith('block');
    expect(mockOnUpdateEndpointDetail).toHaveBeenCalledWith(
      'endpoint-1',
      'Updated endpoint',
      'Updated description',
      'project-1',
      'token-1',
      'user-1',
      expect.any(Function),
      expect.any(Function),
    );
    expect(mockHideLoader).toHaveBeenCalledTimes(1);
    expect(mockToastSuccess).toHaveBeenCalledWith(
      'The endpoint has been successfully updated.',
    );
  });

  it('keeps settings focused on endpoint metadata and rejects an empty name', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    renderSettings();

    await user.click(screen.getByRole('button', { name: 'Edit tags' }));
    expect(mockOnShowEditTagVisible).toHaveBeenCalledWith(currentEndpoint);
    expect(
      screen.queryByRole('button', { name: 'View integration' }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText('Instructions')).not.toBeInTheDocument();

    await user.click(screen.getByDisplayValue('Customer support analysis'));
    await user.keyboard('{Control>}a{/Control}');
    await user.paste(String('   '));
    await user.click(screen.getByRole('button', { name: 'Save changes' }));

    expect(
      screen.getByText('Please provide an endpoint name.'),
    ).toBeInTheDocument();
    expect(mockOnUpdateEndpointDetail).not.toHaveBeenCalled();
  });

  it('hides endpoint mutation actions from read-only project members', () => {
    renderSettings([Permission.ProjectResourcesRead]);

    expect(
      screen.queryByRole('button', { name: 'Save changes' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Edit tags' }),
    ).not.toBeInTheDocument();
  });
});
