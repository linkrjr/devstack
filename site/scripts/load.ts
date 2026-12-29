// Reads the repository README from disk. Shared by the page generator and the
// Astro config, so the sidebar is always computed from the same source.
import { existsSync, readFileSync, statSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';
import { parseReadme } from './readme';

export const repoRoot = fileURLToPath(new URL('../../', import.meta.url));

export function loadReadme(root = repoRoot) {
  const source = readFileSync(join(root, 'README.md'), 'utf8');
  return parseReadme(
    source,
    (p) => existsSync(join(root, p)),
    (p) => statSync(join(root, p)).isDirectory(),
  );
}
