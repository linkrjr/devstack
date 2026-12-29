import { describe, expect, test } from 'bun:test';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { formatErrors, parseReadme } from './readme';

const exists = (files: string[]) => (p: string) => files.includes(p);

const README = `# devstack

Intro paragraph with a [link](#install).

## Requirements

- macOS

## Install

Run \`go install\`. See [the skill](skills/devstack/SKILL.md) and [site](https://example.com).

### Claude Code skill

Details, see [config](#project-config-devstackyaml) and [req](#requirements).

## Project config: \`devstack.yaml\`

| a | b |
|---|---|
| 1 | 2 |

### Saving the running stack

\`\`\`sh
# not a heading
devstack save
\`\`\`

Back to [skill](#claude-code-skill) and [here](#saving-the-running-stack).

## Testing

Run the tests.
`;

const files = ['skills/devstack/SKILL.md'];

describe('parseReadme', () => {
  const { pages, errors } = parseReadme(README, exists(files));

  test('splits on ## in README order, intro first, without Testing', () => {
    expect(pages.map((p) => p.title)).toEqual([
      'Overview',
      'Requirements',
      'Install',
      'Project config: devstack.yaml',
    ]);
    expect(pages.map((p) => p.slug)).toEqual([
      'overview',
      'requirements',
      'install',
      'project-config-devstack-yaml',
    ]);
    expect(errors).toEqual([]);
  });

  test('keeps all content, drops the page heading, keeps ### and code fences', () => {
    const cfg = pages[3].body;
    expect(cfg).not.toContain('## Project config');
    expect(cfg).toContain('### Saving the running stack');
    expect(cfg).toContain('| 1 | 2 |');
    expect(cfg).toContain('# not a heading');
    expect(pages[0].body).toContain('Intro paragraph');
    expect(pages[0].body).not.toContain('# devstack');
  });

  test('anchors to another page become base-prefixed page links', () => {
    expect(pages[2].body).toContain('[config](/devstack/project-config-devstack-yaml/)');
    expect(pages[2].body).toContain('[req](/devstack/requirements/)');
    expect(pages[0].body).toContain('[link](/devstack/install/)');
  });

  test('anchors to a ### heading keep the fragment, same page or not', () => {
    expect(pages[3].body).toContain('[skill](/devstack/install/#claude-code-skill)');
    expect(pages[3].body).toContain('[here](#saving-the-running-stack)');
  });

  test('repo file links go to GitHub main, external links are unchanged', () => {
    expect(pages[2].body).toContain(
      '[the skill](https://github.com/linkrjr/devstack/blob/main/skills/devstack/SKILL.md)',
    );
    expect(pages[2].body).toContain('[site](https://example.com)');
  });

  test('links inside code are left alone', () => {
    const r = parseReadme('# x\n\n## A\n\n`[a](#nope)`\n', exists([]));
    expect(r.errors).toEqual([]);
    expect(r.pages[1].body).toContain('`[a](#nope)`');
  });

  test('a link to the Testing section goes to the README on GitHub', () => {
    const r = parseReadme('# x\n\n## A\n\n[t](#testing)\n\n## Testing\n\ntext\n', exists([]));
    expect(r.errors).toEqual([]);
    expect(r.pages[1].body).toContain('[t](https://github.com/linkrjr/devstack/blob/main/README.md#testing)');
  });
});

describe('link errors', () => {
  test('missing anchor and missing file are reported with link, line and section', () => {
    const src = '# x\n\n## A\n\n### Sub\n\n[bad](#nope) and [file](docs/missing.md)\n';
    const { errors } = parseReadme(src, exists([]));
    expect(errors.map((e) => e.link)).toEqual(['#nope', 'docs/missing.md']);
    expect(errors[0].line).toBe(7);
    expect(errors[0].section).toBe('## A > ### Sub');
    const text = formatErrors(errors);
    expect(text).toContain('README.md:7');
    expect(text).toContain('[bad](#nope)');
    expect(text).toContain('## A > ### Sub');
    expect(text).toContain('docs/missing.md');
  });
});

describe('the real README', () => {
  const path = join(import.meta.dir, '../../README.md');
  const source = readFileSync(path, 'utf8');
  const repo = join(import.meta.dir, '../..');
  const { pages, errors } = parseReadme(source, (p) => existsSync(join(repo, p)));

  test('has no broken links', () => {
    expect(formatErrors(errors)).toBe('');
  });

  test('every ## section except Testing is a page, in order', () => {
    const titles = [...source.matchAll(/^## (.+)$/gm)]
      .map((m) => m[1].replaceAll('`', ''))
      .filter((t) => t !== 'Testing');
    expect(pages.slice(1).map((p) => p.title)).toEqual(titles);
    expect(pages.map((p) => p.slug)).toContain('project-config-devstack-yaml');
  });

  test('no content outside Testing is lost', () => {
    const all = pages.map((p) => p.body).join('\n');
    const lines = source
      .slice(0, source.indexOf('\n## Testing'))
      .split('\n')
      .filter((l) => l.trim() && !/^#{1,2} /.test(l) && !l.includes(']('));
    for (const l of lines) expect(all).toContain(l);
  });
});
