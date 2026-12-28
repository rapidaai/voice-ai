import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, resolve } from 'node:path';
import test from 'node:test';

import {
  checkComponentContract,
  findDirectCarbonImports,
  findRawTypographyUtilities,
} from './check-component-contract.mjs';

const writeFixture = (root, relativePath, source) => {
  const target = resolve(root, relativePath);
  mkdirSync(dirname(target), { recursive: true });
  writeFileSync(target, source);
};

const createFixture = context => {
  const root = mkdtempSync(resolve(tmpdir(), 'ui-component-contract-'));
  context.after(() => rmSync(root, { recursive: true, force: true }));
  return root;
};

test('accepts shared UI imports and canonical typography', context => {
  const root = createFixture(context);
  writeFixture(
    root,
    'src/app/pages/home.tsx',
    'import { Text } from \'@/app/components/ui/primitives\';\nexport const Home = () => <Text variant="body-01">Home</Text>;\n',
  );

  assert.deepEqual(checkComponentContract(root), []);
});

test('rejects direct Carbon imports from pages', context => {
  const root = createFixture(context);
  writeFixture(
    root,
    'src/app/pages/home.tsx',
    "import { Button } from '@carbon/react';\nexport const Home = () => <Button>Home</Button>;\n",
  );

  assert.deepEqual(checkComponentContract(root), [
    'src/app/pages/home.tsx: import Carbon through components/ui',
  ]);
});

test('rejects raw typography utilities in pages and layouts', context => {
  const root = createFixture(context);
  writeFixture(
    root,
    'src/app/components/layout/header.tsx',
    'export const Header = () => <h1 className="text-md text-xl font-semibold leading-tight tracking-wide">Home</h1>;\n',
  );

  assert.deepEqual(checkComponentContract(root), [
    'src/app/components/layout/header.tsx: use Text or typographyClassNames instead of font-semibold, leading-tight, text-md, text-xl, tracking-wide',
  ]);
});

test('recognizes Carbon subpaths and arbitrary typography', () => {
  assert.deepEqual(
    findDirectCarbonImports(
      "import IconIndicator from '@carbon/react/es/components/IconIndicator';",
    ),
    ["'@carbon/react/es/components/IconIndicator'"],
  );
  assert.deepEqual(
    findRawTypographyUtilities(
      'className="md:text-[1.125rem] font-[600] leading-[1.5rem] text-sm/6 [&_h1]:!text-5xl"',
    ),
    [
      'md:text-[1.125rem]',
      'font-[600]',
      'leading-[1.5rem]',
      'text-sm/6',
      '[&_h1]:!text-5xl',
    ],
  );
});
