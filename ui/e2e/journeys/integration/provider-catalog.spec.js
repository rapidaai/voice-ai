const { expect, gotoJourney, test } = require('../../fixtures');
const { routeJourneys } = require('../../route-manifest');

const googleJourney = routeJourneys.find(
  journey => journey.id === 'integration.googleSpeechService',
);
const azureJourney = routeJourneys.find(
  journey => journey.id === 'integration.azureSpeechService',
);

test('provider page scrolling collapses the descriptive header', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 600 });
  await gotoJourney(page, googleJourney);

  const pageScroll = page.locator('[data-page-scroll]');
  await expect(pageScroll).toBeVisible();
  expect(
    await pageScroll.evaluate(
      element => element.scrollHeight > element.clientHeight,
    ),
  ).toBe(true);

  await pageScroll.evaluate(element => element.scrollTo({ top: 240 }));
  const stickyHeader = page.locator('[data-page-header-sticky]');
  await expect(stickyHeader).toHaveAttribute('data-stuck', 'true');
  await expect(
    stickyHeader.getByRole('button', { name: 'Add new credential' }),
  ).toBeVisible();
  const pagination = page.getByRole('navigation', { name: 'Voice Pagination' });
  const pageBox = await pageScroll.boundingBox();
  const paginationBox = await pagination.boundingBox();
  expect(
    Math.abs(
      paginationBox.y + paginationBox.height - pageBox.y - pageBox.height,
    ),
  ).toBeLessThanOrEqual(1);
});

test('provider catalog uses the platform table toolbar and pagination', async ({
  page,
}) => {
  const previewRequests = [];
  page.on('request', request => {
    if (/\.(mp3|wav)(\?|$)/i.test(request.url())) {
      previewRequests.push(request.url());
    }
  });
  await page.route('https://docs.cloud.google.com/**', route =>
    route.fulfill({ status: 204 }),
  );

  await gotoJourney(page, googleJourney);

  await expect(
    page.locator('[data-testid="voice-catalog-table"] tbody tr'),
  ).toHaveCount(10);

  await expect(
    page.getByRole('heading', { name: 'Voice catalogue' }),
  ).toHaveCount(0);

  const toolbar = page.getByRole('group', { name: 'data table toolbar' });
  await expect(
    page
      .locator('[data-page-header]')
      .getByRole('button', { name: 'Add new credential' }),
  ).toBeVisible();

  for (const header of [
    'Voice',
    'Languages',
    'Persona',
    'Use cases',
    'Voice ID',
    'Preview',
  ]) {
    await expect(
      page.getByRole('columnheader', { name: header, exact: true }),
    ).toBeVisible();
  }

  const searchContainer = page.locator(
    '.cds--toolbar-search-container-persistent',
  );
  const search = toolbar.getByRole('searchbox', { name: 'Search voices' });
  await expect(searchContainer).toHaveClass(/-persistent/);
  await expect(search).toBeVisible();
  await search.focus();
  await expect(search).toBeVisible();
  await search.blur();
  await expect(search).toBeVisible();

  const pageSizeSelect = page.getByLabel('Items per page:');
  await expect(pageSizeSelect).toHaveValue('10');
  await expect(pageSizeSelect.locator('option')).toHaveText([
    '10',
    '20',
    '50',
    '100',
  ]);

  const firstExpandButton = page
    .getByRole('button', { name: /^Expand .* details$/ })
    .first();
  await firstExpandButton.click();
  await expect(firstExpandButton).toHaveAttribute('aria-expanded', 'true');
  await expect(
    page.locator('[data-testid="voice-catalog-table"] tbody tr'),
  ).toHaveCount(11);

  await expect(page.locator('audio')).toHaveCount(0);
  expect(previewRequests).toEqual([]);

  await page
    .getByRole('button', { name: /^Preview / })
    .first()
    .click();
  await expect.poll(() => previewRequests.length).toBe(1);
  await expect(page.locator('audio')).toHaveCount(0);
});

test('provider catalog keeps horizontal scrolling inside the table', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await gotoJourney(page, azureJourney);

  const table = page.getByTestId('voice-catalog-table');
  const tableViewport = table.locator('..');
  const previewHeader = page.getByRole('columnheader', {
    name: 'Preview',
    exact: true,
  });

  await expect(previewHeader).toBeVisible();
  expect(
    await table.evaluate(
      element => element.scrollWidth > element.parentElement.clientWidth,
    ),
  ).toBe(true);
  expect(
    await previewHeader.evaluate(
      element => element.scrollWidth <= element.clientWidth,
    ),
  ).toBe(true);
  await expect(tableViewport).toHaveJSProperty('scrollLeft', 0);
  expect(
    await page
      .locator('[data-page-scroll]')
      .evaluate(element => element.scrollWidth <= element.clientWidth),
  ).toBe(true);
  await tableViewport.evaluate(element => {
    element.scrollLeft = element.scrollWidth;
  });
  await expect(previewHeader).toBeInViewport();
});

for (const journeyId of [
  'integration.models',
  'integration.personalCredential',
]) {
  test(`${journeyId} uses the dashboard boundary and fits narrow screens`, async ({
    page,
  }) => {
    const journey = routeJourneys.find(item => item.id === journeyId);
    await page.setViewportSize({ width: 1600, height: 1000 });
    await gotoJourney(page, journey);
    const main = page.locator('main[data-page-scroll]');
    const header = main.locator('[data-page-header-content]');
    expect((await header.boundingBox()).width).toBe(1200);
    await expect(main.getByRole('separator').first()).toBeVisible();
    if (journeyId === 'integration.models') {
      const cards = main.locator('[aria-label="Providers"] > div');
      const firstCard = await cards.nth(0).boundingBox();
      const fourthCard = await cards.nth(3).boundingBox();
      expect(firstCard.width).toBeLessThanOrEqual(280);
      expect(fourthCard.y).toBe(firstCard.y);
      const search = main.getByRole('searchbox', { name: 'Search providers' });
      await search.fill('Cartesia');
      await expect(main.locator('[aria-label="Providers"] > div')).toHaveCount(
        1,
      );
      await search.fill('');
    } else {
      const tokenSection = main.getByRole('region', { name: 'Access Token' });
      expect((await tokenSection.boundingBox()).width).toBeLessThanOrEqual(960);
      await expect(
        tokenSection.getByLabel('Authorization', { exact: true }),
      ).toHaveAttribute('type', 'password');
      await expect(
        main.getByRole('region', { name: 'Request Context' }),
      ).toBeVisible();
      await expect(main.getByLabel('User ID', { exact: true })).toHaveAttribute(
        'readonly',
        '',
      );
      await expect(
        main.getByLabel('Project ID', { exact: true }),
      ).toHaveAttribute('readonly', '');
    }
    await page.setViewportSize({ width: 390, height: 844 });
    await expect
      .poll(() =>
        main.evaluate(element => element.scrollWidth <= element.clientWidth),
      )
      .toBe(true);
    await expect(main.getByRole('heading', { level: 1 })).toBeVisible();
  });
}
