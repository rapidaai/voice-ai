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
  GetAllProjectResponse,
  Paginated,
  Project,
  User,
} = require('@rapidaai/react');

const PROJECT_LIST_PATH = '**/web_api.ProjectService/GetAllProject';
const projectsPath = '/organization/projects';
const viewport = { width: 1024, height: 900 };
const journey = { id: 'organization.projects' };

function timestamp(value) {
  const result = new Timestamp();
  result.fromDate(new Date(value));
  return result;
}

function buildProjectListResponse(itemCount = 1) {
  const member = new User();
  member.setId('101');
  member.setName('E2E User');
  member.setEmail('e2e@example.test');

  const projects = Array.from({ length: itemCount }, (_, index) => {
    const project = new Project();
    project.setId(String(302 + index));
    project.setName(index === 0 ? 'Customer support' : `Project ${index + 1}`);
    project.setDescription('Customer support automation workspace.');
    project.setMembersList([member]);
    project.setStatus('ACTIVE');
    project.setCreateddate(timestamp('2026-10-17T08:28:00Z'));
    return project;
  });

  const paginated = new Paginated();
  paginated.setCurrentpage(1);
  paginated.setTotalitem(itemCount);

  const response = new GetAllProjectResponse();
  response.setCode(200);
  response.setSuccess(true);
  response.setDataList(projects);
  response.setPaginated(paginated);
  return Buffer.from(response.serializeBinary());
}

test('organization projects keep pagination visible while long results scroll', async ({
  page,
}) => {
  await page.setViewportSize(viewport);
  await authenticatePage(page);
  await page.route(PROJECT_LIST_PATH, route =>
    fulfillGrpcWeb(route, buildProjectListResponse(25)),
  );

  await page.goto(projectsPath);

  await expect(page.getByText('Project 25', { exact: true })).toBeVisible();
  const pageScroll = page.locator('[data-page-scroll]');
  const pagination = page.getByRole('navigation', {
    name: 'Project Pagination',
  });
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
  const tableRegion = page.getByRole('region', { name: 'Projects Table' });
  expect(
    await tableRegion.evaluate(
      element => element.scrollHeight - element.clientHeight,
    ),
  ).toBeLessThanOrEqual(1);
  const paginationBox = await page
    .getByRole('navigation', { name: 'Project Pagination' })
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

for (const colorMode of ['light', 'dark']) {
  test(`organization projects loading in ${colorMode} mode`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await setColorMode(page, colorMode);
    await authenticatePage(page);
    await page.route(PROJECT_LIST_PATH, () => {});

    await page.goto(projectsPath);

    await expect(
      page.getByRole('heading', { level: 1, name: 'Projects' }),
    ).toBeVisible();
    await expect(
      page.locator('.cds--data-table-container.cds--skeleton'),
    ).toBeVisible();

    await expect(page).toHaveScreenshot(
      ['organization', 'projects', 'loading', `lg-${colorMode}.png`],
      { fullPage: true, maxDiffPixelRatio: 0.01 },
    );
  });

  test(`organization projects table and row actions in ${colorMode} mode`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await setColorMode(page, colorMode);
    await authenticatePage(page);
    await page.route(PROJECT_LIST_PATH, route =>
      fulfillGrpcWeb(route, buildProjectListResponse()),
    );

    await page.goto(projectsPath);

    await expect(
      page.getByText('Customer support', { exact: true }),
    ).toBeVisible();
    await expect(
      page.getByPlaceholder('Search for name, role, collaborator, status'),
    ).toBeVisible();
    const pagination = page.getByRole('navigation', {
      name: 'Project Pagination',
    });
    await expect(pagination).toHaveCSS('position', 'sticky');
    const paginationBox = await page
      .getByRole('navigation', { name: 'Project Pagination' })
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
      ['organization', 'projects', 'success', `lg-${colorMode}.png`],
      { fullPage: true, maxDiffPixelRatio: 0.01 },
    );

    await expect(page.getByRole('radio')).toHaveCount(0);
    const edit = page.getByRole('button', { name: 'Edit Project' });
    const actions = page.getByRole('button', {
      name: 'Actions',
    });
    await expect(edit).toBeVisible();
    await expect(actions).toBeVisible();
    await actions.focus();
    await actions.press('Enter');
    await expect(page.getByRole('menuitem', { name: 'Delete' })).toBeVisible();

    await expect(page).toHaveScreenshot(
      ['organization', 'projects', 'row-actions', `lg-${colorMode}.png`],
      { fullPage: true, maxDiffPixelRatio: 0.01 },
    );
    await page.keyboard.press('Escape');
    await expect(actions).toBeFocused();
    await edit.click();
    await expect(page.getByRole('dialog')).toBeVisible();
  });
}

test('project actions stay visible while a narrow table scrolls horizontally', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await authenticatePage(page);
  await page.route(PROJECT_LIST_PATH, route =>
    fulfillGrpcWeb(route, buildProjectListResponse()),
  );
  await page.goto(projectsPath);

  const actions = page.getByRole('button', {
    name: 'Actions',
  });
  const edit = page.getByRole('button', { name: 'Edit Project' });
  await expect(actions).toBeVisible();
  const initialBox = await actions.boundingBox();
  const scroller = page.locator('.cds--data-table-content');
  await page.getByRole('table', { name: 'Projects', exact: true }).focus();
  await page.keyboard.press('ArrowRight');
  await expect
    .poll(() => scroller.evaluate(element => element.scrollLeft))
    .toBeGreaterThan(0);
  await scroller.evaluate(element => {
    element.scrollLeft = element.scrollWidth;
  });
  expect(
    await scroller.evaluate(element => element.scrollLeft),
  ).toBeGreaterThan(0);
  const scrolledBox = await actions.boundingBox();
  expect(scrolledBox.x).toBeCloseTo(initialBox.x, 0);
  expect(scrolledBox.x + scrolledBox.width).toBeLessThanOrEqual(390);
  await expect(edit).toBeVisible();
  await actions.click();
  await expect(page.getByRole('menuitem', { name: 'Delete' })).toBeVisible();
  await page.getByRole('menuitem', { name: 'Delete' }).click();
  await expect(page.getByRole('dialog')).toContainText('Customer support');
});
