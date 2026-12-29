import { expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const landing = readFileSync(join(import.meta.dir, '../src/content/docs/index.mdx'), 'utf8');
const readme = readFileSync(join(import.meta.dir, '../../README.md'), 'utf8');

// The landing page is hand-written, so a service added to the README must be added there too.
test('every service in the README Services table is on the landing page', () => {
  const section = readme.split(/^## Services$/m)[1].split(/^## /m)[0];
  const names = [...section.matchAll(/^\| `([a-z0-9-]+)` \|/gm)].map((m) => m[1]);
  expect(names.length).toBeGreaterThanOrEqual(20);
  for (const name of names) expect(landing).toContain(`\`${name}\``);
});

test('the landing page has the install command, a usage example and the docs link', () => {
  expect(landing).toContain('go install github.com/linkrjr/devstack/cmd/devstack@latest');
  expect(landing).toContain('devstack up postgres redis');
  expect(landing).toContain('devstack status');
  expect(landing).toContain('Read the docs');
});
