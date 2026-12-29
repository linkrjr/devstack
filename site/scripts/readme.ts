// Splits the repository README into docs pages and rewrites its links.
// The README is the only content source: nothing here is committed as page text.
import GithubSlugger from 'github-slugger';
import { fromMarkdown } from 'mdast-util-from-markdown';
import { gfmFromMarkdown } from 'mdast-util-gfm';
import { toString } from 'mdast-util-to-string';
import { gfm } from 'micromark-extension-gfm';
import type { Heading, Nodes, Root } from 'mdast';

export const BASE = '/devstack/';
export const REPO_URL = 'https://github.com/linkrjr/devstack';
export const README_URL = `${REPO_URL}/blob/main/README.md`;
export const EDIT_URL = `${REPO_URL}/edit/main/README.md`;
export const EXCLUDED_SECTION = 'Testing';
// Starlight's own pages (src/content/docs/index.mdx and 404.mdx) use these URLs.
const RESERVED_SLUGS = ['index', '404'];

export interface Page {
  title: string;
  slug: string;
  /** Markdown body with the page heading removed and links rewritten. */
  body: string;
}

export interface LinkError {
  line: number;
  section: string;
  link: string;
  /** The link as written in the README, when it differs from `link`. */
  text?: string;
  reason: string;
}

interface Section {
  title: string | null; // null: the page is not published
  slug: string | null;
  start: number; // body start offset
  end: number; // body end offset
  excluded: boolean;
}

interface Target {
  /** Section index holding the heading. */
  section: number;
  /** Heading id on the site page, or null when the heading is the page title. */
  id: string | null;
  /** The anchor as GitHub writes it. */
  github: string;
}

interface Edit {
  offset: number;
  length: number;
  text: string;
}

const isUrl = (u: string) => /^([a-z][a-z0-9+.-]*:|\/\/)/i.test(u);

function walk(node: Nodes, fn: (n: Nodes) => void) {
  fn(node);
  if ('children' in node) for (const c of node.children) walk(c as Nodes, fn);
}

export function parseReadme(
  source: string,
  fileExists: (repoPath: string) => boolean,
  isDir: (repoPath: string) => boolean = () => false,
): { pages: Page[]; errors: LinkError[] } {
  const tree: Root = fromMarkdown(source, {
    extensions: [gfm()],
    mdastExtensions: [gfmFromMarkdown()],
  });
  const errors: LinkError[] = [];
  const off = (n: Nodes, which: 'start' | 'end') => n.position![which].offset!;

  // 1. Sections: the intro, then one per `##` heading.
  const h2s = tree.children.filter((n): n is Heading => n.type === 'heading' && n.depth === 2);
  const h1 = tree.children.find((n): n is Heading => n.type === 'heading' && n.depth === 1);
  const sections: Section[] = [];
  const introStart = h1 ? off(h1, 'end') : 0;
  sections.push({
    title: 'Overview',
    slug: 'overview',
    start: introStart,
    end: h2s.length ? off(h2s[0], 'start') : source.length,
    excluded: false,
  });
  const slugger = new GithubSlugger();
  const used = new Set(['overview', ...RESERVED_SLUGS]);
  h2s.forEach((h, i) => {
    const title = toString(h);
    const excluded = title === EXCLUDED_SECTION;
    let slug: string | null = null;
    if (!excluded) {
      // A dot reads as a word break in a URL ("devstack.yaml" -> "devstack-yaml").
      slug = slugger.slug(title.replaceAll('.', ' '));
      if (used.has(slug)) {
        errors.push({
          line: h.position!.start.line,
          section: `## ${title}`,
          link: `## ${title}`,
          reason: `the page URL "${slug}" is already used by another page`,
        });
      }
      used.add(slug);
    }
    sections.push({
      title: excluded ? null : title,
      slug,
      start: off(h, 'end'),
      end: i + 1 < h2s.length ? off(h2s[i + 1], 'start') : source.length,
      excluded,
    });
  });
  const sectionAt = (offset: number) => {
    let found = 0;
    sections.forEach((s, i) => {
      if (i > 0 && offset >= off(h2s[i - 1], 'start')) found = i;
    });
    return found;
  };

  // 2. Heading anchors: GitHub numbers duplicates across the whole README,
  // the site numbers them per page.
  const ghSlugger = new GithubSlugger();
  const siteSluggers = sections.map(() => new GithubSlugger());
  const targets = new Map<string, Target>();
  walk(tree, (n) => {
    if (n.type !== 'heading') return;
    const github = ghSlugger.slug(toString(n));
    const section = sectionAt(off(n, 'start'));
    const isTitle = n === h1 || (n.depth === 2 && sections[section].start === off(n, 'end'));
    const id = isTitle ? null : siteSluggers[section].slug(toString(n));
    if (!targets.has(github)) targets.set(github, { section, id, github });
  });

  // 3. Links.
  const edits: Edit[][] = sections.map(() => []);
  const stack: Heading[] = [];
  const sectionPath = () =>
    stack
      .filter((h) => h.depth >= 2)
      .map((h) => `${'#'.repeat(h.depth)} ${toString(h)}`)
      .join(' > ') || (stack[0] ? `# ${toString(stack[0])}` : '(top of README)');

  const resolveAnchor = (current: number, fragment: string): string | null => {
    let name = fragment;
    try {
      name = decodeURIComponent(fragment);
    } catch {
      /* keep the raw fragment */
    }
    const t = targets.get(name);
    if (!t) return null;
    const s = sections[t.section];
    // Testing has no page, so its anchors stay on the README on GitHub.
    if (s.excluded) return `${README_URL}#${t.github}`;
    const page = `${BASE}${s.slug}/`;
    if (t.id === null) return page;
    return t.section === current ? `#${t.id}` : `${page}#${t.id}`;
  };

  walk(tree, (n) => {
    if (n.type === 'heading') {
      while (stack.length && stack[stack.length - 1].depth >= n.depth) stack.pop();
      stack.push(n);
      return;
    }
    if (n.type !== 'link' && n.type !== 'definition' && n.type !== 'image') return;
    const url = n.url;
    if (!url || isUrl(url)) return;
    const start = off(n, 'start');
    const raw = source.slice(start, off(n, 'end'));
    const fail = (reason: string) =>
      errors.push({
        line: n.position!.start.line,
        section: sectionPath(),
        link: url,
        text: raw,
        reason,
      });
    const current = sectionAt(start);

    let replacement: string | null = null;
    const hashAt = url.indexOf('#');
    const path = (hashAt < 0 ? url : url.slice(0, hashAt)).replace(/^\.?\//, '');
    const fragment = hashAt < 0 ? '' : url.slice(hashAt + 1);
    if (path === '' || path === 'README.md') {
      if (fragment === '') {
        replacement = BASE;
      } else {
        replacement = resolveAnchor(current, fragment);
        if (replacement === null) return fail(`no heading with anchor "#${fragment}" in the README`);
      }
    } else {
      if (!fileExists(path)) return fail(`no such file in the repository: ${path}`);
      const kind = isDir(path) ? 'tree' : 'blob';
      replacement = `${REPO_URL}/${kind}/main/${path.replace(/\/$/, '')}${fragment ? `#${fragment}` : ''}`;
    }

    // mdast gives the node's position but not the position of its URL, so find the
    // URL in the node's source text.
    const idx = n.type === 'definition' ? raw.lastIndexOf(url) : raw.lastIndexOf(`](${url}`) + 2;
    if (idx < (n.type === 'definition' ? 0 : 2) || !raw.startsWith(url, idx)) {
      return fail('cannot locate the link target in the README source');
    }
    edits[current].push({ offset: start + idx, length: url.length, text: replacement });
  });

  // 4. Pages.
  const pages: Page[] = [];
  sections.forEach((s, i) => {
    if (s.excluded) return;
    let body = source.slice(s.start, s.end);
    // Last edit first, so the offsets of the earlier edits stay valid.
    for (const e of edits[i].sort((a, b) => b.offset - a.offset)) {
      const o = e.offset - s.start;
      body = body.slice(0, o) + e.text + body.slice(o + e.length);
    }
    pages.push({ title: s.title!, slug: s.slug!, body: `${body.trim()}\n` });
  });
  return { pages, errors };
}

export function formatErrors(errors: LinkError[]): string {
  return errors
    .map((e) =>
      [`README.md:${e.line}  in ${e.section}`, `  link:   ${e.text ?? e.link}`, `  reason: ${e.reason}`].join(
        '\n',
      ),
    )
    .join('\n\n');
}
