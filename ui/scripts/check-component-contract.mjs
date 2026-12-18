#!/usr/bin/env node

import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const productionSourcePattern = /\.[cm]?[jt]sx?$/;
const excludedSourcePattern =
  /(?:^|\/)(?:__tests__|generated)(?:\/|$)|\.(?:test|spec|stories)\.[cm]?[jt]sx?$/;
const directCarbonImportPattern =
  /['"]@carbon\/(?:react|ibm-products)(?:\/[^'"]*)?['"]/g;
const rawTypographyUtilityPattern =
  /(?:^|[\s'"`])((?:!?[^\s'"`:]+:)*!?(?:text-(?:xs|sm|md|base|lg|xl|[2-9]xl|\[[^\]]+\])(?:\/(?:none|tight|snug|normal|relaxed|loose|[3-9]|10|\[[^\]]+\]))?|font-(?:sans|mono|thin|extralight|light|normal|medium|semibold|bold|extrabold|black|\[[^\]]+\])|leading-(?:none|tight|snug|normal|relaxed|loose|[3-9]|10|\[[^\]]+\])|tracking-(?:tighter|tight|normal|wide|wider|widest|\[[^\]]+\]))!?)(?=$|[\s'"`])/gi;

const listProductionSources = directory => {
  if (!existsSync(directory)) return [];
  const sources = [];
  for (const entry of readdirSync(directory, { withFileTypes: true })) {
    const entryPath = resolve(directory, entry.name);
    if (entry.isDirectory()) {
      sources.push(...listProductionSources(entryPath));
    } else if (
      productionSourcePattern.test(entry.name) &&
      !excludedSourcePattern.test(entryPath.replaceAll('\\', '/'))
    ) {
      sources.push(entryPath);
    }
  }
  return sources;
};

const toUiPath = (uiRoot, sourcePath) =>
  relative(uiRoot, sourcePath).replaceAll('\\', '/');

export const findDirectCarbonImports = source =>
  [...source.matchAll(directCarbonImportPattern)].map(match => match[0]);

export const findRawTypographyUtilities = source =>
  [...source.matchAll(rawTypographyUtilityPattern)].map(match => match[1]);

export const checkComponentContract = (uiRoot = process.cwd()) => {
  const errors = [];
  const pagesRoot = resolve(uiRoot, 'src/app/pages');
  const typographyRoots = [
    pagesRoot,
    resolve(uiRoot, 'src/app/components/layout'),
  ];

  for (const sourcePath of listProductionSources(pagesRoot)) {
    const source = readFileSync(sourcePath, 'utf8');
    const imports = findDirectCarbonImports(source);
    if (imports.length > 0) {
      errors.push(
        `${toUiPath(uiRoot, sourcePath)}: import Carbon through components/ui`,
      );
    }
  }

  for (const typographyRoot of typographyRoots) {
    for (const sourcePath of listProductionSources(typographyRoot)) {
      const source = readFileSync(sourcePath, 'utf8');
      const utilities = [...new Set(findRawTypographyUtilities(source))].sort();
      if (utilities.length > 0) {
        errors.push(
          `${toUiPath(uiRoot, sourcePath)}: use Text or typographyClassNames instead of ${utilities.join(', ')}`,
        );
      }
    }
  }

  return errors.sort();
};

const isMain =
  process.argv[1] &&
  resolve(process.argv[1]) === resolve(fileURLToPath(import.meta.url));

if (isMain) {
  const errors = checkComponentContract(process.argv[2] || process.cwd());
  if (errors.length > 0) {
    console.error('UI component contract check failed:');
    errors.forEach(error => console.error(`- ${error}`));
    process.exitCode = 1;
  } else {
    console.log('UI component contract check passed.');
  }
}
