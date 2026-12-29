// Checks the built site: every internal link and heading anchor resolves
// under the base path. Run after `astro build`.
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';
import { BASE } from './readme';

const dist = fileURLToPath(new URL('../dist/', import.meta.url));

function htmlFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((f) => {
    const p = join(dir, f);
    return statSync(p).isDirectory() ? htmlFiles(p) : p.endsWith('.html') ? [p] : [];
  });
}

const ids = new Map<string, Set<string>>();
const idsOf = (file: string) => {
  if (!ids.has(file)) {
    const html = readFileSync(file, 'utf8');
    ids.set(file, new Set([...html.matchAll(/\sid="([^"]+)"/g)].map((m) => m[1])));
  }
  return ids.get(file)!;
};

const problems: string[] = [];
for (const file of htmlFiles(dist)) {
  const html = readFileSync(file, 'utf8');
  const here = file.slice(dist.length);
  for (const m of html.matchAll(/\s(?:href|src)="([^"]+)"/g)) {
    const url = m[1];
    if (/^([a-z][a-z0-9+.-]*:|\/\/)/i.test(url)) continue;
    if (url.startsWith('/') && !url.startsWith(BASE)) {
      problems.push(`${here}: "${url}" is outside the base path ${BASE}`);
      continue;
    }
    const [path, fragment] = url.slice(url.startsWith('/') ? BASE.length : 0).split('#');
    let target = file;
    if (path) {
      const p = join(dist, path);
      target = existsSync(p) && statSync(p).isDirectory() ? join(p, 'index.html') : p;
      if (!existsSync(target)) {
        problems.push(`${here}: "${url}" does not exist in the build`);
        continue;
      }
    }
    if (fragment && target.endsWith('.html') && !idsOf(target).has(fragment)) {
      problems.push(`${here}: "${url}" points at a missing heading id`);
    }
  }
}

if (problems.length) {
  console.error(`\nBuilt site has ${problems.length} broken link(s):\n${[...new Set(problems)].join('\n')}\n`);
  process.exit(1);
}
console.log('Built site: all internal links and anchors resolve');
