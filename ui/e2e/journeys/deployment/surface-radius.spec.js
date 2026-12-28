const { expect, gotoJourney, setColorMode, test } = require('../../fixtures');
const { routeJourneys } = require('../../route-manifest');

async function surfaceRadius(page, token) {
  return page.evaluate(token => {
    const probe = document.createElement('div');
    probe.style.borderRadius = `var(${token})`;
    document.body.append(probe);
    const radius = getComputedStyle(probe).borderTopLeftRadius;
    probe.remove();
    return radius;
  }, token);
}

async function expectCorners(locator, corners) {
  await expect
    .poll(() =>
      locator.evaluate(element => {
        const style = getComputedStyle(element);
        return [
          style.borderStartStartRadius,
          style.borderStartEndRadius,
          style.borderEndStartRadius,
          style.borderEndEndRadius,
        ];
      }),
    )
    .toEqual(corners);
}

for (const colorMode of ['light', 'dark']) {
  test(`application shapes and editor content follow radius tokens in ${colorMode} mode`, async ({
    page,
  }, testInfo) => {
    await setColorMode(page, colorMode);
    await gotoJourney(
      page,
      routeJourneys.find(journey => journey.id === 'auth.signin'),
    );
    await page.evaluate(() => {
      const samples = document.createElement('section');
      samples.dataset.testid = 'radius-samples';
      samples.setAttribute('aria-label', 'Radius samples');
      samples.style.cssText = 'display:flex;gap:16px;padding:24px';
      samples.innerHTML = `
        <div class="app-radius-control" data-shape="control">Control</div>
        <div class="app-radius-surface" data-shape="surface">Surface</div>
        <button class="cds--btn cds--btn--ghost app-radius-full" data-shape="full">Circle</button>
        <div class="app-radius-none" style="border-radius:4px" data-shape="none">Square</div>
        <div class="app-rich-text"><code>Inline code</code><div data-lang="js">Code block</div></div>
        <div class="markdown-editor"><img alt="Markdown image" width="80" height="40" src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='80' height='40'%3E%3Crect width='80' height='40' fill='gray'/%3E%3C/svg%3E"></div>
        <div class="app-endpoint-latency-chart"><div class="recharts-default-tooltip" style="border-radius:4px">Chart tooltip</div></div>
      `;
      document.body.append(samples);
    });
    const samples = page.getByTestId('radius-samples');
    const control = await surfaceRadius(page, '--app-radius-control');
    const surface = await surfaceRadius(page, '--app-radius-surface');
    const full = await surfaceRadius(page, '--app-radius-full');
    expect(control).toBe('8px');
    expect(surface).toBe('8px');
    for (const selector of ['[data-shape="control"]', 'code', '[data-lang]']) {
      await expect(samples.locator(selector)).toHaveCSS(
        'border-radius',
        control,
      );
    }
    await expect(samples.locator('[data-shape="surface"]')).toHaveCSS(
      'border-radius',
      surface,
    );
    await expect(samples.getByRole('img')).toHaveCSS('border-radius', surface);
    const circle = samples.getByRole('button', { name: 'Circle' });
    await circle.focus();
    await expect(circle).toBeFocused();
    await expectCorners(circle, [full, full, full, full]);
    for (const selector of [
      '[data-shape="none"]',
      '.recharts-default-tooltip',
    ]) {
      await expect(samples.locator(selector)).toHaveCSS('border-radius', '0px');
    }
    await samples.screenshot({
      path: testInfo.outputPath('radius-samples.png'),
    });

    await page.addStyleTag({
      content:
        ':root { --app-radius-control: 12px; --app-radius-surface: 16px; }',
    });
    for (const selector of ['[data-shape="control"]', 'code', '[data-lang]']) {
      await expect(samples.locator(selector)).toHaveCSS(
        'border-radius',
        '12px',
      );
    }
    await expect(samples.locator('[data-shape="surface"]')).toHaveCSS(
      'border-radius',
      '16px',
    );
    await expect(samples.getByRole('img')).toHaveCSS('border-radius', '16px');
    await expectCorners(circle, [full, full, full, full]);
    for (const selector of [
      '[data-shape="none"]',
      '.recharts-default-tooltip',
    ]) {
      await expect(samples.locator(selector)).toHaveCSS('border-radius', '0px');
    }
  });

  test(`shared radii round assistant choices and join table actions in ${colorMode} mode`, async ({
    page,
  }, testInfo) => {
    await setColorMode(page, colorMode);
    await gotoJourney(
      page,
      routeJourneys.find(journey => journey.id === 'deployment.assistant'),
    );
    const radius = await surfaceRadius(page, '--app-radius-control');
    const actions = page
      .getByRole('button', { name: 'View detail', exact: true })
      .first()
      .locator('xpath=ancestor::td');
    const buttons = actions.locator('button');
    expect(await buttons.count()).toBeGreaterThan(1);
    await expectCorners(buttons.first(), [radius, '0px', radius, '0px']);
    await expectCorners(buttons.last(), ['0px', radius, '0px', radius]);
    await buttons.first().focus();
    await expect(buttons.first()).toBeFocused();
    await expectCorners(buttons.first(), [radius, '0px', radius, '0px']);
    const pagination = page.locator('.cds--pagination .cds--btn');
    expect(await pagination.count()).toBeGreaterThan(1);
    for (const button of await pagination.all()) {
      await expectCorners(button, ['0px', '0px', '0px', '0px']);
    }

    await page.getByRole('button', { name: 'Create new assistant' }).click();
    const dialog = page.getByRole('dialog').filter({
      has: page.getByRole('heading', { name: 'Create an assistant' }),
    });
    // Wait for Carbon's opening focus before moving focus to an option.
    await expect(
      dialog.getByRole('button', { name: 'Close', exact: true }),
    ).toBeFocused();
    const cards = dialog.locator('.cds--tile');
    await expect(cards).toHaveCount(3);
    const cardRadius = await surfaceRadius(page, '--app-radius-surface');
    for (const card of await cards.all()) {
      await expect(card).toHaveCSS('border-radius', cardRadius);
    }
    await cards.first().focus();
    await expect(cards.first()).toBeFocused();
    await expect(cards.first()).toHaveCSS('border-radius', cardRadius);
    await dialog.screenshot({
      path: testInfo.outputPath('assistant-choice-cards.png'),
    });
    await page.addStyleTag({
      content: `:root { --app-radius-surface: calc(${cardRadius} * 2); }`,
    });
    const changedRadius = await surfaceRadius(page, '--app-radius-surface');
    for (const card of await cards.all()) {
      await expect(card).toHaveCSS('border-radius', changedRadius);
    }
  });

  test(`shared radii keep role footer seams straight in ${colorMode} mode`, async ({
    page,
  }, testInfo) => {
    await setColorMode(page, colorMode);
    await gotoJourney(
      page,
      routeJourneys.find(journey => journey.id === 'organization.roles'),
    );
    await page
      .getByRole('button', { name: 'Create role', exact: true })
      .click();
    const dialog = page.locator('.role-create-tearsheet');
    const buttons = dialog.locator('.c4p--action-set button');
    await expect(buttons).toHaveCount(3);
    await expect(
      dialog.getByRole('button', { name: 'Back', exact: true }),
    ).toBeDisabled();
    for (const button of await buttons.all()) {
      await expectCorners(button, ['0px', '0px', '0px', '0px']);
    }
    await dialog.getByLabel('Role name', { exact: true }).fill('Radius review');
    await dialog.getByLabel('Role key', { exact: true }).fill('radius_review');
    await dialog.getByRole('button', { name: 'Next', exact: true }).click();
    const back = dialog.getByRole('button', { name: 'Back', exact: true });
    await expect(back).toBeEnabled();
    await back.focus();
    await expect(back).toBeFocused();
    await expectCorners(back, ['0px', '0px', '0px', '0px']);
    await dialog.locator('.c4p--action-set').screenshot({
      path: testInfo.outputPath('role-footer.png'),
    });
  });

  test(`shared radii join template category tabs in ${colorMode} mode`, async ({
    page,
  }, testInfo) => {
    await setColorMode(page, colorMode);
    await gotoJourney(
      page,
      routeJourneys.find(
        journey => journey.path === '/deployment/assistant/create-assistant',
      ),
    );
    await page
      .getByRole('button', { name: /Quick start.*Usecase Template/ })
      .click();
    const dialog = page.getByRole('dialog').filter({
      has: page.getByRole('heading', { name: 'Select a usecase template' }),
    });
    const tabs = dialog.locator('.cds--content-switcher-btn');
    expect(await tabs.count()).toBeGreaterThan(2);
    const radius = await surfaceRadius(page, '--app-radius-control');
    await expectCorners(tabs.first(), [radius, '0px', radius, '0px']);
    await expectCorners(tabs.last(), ['0px', radius, '0px', radius]);
    await tabs.nth(1).focus();
    await expect(tabs.nth(1)).toBeFocused();
    expect(
      await tabs
        .nth(1)
        .evaluate(
          element => getComputedStyle(element, '::before').borderRadius,
        ),
    ).toBe('0px');
    await tabs.last().focus();
    await tabs.last().hover();
    expect(
      await tabs
        .last()
        .evaluate(
          element => getComputedStyle(element, '::after').borderEndEndRadius,
        ),
    ).toBe(radius);
    await tabs.nth(1).click();
    await expectCorners(tabs.nth(1), ['0px', '0px', '0px', '0px']);
    await expect(tabs.nth(1)).toHaveAttribute('aria-selected', 'true');
    const cards = dialog.locator('.cds--tile');
    expect(await cards.count()).toBeGreaterThan(0);
    await expect(cards.first()).toHaveCSS(
      'border-radius',
      await surfaceRadius(page, '--app-radius-surface'),
    );
    await dialog.screenshot({
      path: testInfo.outputPath('assistant-templates.png'),
    });
  });
}
