import { expect, test } from 'bun:test';
import { readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const dir = join(import.meta.dir, '../src/assets/hero');
const webpPath = join(dir, 'hero-background.webp');
const svg = readFileSync(join(dir, 'hero-background.svg'), 'utf8');
const prompt = readFileSync(join(dir, 'prompt.md'), 'utf8');

// Pixel width of a WebP file, read from its header (lossy VP8, lossless VP8L or extended VP8X).
function webpWidth(buf: Buffer): number {
  expect(buf.toString('ascii', 0, 4)).toBe('RIFF');
  expect(buf.toString('ascii', 8, 12)).toBe('WEBP');
  const kind = buf.toString('ascii', 12, 16);
  if (kind === 'VP8X') return 1 + buf.readUIntLE(24, 3);
  if (kind === 'VP8L') return 1 + (buf.readUInt32LE(21) & 0x3fff);
  if (kind === 'VP8 ') return buf.readUInt16LE(26) & 0x3fff;
  throw new Error(`unknown WebP chunk ${kind}`);
}

test('the hero image is WebP, at most 300 KB and at least 1920 px wide', () => {
  const buf = readFileSync(webpPath);
  expect(buf.toString('ascii', 8, 12)).toBe('WEBP');
  expect(statSync(webpPath).size).toBeLessThanOrEqual(300 * 1024);
  expect(webpWidth(buf)).toBeGreaterThanOrEqual(1920);
});

test('the prompt names devstack and the services the image stands for', () => {
  const names = [
    'devstack', 'local servers', 'cloud', 'Docker containers', 'n8n', 'Redis', 'Postgres',
    'MySQL', 'MongoDB', 'Kafka', 'RabbitMQ', 'Vault', 'Keycloak', 'Grafana', 'Ollama',
    'LiteLLM', 'Activepieces',
  ];
  for (const name of names) expect(prompt.toLowerCase()).toContain(name.toLowerCase());
  expect(prompt).toContain('Claude');
  expect(prompt).toContain('SVG');
});

test('the SVG source has no text, fonts or embedded images', () => {
  expect(svg.startsWith('<svg')).toBe(true);
  expect(svg).not.toMatch(/<(text|tspan|textPath|image|font)\b/i);
});
