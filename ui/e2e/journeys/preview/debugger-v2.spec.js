const {
  COLOR_MODES,
  SCREENSHOT_VIEWPORTS,
  authenticatePage,
  expect,
  setColorMode,
  test,
} = require('../../fixtures');
const {
  ASSISTANT_ID,
  mockDebuggerAssistant,
} = require('../../mocks/clients/assistant');

const openChatConfiguration = async page => {
  const configurationButton = page.getByRole('button', {
    name: 'Configuration',
    exact: true,
  });
  if ((await configurationButton.getAttribute('aria-expanded')) !== 'true') {
    await configurationButton.click();
  }
};

for (const legacyRoute of [
  {
    path: `/preview/chat/${ASSISTANT_ID}`,
    destination: `/deployment/assistant/${ASSISTANT_ID}/playground/chat`,
    heading: 'Chat',
  },
  {
    path: `/preview/v2/chat/${ASSISTANT_ID}`,
    destination: `/deployment/assistant/${ASSISTANT_ID}/playground/chat`,
    heading: 'Chat',
  },
  {
    path: `/preview/call/${ASSISTANT_ID}`,
    destination: `/deployment/assistant/${ASSISTANT_ID}/playground/phone`,
    heading: 'Debug Phone Call',
  },
]) {
  test(`legacy debugger route ${legacyRoute.path} redirects to the assistant playground`, async ({
    page,
  }) => {
    await authenticatePage(page);
    await mockDebuggerAssistant(page);

    await page.goto(legacyRoute.path);

    await expect(page).toHaveURL(legacyRoute.destination);
    await expect(
      page.getByRole('heading', { name: legacyRoute.heading }),
    ).toBeVisible();
  });
}

test('chat configuration remains an overlay below 1056px', async ({ page }) => {
  await page.setViewportSize({ width: 1040, height: 900 });
  await authenticatePage(page);
  await mockDebuggerAssistant(page);

  await page.goto(`/deployment/assistant/${ASSISTANT_ID}/playground/chat`);
  await expect(
    page.getByRole('button', { name: 'Configuration' }),
  ).toHaveAttribute('aria-expanded', 'false');
  await openChatConfiguration(page);

  await expect(
    page.getByRole('dialog', { name: 'Session Configuration' }),
  ).toBeVisible();
  const backdrop = page.getByRole('button', { name: 'Close details panel' });
  await expect(backdrop).toBeVisible();
  await expect(
    page.getByRole('region', { name: 'Conversation' }),
  ).toHaveAttribute('inert', '');

  await backdrop.click({ position: { x: 8, y: 8 } });
  await expect(
    page.getByRole('dialog', { name: 'Session Configuration' }),
  ).toHaveCount(0);
  await expect(
    page.getByRole('region', { name: 'Conversation' }),
  ).not.toHaveAttribute('inert', '');
});

test('Carbon expanded composer contains chat actions at 320px', async ({
  page,
}) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await authenticatePage(page);
  await mockDebuggerAssistant(page);
  await page.goto(`/deployment/assistant/${ASSISTANT_ID}/playground/chat`);

  const editor = page.getByRole('textbox', { name: 'Write your prompt' });
  const inputContainer = page.locator('.cds-aichat--input-container').first();
  const conversation = page.getByRole('region', {
    name: 'Conversation',
    exact: true,
  });
  const idleControls = page.getByRole('group', { name: 'Chat input controls' });
  await expect(editor).toBeVisible();
  await expect(idleControls).toBeVisible();

  await expect(inputContainer).toHaveClass(
    /cds-aichat--input-container--expanded/,
  );

  const assertContainedActionRow = async actions => {
    const [
      actionBounds,
      containerBounds,
      conversationBounds,
      containerMetrics,
      actionMetrics,
    ] = await Promise.all([
      actions.boundingBox(),
      inputContainer.boundingBox(),
      conversation.boundingBox(),
      inputContainer.evaluate(element => ({
        clientWidth: element.clientWidth,
        scrollWidth: element.scrollWidth,
      })),
      actions.evaluate(element => ({
        borderTopWidth: getComputedStyle(element).borderTopWidth,
        clientWidth: element.clientWidth,
        scrollWidth: element.scrollWidth,
      })),
    ]);

    expect(actionBounds).not.toBeNull();
    expect(containerBounds).not.toBeNull();
    expect(conversationBounds).not.toBeNull();
    expect(actionBounds.x).toBeGreaterThanOrEqual(containerBounds.x);
    expect(actionBounds.x + actionBounds.width).toBeLessThanOrEqual(
      containerBounds.x + containerBounds.width + 2,
    );
    expect(actionBounds.y).toBeGreaterThanOrEqual(containerBounds.y);
    expect(actionBounds.y + actionBounds.height).toBeLessThanOrEqual(
      containerBounds.y + containerBounds.height + 2,
    );
    expect(containerMetrics.scrollWidth).toBeLessThanOrEqual(
      containerMetrics.clientWidth,
    );
    expect(actionMetrics.scrollWidth).toBeLessThanOrEqual(
      actionMetrics.clientWidth,
    );
    expect(actionBounds.y + actionBounds.height).toBeLessThanOrEqual(
      conversationBounds.y + conversationBounds.height,
    );
  };

  await assertContainedActionRow(idleControls);

  const composerStyle = await inputContainer.evaluate(element => ({
    borderRadius: getComputedStyle(element).borderRadius,
    borderTopWidth: getComputedStyle(element).borderTopWidth,
  }));
  expect(composerStyle.borderRadius).toBe('0px');
  expect(composerStyle.borderTopWidth).toBe('1px');
});

for (const colorMode of COLOR_MODES) {
  test(`voice control retains Carbon motion and hover contrast in ${colorMode} mode`, async ({
    page,
  }) => {
    await page.emulateMedia({ reducedMotion: 'no-preference' });
    await setColorMode(page, colorMode);
    await authenticatePage(page);
    await mockDebuggerAssistant(page);

    await page.goto(`/deployment/assistant/${ASSISTANT_ID}/playground/chat`);
    const voiceButton = page.getByRole('button', {
      name: 'Start voice conversation',
    });
    await voiceButton.hover();
    expect(
      await voiceButton.evaluate(element => {
        return getComputedStyle(element).transitionDuration;
      }),
    ).not.toBe('0s');

    const contrast = await voiceButton.evaluate(element => {
      const parseColor = color => {
        const channels = color.match(/[\d.]+/g).map(Number);
        return [...channels.slice(0, 3), channels[3] ?? 1];
      };
      const composite = (foreground, background) => {
        const alpha = foreground[3] + background[3] * (1 - foreground[3]);
        return [
          ...foreground
            .slice(0, 3)
            .map(
              (channel, index) =>
                (channel * foreground[3] +
                  background[index] * background[3] * (1 - foreground[3])) /
                alpha,
            ),
          alpha,
        ];
      };
      const relativeLuminance = color => {
        const channels = color
          .slice(0, 3)
          .map(channel => channel / 255)
          .map(channel =>
            channel <= 0.04045
              ? channel / 12.92
              : ((channel + 0.055) / 1.055) ** 2.4,
          );
        return (
          channels[0] * 0.2126 + channels[1] * 0.7152 + channels[2] * 0.0722
        );
      };
      const styles = getComputedStyle(element);
      const foregroundColor = parseColor(styles.color);
      let backgroundColor = parseColor(styles.backgroundColor);
      let backgroundElement = element.parentElement;
      while (backgroundColor[3] < 1 && backgroundElement) {
        backgroundColor = composite(
          backgroundColor,
          parseColor(getComputedStyle(backgroundElement).backgroundColor),
        );
        const parentElement = backgroundElement.parentElement;
        const root = backgroundElement.getRootNode();
        backgroundElement =
          parentElement ?? (root instanceof ShadowRoot ? root.host : null);
      }
      const foreground = relativeLuminance(foregroundColor);
      const background = relativeLuminance(backgroundColor);
      return {
        backgroundColor,
        color: styles.color,
        ratio:
          (Math.max(foreground, background) + 0.05) /
          (Math.min(foreground, background) + 0.05),
      };
    });

    expect(contrast.ratio, JSON.stringify(contrast)).toBeGreaterThanOrEqual(3);
  });
}

for (const viewport of SCREENSHOT_VIEWPORTS) {
  for (const colorMode of COLOR_MODES) {
    test(`debugger v2 success screenshot at ${viewport.name} in ${colorMode} mode`, async ({
      page,
    }) => {
      await page.setViewportSize(viewport);
      await setColorMode(page, colorMode);
      await authenticatePage(page);
      await mockDebuggerAssistant(page);

      await page.goto(`/deployment/assistant/${ASSISTANT_ID}/playground/chat`);
      await expect(
        page.getByRole('heading', {
          name: 'Chat',
          exact: true,
        }),
      ).toBeVisible();
      await expect(
        page.getByText('Hello! How can I help you today?', { exact: true }),
      ).toBeVisible();
      await expect(
        page.getByRole('button', { name: 'Start voice conversation' }),
      ).toBeEnabled();
      await expect(
        page.getByRole('button', { name: 'Back to assistant' }),
      ).toHaveCount(0);

      const getDecoration = locator =>
        locator.evaluate(element => {
          const styles = getComputedStyle(element);
          return {
            borderBottomWidth: styles.borderBottomWidth,
            boxShadow: styles.boxShadow,
          };
        });
      const [globalHeader, debuggerToolbar] = await Promise.all([
        getDecoration(
          page.locator('header').filter({
            has: page.getByRole('navigation', { name: 'Breadcrumb' }),
          }),
        ),
        getDecoration(
          page.getByRole('toolbar', { name: 'Conversation toolbar' }),
        ),
      ]);
      expect(globalHeader).toEqual({
        borderBottomWidth: '1px',
        boxShadow: 'none',
      });
      expect(debuggerToolbar).toEqual(globalHeader);
      await expect(
        page.locator('cds-aichat-shell .header.has-content'),
      ).toHaveCount(0);

      if (viewport.width >= 1280) {
        const assistantNavBounds = await page
          .getByRole('navigation', { name: 'Assistant actions' })
          .boundingBox();
        const conversationBounds = await page
          .getByRole('region', { name: 'Conversation' })
          .boundingBox();
        expect(assistantNavBounds).not.toBeNull();
        expect(conversationBounds).not.toBeNull();
        expect(conversationBounds.x).toBeGreaterThanOrEqual(
          assistantNavBounds.x + assistantNavBounds.width - 1,
        );
      }

      await expect(
        page.getByRole('button', { name: 'Configuration', exact: true }),
      ).toHaveAttribute(
        'aria-expanded',
        viewport.width >= 1056 ? 'true' : 'false',
      );
      await openChatConfiguration(page);
      const languageModel = page.getByRole('button', {
        name: /Language model, openai, gpt-4\.1-mini/i,
      });
      await expect(page.getByText('rapida.credential_id')).toHaveCount(0);
      await expect(page.getByText('credential-secret-123')).toHaveCount(0);
      await expect(
        page.getByRole('button', { name: 'Copy Model' }).first(),
      ).toBeVisible();
      if ((await languageModel.getAttribute('aria-expanded')) === 'true') {
        await languageModel.click();
      }
      await page
        .getByRole('button', { name: 'Arguments, 3 variables' })
        .click();

      const customerName = page.getByRole('textbox', {
        name: '{{customer_name}}',
      });
      const deliveryInstructions = page.getByRole('textbox', {
        name: '{{delivery_instructions}}',
      });
      const orderContext = page.getByRole('textbox', {
        name: '{{order_context}}',
      });
      await expect(customerName).toHaveValue('Prashant');
      await expect(deliveryInstructions).toHaveValue(
        'Leave the package with reception if no one answers.',
      );
      await expect(orderContext).toHaveValue('{ "priority": "express" }');
      expect(
        await deliveryInstructions.evaluate(element => {
          const label = document.querySelector(`label[for="${element.id}"]`);
          if (!label) return true;
          return (
            label.getBoundingClientRect().bottom >
            element.getBoundingClientRect().top
          );
        }),
      ).toBe(false);
      await orderContext.scrollIntoViewIfNeeded();
      await page.evaluate(() => document.fonts.ready);

      await expect(page).toHaveScreenshot(
        ['assistant', 'chat', 'success', `${viewport.name}-${colorMode}.png`],
        { fullPage: true, maxDiffPixelRatio: 0.01 },
      );
    });
  }
}

const configurationViewport = SCREENSHOT_VIEWPORTS.find(
  viewport => viewport.name === 'xl',
);

for (const colorMode of COLOR_MODES) {
  test(`phone debugger configuration in ${colorMode} mode`, async ({
    page,
  }) => {
    await page.setViewportSize(configurationViewport);
    await setColorMode(page, colorMode);
    await authenticatePage(page);
    await mockDebuggerAssistant(page);

    await page.goto(`/deployment/assistant/${ASSISTANT_ID}/playground/phone`);
    await page.getByRole('button', { name: 'Configuration' }).click();
    await expect(
      page.getByRole('complementary', { name: 'Session configuration' }),
    ).toBeVisible();
    await expect(page.getByText('Twilio')).toBeVisible();
    await expect(
      page.getByRole('heading', { name: 'Arguments' }),
    ).toBeVisible();
    await page.evaluate(() => document.fonts.ready);

    await expect(page).toHaveScreenshot(
      ['assistant', 'phone', 'configuration', `${colorMode}.png`],
      { fullPage: true, maxDiffPixelRatio: 0.01 },
    );
  });
}

for (const colorMode of COLOR_MODES) {
  test(`debugger v2 copyable configuration in ${colorMode} mode`, async ({
    page,
  }) => {
    await page.setViewportSize(configurationViewport);
    await setColorMode(page, colorMode);
    await authenticatePage(page);
    await mockDebuggerAssistant(page);

    await page.goto(`/deployment/assistant/${ASSISTANT_ID}/playground/chat`);
    await openChatConfiguration(page);
    await page
      .getByRole('button', { name: /Speech to text, Deepgram, nova-3/ })
      .click();
    await page
      .getByRole('button', { name: /Text to speech, Cartesia, sonic-2/ })
      .click();

    await expect(page.getByText('rapida.credential_id')).toHaveCount(0);
    await expect(page.getByText('credential-secret-123')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Copy Model' })).toHaveCount(
      3,
    );
    await expect(
      page.getByRole('button', { name: 'Copy Voice' }),
    ).toBeVisible();
    await expect(
      page.getByRole('button', { name: 'Copy Provider' }),
    ).toHaveCount(0);
    await page.evaluate(() => document.fonts.ready);

    await expect(page).toHaveScreenshot(
      ['assistant', 'chat', 'configuration', `${colorMode}.png`],
      { fullPage: true, maxDiffPixelRatio: 0.01 },
    );
  });
}

for (const viewport of SCREENSHOT_VIEWPORTS) {
  for (const colorMode of COLOR_MODES) {
    test(`debugger v2 voice unavailable screenshot at ${viewport.name} in ${colorMode} mode`, async ({
      page,
    }) => {
      await page.setViewportSize(viewport);
      await setColorMode(page, colorMode);
      await authenticatePage(page);
      await mockDebuggerAssistant(page, { withSpeechToText: false });

      await page.goto(`/deployment/assistant/${ASSISTANT_ID}/playground/chat`);
      await expect(
        page.getByText('Hello! How can I help you today?', { exact: true }),
      ).toBeVisible();
      const unavailableVoice = page.getByRole('button', {
        name: 'Voice is not configured',
      });
      await unavailableVoice.click();
      await expect(unavailableVoice).toHaveAttribute('aria-expanded', 'true');
      await expect(
        page.getByText(
          'Configure speech to text to start a voice conversation.',
          { exact: true },
        ),
      ).toBeVisible();
      await expect(
        page.getByRole('button', { name: 'Configure voice' }),
      ).toBeVisible();
      await page.evaluate(() => document.fonts.ready);

      await expect(page).toHaveScreenshot(
        [
          'assistant',
          'chat',
          'voice-unavailable',
          `${viewport.name}-${colorMode}.png`,
        ],
        { fullPage: true, maxDiffPixelRatio: 0.01 },
      );
    });
  }
}

for (const viewport of SCREENSHOT_VIEWPORTS) {
  for (const colorMode of COLOR_MODES) {
    test(`phone debugger success screenshot at ${viewport.name} in ${colorMode} mode`, async ({
      page,
    }) => {
      await page.setViewportSize(viewport);
      await setColorMode(page, colorMode);
      await authenticatePage(page);
      await mockDebuggerAssistant(page);

      await page.goto(`/deployment/assistant/${ASSISTANT_ID}/playground/phone`);
      await expect(
        page.getByRole('heading', { name: 'Debug Phone Call' }),
      ).toBeVisible();
      const startCallButton = page.getByRole('button', { name: 'Start Call' });
      await expect(startCallButton).toBeEnabled();
      const startCallBox = await startCallButton.boundingBox();
      expect(startCallBox).not.toBeNull();
      expect(
        Math.abs(startCallBox.y + startCallBox.height - viewport.height),
      ).toBeLessThanOrEqual(1);
      await expect(
        page.getByRole('link', { name: 'Chat', exact: true }),
      ).toBeVisible();
      await page.evaluate(() => document.fonts.ready);

      await expect(page).toHaveScreenshot(
        ['assistant', 'phone', 'success', `${viewport.name}-${colorMode}.png`],
        { fullPage: true, maxDiffPixelRatio: 0.01 },
      );
    });
  }
}
