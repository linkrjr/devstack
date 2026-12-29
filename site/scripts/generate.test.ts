import { expect, test } from 'bun:test';
import { renderPage } from './generate';

test('generated pages carry the title, the README edit link and their sidebar order', () => {
  const md = renderPage({ title: 'Project config: devstack.yaml', slug: 'x', body: 'Body\n' }, 5);
  expect(md).toContain('title: "Project config: devstack.yaml"');
  expect(md).toContain('editUrl: https://github.com/linkrjr/devstack/edit/main/README.md');
  expect(md).toContain('order: 5');
  expect(md.endsWith('\nBody\n')).toBe(true);
});
