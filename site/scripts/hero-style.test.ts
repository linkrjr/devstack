import { expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const css = readFileSync(join(import.meta.dir, '../src/styles/hero.css'), 'utf8');
const config = readFileSync(join(import.meta.dir, '../astro.config.ts'), 'utf8');

type Rgb = [number, number, number];

const luminance = ([r, g, b]: Rgb) => {
  const c = [r, g, b].map((v) => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
};
const contrast = (a: Rgb, b: Rgb) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
};
// The overlay is composited over the image in sRGB space, like the browser does.
const over = (overlay: Rgb, alpha: number, image: Rgb): Rgb =>
  overlay.map((o, i) => o * alpha + image[i] * (1 - alpha)) as Rgb;

function overlayFor(selector: string): { rgb: Rgb; alpha: number } {
  const block = css.split(selector)[1].split('}')[0];
  const m = block.match(/--hero-overlay:\s*rgba\((\d+),\s*(\d+),\s*(\d+),\s*([\d.]+)\)/)!;
  return { rgb: [+m[1], +m[2], +m[3]], alpha: +m[4] };
}

const BLACK: Rgb = [0, 0, 0];
const WHITE: Rgb = [255, 255, 255];
// Starlight text colours on the hero (from its props.css), converted from hsl.
const dark = { title: [255, 255, 255] as Rgb, tagline: [192, 194, 201] as Rgb, link: [178, 199, 255] as Rgb };
const light = { title: [23, 24, 28] as Rgb, tagline: [53, 56, 65] as Rgb, link: [15, 28, 138] as Rgb };

test('hero text meets WCAG AA over the overlay in dark mode, even over the brightest image pixel', () => {
  const o = overlayFor(':root {');
  const bg = over(o.rgb, o.alpha, WHITE);
  expect(contrast(dark.title, bg)).toBeGreaterThanOrEqual(3);
  expect(contrast(dark.tagline, bg)).toBeGreaterThanOrEqual(4.5);
  expect(contrast(dark.link, bg)).toBeGreaterThanOrEqual(4.5);
});

test('hero text meets WCAG AA over the overlay in light mode, even over the darkest image pixel', () => {
  const o = overlayFor(":root[data-theme='light'] {");
  const bg = over(o.rgb, o.alpha, BLACK);
  expect(contrast(light.title, bg)).toBeGreaterThanOrEqual(3);
  expect(contrast(light.tagline, bg)).toBeGreaterThanOrEqual(4.5);
  expect(contrast(light.link, bg)).toBeGreaterThanOrEqual(4.5);
});

test('the background is scoped to the landing hero and is a decorative CSS background', () => {
  expect(config).toContain("customCss: ['./src/styles/hero.css']");
  expect(css).toContain('[data-has-hero] .hero::before');
  expect(css).toContain("url('../assets/hero/hero-background.webp')");
  expect(css).toContain('background-size: cover');
  expect(css).toContain('background-color: var(--sl-color-bg)');
  // Every rule that paints the image sits under [data-has-hero].
  const painted = css.split('}').filter((b) => b.includes('hero-background.webp'));
  for (const b of painted) expect(b).toContain('[data-has-hero]');
});
