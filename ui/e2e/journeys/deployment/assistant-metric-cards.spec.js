const {
  authenticatePage,
  checkA11y,
  expect,
  gotoJourney,
  setColorMode,
  test,
} = require('../../fixtures');
const { ASSISTANT_DASHBOARD_PATH } = require('../../mocks/clients/assistant');
const { routeJourneys } = require('../../route-manifest');

const journey = routeJourneys.find(
  candidate => candidate.id === 'deployment.assistantOverview',
);

for (const colorMode of ['light', 'dark']) {
  test(`assistant shared metric cards preserve values and session navigation in ${colorMode} mode`, async ({
    page,
  }, testInfo) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await setColorMode(page, colorMode);
    await gotoJourney(page, journey);

    const cards = page.locator('[data-metric-card]');
    await expect(cards).toHaveCount(11);
    const configuredRadius = await page
      .locator('html')
      .evaluate(element =>
        getComputedStyle(element)
          .getPropertyValue('--app-radius-surface')
          .trim(),
      );
    expect(configuredRadius).not.toBe('');
    for (const radius of [configuredRadius, `calc(${configuredRadius} * 2)`]) {
      const override = await page.addStyleTag({
        content: `:root { --app-radius-surface: ${radius}; }`,
      });
      try {
        const expectedRadius = await page.evaluate(() => {
          const probe = document.createElement('div');
          probe.style.borderRadius = 'var(--app-radius-surface)';
          document.body.append(probe);
          const resolvedRadius = getComputedStyle(probe).borderRadius;
          probe.remove();
          return resolvedRadius;
        });
        for (const card of await cards.all()) {
          await expect(card).toHaveCSS('border-radius', expectedRadius);
        }
      } finally {
        await override.evaluate(element => element.remove());
      }
    }
    const sessions = page.getByRole('article', { name: 'Sessions' });
    for (const title of [
      'Session details',
      'Latency',
      'Usage totals',
      'Sources',
      'Languages',
      'Reliability',
      'Message activity',
    ]) {
      const card = page.getByRole('article', { name: title, exact: true });
      await expect(card).toHaveAttribute('data-metric-card');
      await expect(card.locator('header')).toHaveCSS('height', '40px');
      await expect(card).toHaveCSS(
        'background-color',
        await sessions.evaluate(
          element => getComputedStyle(element).backgroundColor,
        ),
      );
    }
    await expect(
      page
        .getByRole('article', { name: 'Latency', exact: true })
        .locator('.recharts-surface'),
    ).toBeVisible();
    const languages = page.getByRole('article', { name: 'Languages' });
    await expect(languages.locator('.h-2').first()).not.toHaveCSS(
      'background-color',
      await languages.evaluate(
        element => getComputedStyle(element).backgroundColor,
      ),
    );
    await expect(
      sessions.getByText('Total sessions', { exact: true }),
    ).toBeVisible();
    await expect(sessions.getByText('1,284', { exact: true })).toBeVisible();
    await expect(
      sessions.getByText('18 active, 1,225 completed'),
    ).toBeVisible();
    await testInfo.attach('assistant metric cards', {
      body: await cards.first().locator('..').screenshot(),
      contentType: 'image/png',
    });
    await testInfo.attach('assistant analytics cards', {
      body: await page.getByTestId('assistant-overview-content').screenshot(),
      contentType: 'image/png',
    });
    await checkA11y(page, journey);

    await page.getByRole('button', { name: 'Messages information' }).click();
    await expect(
      page.getByText('Total messages and tokens used in the selected period.'),
    ).toBeVisible();
    await page.keyboard.press('Escape');

    await sessions.getByRole('button', { name: 'Sessions actions' }).click();
    await page.getByRole('button', { name: 'Go to sessions' }).click();
    await expect(page).toHaveURL(/\/sessions$/);
  });

  test(`assistant shared metric cards retain loading and unavailable states in ${colorMode} mode`, async ({
    page,
  }) => {
    await setColorMode(page, colorMode);
    await authenticatePage(page);
    let rejectDashboard;
    const dashboardFailure = new Promise(resolve => {
      rejectDashboard = resolve;
    });
    await page.route(ASSISTANT_DASHBOARD_PATH, async route => {
      await dashboardFailure;
      await route.abort('failed');
    });
    await page.goto(journey.path);
    const sessions = page.getByRole('article', { name: 'Sessions' });
    try {
      await expect(sessions).toHaveAttribute('aria-busy', 'true');
      await expect(
        sessions.locator('.cds--skeleton__text').first(),
      ).toBeVisible();
      await expect(
        sessions.getByText('Total sessions', { exact: true }),
      ).toBeHidden();
    } finally {
      rejectDashboard();
    }
    await expect(sessions).not.toHaveAttribute('aria-busy', 'true');
    await expect(sessions.getByText('--', { exact: true })).toBeVisible();
    await expect(sessions.getByText('Dashboard data not loaded')).toBeVisible();
  });
}
