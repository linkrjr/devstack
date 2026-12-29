import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import { loadReadme } from './scripts/load';
import { BASE, README_URL, REPO_URL } from './scripts/readme';

// The sidebar is the README's sections in order, then a link to its Testing section.
const { pages } = loadReadme();

export default defineConfig({
  site: 'https://devstack.rgomes.me',
  base: BASE,
  integrations: [
    starlight({
      title: 'devstack',
      description:
        'One command starts the backing services your project needs in Docker, and prints how to connect to them.',
      social: [{ icon: 'github', label: 'GitHub', href: REPO_URL }],
      sidebar: [
        ...pages.map((p) => ({ label: p.title, slug: p.slug })),
        { label: 'Contributing', link: `${README_URL}#testing`, badge: 'GitHub' },
      ],
      customCss: ['./src/styles/hero.css'],
      components: { PageFrame: './src/components/PageFrame.astro' },
      tableOfContents: { minHeadingLevel: 2, maxHeadingLevel: 4 },
    }),
  ],
});
