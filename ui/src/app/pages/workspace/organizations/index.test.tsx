import '@/test-utils/carbon-layout';
import { CarbonFeatureFlags } from '@/app/components/app-shell/carbon-feature-flags';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { AuthContext } from '@/context/auth-context';
import { OrganizationsPage } from './index';
import {
  createWorkspaceOrganization,
  getWorkspaceOrganization,
  listWorkspaceOrganizations,
  listWorkspaceOrganizationAuditEvents,
  updateWorkspaceOrganization,
} from '@/clients';

jest.mock('@/app/components/app-shell/helmet', () => ({ Helmet: () => null }));
jest.mock('@/clients', () => ({
  createWorkspaceOrganization: jest.fn(),
  getWorkspaceOrganization: jest.fn(),
  listWorkspaceOrganizations: jest.fn(),
  listWorkspaceOrganizationAuditEvents: jest.fn(),
  updateWorkspaceOrganization: jest.fn(),
}));
const permissionsList = [
  'organization.read',
  'organization.update',
  'organization.audit.read',
].map(key => ({ key }));
const organizations = [
  {
    id: '1',
    name: 'Acme',
    projectsList: [{ id: '11' }],
    rolesList: [{ name: 'Organization Owner', permissionsList }],
  },
  {
    id: '2',
    name: 'Northwind',
    projectsList: [],
    rolesList: [{ name: 'Organization Admin', permissionsList }],
  },
];
let listedOrganizations = organizations;
let profiles: Record<
  string,
  {
    name: string;
    size: string;
    industry: string;
    contact: string;
    contactName: string;
    contactPhone: string;
  }
>;
const authorize = jest.fn();

beforeEach(() => {
  jest.clearAllMocks();
  profiles = Object.fromEntries(
    organizations.map(item => [
      item.id,
      {
        name: item.name,
        size: '',
        industry: '',
        contact: '',
        contactName: '',
        contactPhone: '',
      },
    ]),
  );
  authorize.mockImplementation(success => success());
  (listWorkspaceOrganizations as jest.Mock).mockImplementation(
    ({ name = '', page, pageSize }) => {
      const matches = listedOrganizations.filter(item =>
        profiles[item.id].name
          .toLowerCase()
          .includes(name.trim().toLowerCase()),
      );
      return Promise.resolve({
        getSuccess: () => true,
        getDataList: () =>
          matches.slice((page - 1) * pageSize, page * pageSize).map(item => ({
            toObject: () => ({ id: item.id, ...profiles[item.id] }),
          })),
        getPaginated: () => ({ getTotalitem: () => matches.length }),
      });
    },
  );
  (getWorkspaceOrganization as jest.Mock).mockImplementation(
    ({ auth, callback }) => {
      const profile = profiles[auth.organizationId];
      callback(null, {
        getSuccess: () => true,
        getData: () => ({
          getId: () => auth.organizationId,
          getName: () => profile.name,
          getSize: () => profile.size,
          getIndustry: () => profile.industry,
          getContact: () => profile.contact,
          getContactname: () => profile.contactName,
          getContactphone: () => profile.contactPhone,
        }),
      });
    },
  );
  (updateWorkspaceOrganization as jest.Mock).mockImplementation(
    ({ organizationId, callback, ...values }) => {
      for (const key of [
        'name',
        'size',
        'industry',
        'contact',
        'contactName',
        'contactPhone',
      ]) {
        if (values[key] !== undefined)
          profiles[organizationId][key] = values[key];
      }
      callback(null, { getSuccess: () => true });
    },
  );
  (listWorkspaceOrganizationAuditEvents as jest.Mock).mockResolvedValue({
    getSuccess: () => true,
    getDataList: () => [],
    getPaginated: () => ({ getTotalitem: () => 0 }),
  });
});

function Location() {
  return <div data-testid="location">{useLocation().pathname}</div>;
}
async function renderPage(
  setCurrentContext = jest.fn(() => true),
  entries = organizations,
  currentOrganizationId: string | null = organizations[0].id,
) {
  listedOrganizations = entries;
  const view = render(
    <CarbonFeatureFlags>
      <MemoryRouter initialEntries={['/organization']}>
        <AuthContext.Provider
          value={
            {
              authentication: { user: { id: '11' } },
              token: { token: 'token' },
              authorize,
              getOrganizations: () => entries,
              getCurrentOrganization: () =>
                entries.find(
                  organization => organization.id === currentOrganizationId,
                ),
              setCurrentContext,
            } as never
          }
        >
          <OrganizationsPage />
          <Location />
        </AuthContext.Provider>
      </MemoryRouter>
    </CarbonFeatureFlags>,
  );
  await waitFor(() =>
    expect(screen.queryAllByText('Loading organizations…')).toHaveLength(0),
  );
  return view;
}
describe('Organizations', () => {
  it('lists organization profiles and marks only the current organization Active', async () => {
    await renderPage();
    expect(
      screen.getByRole('heading', { name: 'Organizations' }),
    ).toBeInTheDocument();
    expect(screen.getByText('Acme')).toBeInTheDocument();
    expect(screen.getByText('Northwind')).toBeInTheDocument();
    expect(screen.queryByText('Current organization')).not.toBeInTheDocument();
    expect(screen.getAllByText('Type: Not set')).toHaveLength(2);
    expect(screen.getAllByText('Industry: Not set')).toHaveLength(2);
    const acmeCard = screen.getByText('Acme').closest('li')!;
    const northwindCard = screen.getByText('Northwind').closest('li')!;
    expect(within(acmeCard).getByText('Active')).toBeInTheDocument();
    expect(within(northwindCard).queryByText('Active')).not.toBeInTheDocument();
    expect(screen.queryByText('Organization Owner')).not.toBeInTheDocument();
    expect(screen.queryByText('Organization Admin')).not.toBeInTheDocument();
    expect(screen.getByText('2 of 2')).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Switch to Acme' }),
    ).toBeDisabled();
    expect(
      screen.getByRole('button', { name: 'Create Organization' }),
    ).toBeInTheDocument();
  });
  it('marks the selected organization Active regardless of its roles or list position', async () => {
    await renderPage(
      undefined,
      [organizations[0], { ...organizations[1], rolesList: [] }],
      '2',
    );
    const northwindCard = screen.getByText('Northwind').closest('li')!;
    expect(within(northwindCard).getByText('Active')).toBeInTheDocument();
    expect(screen.getAllByText('Active')).toHaveLength(1);
    expect(screen.queryByText('No organization role')).not.toBeInTheDocument();
  });
  it('does not mark any organization Active when none is selected', async () => {
    await renderPage(undefined, organizations, null);
    expect(screen.queryByText('Active')).not.toBeInTheDocument();
  });
  it('switches to an organization without projects while staying on the organization list', async () => {
    const user = userEvent.setup();
    const switchContext = jest.fn(() => true);
    await renderPage(switchContext);
    await user.click(
      screen.getByRole('button', { name: 'Switch to Northwind' }),
    );
    expect(switchContext).toHaveBeenCalledWith(organizations[1]);
    expect(screen.getByTestId('location')).toHaveTextContent('/organization');
  });
  it('keeps the current context when switching is rejected', async () => {
    const user = userEvent.setup();
    await renderPage(jest.fn(() => false));
    await user.click(
      screen.getByRole('button', { name: 'Switch to Northwind' }),
    );
    expect(
      await screen.findByText('Unable to switch organization'),
    ).toBeInTheDocument();
    expect(screen.getByTestId('location')).toHaveTextContent('/organization');
  });
  it('searches by organization name and recovers from an empty search', async () => {
    const user = userEvent.setup();
    await renderPage();
    const search = screen.getByRole('searchbox', {
      name: 'Search organizations',
    });
    await user.type(search, 'NORTH');
    expect(screen.queryByText('Acme')).not.toBeInTheDocument();
    expect(screen.getByText('Northwind')).toBeInTheDocument();
    expect(screen.getByText('1 of 1')).toBeInTheDocument();
    await user.type(search, 'missing');
    expect(
      screen.getByRole('heading', { name: 'No matching organizations' }),
    ).toBeInTheDocument();
    await user.clear(search);
    expect(screen.getByText('Acme')).toBeInTheDocument();
    expect(screen.getByText('2 of 2')).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Switch to Acme' }),
    ).toBeDisabled();
  });
  it('offers organization creation for an empty membership list', async () => {
    await renderPage(undefined, []);
    expect(
      screen.getByRole('heading', { name: 'No organizations yet' }),
    ).toBeInTheDocument();
  });
  it('opens creation in a dialog and clears the draft when cancelled', async () => {
    const user = userEvent.setup();
    await renderPage();
    const createButton = screen.getByRole('button', {
      name: 'Create Organization',
    });
    await user.click(createButton);
    const dialog = screen.getByRole('dialog', { name: 'Create Organization' });
    await user.type(
      within(dialog).getByLabelText('Organization Name'),
      'Draft organization',
    );
    expect(screen.getByTestId('location')).toHaveTextContent(
      /^\/organization$/,
    );
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(createButton).toHaveFocus();
    await user.click(createButton);
    expect(screen.getByLabelText('Organization Name')).toHaveValue('');
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it.each(['Create Organization', 'Edit Organization'])(
    'uses title case labels and accessible field help in %s',
    async title => {
      const user = userEvent.setup();
      await renderPage();
      if (title === 'Create Organization') {
        await user.click(screen.getByRole('button', { name: title }));
      } else {
        await user.click(
          within(screen.getByText('Acme').closest('li')!).getByRole('button', {
            name: 'Actions',
          }),
        );
        await user.click(screen.getByRole('menuitem', { name: title }));
      }
      const dialog = screen.getByRole('dialog', { name: title });
      const name = within(dialog).getByRole('textbox', {
        name: 'Organization Name',
      });
      expect(name).toBeRequired();
      expect(name).toHaveAttribute('placeholder', 'e.g., Acme');
      expect(
        within(dialog).getByRole('combobox', {
          name: 'Organization Type',
        }),
      ).toBeRequired();
      expect(
        within(dialog).getByRole('textbox', { name: 'Industry' }),
      ).toHaveAttribute('placeholder', 'e.g., Healthcare, finance, or retail');
      await user.click(name);
      await user.tab({ shift: true });
      const nameHelp = within(dialog).getByRole('button', {
        name: 'Organization Name information',
      });
      expect(nameHelp).toHaveFocus();
      await user.keyboard('{Enter}');
      expect(
        await screen.findByText(
          'Use a name your team will recognize across the workspace.',
        ),
      ).toBeVisible();
      await user.click(nameHelp);
      await user.click(
        within(dialog).getByRole('button', {
          name: 'Organization Type information',
        }),
      );
      expect(
        await screen.findByText(
          'Choose the option that best describes your organization: agency, in-house team, or enterprise.',
        ),
      ).toBeVisible();
      await user.click(
        within(dialog).getByRole('button', { name: 'Industry information' }),
      );
      expect(
        await screen.findByText(
          'Enter the primary industry your organization operates in.',
        ),
      ).toBeVisible();
      expect(
        screen.queryByText('Select an organization type.'),
      ).not.toBeInTheDocument();
      expect(screen.queryByText('Enter an industry.')).not.toBeInTheDocument();
    },
  );

  it('validates creation only on submit and rechecks errors on the next submit', async () => {
    const user = userEvent.setup();
    await renderPage();
    await user.click(
      screen.getByRole('button', { name: 'Create Organization' }),
    );
    const dialog = screen.getByRole('dialog', { name: 'Create Organization' });
    const name = within(dialog).getByLabelText('Organization Name');
    const industry = within(dialog).getByLabelText('Industry');
    const submit = within(dialog).getByRole('button', {
      name: 'Create Organization',
    });
    await user.type(name, '   ');
    await user.click(industry);
    await user.tab();
    expect(
      screen.queryByText('Enter an organization name.'),
    ).not.toBeInTheDocument();
    expect(screen.queryByText('Enter an industry.')).not.toBeInTheDocument();
    await user.click(submit);
    expect(
      await screen.findByText('Enter an organization name.'),
    ).toBeInTheDocument();
    expect(
      screen.getByText('Select an organization type.'),
    ).toBeInTheDocument();
    expect(screen.getByText('Enter an industry.')).toBeInTheDocument();
    await user.type(industry, 'Healthcare');
    await user.selectOptions(
      within(dialog).getByLabelText('Organization Type'),
      'agency',
    );
    await user.tab();
    expect(
      screen.getByText('Select an organization type.'),
    ).toBeInTheDocument();
    expect(screen.getByText('Enter an industry.')).toBeInTheDocument();
    await user.click(submit);
    expect(screen.getByText('Enter an organization name.')).toBeInTheDocument();
    expect(
      screen.queryByText('Select an organization type.'),
    ).not.toBeInTheDocument();
    expect(screen.queryByText('Enter an industry.')).not.toBeInTheDocument();
    expect(dialog).toBeInTheDocument();
  });

  it('persists only the selected organization profile without switching workspaces', async () => {
    const user = userEvent.setup();
    const switchContext = jest.fn(() => true);
    await renderPage(switchContext);
    const northwindCard = within(screen.getByText('Northwind').closest('li')!);
    await user.click(northwindCard.getByRole('button', { name: 'Actions' }));
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Organization' }),
    );
    const dialog = screen.getByRole('dialog', { name: 'Edit Organization' });
    expect(within(dialog).getByLabelText('Organization Name')).toHaveValue(
      'Northwind',
    );
    expect(within(dialog).getByLabelText('Organization Type')).toHaveValue('');
    expect(
      within(dialog).getByRole('button', { name: 'Save changes' }),
    ).toBeDisabled();
    await user.clear(within(dialog).getByLabelText('Organization Name'));
    await user.type(
      within(dialog).getByLabelText('Organization Name'),
      'northwind AI',
    );
    await user.selectOptions(
      within(dialog).getByLabelText('Organization Type'),
      'enterprise',
    );
    await user.type(within(dialog).getByLabelText('Industry'), 'Healthcare');
    await user.click(
      within(dialog).getByRole('button', { name: 'Save changes' }),
    );
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(await screen.findByText('northwind AI')).toBeInTheDocument();
    expect(
      screen.getByText('Type: Enterprise with multiple teams'),
    ).toBeInTheDocument();
    expect(screen.getByText('Industry: Healthcare')).toBeInTheDocument();
    expect(screen.getByText('Acme')).toBeInTheDocument();
    expect(screen.getByText('Type: Not set')).toBeInTheDocument();
    expect(switchContext).not.toHaveBeenCalled();
    expect(organizations[1].name).toBe('Northwind');
    expect(screen.getByTestId('location')).toHaveTextContent(
      /^\/organization$/,
    );
    const refreshedActions = within(
      screen.getByText('northwind AI').closest('li')!,
    ).getByRole('button', { name: 'Actions' });
    await user.click(refreshedActions);
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Organization' }),
    );
    expect(screen.getByLabelText('Organization Name')).toHaveValue(
      'northwind AI',
    );
    expect(screen.getByLabelText('Organization Type')).toHaveValue(
      'enterprise',
    );
    expect(screen.getByLabelText('Industry')).toHaveValue('Healthcare');
  });

  it('discards an edit draft on cancel or Escape and restores the options button focus', async () => {
    const user = userEvent.setup();
    await renderPage();
    const optionsButton = within(
      screen.getByText('Acme').closest('li')!,
    ).getByRole('button', { name: 'Actions' });
    await user.click(optionsButton);
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Organization' }),
    );
    await user.type(screen.getByLabelText('Organization Name'), ' draft');
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await waitFor(() => expect(optionsButton).toHaveFocus());
    await user.click(optionsButton);
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Organization' }),
    );
    expect(screen.getByLabelText('Organization Name')).toHaveValue('Acme');
    await user.type(screen.getByLabelText('Industry'), 'Draft industry');
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(
      screen.queryByText('Industry: Draft industry'),
    ).not.toBeInTheDocument();
  });

  it('rejects whitespace-only organization profile fields', async () => {
    const user = userEvent.setup();
    await renderPage();
    await user.click(
      within(screen.getByText('Acme').closest('li')!).getByRole('button', {
        name: 'Actions',
      }),
    );
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Organization' }),
    );
    await user.clear(screen.getByLabelText('Organization Name'));
    await user.type(screen.getByLabelText('Organization Name'), '   ');
    await user.selectOptions(
      screen.getByLabelText('Organization Type'),
      'agency',
    );
    await user.type(screen.getByLabelText('Industry'), '   ');
    await user.tab();
    expect(
      screen.queryByText('Enter an organization name.'),
    ).not.toBeInTheDocument();
    expect(screen.queryByText('Enter an industry.')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    expect(
      await screen.findByText('Enter an organization name.'),
    ).toBeInTheDocument();
    expect(await screen.findByText('Enter an industry.')).toBeInTheDocument();
    expect(
      screen.getByRole('dialog', { name: 'Edit Organization' }),
    ).toBeInTheDocument();
    expect(screen.getByText('Acme')).toBeInTheDocument();
  });

  it('saves and reopens contact details for only the selected organization', async () => {
    const user = userEvent.setup();
    const switchContext = jest.fn(() => true);
    await renderPage(switchContext);
    const acmeActions = within(
      screen.getByText('Acme').closest('li')!,
    ).getByRole('button', { name: 'Actions' });
    const northwindActions = within(
      screen.getByText('Northwind').closest('li')!,
    ).getByRole('button', { name: 'Actions' });
    await user.click(acmeActions);
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Contact Person' }),
    );
    const dialog = screen.getByRole('dialog', { name: 'Edit Contact Person' });
    expect(within(dialog).getByText('Acme')).toBeInTheDocument();
    expect(
      screen.queryByRole('dialog', { name: 'Edit Organization' }),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).getByRole('button', { name: 'Save changes' }),
    ).toBeDisabled();
    await user.type(within(dialog).getByLabelText('Full Name'), 'Jane Smith');
    await user.type(
      within(dialog).getByLabelText('Email Address'),
      'jane@acme.com',
    );
    await user.type(
      within(dialog).getByLabelText('Phone Number (Optional)'),
      '+1 415 555 0123',
    );
    await user.click(
      within(dialog).getByRole('button', { name: 'Save changes' }),
    );
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await waitFor(() => expect(acmeActions).toHaveFocus());
    await user.click(acmeActions);
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Contact Person' }),
    );
    expect(screen.getByLabelText('Full Name')).toHaveValue('Jane Smith');
    expect(screen.getByLabelText('Email Address')).toHaveValue('jane@acme.com');
    expect(screen.getByLabelText('Phone Number (Optional)')).toHaveValue(
      '+1 415 555 0123',
    );
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(acmeActions).toHaveFocus());
    await user.click(northwindActions);
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Contact Person' }),
    );
    expect(screen.getByLabelText('Full Name')).toHaveValue('');
    expect(screen.getByLabelText('Email Address')).toHaveValue('');
    expect(screen.getByLabelText('Phone Number (Optional)')).toHaveValue('');
    await user.type(screen.getByLabelText('Full Name'), 'Alex Lee');
    await user.type(
      screen.getByLabelText('Email Address'),
      'alex@northwind.com',
    );
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await waitFor(() => expect(northwindActions).toHaveFocus());
    await user.click(northwindActions);
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Contact Person' }),
    );
    expect(screen.getByLabelText('Full Name')).toHaveValue('Alex Lee');
    expect(screen.getByLabelText('Phone Number (Optional)')).toHaveValue('');
    expect(switchContext).not.toHaveBeenCalled();
    expect(screen.getByTestId('location')).toHaveTextContent(
      /^\/organization$/,
    );
  });

  it('discards contact drafts on Cancel and Escape', async () => {
    const user = userEvent.setup();
    await renderPage();
    const actions = within(screen.getByText('Acme').closest('li')!).getByRole(
      'button',
      { name: 'Actions' },
    );
    await user.click(actions);
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Contact Person' }),
    );
    await user.type(screen.getByLabelText('Full Name'), 'Draft name');
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await waitFor(() => expect(actions).toHaveFocus());
    await user.click(actions);
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Contact Person' }),
    );
    expect(screen.getByLabelText('Full Name')).toHaveValue('');
    await user.type(screen.getByLabelText('Email Address'), 'draft@acme.com');
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await waitFor(() => expect(actions).toHaveFocus());
    await user.click(actions);
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Contact Person' }),
    );
    expect(screen.getByLabelText('Email Address')).toHaveValue('');
  });

  it('opens the target audit without switching organizations or adding a project context', async () => {
    const user = userEvent.setup();
    const switchContext = jest.fn(() => true);
    await renderPage(switchContext);
    const actions = within(
      screen.getByText('Northwind').closest('li')!,
    ).getByRole('button', { name: 'Actions' });
    await user.click(actions);
    await user.click(
      screen.getByRole('menuitem', { name: 'Activities & Audit' }),
    );
    expect(
      await screen.findByText('No audit events in the last year.'),
    ).toBeInTheDocument();
    expect(listWorkspaceOrganizationAuditEvents).toHaveBeenCalledWith({
      page: 1,
      pageSize: 10,
      auth: { organizationId: '2', token: 'token', userId: '11' },
    });
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await waitFor(() => expect(actions).toHaveFocus());
    expect(switchContext).not.toHaveBeenCalled();
  });

  it('keeps invalid contact details in the modal until corrected', async () => {
    const user = userEvent.setup();
    await renderPage();
    await user.click(
      within(screen.getByText('Acme').closest('li')!).getByRole('button', {
        name: 'Actions',
      }),
    );
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Contact Person' }),
    );
    await user.type(screen.getByLabelText('Full Name'), '   ');
    await user.type(screen.getByLabelText('Email Address'), 'not-an-email');
    await user.tab();
    expect(screen.queryByText('Enter a contact name.')).not.toBeInTheDocument();
    expect(
      screen.queryByText('Enter a valid email address.'),
    ).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    expect(
      await screen.findByText('Enter a contact name.'),
    ).toBeInTheDocument();
    expect(
      await screen.findByText('Enter a valid email address.'),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('dialog', { name: 'Edit Contact Person' }),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Email Address')).toHaveValue('not-an-email');
    await user.clear(screen.getByLabelText('Full Name'));
    await user.type(screen.getByLabelText('Full Name'), 'Jane Smith');
    await user.clear(screen.getByLabelText('Email Address'));
    await user.type(screen.getByLabelText('Email Address'), 'jane@acme.com');
    await user.tab();
    expect(
      screen.getByText('Enter a valid email address.'),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
  it('renders stored organization metadata and uses each card membership for actions', async () => {
    profiles['1'].size = 'agency';
    profiles['1'].industry = 'Healthcare';
    await renderPage(undefined, [
      organizations[0],
      { ...organizations[1], rolesList: [] },
    ]);
    expect(
      screen.getByText('Type: Agency or system integrator'),
    ).toBeInTheDocument();
    expect(screen.getByText('Industry: Healthcare')).toBeInTheDocument();
    expect(
      within(screen.getByText('Northwind').closest('li')!).queryByRole(
        'button',
        { name: 'Actions' },
      ),
    ).not.toBeInTheDocument();
    expect(
      within(screen.getByText('Acme').closest('li')!).getByRole('button', {
        name: 'Actions',
      }),
    ).toBeInTheDocument();
  });

  it('shows load errors and retries instead of showing an empty organization list', async () => {
    (listWorkspaceOrganizations as jest.Mock).mockRejectedValueOnce(
      new Error('unavailable'),
    );
    const user = userEvent.setup();
    await renderPage();
    expect(
      screen.getByText('Unable to load organizations'),
    ).toBeInTheDocument();
    expect(screen.queryByText('No organizations yet')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Retry' }));
    expect(await screen.findByText('Acme')).toBeInTheDocument();
  });

  it('keeps a failed contact save open, clears phone on retry, and never switches context', async () => {
    profiles['2'] = {
      name: 'Northwind',
      size: 'agency',
      industry: 'Support',
      contact: 'alex@example.com',
      contactName: 'Alex',
      contactPhone: '+1 555 1000',
    };
    const user = userEvent.setup();
    const switchContext = jest.fn();
    await renderPage(switchContext);
    await user.click(
      within(screen.getByText('Northwind').closest('li')!).getByRole('button', {
        name: 'Actions',
      }),
    );
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Contact Person' }),
    );
    expect(screen.getByLabelText('Full Name')).toHaveValue('Alex');
    await user.clear(screen.getByLabelText('Phone Number (Optional)'));
    (updateWorkspaceOrganization as jest.Mock).mockImplementationOnce(
      ({ callback }) =>
        callback(null, {
          getSuccess: () => false,
          getError: () => ({
            getHumanmessage: () => 'Contact update rejected.',
          }),
        }),
    );
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    expect(
      await screen.findByText('Contact update rejected.'),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Phone Number (Optional)')).toHaveValue('');
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    await waitFor(() =>
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument(),
    );
    expect(updateWorkspaceOrganization).toHaveBeenLastCalledWith(
      expect.objectContaining({
        organizationId: '2',
        contactPhone: '',
        auth: { organizationId: '2', token: 'token', userId: '11' },
      }),
    );
    expect(switchContext).not.toHaveBeenCalled();
  });

  it('retries only authorization after a saved rename cannot refresh', async () => {
    profiles['1'].size = 'agency';
    profiles['1'].industry = 'Support';
    const user = userEvent.setup();
    await renderPage();
    await user.click(
      within(screen.getByText('Acme').closest('li')!).getByRole('button', {
        name: 'Actions',
      }),
    );
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Organization' }),
    );
    await user.clear(screen.getByLabelText('Organization Name'));
    await user.type(screen.getByLabelText('Organization Name'), 'Acme renamed');
    authorize.mockImplementationOnce((_success, failure) =>
      failure('unavailable'),
    );
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    expect(
      await screen.findByText(
        'Changes saved. Refresh your organizations to continue.',
      ),
    ).toBeInTheDocument();
    expect(updateWorkspaceOrganization).toHaveBeenCalledTimes(1);
    await user.click(
      screen.getByRole('button', { name: 'Refresh organizations' }),
    );
    await waitFor(() =>
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument(),
    );
    expect(await screen.findByText('Acme renamed')).toBeInTheDocument();
    expect(updateWorkspaceOrganization).toHaveBeenCalledTimes(1);
  });

  it('ignores a contact response after closing its target and opening another organization', async () => {
    (getWorkspaceOrganization as jest.Mock).mockImplementation(() => undefined);
    const user = userEvent.setup();
    await renderPage();
    const acmeActions = within(
      screen.getByText('Acme').closest('li')!,
    ).getByRole('button', { name: 'Actions' });
    await user.click(acmeActions);
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Contact Person' }),
    );
    const first = (getWorkspaceOrganization as jest.Mock).mock.calls[0][0];
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(acmeActions).toHaveFocus());
    await user.click(
      within(screen.getByText('Northwind').closest('li')!).getByRole('button', {
        name: 'Actions',
      }),
    );
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Contact Person' }),
    );
    const second = (getWorkspaceOrganization as jest.Mock).mock.calls[1][0];
    act(() =>
      first.callback(null, {
        getSuccess: () => true,
        getData: () => ({
          getId: () => '1',
          getContactname: () => 'Private Acme',
          getContact: () => 'private@acme.com',
          getContactphone: () => '+1 555 1234',
        }),
      }),
    );
    expect(screen.getByLabelText('Full Name')).toHaveValue('');
    expect(screen.getByLabelText('Email Address')).toHaveValue('');
    act(() =>
      second.callback(null, {
        getSuccess: () => true,
        getData: () => ({
          getId: () => '2',
          getContactname: () => 'Northwind contact',
          getContact: () => 'northwind@example.com',
          getContactphone: () => '',
        }),
      }),
    );
    expect(screen.getByLabelText('Full Name')).toHaveValue('Northwind contact');
    expect(screen.getByLabelText('Email Address')).toHaveValue(
      'northwind@example.com',
    );
  });

  it('refreshes the list after confirmed organization creation', async () => {
    const user = userEvent.setup();
    await renderPage();
    (createWorkspaceOrganization as jest.Mock).mockImplementation(
      ({ callback }) =>
        callback(null, {
          getSuccess: () => true,
          getData: () => ({ getId: () => '2' }),
        }),
    );
    await user.click(
      screen.getByRole('button', { name: 'Create Organization' }),
    );
    const dialog = screen.getByRole('dialog', { name: 'Create Organization' });
    await user.type(
      within(dialog).getByLabelText('Organization Name'),
      'Another organization',
    );
    await user.selectOptions(
      within(dialog).getByLabelText('Organization Type'),
      'agency',
    );
    await user.type(within(dialog).getByLabelText('Industry'), 'Support');
    await user.click(
      within(dialog).getByRole('button', { name: 'Create Organization' }),
    );
    await waitFor(() =>
      expect(listWorkspaceOrganizations).toHaveBeenCalledTimes(2),
    );
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(createWorkspaceOrganization).toHaveBeenCalledTimes(1);
  });
  it('uses server pagination and ignores an older name search response', async () => {
    const user = userEvent.setup();
    await renderPage();
    let resolveOld: (value: unknown) => void = () => undefined;
    (listWorkspaceOrganizations as jest.Mock).mockImplementationOnce(
      () =>
        new Promise(resolve => {
          resolveOld = resolve;
        }),
    );
    const search = screen.getByRole('searchbox', {
      name: 'Search organizations',
    });
    await user.type(search, 'Old');
    await user.clear(search);
    await user.type(search, 'North');
    expect(await screen.findByText('Northwind')).toBeInTheDocument();
    await act(async () =>
      resolveOld({
        getSuccess: () => true,
        getDataList: () => [
          {
            toObject: () => ({
              id: '1',
              name: 'Old response',
              size: '',
              industry: '',
            }),
          },
        ],
        getPaginated: () => ({ getTotalitem: () => 1 }),
      }),
    );
    expect(screen.queryByText('Old response')).not.toBeInTheDocument();
    expect(listWorkspaceOrganizations).toHaveBeenLastCalledWith(
      expect.objectContaining({ page: 1, name: 'North' }),
    );
    (listWorkspaceOrganizations as jest.Mock).mockImplementation(({ page }) =>
      Promise.resolve({
        getSuccess: () => true,
        getDataList: () => [
          {
            toObject: () => ({
              id: '1',
              name: page === 1 ? 'First page' : 'Second page',
              size: 'agency',
              industry: 'Support',
            }),
          },
        ],
        getPaginated: () => ({ getTotalitem: () => 11 }),
      }),
    );
    await user.clear(
      screen.getByRole('searchbox', { name: 'Search organizations' }),
    );
    expect(await screen.findByText('First page')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Next page' }));
    expect(await screen.findByText('Second page')).toBeInTheDocument();
    expect(screen.queryByText('First page')).not.toBeInTheDocument();
    expect(listWorkspaceOrganizations).toHaveBeenLastCalledWith(
      expect.objectContaining({ page: 2, pageSize: 10 }),
    );
  });

  it('keeps failed organization reads in the dialog and retries the same target', async () => {
    const user = userEvent.setup();
    await renderPage();
    (getWorkspaceOrganization as jest.Mock).mockImplementationOnce(
      ({ callback }) => callback(new Error('unavailable'), null),
    );
    await user.click(
      within(screen.getByText('Northwind').closest('li')!).getByRole('button', {
        name: 'Actions',
      }),
    );
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Organization' }),
    );
    expect(
      await screen.findByText(
        'Unable to load organization details. Try again.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Organization Name')).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Retry' }));
    expect(screen.getByLabelText('Organization Name')).toHaveValue('Northwind');
    expect(getWorkspaceOrganization).toHaveBeenLastCalledWith(
      expect.objectContaining({
        auth: { organizationId: '2', token: 'token', userId: '11' },
      }),
    );
  });

  it('ignores a completed profile mutation after the page unmounts', async () => {
    profiles['1'].size = 'agency';
    profiles['1'].industry = 'Support';
    const user = userEvent.setup();
    const view = await renderPage();
    (updateWorkspaceOrganization as jest.Mock).mockImplementation(
      () => undefined,
    );
    await user.click(
      within(screen.getByText('Acme').closest('li')!).getByRole('button', {
        name: 'Actions',
      }),
    );
    await user.click(
      screen.getByRole('menuitem', { name: 'Edit Organization' }),
    );
    await user.type(screen.getByLabelText('Organization Name'), ' changed');
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    const callback = (updateWorkspaceOrganization as jest.Mock).mock.calls[0][0]
      .callback;
    view.unmount();
    act(() => callback(null, { getSuccess: () => true }));
    expect(authorize).not.toHaveBeenCalled();
  });
});
