const {
  COLOR_MODES,
  expect,
  gotoJourney,
  setColorMode,
  test,
} = require('../../fixtures');
const { routeJourneys } = require('../../route-manifest');

for (const mode of COLOR_MODES) {
  for (const id of [
    'auth.signin',
    'auth.signup',
    'auth.forgotPassword',
    'auth.changePassword',
    'onboarding.organization',
    'onboarding.project',
  ]) {
    test(`${id} has consistent card and input group corners in ${mode}`, async ({
      page,
    }) => {
      await setColorMode(page, mode);
      await gotoJourney(
        page,
        routeJourneys.find(journey => journey.id === id),
      );

      const surface = id.startsWith('auth.')
        ? page.getByRole('region', { name: 'Account access' }).locator('> div')
        : page.getByRole('region', { name: 'Workspace setup' });
      await expect(surface).toHaveCSS('border-radius', '8px');

      const inputs = surface.locator('input, select, textarea');
      const count = await inputs.count();
      expect(count).toBeGreaterThan(0);
      for (let index = 0; index < count; index += 1) {
        const input = inputs.nth(index);
        const top = index === 0 ? '8px' : '0px';
        const bottom = index === count - 1 ? '8px' : '0px';
        await input.focus();
        await expect(input).toBeFocused();
        for (const corner of ['top-left', 'top-right']) {
          await expect(input).toHaveCSS(`border-${corner}-radius`, top);
        }
        for (const corner of ['bottom-left', 'bottom-right']) {
          await expect(input).toHaveCSS(`border-${corner}-radius`, bottom);
        }
        const field = input.locator(
          'xpath=ancestor::*[contains(@class,"cds--form-item")][1]',
        );
        await expect(field).toHaveCSS('border-top-left-radius', top);
        await expect(field).toHaveCSS('border-bottom-right-radius', bottom);
        if (index > 0) {
          const previous = inputs
            .nth(index - 1)
            .locator('xpath=ancestor::*[contains(@class,"cds--form-item")][1]');
          const previousBounds = await previous.boundingBox();
          const bounds = await field.boundingBox();
          expect(bounds.y).toBeCloseTo(
            previousBounds.y + previousBounds.height,
          );
        }
      }
    });
  }

  test(`validation and password visibility preserve joined corners in ${mode}`, async ({
    page,
  }) => {
    await setColorMode(page, mode);
    await gotoJourney(
      page,
      routeJourneys.find(journey => journey.id === 'auth.signin'),
    );
    await page.getByRole('button', { name: 'Log in', exact: true }).click();

    const email = page.getByLabel('Email address');
    const password = page.locator('#signin-password');
    for (const input of [email, password]) {
      await expect(input).toHaveAttribute('data-invalid', 'true');
      const outline = input.locator('..');
      await expect(outline).toHaveCSS('outline-style', 'solid');
      await expect(outline).toHaveCSS('outline-width', '2px');
      await input.focus();
      await expect(input).toBeFocused();
      await expect(outline).toHaveCSS('outline-width', '2px');
    }
    await expect(email.locator('..')).toHaveCSS(
      'border-radius',
      '8px 8px 0px 0px',
    );
    await expect(password.locator('..')).toHaveCSS(
      'border-radius',
      '0px 0px 8px 8px',
    );
    await page.getByRole('button', { name: 'Show password' }).click();
    await expect(password).toHaveAttribute('type', 'text');
    await expect(password).toHaveCSS('border-radius', '0px 0px 8px 8px');
  });
}
