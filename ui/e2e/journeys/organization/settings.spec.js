const {
  authenticatePage,
  checkA11y,
  expect,
  gotoJourney,
  mockAuthenticationOperation,
  setColorMode,
  test,
} = require('../../fixtures');
const { routeJourneys } = require('../../route-manifest');
const {
  fulfillGrpcWeb,
  protobufBoolean,
  protobufBytes,
  protobufString,
  protobufUnsignedInteger,
} = require('../../mocks/grpc-web');
const journey = id =>
  routeJourneys.find(item => item.id === `organization.${id}`);
const createPath = '**/web_api.OrganizationService/CreateOrganization';

test('organization management keeps projects in the sidebar and creates organizations in a modal', async ({
  page,
}) => {
  await gotoJourney(page, journey('all'));
  const tabs = page.getByRole('tablist', {
    name: 'Organization settings',
    exact: true,
  });
  await expect(tabs).toHaveCount(0);
  await page.getByRole('link', { name: 'Projects', exact: true }).click();
  await expect(page).toHaveURL(/\/organization\/projects$/);
  await expect(tabs).toHaveCount(0);
  await page
    .locator('aside')
    .getByRole('link', { name: 'Organization', exact: true })
    .click();
  await page
    .getByRole('button', { name: 'Create Organization', exact: true })
    .click();
  const dialog = page.getByRole('dialog', { name: 'Create Organization' });
  await expect(dialog).toBeVisible();
  await expect(page).toHaveURL(/\/organization$/);
  await dialog
    .getByLabel('Organization Name', { exact: true })
    .fill('Draft organization');
  await dialog
    .getByRole('button', { name: 'Organization Type information' })
    .click();
  await expect(
    dialog.getByText(
      'Choose the option that best describes your organization: agency, in-house team, or enterprise.',
    ),
  ).toBeVisible();
  await dialog
    .getByRole('button', { name: 'Organization Type information' })
    .click();
  await expect(
    dialog.getByText('Select an organization type.', { exact: true }),
  ).toHaveCount(0);
  await expect(
    dialog.getByText('Enter an industry.', { exact: true }),
  ).toHaveCount(0);
  await dialog
    .getByRole('button', { name: 'Create Organization', exact: true })
    .click();
  await expect(
    dialog.getByText('Select an organization type.', { exact: true }),
  ).toBeVisible();
  await expect(
    dialog.getByText('Enter an industry.', { exact: true }),
  ).toBeVisible();
  await checkA11y(page, journey('all'));
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await expect(dialog).toHaveCount(0);
  await page
    .getByRole('button', { name: 'Create Organization', exact: true })
    .click();
  await expect(
    dialog.getByLabel('Organization Name', { exact: true }),
  ).toHaveValue('');
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
});

test('a second organization is selected only after creation and membership refresh succeed', async ({
  page,
}) => {
  await page.route(createPath, route => {
    if (route.request().method() !== 'POST') return route.fallback();
    expect(route.request().headers()['x-organization-id']).toBeUndefined();
    return fulfillGrpcWeb(
      route,
      Buffer.concat([
        protobufBoolean(2, true),
        protobufBytes(3, protobufUnsignedInteger(1, 203)),
      ]),
    );
  });
  await mockAuthenticationOperation(page, 'authorize', {
    success: true,
    authentication: { multipleOrganizations: true, organizationSettings: true },
  });
  await gotoJourney(page, journey('all'));
  await page
    .getByRole('button', { name: 'Create Organization', exact: true })
    .click();
  await page
    .getByLabel('Organization Name', { exact: true })
    .fill('Northwind Group');
  await page
    .getByLabel('Organization Type', { exact: true })
    .selectOption('enterprise');
  await page.getByLabel('Industry', { exact: true }).fill('Software');
  await page
    .getByRole('dialog', { name: 'Create Organization' })
    .getByRole('button', { name: 'Create Organization', exact: true })
    .click();
  await expect(page).toHaveURL(/\/organization$/);
  await expect(
    page.getByRole('dialog', { name: 'Create Organization' }),
  ).toHaveCount(0);
  await expect(
    page
      .getByRole('listitem')
      .filter({ has: page.getByText('Northwind Group', { exact: true }) })
      .getByText('Active', { exact: true }),
  ).toBeVisible();
});

for (const mode of ['light', 'dark']) {
  test(`organization audit modal and billing navigation in ${mode} mode`, async ({
    page,
  }) => {
    await setColorMode(page, mode);
    await gotoJourney(page, journey('all'));
    const actions = page
      .getByRole('listitem')
      .filter({ has: page.getByText('E2E Organization', { exact: true }) })
      .getByRole('button', { name: 'Actions', exact: true });
    await actions.click();
    await page.getByRole('menuitem', { name: 'Activities & Audit' }).click();
    const dialog = page.getByRole('dialog', { name: 'Activities & Audit' });
    await expect(
      dialog.getByText('E2E Organization', { exact: true }),
    ).toBeVisible();
    await expect(
      dialog.getByRole('region', { name: 'Organization Audit Table' }),
    ).toBeFocused();
    await expect(dialog.getByRole('searchbox')).toHaveCount(0);
    await expect(
      dialog.getByText('Organization events', { exact: true }),
    ).toHaveCount(0);
    await dialog
      .getByRole('combobox', { name: 'Items per page:' })
      .selectOption('5');
    await expect(
      dialog.getByText('organization.contact.updated', { exact: true }),
    ).toHaveCount(0);
    await dialog
      .getByRole('button', { name: 'Next page', exact: true })
      .click();
    await dialog
      .getByRole('button', {
        name: 'Expand organization.contact.updated details',
      })
      .click();
    await expect(
      dialog.getByRole('region', {
        name: 'organization.contact.updated details',
      }),
    ).toContainText('Organization contact updated.');
    await expect(
      dialog.getByRole('button', { name: 'Next page', exact: true }),
    ).toBeDisabled();
    await dialog
      .getByRole('combobox', { name: 'Items per page:' })
      .selectOption('10');
    await dialog
      .getByRole('button', {
        name: 'Expand organization.update.failed details',
      })
      .click();
    const pagination = dialog.locator('.cds--pagination');
    const paginationBefore = await pagination.boundingBox();
    const tableRegion = dialog.getByRole('region', {
      name: 'Organization Audit Table',
    });
    await tableRegion.evaluate(element => {
      element.scrollTop = element.scrollHeight;
    });
    await expect(pagination).toBeVisible();
    const paginationAfter = await pagination.boundingBox();
    expect(paginationAfter.y).toBeCloseTo(paginationBefore.y, 0);
    await expect(page.getByRole('dialog')).toHaveCount(1);
    await expect(page).toHaveURL(/\/organization$/);
    await checkA11y(page, journey('all'));
    await dialog.getByRole('button', { name: 'Close', exact: true }).click();
    await expect(dialog).toHaveCount(0);
    await expect(actions).toBeFocused();
    await page
      .getByRole('link', { name: 'Billing and Payments', exact: true })
      .click();
    await expect(page).toHaveURL(/\/organization\/billing$/);
    await expect(
      page.getByRole('heading', { name: 'Billing and Payments', exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole('tab', { name: 'Billing', exact: true }),
    ).toBeVisible();
  });

  test(`organization contact person modal saves and cancels in ${mode} mode`, async ({
    page,
  }) => {
    await page.setViewportSize({ width: 375, height: 900 });
    await setColorMode(page, mode);
    await gotoJourney(page, journey('all'));
    const actions = page
      .getByRole('listitem')
      .filter({ has: page.getByText('E2E Organization', { exact: true }) })
      .getByRole('button', { name: 'Actions', exact: true });
    await actions.click();
    await page.getByRole('menuitem', { name: 'Edit Contact Person' }).click();
    const dialog = page.getByRole('dialog', { name: 'Edit Contact Person' });
    await expect(dialog.getByLabel('Full Name')).toBeFocused();
    await expect(
      dialog.getByText('E2E Organization', { exact: true }),
    ).toBeVisible();
    await expect(
      dialog.getByRole('button', { name: 'Save changes' }),
    ).toBeDisabled();
    await dialog.getByLabel('Full Name').fill('Jane Smith');
    await dialog.getByLabel('Email Address').fill('jane@example.com');
    await dialog.getByLabel('Phone Number (Optional)').fill('+1 415 555 0123');
    await checkA11y(page, journey('all'));
    await dialog.getByRole('button', { name: 'Save changes' }).click();
    await expect(dialog).toHaveCount(0);
    await expect(actions).toBeFocused();
    await expect(page).toHaveURL(/\/organization$/);
    await actions.click();
    await page.getByRole('menuitem', { name: 'Edit Contact Person' }).click();
    await expect(dialog.getByLabel('Full Name')).toHaveValue('Jane Smith');
    await expect(dialog.getByLabel('Email Address')).toHaveValue(
      'jane@example.com',
    );
    await expect(dialog.getByLabel('Phone Number (Optional)')).toHaveValue(
      '+1 415 555 0123',
    );
    await dialog.getByLabel('Phone Number (Optional)').fill('');
    await dialog.getByRole('button', { name: 'Save changes' }).click();
    await expect(dialog).toHaveCount(0);
    await page.reload();
    await actions.click();
    await page.getByRole('menuitem', { name: 'Edit Contact Person' }).click();
    await expect(dialog.getByLabel('Full Name')).toHaveValue('Jane Smith');
    await expect(dialog.getByLabel('Phone Number (Optional)')).toHaveValue('');
    await dialog.getByLabel('Full Name').fill('Unsaved contact');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await actions.click();
    await page.getByRole('menuitem', { name: 'Edit Contact Person' }).click();
    await expect(dialog.getByLabel('Full Name')).toHaveValue('Jane Smith');
    await page.keyboard.press('Escape');
    await expect(dialog).toHaveCount(0);
    await expect(actions).toBeFocused();
  });

  test(`organization cards persist profile changes in ${mode} mode`, async ({
    page,
  }) => {
    await setColorMode(page, mode);
    await mockAuthenticationOperation(page, 'authorize', {
      success: true,
      authentication: {
        organizationSettings: true,
        organizationName: 'voiceAI',
      },
    });
    await gotoJourney(page, journey('all'), { preserveStoredSession: true });
    const options = page
      .getByRole('listitem')
      .filter({ has: page.getByText('E2E Organization', { exact: true }) })
      .getByRole('button', { name: 'Actions', exact: true });
    await expect(page.getByText('Active', { exact: true })).toBeVisible();
    await options.click();
    await page.getByRole('menuitem', { name: 'Edit Organization' }).click();
    const dialog = page.getByRole('dialog', { name: 'Edit Organization' });
    await expect(
      dialog.getByLabel('Organization Name', { exact: true }),
    ).toHaveValue('E2E Organization');
    await expect(
      dialog.getByRole('button', { name: 'Save changes' }),
    ).toBeDisabled();
    await dialog
      .getByLabel('Organization Name', { exact: true })
      .fill('Draft organization');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(dialog).toHaveCount(0);
    await expect(options).toBeFocused();
    await options.click();
    await page.getByRole('menuitem', { name: 'Edit Organization' }).click();
    await expect(
      dialog.getByLabel('Organization Name', { exact: true }),
    ).toHaveValue('E2E Organization');
    await dialog
      .getByLabel('Organization Name', { exact: true })
      .fill('voiceAI');
    await dialog
      .getByLabel('Organization Type', { exact: true })
      .selectOption('in-house');
    await dialog.getByLabel('Industry', { exact: true }).fill('Healthcare');
    const nameBounds = await dialog
      .getByLabel('Organization Name', { exact: true })
      .boundingBox();
    for (const label of ['Organization Type', 'Industry']) {
      const bounds = await dialog
        .getByLabel(label, { exact: true })
        .boundingBox();
      expect(bounds.x).toBeCloseTo(nameBounds.x, 0);
      expect(bounds.width).toBeCloseTo(nameBounds.width, 0);
    }
    await checkA11y(page, journey('all'));
    await dialog.getByRole('button', { name: 'Save changes' }).click();
    await expect(dialog).toHaveCount(0);
    const persistedCard = page
      .getByRole('listitem')
      .filter({ has: page.getByText('voiceAI', { exact: true }) });
    await expect(
      persistedCard.getByText('voiceAI', { exact: true }),
    ).toBeVisible();
    await expect(
      page.getByText('Type: In-house product team', { exact: true }),
    ).toBeVisible();
    await expect(
      page.getByText('Industry: Healthcare', { exact: true }),
    ).toBeVisible();
    await expect(page).toHaveURL(/\/organization$/);
    await expect(
      page.getByRole('button', { name: /Current organization: voiceAI/ }),
    ).toBeVisible();
    await page.reload();
    await expect(persistedCard).toBeVisible();
    await persistedCard
      .getByRole('button', { name: 'Actions', exact: true })
      .click();
    await page.getByRole('menuitem', { name: 'Edit Organization' }).click();
    await expect(
      dialog.getByLabel('Organization Name', { exact: true }),
    ).toHaveValue('voiceAI');
    await expect(dialog.getByLabel('Industry', { exact: true })).toHaveValue(
      'Healthcare',
    );
  });
}

test('Organizations switches to a membership without projects', async ({
  page,
}) => {
  await authenticatePage(page, { preserveStoredSession: true });
  await page.goto('/organization');
  await page.evaluate(() => {
    const state = JSON.parse(localStorage.getItem('rpd::__user'));
    const first = state.state.authentication.organizationsList[0];
    state.state.authentication.organizationsList.push({
      ...first,
      id: '203',
      name: 'Northwind Group',
      projectsList: [],
    });
    localStorage.setItem('rpd::__user', JSON.stringify(state));
  });
  await page.goto('/organization');
  await page.getByRole('button', { name: 'Switch to Northwind Group' }).click();
  await expect(page).toHaveURL(/\/organization$/);
  await expect(
    page.getByRole('dialog', { name: 'Create Organization' }),
  ).toHaveCount(0);
  await expect(
    page
      .getByRole('listitem')
      .filter({ has: page.getByText('Northwind Group', { exact: true }) })
      .getByText('Active', { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('button', {
      name: /Current organization: Northwind Group. No project selected/,
    }),
  ).toBeVisible();
  await page.goto('/organization');
  const selectedCard = page
    .getByRole('listitem')
    .filter({ has: page.getByText('Northwind Group', { exact: true }) });
  await expect(selectedCard.getByText('Active', { exact: true })).toBeVisible();
  await expect(page.getByText('Active', { exact: true })).toHaveCount(1);
});

test('creation displays API rejection and preserves the entered details', async ({
  page,
}) => {
  await page.route(createPath, route =>
    route.request().method() === 'POST'
      ? fulfillGrpcWeb(
          route,
          protobufBytes(
            5,
            protobufString(
              3,
              'You are already part of an active organization.',
            ),
          ),
        )
      : route.fallback(),
  );
  await gotoJourney(page, journey('all'));
  await page
    .getByRole('button', { name: 'Create Organization', exact: true })
    .click();
  await page
    .getByLabel('Organization Name', { exact: true })
    .fill('Northwind Group');
  await page
    .getByLabel('Organization Type', { exact: true })
    .selectOption('enterprise');
  await page.getByLabel('Industry', { exact: true }).fill('Software');
  await page
    .getByRole('dialog', { name: 'Create Organization' })
    .getByRole('button', { name: 'Create Organization', exact: true })
    .click();
  await expect(
    page.getByText('You are already part of an active organization.'),
  ).toBeVisible();
  await expect(
    page
      .getByRole('dialog', { name: 'Create Organization' })
      .getByText('Error', { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByLabel('Organization Name', { exact: true }),
  ).toHaveValue('Northwind Group');
});

for (const mode of ['light', 'dark']) {
  test(`billing without setup keeps tabs and their own states in ${mode} mode`, async ({
    page,
  }) => {
    await page.route(
      '**/billing_api.BillingService/GetBillingOverview',
      route => {
        if (route.request().method() !== 'POST') return route.fallback();
        return fulfillGrpcWeb(
          route,
          Buffer.concat([
            protobufUnsignedInteger(1, 404),
            protobufBytes(
              4,
              Buffer.concat([
                protobufUnsignedInteger(1, 12602),
                protobufString(
                  3,
                  'The billing information for this organization is unavailable.',
                ),
              ]),
            ),
          ]),
        );
      },
    );
    await page.route('**/billing_api.BillingService/ListInvoices', route => {
      if (route.request().method() !== 'POST') return route.fallback();
      return fulfillGrpcWeb(
        route,
        Buffer.concat([
          protobufUnsignedInteger(1, 200),
          protobufBoolean(2, true),
          protobufBytes(5, protobufUnsignedInteger(1, 1)),
        ]),
      );
    });
    await setColorMode(page, mode);
    await gotoJourney(page, {
      ...journey('billing'),
      readyText: 'Billing Not Set Up',
    });
    const heading = page.getByRole('heading', { name: 'Billing Not Set Up' });
    await expect(heading).toBeVisible();
    await expect(
      page.getByText('Billing hasn’t been set up for this organization yet.'),
    ).toBeVisible();
    await expect(page.getByRole('tab')).toHaveText([
      'Billing',
      'Invoices',
      'Packages',
      'Utilization',
    ]);
    await expect(page.locator('[data-metric-card]')).toHaveCount(0);
    await expect(page.getByText('Unavailable', { exact: true })).toHaveCount(0);
    const state = heading.locator('..');
    await expect(state).toHaveCSS('align-items', 'center');
    await expect(state).toHaveCSS('justify-content', 'center');
    await checkA11y(page, journey('billing'));
    await page.getByRole('tab', { name: 'Invoices', exact: true }).click();
    await expect(
      page.getByRole('heading', { name: 'No Invoices Yet' }),
    ).toBeVisible();
    await expect(page.getByText('Unavailable', { exact: true })).toHaveCount(0);
    await checkA11y(page, journey('billing'));
    await page.getByRole('tab', { name: 'Packages', exact: true }).click();
    await expect(
      page.getByRole('region', { name: 'Scale Package' }),
    ).toBeVisible();
    await expect(
      page.getByRole('button', { name: 'Upgrade to Scale' }),
    ).toBeDisabled();
    await page.getByRole('tab', { name: 'Utilization', exact: true }).click();
    await expect(
      page.getByRole('table', { name: 'Project Usage', exact: true }),
    ).toBeVisible();
    await page.getByRole('tab', { name: 'Billing', exact: true }).click();
    await expect(heading).toBeVisible();
  });

  test(`billing tabs share the dashboard content width in ${mode} mode`, async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await setColorMode(page, mode);
    await gotoJourney(page, journey('billing'));
    await expect(
      page.getByRole('region', { name: 'Current Plan' }),
    ).toContainText('Scale');
    const header = await page
      .locator('[data-page-header-content]')
      .boundingBox();
    expect(header.width).toBe(1200);
    for (const name of ['Billing', 'Invoices', 'Packages', 'Utilization']) {
      await page.getByRole('tab', { name, exact: true }).click();
      const panel = page.getByRole('tabpanel', { name, exact: true });
      const bounds = await panel.boundingBox();
      const heading = await page
        .getByRole('heading', { name: 'Billing and Payments', exact: true })
        .boundingBox();
      const tabs = await page
        .getByRole('tablist', { name: 'Tabs' })
        .boundingBox();
      expect(bounds.x).toBeCloseTo(heading.x, 0);
      expect(tabs.x).toBeCloseTo(heading.x, 0);
      expect(bounds.width).toBeCloseTo(header.width - 64, 0);
      const tabBar = page.locator('[data-billing-page] .cds--tabs');
      const tabBarBounds = await tabBar.boundingBox();
      expect(tabBarBounds.x).toBeCloseTo(bounds.x, 0);
      expect(tabBarBounds.width).toBeCloseTo(bounds.width, 0);
      expect(tabBarBounds.y + tabBarBounds.height).toBeCloseTo(
        tabs.y + tabs.height,
        0,
      );
      expect(
        await tabBar.evaluate(element => getComputedStyle(element).boxShadow),
      ).toContain('0px -2px 0px 0px inset');
      await expect(page.getByRole('tab', { name, exact: true })).toHaveCSS(
        'border-bottom-width',
        '2px',
      );
      await expect(panel.locator(':scope > div')).toHaveCSS(
        'border-top-width',
        '0px',
      );
      expect(
        await panel.evaluate(
          element => element.scrollWidth - element.clientWidth,
        ),
      ).toBeLessThanOrEqual(1);
      if (name === 'Billing' || name === 'Invoices') {
        for (const card of await panel.locator('[data-metric-card]').all()) {
          expect((await card.boundingBox()).width).toBe(256);
        }
      }
      if (name === 'Packages') {
        for (const card of await panel.locator('.cds--tile').all()) {
          expect((await card.boundingBox()).width).toBe(256);
        }
      }
      if (name === 'Invoices') {
        await expect(
          panel.getByRole('table', { name: 'Invoices', exact: true }),
        ).toBeVisible();
        const pagination = await page
          .getByRole('navigation', { name: 'Invoice Pagination' })
          .boundingBox();
        expect(pagination.x).toBeCloseTo(bounds.x, 0);
        expect(pagination.width).toBeCloseTo(bounds.width, 0);
        expect(pagination.y + pagination.height).toBeCloseTo(
          bounds.y + bounds.height,
          0,
        );
      }
    }
  });

  test(`billing uses dashboard page scrolling in ${mode} mode`, async ({
    page,
  }) => {
    for (const viewport of [
      { width: 1920, height: 480 },
      { width: 390, height: 600 },
    ]) {
      await page.setViewportSize(viewport);
      await setColorMode(page, mode);
      await gotoJourney(page, journey('billing'));
      await expect(
        page.getByRole('region', { name: 'Current Plan' }),
      ).toContainText('Scale');
      const billingPage = page.locator('[data-billing-page]');
      const header = billingPage.locator('[data-page-header]');
      const tabs = billingPage.getByRole('tablist');
      await expect(header).toHaveCSS('border-bottom-width', '0px');
      for (const name of ['Billing', 'Invoices', 'Packages', 'Utilization']) {
        await page.locator('[data-page-header]').scrollIntoViewIfNeeded();
        await tabs.getByRole('tab', { name, exact: true }).press('Enter');
        const panel = page.getByRole('tabpanel', { name, exact: true });
        if (name === 'Utilization') {
          await panel
            .getByRole('button', {
              name: 'Expand E2E Project usage',
              exact: true,
            })
            .click();
          await expect(
            panel.getByRole('table', { name: 'E2E Project service usage' }),
          ).toBeVisible();
        }
        await header.scrollIntoViewIfNeeded();
        const headerBefore = await header.boundingBox();
        const tabsBefore = await tabs.boundingBox();
        await panel
          .locator('button:visible, a[href]:visible, select:visible')
          .last()
          .scrollIntoViewIfNeeded();
        const canScroll = await billingPage.evaluate(
          element => element.scrollHeight > element.clientHeight + 1,
        );
        const headerAfter = await header.boundingBox();
        const tabsAfter = await tabs.boundingBox();
        if (canScroll) {
          await expect
            .poll(() => billingPage.evaluate(element => element.scrollTop))
            .toBeGreaterThan(0);
          expect(headerAfter.y).toBeLessThan(headerBefore.y);
          expect(tabsAfter.y).toBeLessThan(tabsBefore.y);
        } else {
          expect(headerAfter.y).toBeCloseTo(headerBefore.y, 0);
          expect(tabsAfter.y).toBeCloseTo(tabsBefore.y, 0);
        }
        expect(
          await billingPage
            .locator('*')
            .evaluateAll(
              elements =>
                elements.filter(
                  element =>
                    element.clientHeight > 0 &&
                    element.scrollHeight > element.clientHeight + 1 &&
                    ['auto', 'scroll'].includes(
                      getComputedStyle(element).overflowY,
                    ),
                ).length,
            ),
        ).toBe(0);
      }
    }
  });

  test(`billing shows persisted values and disabled hosted actions in ${mode} mode`, async ({
    page,
  }) => {
    const { getBillingMockRequests } = require('../../mocks/clients/billing');
    await page.clock.setFixedTime(new Date('2026-12-19T12:00:00Z'));
    await setColorMode(page, mode);
    await gotoJourney(page, journey('billing'));
    const tabs = page.getByRole('tablist', { name: 'Tabs' });
    await expect(tabs.getByRole('tab')).toHaveText([
      'Billing',
      'Invoices',
      'Packages',
      'Utilization',
    ]);
    await expect(
      tabs.getByRole('tab', { name: 'Billing', exact: true }),
    ).toHaveAttribute('aria-selected', 'true');
    const subscription = page.getByRole('region', { name: 'Current Plan' });
    const payment = page.getByRole('region', { name: 'Payment Method' });
    await expect(subscription).toContainText('Scale');
    await expect(subscription).toContainText('Current period ends Jan 1, 2027');
    await expect(subscription.getByRole('term')).toHaveText([
      'Current Period',
      'Billing Interval',
    ]);
    await expect(payment).toContainText('Visa ending in 4242');
    await expect(payment).toContainText('E2E User');
    await expect(payment).toContainText('e2e@example.test');
    await expect(
      page.getByRole('button', { name: 'Update Payment Method', exact: true }),
    ).toBeDisabled();
    await expect(
      page.getByRole('button', { name: 'Manage Billing', exact: true }),
    ).toBeDisabled();
    await expect(
      page.getByRole('region', { name: 'Upcoming Invoice' }),
    ).toContainText('Upcoming invoice unavailable');
    const cards = page.getByRole('group', { name: 'Recorded Usage' });
    await expect(cards.getByRole('article')).toHaveCount(1);
    await expect(
      cards.getByRole('article', { name: 'Speech Recognition' }),
    ).toContainText('190,422');
    await expect(
      page.getByRole('heading', { name: /Current .* Allowances/ }),
    ).toHaveCount(0);
    await cards
      .getByRole('button', { name: 'Speech Recognition information' })
      .click();
    await expect(
      page.getByText(
        "Recorded processing time across this organization's projects for the selected period.",
        { exact: true },
      ),
    ).toBeVisible();
    await page.keyboard.press('Escape');
    const billingPanel = page.getByRole('tabpanel', {
      name: 'Billing',
      exact: true,
    });
    const sectionOrder = await billingPanel
      .getByRole('heading')
      .allTextContents();
    const expectedSections = [
      'Usage This Period',
      'Payment Method',
      'Current Plan',
      'Upcoming Invoice',
    ];
    expect(
      sectionOrder.filter(name => expectedSections.includes(name)),
    ).toEqual(expectedSections);
    const separators = billingPanel.getByRole('separator');
    await expect(separators).toHaveCount(3);
    const billingBounds = await billingPanel.boundingBox();
    for (const separator of await separators.all()) {
      await expect(separator).toHaveCSS('border-top-width', '1px');
      const bounds = await separator.boundingBox();
      expect(bounds.x).toBeCloseTo(billingBounds.x, 0);
      expect(bounds.width).toBeCloseTo(billingBounds.width, 0);
    }
    const methodSectionBounds = await payment.boundingBox();
    expect(methodSectionBounds.width).toBeLessThanOrEqual(768);
    expect(
      (await payment.locator('.cds--tile').boundingBox()).width,
    ).toBeGreaterThan(methodSectionBounds.width / 2);
    await page.getByRole('combobox', { name: 'Usage Period' }).click();
    await page.getByRole('option').nth(4).click();
    await expect(
      cards.getByRole('article', { name: 'Speech Recognition' }),
    ).toContainText('125');
    await page.getByRole('combobox', { name: 'Usage Period' }).click();
    await page.getByRole('option').first().click();
    await checkA11y(page, journey('billing'));

    expect(
      getBillingMockRequests(page).filter(
        item =>
          item.operation === 'GetOrganizationUsageSummary' &&
          item.criteria.some(criterion => criterion.key === 'projectId'),
      ),
    ).toHaveLength(0);
    await page.locator('[data-page-header]').scrollIntoViewIfNeeded();
    await tabs
      .getByRole('tab', { name: 'Utilization', exact: true })
      .press('Enter');
    const headerBounds = await page.locator('[data-page-header]').boundingBox();
    const tabBounds = await tabs.boundingBox();
    expect(tabBounds.y).toBeCloseTo(headerBounds.y + headerBounds.height, 0);
    const projectTable = page.getByRole('table', {
      name: 'Project Usage',
      exact: true,
    });
    await expect(projectTable.getByRole('columnheader')).toHaveText([
      'Project Usage Details',
      'Project',
    ]);
    await expect(projectTable).toContainText('E2E Project');
    expect(
      getBillingMockRequests(page).filter(
        item =>
          item.operation === 'GetOrganizationUsageSummary' &&
          item.criteria.some(criterion => criterion.key === 'projectId'),
      ),
    ).toHaveLength(0);
    const panelBounds = await page
      .getByRole('tabpanel', { name: 'Utilization' })
      .boundingBox();
    const tableBounds = await projectTable.boundingBox();
    expect(tableBounds.x).toBeCloseTo(panelBounds.x, 0);
    expect(tableBounds.width).toBeCloseTo(panelBounds.width, 0);
    const toolbarBounds = await page
      .locator('[aria-label="Project Usage Toolbar"]')
      .boundingBox();
    expect(tableBounds.y).toBeCloseTo(
      toolbarBounds.y + toolbarBounds.height,
      0,
    );
    const searchBounds = await page
      .getByRole('searchbox', { name: 'Search Projects' })
      .boundingBox();
    const filterBounds = await page
      .getByRole('button', { name: 'Filter by date' })
      .boundingBox();
    expect(filterBounds.y).toBeCloseTo(searchBounds.y, 0);
    expect(filterBounds.height).toBeCloseTo(searchBounds.height, 0);
    expect(filterBounds.x + filterBounds.width).toBeCloseTo(
      toolbarBounds.x + toolbarBounds.width,
      0,
    );
    const projectPagination = await page
      .getByRole('navigation', { name: 'Project Pagination' })
      .boundingBox();
    expect(projectPagination.y + projectPagination.height).toBeCloseTo(
      panelBounds.y + panelBounds.height,
      0,
    );
    await page
      .getByRole('button', { name: 'Expand E2E Project usage', exact: true })
      .focus();
    await page.keyboard.press('Enter');
    const projectUsage = page.getByRole('region', {
      name: 'E2E Project usage',
      exact: true,
    });
    const usageTable = projectUsage.getByRole('table', {
      name: 'E2E Project service usage',
      exact: true,
    });
    await expect(usageTable).toBeVisible();
    await expect(usageTable.getByRole('columnheader')).toHaveText([
      'Usage Type',
      'Total Usage',
      'Unit',
      'Events',
    ]);
    const speechUsage = usageTable.getByRole('row').filter({
      has: page.getByRole('cell', { name: 'Speech Recognition', exact: true }),
    });
    await expect(speechUsage.getByRole('cell').nth(1)).toHaveText('190,422');
    await expect(speechUsage.getByRole('cell').nth(2)).toHaveText('seconds');
    await expect(speechUsage.getByRole('cell').nth(3)).not.toBeEmpty();
    expect(
      getBillingMockRequests(page).filter(
        item =>
          item.operation === 'GetOrganizationUsageSummary' &&
          item.criteria.some(criterion => criterion.key === 'projectId'),
      ),
    ).toHaveLength(1);
    const usageRequest = getBillingMockRequests(page).find(
      item =>
        item.operation === 'GetOrganizationUsageSummary' &&
        item.criteria.some(criterion => criterion.key === 'projectId'),
    );
    expect(usageRequest.criteria).toEqual([
      { key: 'occurredAt', logic: '>=', value: expect.any(String) },
      { key: 'occurredAt', logic: '<', value: expect.any(String) },
      { key: 'projectId', logic: '=', value: '302' },
    ]);
    const expandedBounds = await usageTable.boundingBox();
    expect(expandedBounds.x).toBeGreaterThan(tableBounds.x);
    expect(expandedBounds.x + expandedBounds.width).toBeLessThan(
      tableBounds.x + tableBounds.width,
    );
    await checkA11y(page, journey('billing'));
    await page
      .getByRole('button', { name: 'Collapse E2E Project usage', exact: true })
      .click();
    await expect(projectUsage).toHaveCount(0);
    await page.getByRole('button', { name: 'Filter by date' }).click();
    await page.getByLabel('From', { exact: true }).fill('12/01/2026');
    await page.getByLabel('From', { exact: true }).press('Enter');
    await page.getByLabel('To', { exact: true }).fill('12/19/2026');
    await page.getByLabel('To', { exact: true }).press('Enter');
    await page.getByRole('button', { name: 'Apply', exact: true }).click();
    await page
      .getByRole('button', { name: 'Expand E2E Project usage', exact: true })
      .click();
    await expect(usageTable).toBeVisible();
    const filteredUsage = getBillingMockRequests(page)
      .filter(
        item =>
          item.operation === 'GetOrganizationUsageSummary' &&
          item.criteria.some(criterion => criterion.key === 'projectId'),
      )
      .at(-1);
    expect(filteredUsage.criteria).toContainEqual({
      key: 'occurredAt',
      logic: '>=',
      value: '2026-12-01T00:00:00.000Z',
    });
    expect(filteredUsage.criteria).toContainEqual({
      key: 'occurredAt',
      logic: '<',
      value: '2026-12-20T00:00:00.000Z',
    });

    await page.locator('[data-page-header]').scrollIntoViewIfNeeded();
    await tabs
      .getByRole('tab', { name: 'Invoices', exact: true })
      .press('Enter');
    const invoicePanel = page.getByRole('tabpanel', {
      name: 'Invoices',
      exact: true,
    });
    const invoicesTable = invoicePanel.getByRole('table', {
      name: 'Invoices',
      exact: true,
    });
    await expect(invoicesTable).toBeVisible();
    await expect(invoicesTable.getByRole('columnheader')).toHaveText([
      'Invoice',
      'Billing Period',
      'Issued',
      'Plan',
      'Amount',
      'Status',
      'Actions',
    ]);
    await expect(invoicesTable.getByRole('row')).toHaveCount(11);
    await expect(
      invoicePanel.getByRole('article', { name: 'Paid This Year' }),
    ).toContainText(/USD\s*9,000.00/);
    await expect(
      invoicePanel.getByRole('article', { name: 'Paid This Year' }),
    ).toContainText(/EUR\s*200.00/);
    await expect(
      invoicePanel.getByRole('article', { name: 'Outstanding', exact: true }),
    ).toContainText(/USD\s*1,234.50/);
    const invoicePagination = page.getByRole('navigation', {
      name: 'Invoice Pagination',
    });
    await expect(invoicePagination).toContainText('21 items');
    await invoicePagination.getByRole('button', { name: 'Next page' }).click();
    await expect(
      page.getByRole('button', { name: 'View Invoice INV-2026-011' }),
    ).toBeVisible();
    expect(
      getBillingMockRequests(page)
        .filter(item => item.operation === 'ListInvoices')
        .at(-1).page,
    ).toBe(2);
    const invoiceSearch = page.getByRole('searchbox', {
      name: 'Search Invoices',
    });
    await invoiceSearch.fill('missing');
    await expect(
      page.getByRole('heading', { name: 'No Matching Invoices' }),
    ).toBeVisible();
    const searchRequest = getBillingMockRequests(page)
      .filter(item => item.operation === 'ListInvoices')
      .at(-1);
    expect(searchRequest.page).toBe(1);
    expect(searchRequest.criteria).toEqual([
      { key: 'number', logic: 'contains', value: 'missing' },
    ]);
    await expect(
      invoicePanel.getByRole('article', { name: 'Paid This Year' }),
    ).toContainText(/USD\s*9,000.00/);
    await invoiceSearch.fill('021');
    await expect(
      page.getByRole('button', { name: 'Download Invoice INV-2026-021' }),
    ).toBeDisabled();
    await page
      .getByRole('button', { name: 'View Invoice INV-2026-021' })
      .click();
    const invoiceDialog = page.getByRole('dialog', {
      name: 'Invoice INV-2026-021',
    });
    await expect(invoiceDialog).toContainText(/USD\s*500.00/);
    await expect(invoiceDialog).toContainText('Unavailable');
    await expect(
      invoiceDialog.getByRole('button', {
        name: 'Download Invoice',
        exact: true,
      }),
    ).toBeDisabled();
    await expect(
      invoiceDialog.getByRole('button', { name: 'Close', exact: true }).last(),
    ).toBeFocused();
    await checkA11y(page, journey('billing'));
    await page.keyboard.press('Escape');
    await expect(invoiceDialog).toBeHidden();
    await expect(
      page.getByRole('button', { name: 'View Invoice INV-2026-021' }),
    ).toBeFocused();
    await checkA11y(page, journey('billing'));

    await page.locator('[data-page-header]').scrollIntoViewIfNeeded();
    await tabs
      .getByRole('tab', { name: 'Packages', exact: true })
      .press('Enter');
    for (const [name, price] of [
      ['Launch', /USD\s*0.00/],
      ['Scale', /USD\s*500.00/],
      ['Grow', /USD\s*2,000.00/],
      ['Enterprise', /Contact Sales/],
    ]) {
      const card = page.getByRole('region', {
        name: `${name} Package`,
        exact: true,
      });
      await expect(card).toContainText(price);
      const action = card.locator('button, a').first();
      await expect(action).toHaveCSS('height', '40px');
      const width = await action.evaluate(element => ({
        actual: element.getBoundingClientRect().width,
        available: element.parentElement.getBoundingClientRect().width,
      }));
      expect(width.actual).toBeCloseTo(width.available, 0);
    }
    await expect(
      page.getByRole('button', { name: 'Current Package', exact: true }),
    ).toBeDisabled();
    await expect(
      page.getByRole('button', { name: 'Default Package', exact: true }),
    ).toBeDisabled();
    for (const name of ['Book a Demo', 'Contact Sales']) {
      await expect(
        page.getByRole('link', { name, exact: true }),
      ).toHaveAttribute(
        'href',
        'https://cal.com/prashant-srivastav-u8duzh/30min',
      );
    }
    await expect(page.getByRole('dialog')).toHaveCount(0);
    expect(
      getBillingMockRequests(page).filter(item =>
        item.operation.startsWith('Create'),
      ),
    ).toHaveLength(0);
    for (const request of getBillingMockRequests(page)) {
      expect(request.organizationId).toBe('202');
      expect(request.userId).toBe('101');
      expect(request.projectId).toBeUndefined();
    }
    await checkA11y(page, journey('billing'));
  });

  test(`billing keeps wide tables inside the active panel on mobile in ${mode} mode`, async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await setColorMode(page, mode);
    await gotoJourney(page, journey('billing'));
    await expect(
      page.getByRole('region', { name: 'Current Plan' }),
    ).toContainText('Scale');
    const tabs = page.getByRole('tablist', { name: 'Tabs' });
    await page.locator('[data-page-header]').scrollIntoViewIfNeeded();
    await tabs
      .getByRole('tab', { name: 'Utilization', exact: true })
      .press('Enter');
    await page
      .getByRole('button', { name: 'Expand E2E Project usage', exact: true })
      .click();
    await expect(
      page.getByRole('table', {
        name: 'E2E Project service usage',
        exact: true,
      }),
    ).toBeVisible();
    await checkA11y(page, journey('billing'));
    for (const name of ['Billing', 'Invoices', 'Packages', 'Utilization']) {
      await page.locator('[data-page-header]').scrollIntoViewIfNeeded();
      await tabs.getByRole('tab', { name, exact: true }).press('Enter');
      const panel = page.getByRole('tabpanel', { name, exact: true });
      await expect(panel).toBeVisible();
      await expect
        .poll(() =>
          panel.evaluate(element => element.scrollWidth - element.clientWidth),
        )
        .toBeLessThanOrEqual(1);
      if (name === 'Billing') {
        const subscription = panel.getByRole('region', {
          name: 'Current Plan',
          exact: true,
        });
        const payment = panel.getByRole('region', {
          name: 'Payment Method',
          exact: true,
        });
        const subscriptionBounds = await subscription.boundingBox();
        const paymentBounds = await payment.boundingBox();
        expect(subscriptionBounds.y).toBeGreaterThan(
          paymentBounds.y + paymentBounds.height,
        );
        const cards = panel.getByRole('group', {
          name: 'Recorded Usage',
        });
        await expect(cards).not.toHaveAttribute('tabindex', '0');
        await expect
          .poll(() =>
            cards.evaluate(
              element => element.scrollWidth - element.clientWidth,
            ),
          )
          .toBeLessThanOrEqual(1);
      }
      if (name === 'Invoices') {
        await expect(
          panel.getByRole('table', { name: 'Invoices', exact: true }),
        ).toBeVisible();
        const panelBounds = await panel.boundingBox();
        const paginationBounds = await page
          .getByRole('navigation', { name: 'Invoice Pagination' })
          .boundingBox();
        expect(paginationBounds.y + paginationBounds.height).toBeCloseTo(
          panelBounds.y + panelBounds.height,
          0,
        );
        const invoiceTable = panel.getByRole('region', {
          name: 'Invoice Table',
          exact: true,
        });
        await expect(invoiceTable).toHaveAttribute('tabindex', '0');
        expect(
          await invoiceTable.evaluate(
            element => element.scrollWidth - element.clientWidth,
          ),
        ).toBeGreaterThan(0);
        await invoiceTable.focus();
        const startScroll = await invoiceTable.evaluate(
          element => element.scrollLeft,
        );
        await page.keyboard.press('ArrowRight');
        await page.keyboard.press('ArrowRight');
        await expect
          .poll(() => invoiceTable.evaluate(element => element.scrollLeft))
          .toBeGreaterThan(startScroll);
      }
      await checkA11y(page, journey('billing'));
    }
    await page.locator('[data-page-header]').scrollIntoViewIfNeeded();
    await tabs
      .getByRole('tab', { name: 'Billing', exact: true })
      .press('Enter');
    await expect(
      page.getByRole('button', { name: 'Update Payment Method' }),
    ).toBeDisabled();
    await expect(
      page.getByRole('dialog', { name: 'Update Payment Method' }),
    ).toHaveCount(0);
  });
}

test.describe('billing dates outside UTC', () => {
  test.use({ timezoneId: 'Asia/Kolkata' });

  test('uses the UTC billing month at a local month boundary', async ({
    page,
  }) => {
    const { getBillingMockRequests } = require('../../mocks/clients/billing');
    await page.clock.setFixedTime(new Date('2026-12-01T00:30:00+05:30'));
    await gotoJourney(page, journey('billing'));
    await expect(
      page.getByRole('combobox', { name: 'Usage Period' }),
    ).toContainText('November 2026');
    await page.getByRole('tab', { name: 'Utilization', exact: true }).click();
    await page
      .getByRole('button', { name: 'Expand E2E Project usage' })
      .click();
    await expect(
      page.getByRole('table', { name: 'E2E Project service usage' }),
    ).toBeVisible();
    const request = getBillingMockRequests(page).find(
      item =>
        item.operation === 'GetOrganizationUsageSummary' &&
        item.criteria.some(criterion => criterion.key === 'projectId'),
    );
    expect(request.criteria).toEqual([
      { key: 'occurredAt', logic: '>=', value: '2026-11-01T00:00:00.000Z' },
      { key: 'occurredAt', logic: '<', value: '2026-12-01T00:00:00.000Z' },
      { key: 'projectId', logic: '=', value: '302' },
    ]);
  });
});
