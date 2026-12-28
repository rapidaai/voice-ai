const { Timestamp } = require('google-protobuf/google/protobuf/timestamp_pb');
const {
  authenticatePage,
  checkA11y,
  expect,
  setColorMode,
  test,
} = require('../../fixtures');
const { fulfillGrpcWeb } = require('../../mocks/grpc-web');
const {
  AssignedRole,
  GetAllUserResponse,
  Paginated,
  User,
} = require('@rapidaai/react');

const USER_LIST_PATH = '**/web_api.AuthenticationService/GetAllUser';
const usersPath = '/organization/users';
const viewport = { width: 1024, height: 900 };
const journey = { id: 'organization.users' };

function timestamp(value) {
  const result = new Timestamp();
  result.fromDate(new Date(value));
  return result;
}

function buildUserListResponse(itemCount = 1) {
  const users = Array.from({ length: itemCount }, (_, index) => {
    const user = new User();
    user.setId(String(101 + index));
    user.setName(index === 0 ? 'Ada Lovelace' : `User ${index + 1}`);
    user.setEmail(`user-${index + 1}@example.test`);
    const assignedRole = new AssignedRole();
    assignedRole.setRoledefinitionid('103');
    assignedRole.setKey('organization_member');
    assignedRole.setName('Organization Member');
    user.setOrganizationrolesList([assignedRole]);
    user.setStatus('ACTIVE');
    user.setCreateddate(timestamp('2026-10-17T08:28:00Z'));
    return user;
  });

  const paginated = new Paginated();
  paginated.setCurrentpage(1);
  paginated.setTotalitem(itemCount);

  const response = new GetAllUserResponse();
  response.setCode(200);
  response.setSuccess(true);
  response.setDataList(users);
  response.setPaginated(paginated);
  return Buffer.from(response.serializeBinary());
}

test('organization users keep pagination visible while long results scroll', async ({
  page,
}) => {
  await page.setViewportSize(viewport);
  await authenticatePage(page);
  await page.route(USER_LIST_PATH, route =>
    fulfillGrpcWeb(route, buildUserListResponse(25)),
  );

  await page.goto(usersPath);

  await expect(page.getByText('User 25', { exact: true })).toBeVisible();
  const pageScroll = page.locator('[data-page-scroll]');
  const pagination = page.getByRole('navigation', { name: 'User Pagination' });
  await expect(pagination).toHaveCSS('position', 'sticky');
  const initialPaginationBox = await pagination.boundingBox();
  expect(initialPaginationBox.y + initialPaginationBox.height).toBeCloseTo(
    viewport.height,
    0,
  );
  await pageScroll.evaluate(element => {
    element.scrollTop = element.scrollHeight;
  });
  const scrollPosition = await pageScroll.evaluate(element => ({
    clientHeight: element.clientHeight,
    scrollHeight: element.scrollHeight,
    scrollTop: element.scrollTop,
  }));
  expect(scrollPosition.scrollHeight).toBeGreaterThan(
    scrollPosition.clientHeight,
  );
  expect(scrollPosition.scrollTop).toBeGreaterThan(0);

  const pageScrollBox = await pageScroll.boundingBox();
  const toolbarBox = await page.locator('.cds--table-toolbar').boundingBox();
  expect(toolbarBox.y + toolbarBox.height).toBeLessThan(pageScrollBox.y);
  const tableRegion = page.getByRole('region', { name: 'Users Table' });
  expect(
    await tableRegion.evaluate(
      element => element.scrollHeight - element.clientHeight,
    ),
  ).toBeLessThanOrEqual(1);
  const paginationBox = await page
    .getByRole('navigation', { name: 'User Pagination' })
    .boundingBox();
  // Scroll offsets use whole pixels; layout bounds can contain half pixels.
  expect(
    Math.abs(
      paginationBox.y +
        paginationBox.height -
        (pageScrollBox.y + pageScrollBox.height),
    ),
  ).toBeLessThanOrEqual(1);
});

test('organization users show assigned roles and multi-role management', async ({
  page,
}) => {
  await authenticatePage(page);
  await page.route(USER_LIST_PATH, route =>
    fulfillGrpcWeb(route, buildUserListResponse()),
  );

  await page.goto(usersPath);

  await expect(
    page.getByText('Organization Member', { exact: true }),
  ).toBeVisible();
  await expect(page.getByRole('radio')).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Edit User' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Make admin' })).toHaveCount(0);
});

test('organization users do not send project context when no project is selected', async ({
  page,
}) => {
  await authenticatePage(page, { project: false });
  let requestHeaders;
  await page.route(USER_LIST_PATH, async route => {
    requestHeaders = await route.request().allHeaders();
    return fulfillGrpcWeb(route, buildUserListResponse());
  });

  await page.goto(usersPath);

  await expect(page.getByText('Ada Lovelace', { exact: true })).toBeVisible();
  expect(requestHeaders['x-organization-id']).toBe('202');
  expect(requestHeaders).not.toHaveProperty('x-project-id');
});

for (const colorMode of ['light', 'dark']) {
  test(`organization users loading in ${colorMode} mode`, async ({ page }) => {
    await page.setViewportSize(viewport);
    await setColorMode(page, colorMode);
    await authenticatePage(page);
    await page.route(USER_LIST_PATH, () => {});

    await page.goto(usersPath);

    await expect(
      page.getByRole('heading', { level: 1, name: 'Users' }),
    ).toBeVisible();
    await expect(
      page.locator('.cds--data-table-container.cds--skeleton'),
    ).toBeVisible();

    await expect(page).toHaveScreenshot(
      ['organization', 'users', 'loading', `lg-${colorMode}.png`],
      { fullPage: true, maxDiffPixelRatio: 0.01 },
    );
  });

  test(`organization users table and row actions in ${colorMode} mode`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await setColorMode(page, colorMode);
    await authenticatePage(page);
    await page.route(USER_LIST_PATH, route =>
      fulfillGrpcWeb(route, buildUserListResponse()),
    );

    await page.goto(usersPath);

    await expect(page.getByText('Ada Lovelace', { exact: true })).toBeVisible();
    await expect(
      page.getByPlaceholder('Search for name, email, role, status'),
    ).toBeVisible();
    const pagination = page.getByRole('navigation', {
      name: 'User Pagination',
    });
    await expect(pagination).toHaveCSS('position', 'sticky');
    const paginationBox = await page
      .getByRole('navigation', { name: 'User Pagination' })
      .boundingBox();
    expect(paginationBox).not.toBeNull();
    expect(
      Math.abs(viewport.height - (paginationBox.y + paginationBox.height)),
    ).toBeLessThanOrEqual(1);
    const headerBox = await page
      .locator('[data-page-header-content]')
      .boundingBox();
    const dividerBox = await page.getByRole('separator').boundingBox();
    const toolbarBox = await page.locator('.cds--table-toolbar').boundingBox();
    expect(headerBox.width).toBeLessThanOrEqual(1200);
    expect(toolbarBox.x).toBeCloseTo(headerBox.x + 32, 0);
    expect(toolbarBox.width).toBeCloseTo(headerBox.width - 64, 0);
    expect(dividerBox.x).toBeCloseTo(toolbarBox.x, 0);
    expect(dividerBox.width).toBeCloseTo(toolbarBox.width, 0);
    expect(paginationBox.x).toBeCloseTo(toolbarBox.x, 0);
    expect(paginationBox.width).toBeCloseTo(toolbarBox.width, 0);
    await checkA11y(page, journey);

    await expect(page).toHaveScreenshot(
      ['organization', 'users', 'success', `lg-${colorMode}.png`],
      { fullPage: true, maxDiffPixelRatio: 0.01 },
    );

    await expect(page.getByRole('radio')).toHaveCount(0);
    await expect(
      page.getByRole('button', {
        name: 'Edit User',
      }),
    ).toBeVisible();
    const actions = page.getByRole('button', {
      name: 'Actions',
    });
    await actions.click();
    await expect(
      page.getByRole('menuitem', { name: 'Invite to project' }),
    ).toBeVisible();
    await expect(page.getByRole('menuitem', { name: 'Remove' })).toBeVisible();

    await expect(page).toHaveScreenshot(
      ['organization', 'users', 'row-actions', `lg-${colorMode}.png`],
      { fullPage: true, maxDiffPixelRatio: 0.01 },
    );
  });
}

test('user row actions stay visible while the table scrolls horizontally', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await authenticatePage(page);
  await page.route(USER_LIST_PATH, route =>
    fulfillGrpcWeb(route, buildUserListResponse()),
  );
  await page.goto(usersPath);

  const actions = page.getByRole('button', {
    name: 'Actions',
  });
  await expect(actions).toBeVisible();
  const initialBox = await actions.boundingBox();
  const scroller = page
    .getByRole('region', { name: 'Users Table' })
    .locator('.cds--data-table-content');
  await page.getByRole('table', { name: 'Users', exact: true }).focus();
  await page.keyboard.press('ArrowRight');
  await expect
    .poll(() => scroller.evaluate(element => element.scrollLeft))
    .toBeGreaterThan(0);
  await scroller.evaluate(element => {
    element.scrollLeft = element.scrollWidth;
  });
  const scrolledBox = await actions.boundingBox();
  expect(scrolledBox.x).toBeCloseTo(initialBox.x, 0);
  expect(scrolledBox.x + scrolledBox.width).toBeLessThanOrEqual(390);
  await expect(page.getByRole('button', { name: 'Edit User' })).toBeVisible();
  await actions.click();
  await page.getByRole('menuitem', { name: 'Remove' }).click();
  await expect(page.getByRole('dialog')).toContainText('user-1@example.test');
  await expect(
    page.getByRole('button', { name: 'Remove user', exact: true }),
  ).toBeDisabled();
  await page.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(actions).toBeFocused();
});
