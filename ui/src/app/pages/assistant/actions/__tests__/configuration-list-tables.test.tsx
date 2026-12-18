import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import toast from 'react-hot-toast/headless';
import { ConfigureAssistantAnalysisPage } from '@/app/pages/assistant/actions/configure-assistant-analysis';
import { ConfigureAssistantStoragePage } from '@/app/pages/assistant/actions/configure-assistant-storage';
import { ConfigureAssistantTelemetryPage } from '@/app/pages/assistant/actions/configure-assistant-telemetry';
import {
  useAssistantAnalysisPageStore,
  useAssistantStoragePageStore,
  useAssistantTelemetryPageStore,
} from '@/stores/assistant/actions';

jest.mock('@/access', () => ({
  ...jest.requireActual('@/access/console-access'),
  Access: ({ children }: any) => children,
}));

const mockGetAnalysis = jest.fn();
const mockGetStorage = jest.fn();
const mockGetTelemetry = jest.fn();
const mockDeleteAnalysis = jest.fn();
const mockDeleteStorage = jest.fn();
const mockDeleteTelemetry = jest.fn();
const mockUpdateAnalysisEnabled = jest.fn();
const mockUpdateStorageEnabled = jest.fn();
const mockUpdateTelemetryEnabled = jest.fn();
const mockEditAnalysis = jest.fn();
const mockEditStorage = jest.fn();
const mockEditTelemetry = jest.fn();

jest.mock('react-router-dom', () => ({
  ...jest.requireActual('react-router-dom'),
  useParams: () => ({ assistantId: 'assistant-1' }),
}));

jest.mock('@/hooks/use-credential', () => ({
  useCurrentCredential: () => ({
    authId: 'user-1',
    token: 'token-1',
    projectId: 'project-1',
  }),
}));

jest.mock('@/hooks/use-global-navigator', () => ({
  useGlobalNavigation: () => ({
    goToCreateAssistantAnalysis: jest.fn(),
    goToEditAssistantAnalysis: mockEditAnalysis,
    goToCreateAssistantStorage: jest.fn(),
    goToEditAssistantStorage: mockEditStorage,
    goToCreateAssistantTelemetry: jest.fn(),
    goToEditAssistantTelemetry: mockEditTelemetry,
  }),
}));

jest.mock('@/app/pages/assistant/components/settings-shell-header', () => ({
  AssistantSettingsShellHeader: ({ title }: { title: string }) => (
    <header>{title}</header>
  ),
}));

jest.mock(
  '@/app/pages/assistant/actions/configure-assistant-analysis/create-assistant-analysis',
  () => ({ CreateAssistantAnalysis: () => null }),
);
jest.mock(
  '@/app/pages/assistant/actions/configure-assistant-analysis/update-assistant-analysis',
  () => ({ UpdateAssistantAnalysis: () => null }),
);
jest.mock(
  '@/app/pages/assistant/actions/configure-assistant-storage/create-assistant-storage',
  () => ({ CreateAssistantStorage: () => null }),
);
jest.mock(
  '@/app/pages/assistant/actions/configure-assistant-storage/update-assistant-storage',
  () => ({ UpdateAssistantStorage: () => null }),
);
jest.mock(
  '@/app/pages/assistant/actions/configure-assistant-telemetry/create-assistant-telemetry',
  () => ({ CreateAssistantTelemetry: () => null }),
);
jest.mock(
  '@/app/pages/assistant/actions/configure-assistant-telemetry/update-assistant-telemetry',
  () => ({ UpdateAssistantTelemetry: () => null }),
);

jest.mock('react-hot-toast/headless', () => ({
  error: jest.fn(),
  success: jest.fn(),
}));

const option = (key: string, value: string) => ({
  getKey: () => key,
  getValue: () => value,
});

const analysis = {
  getId: () => 'analysis-1',
  getOptionsList: () => [
    option('name', 'Sentiment review'),
    option('endpoint_id', 'endpoint-1'),
    option('endpoint_version', 'v1'),
    option('execution_priority', '1'),
  ],
  getEnabled: () => true,
  getStatus: () => 'ACTIVE',
  getCreateddate: () => undefined,
};

const storage = {
  getId: () => 'storage-1',
  getProvider: () => 'aws-cloud',
  getConfigurationtype: () => 'storage',
  getOptionsList: () => [option('s3_bucket_name', 'recordings')],
  getEnabled: () => true,
  getStatus: () => 'ACTIVE',
  getCreateddate: () => undefined,
};

const telemetry = {
  getId: () => 'telemetry-1',
  getProvider: () => 'custom',
  getConfigurationtype: () => 'telemetry',
  getOptionsList: () => [option('endpoint', 'https://telemetry.example.test')],
  getEnabled: () => true,
  getStatus: () => 'ACTIVE',
  getCreateddate: () => undefined,
};

describe('assistant configuration list tables', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    mockGetAnalysis.mockImplementation(
      (_assistantId, _projectId, _token, _authId, _onError, onSuccess) =>
        onSuccess([analysis]),
    );
    mockGetStorage.mockImplementation(
      (_assistantId, _projectId, _token, _authId, _onError, onSuccess) =>
        onSuccess([storage]),
    );
    mockGetTelemetry.mockImplementation(
      (_assistantId, _projectId, _token, _authId, _onError, onSuccess) =>
        onSuccess([telemetry]),
    );

    useAssistantAnalysisPageStore.setState({
      analysises: [analysis] as any,
      page: 1,
      pageSize: 10,
      totalCount: 1,
      criteria: [],
      getAssistantAnalysis: mockGetAnalysis as any,
      deleteAssistantAnalysis: mockDeleteAnalysis as any,
      updateAssistantAnalysisEnabled: mockUpdateAnalysisEnabled as any,
    });
    useAssistantStoragePageStore.setState({
      storages: [storage] as any,
      page: 1,
      pageSize: 10,
      totalCount: 1,
      criteria: [],
      getAssistantStorage: mockGetStorage as any,
      deleteAssistantStorage: mockDeleteStorage as any,
      updateAssistantStorageEnabled: mockUpdateStorageEnabled as any,
    });
    useAssistantTelemetryPageStore.setState({
      telemetries: [telemetry] as any,
      page: 1,
      pageSize: 10,
      totalCount: 1,
      criteria: [],
      getAssistantTelemetry: mockGetTelemetry as any,
      deleteAssistantTelemetry: mockDeleteTelemetry as any,
      updateAssistantTelemetryEnabled: mockUpdateTelemetryEnabled as any,
    });
  });

  it.each([
    ['Analysis', ConfigureAssistantAnalysisPage],
    ['Storage', ConfigureAssistantStoragePage],
    ['Telemetry', ConfigureAssistantTelemetryPage],
  ])('uses Carbon selection and bottom pagination for %s', async (_, Page) => {
    const interaction = userEvent.setup();
    const { container } = render(<Page />);

    await interaction.click(
      await screen.findByRole('radio', { name: 'Select row' }),
    );

    expect(screen.getByRole('button', { name: 'Edit' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Disable' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete' })).toBeInTheDocument();
    expect(container.querySelector('.cds--pagination')).toHaveClass(
      'sticky',
      'bottom-0',
      'z-10',
      'shrink-0',
    );
  });

  it.each([
    [
      'analysis',
      ConfigureAssistantAnalysisPage,
      mockEditAnalysis,
      'analysis-1',
    ],
    ['storage', ConfigureAssistantStoragePage, mockEditStorage, 'storage-1'],
    [
      'telemetry',
      ConfigureAssistantTelemetryPage,
      mockEditTelemetry,
      'telemetry-1',
    ],
  ])(
    'opens the selected %s configuration for editing',
    async (_, Page, editConfiguration, configurationId) => {
      const interaction = userEvent.setup();
      render(<Page />);

      await interaction.click(
        await screen.findByRole('radio', { name: 'Select row' }),
      );
      await interaction.click(screen.getByRole('button', { name: 'Edit' }));

      expect(editConfiguration).toHaveBeenCalledWith(
        'assistant-1',
        configurationId,
      );
      expect(
        screen.queryByRole('button', { name: 'Edit' }),
      ).not.toBeInTheDocument();
    },
  );

  it.each([
    ['analysis', ConfigureAssistantAnalysisPage],
    ['storage', ConfigureAssistantStoragePage],
    ['telemetry', ConfigureAssistantTelemetryPage],
  ])('closes the %s confirmation modal', async (_, Page) => {
    const interaction = userEvent.setup();
    render(<Page />);

    await interaction.click(
      await screen.findByRole('radio', { name: 'Select row' }),
    );
    await interaction.click(screen.getByRole('button', { name: 'Delete' }));
    await interaction.click(screen.getByRole('button', { name: 'Close' }));

    expect(
      screen.queryByRole('button', { name: 'Cancel' }),
    ).not.toBeInTheDocument();
  });

  it.each([
    ['Analysis', ConfigureAssistantAnalysisPage, mockGetAnalysis],
    ['Storage', ConfigureAssistantStoragePage, mockGetStorage],
    ['Telemetry', ConfigureAssistantTelemetryPage, mockGetTelemetry],
  ])('keeps an in-place table skeleton for %s', async (_, Page, fetchList) => {
    fetchList.mockImplementation(() => undefined);

    const { container } = render(<Page />);

    await waitFor(() => expect(fetchList).toHaveBeenCalled());
    const skeleton = container.querySelector(
      '.cds--data-table-container.cds--skeleton',
    );
    expect(skeleton).toBeInTheDocument();
    expect(skeleton?.parentElement).toHaveClass(
      'flex-1',
      'flex-col',
      'overflow-hidden',
    );
  });

  it.each([
    ['analysis', ConfigureAssistantAnalysisPage, mockGetAnalysis],
    ['storage', ConfigureAssistantStoragePage, mockGetStorage],
    ['telemetry', ConfigureAssistantTelemetryPage, mockGetTelemetry],
  ])('reports a %s configuration loading error', async (_, Page, fetchList) => {
    fetchList.mockImplementation((...args: any[]) =>
      args[4]('Configuration unavailable.'),
    );

    render(<Page />);

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith('Configuration unavailable.'),
    );
  });

  it.each([
    [
      'analysis',
      ConfigureAssistantAnalysisPage,
      mockDeleteAnalysis,
      'Analysis deleted successfully',
    ],
    [
      'storage',
      ConfigureAssistantStoragePage,
      mockDeleteStorage,
      'Storage deleted successfully',
    ],
    [
      'telemetry',
      ConfigureAssistantTelemetryPage,
      mockDeleteTelemetry,
      'Telemetry provider deleted successfully',
    ],
  ])(
    'deletes the selected %s configuration after confirmation',
    async (_, Page, deleteConfiguration, successMessage) => {
      deleteConfiguration.mockImplementation((...args: any[]) => args[6]());
      const interaction = userEvent.setup();
      render(<Page />);

      await interaction.click(
        await screen.findByRole('radio', { name: 'Select row' }),
      );
      await interaction.click(screen.getByRole('button', { name: 'Delete' }));
      await interaction.click(screen.getByRole('button', { name: 'Delete' }));

      await waitFor(() => expect(deleteConfiguration).toHaveBeenCalledTimes(1));
      expect(toast.success).toHaveBeenCalledWith(successMessage);
    },
  );

  it.each([
    [
      'analysis',
      ConfigureAssistantAnalysisPage,
      mockUpdateAnalysisEnabled,
      'Analysis disabled successfully',
    ],
    [
      'storage',
      ConfigureAssistantStoragePage,
      mockUpdateStorageEnabled,
      'Storage disabled successfully',
    ],
    [
      'telemetry',
      ConfigureAssistantTelemetryPage,
      mockUpdateTelemetryEnabled,
      'Telemetry disabled successfully',
    ],
  ])(
    'disables the selected %s configuration after confirmation',
    async (_, Page, updateEnabled, successMessage) => {
      updateEnabled.mockImplementation((...args: any[]) => args[7]());
      const interaction = userEvent.setup();
      render(<Page />);

      await interaction.click(
        await screen.findByRole('radio', { name: 'Select row' }),
      );
      await interaction.click(screen.getByRole('button', { name: 'Disable' }));
      await interaction.click(screen.getByRole('button', { name: 'Disable' }));

      await waitFor(() => expect(updateEnabled).toHaveBeenCalledTimes(1));
      expect(updateEnabled.mock.calls[0][2]).toBe(false);
      expect(toast.success).toHaveBeenCalledWith(successMessage);
    },
  );

  it.each([
    ['analysis', ConfigureAssistantAnalysisPage, mockDeleteAnalysis],
    ['storage', ConfigureAssistantStoragePage, mockDeleteStorage],
    ['telemetry', ConfigureAssistantTelemetryPage, mockDeleteTelemetry],
  ])(
    'cancels deletion of the selected %s configuration',
    async (_, Page, deleteConfiguration) => {
      const interaction = userEvent.setup();
      render(<Page />);

      await interaction.click(
        await screen.findByRole('radio', { name: 'Select row' }),
      );
      await interaction.click(screen.getByRole('button', { name: 'Delete' }));
      await interaction.click(screen.getByRole('button', { name: 'Cancel' }));

      expect(deleteConfiguration).not.toHaveBeenCalled();
      expect(
        screen.queryByRole('button', { name: 'Cancel' }),
      ).not.toBeInTheDocument();
    },
  );

  it.each([
    ['analysis', ConfigureAssistantAnalysisPage, mockDeleteAnalysis],
    ['storage', ConfigureAssistantStoragePage, mockDeleteStorage],
    ['telemetry', ConfigureAssistantTelemetryPage, mockDeleteTelemetry],
  ])(
    'reports a failed %s configuration deletion',
    async (_, Page, deleteConfiguration) => {
      deleteConfiguration.mockImplementation((...args: any[]) =>
        args[5]('Delete failed.'),
      );
      const interaction = userEvent.setup();
      render(<Page />);

      await interaction.click(
        await screen.findByRole('radio', { name: 'Select row' }),
      );
      await interaction.click(screen.getByRole('button', { name: 'Delete' }));
      await interaction.click(screen.getByRole('button', { name: 'Delete' }));

      await waitFor(() =>
        expect(toast.error).toHaveBeenCalledWith('Delete failed.'),
      );
    },
  );

  it.each([
    ['analysis', ConfigureAssistantAnalysisPage, mockUpdateAnalysisEnabled],
    ['storage', ConfigureAssistantStoragePage, mockUpdateStorageEnabled],
    ['telemetry', ConfigureAssistantTelemetryPage, mockUpdateTelemetryEnabled],
  ])(
    'reports a failed %s configuration status update',
    async (_, Page, updateEnabled) => {
      updateEnabled.mockImplementation((...args: any[]) =>
        args[6]('Update failed.'),
      );
      const interaction = userEvent.setup();
      render(<Page />);

      await interaction.click(
        await screen.findByRole('radio', { name: 'Select row' }),
      );
      await interaction.click(screen.getByRole('button', { name: 'Disable' }));
      await interaction.click(screen.getByRole('button', { name: 'Disable' }));

      await waitFor(() =>
        expect(toast.error).toHaveBeenCalledWith('Update failed.'),
      );
    },
  );
});
