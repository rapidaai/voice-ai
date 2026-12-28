import { readFileSync, readdirSync } from 'node:fs';
import { join, relative, resolve } from 'node:path';

const sourceRoot = resolve(process.cwd(), 'src');

const productionFiles = (directory: string): string[] =>
  readdirSync(directory, { withFileTypes: true }).flatMap(entry => {
    if (entry.name === '__tests__' || entry.name === 'generated') return [];
    const path = join(directory, entry.name);
    if (entry.isDirectory()) return productionFiles(path);
    return /\.(?:[cm]?[jt]sx?|s?css)$/.test(entry.name) &&
      !/\.(?:test|spec|stories)\./.test(entry.name)
      ? [path]
      : [];
  });

describe('Application radius ownership', () => {
  it('keeps radius declarations and values in the override stylesheet', () => {
    const violations = productionFiles(sourceRoot).flatMap(path => {
      if (path.endsWith('/styles/carbon-overrides.scss')) return [];
      const source = readFileSync(path, 'utf8');
      return /\bborder(?:-(?:top|bottom|left|right|start|end))*-radius\s*:|\bborder(?:Top|Bottom|Left|Right|Start|End)*Radius\s*:/.test(
        source,
      )
        ? [relative(sourceRoot, path)]
        : [];
    });

    expect(violations).toEqual([]);
  });

  it('prevents component utilities from bypassing the shared radius tokens', () => {
    const violations = productionFiles(sourceRoot).flatMap(path => {
      const source = readFileSync(path, 'utf8');
      return /(?:^|[\s'"`:])!?rounded(?:-\[[^\]]+\]|-[a-z0-9-]+)?!?(?=$|[\s'"`])/.test(
        source,
      )
        ? [relative(sourceRoot, path)]
        : [];
    });

    expect(violations).toEqual([]);
  });
});
