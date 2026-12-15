import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { describe, it } from 'node:test';
import { inflateSync } from 'node:zlib';

// The installable app (docs/STANDARDS.md): the manifest and the icon set are committed in static/, the
// build never generates them, and Apple and Android each need their own file. This pins the whole set so
// a missing or mis-sized file fails here rather than on the Home Screen of the phone that installed it.

const staticDir = new URL('../../static/', import.meta.url);
const appHtml = readFileSync(new URL('../app.html', import.meta.url), 'utf8');

interface Icon {
  src: string;
  sizes: string;
  type: string;
  purpose?: string;
}

interface Manifest {
  name: string;
  short_name: string;
  start_url: string;
  scope: string;
  display: string;
  theme_color: string;
  background_color: string;
  icons: Icon[];
}

const manifest = JSON.parse(
  readFileSync(new URL('manifest.webmanifest', staticDir), 'utf8'),
) as Manifest;

function fileFor(src: string): Buffer {
  const where = new URL(src.replace(/^\//, ''), staticDir);
  assert.ok(existsSync(where), `${src} exists in web/static`);
  return readFileSync(where);
}

interface Png {
  width: number;
  height: number;
  opaque: boolean;
}

// Only what this test needs: the header, and whether every pixel is fully opaque. A PNG with no alpha
// channel and no tRNS chunk is opaque by construction; an RGBA one has to be decoded to say so. Anything
// else (a palette or greyscale-with-alpha image) fails loudly rather than being assumed opaque. iOS
// ignores alpha, so a transparent apple-touch-icon would come out with the wallpaper showing through.
function png(bytes: Buffer): Png {
  assert.ok(
    bytes.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])),
    'a PNG file',
  );
  let width = 0;
  let height = 0;
  let colorType = 0;
  let transparency = false;
  const idat: Buffer[] = [];
  let at = 8;
  while (at + 8 <= bytes.length) {
    const length = bytes.readUInt32BE(at);
    const type = bytes.subarray(at + 4, at + 8).toString('latin1');
    const data = bytes.subarray(at + 8, at + 8 + length);
    if (type === 'IHDR') {
      width = data.readUInt32BE(0);
      height = data.readUInt32BE(4);
      colorType = data[9];
    } else if (type === 'IDAT') {
      idat.push(data);
    } else if (type === 'tRNS') {
      // A tRNS chunk carries transparency in a greyscale, truecolour or palette image.
      transparency = true;
    } else if (type === 'IEND') {
      break;
    }
    at += 12 + length;
  }
  if (transparency) return { width, height, opaque: false };
  if (colorType === 0 || colorType === 2) return { width, height, opaque: true };
  assert.equal(colorType, 6, `the PNG reader here does not decode colour type ${colorType}`);

  const bpp = 4;
  const stride = width * bpp;
  const raw = inflateSync(Buffer.concat(idat));
  let prev = Buffer.alloc(stride);
  let pos = 0;
  for (let y = 0; y < height; y++) {
    const filter = raw[pos++];
    const line = Buffer.from(raw.subarray(pos, pos + stride));
    pos += stride;
    for (let x = 0; x < stride; x++) {
      const a = x >= bpp ? line[x - bpp] : 0;
      const b = prev[x];
      const c = x >= bpp ? prev[x - bpp] : 0;
      let predict = 0;
      if (filter === 1) predict = a;
      else if (filter === 2) predict = b;
      else if (filter === 3) predict = (a + b) >> 1;
      else if (filter === 4) {
        const p = a + b - c;
        const [pa, pb, pc] = [Math.abs(p - a), Math.abs(p - b), Math.abs(p - c)];
        predict = pa <= pb && pa <= pc ? a : pb <= pc ? b : c;
      }
      line[x] = (line[x] + predict) & 0xff;
    }
    for (let x = 3; x < stride; x += 4) {
      if (line[x] !== 255) return { width, height, opaque: false };
    }
    prev = line;
  }
  return { width, height, opaque: true };
}

describe('the manifest', () => {
  it('names the app and installs as its own window', () => {
    assert.equal(manifest.name, 'Glimmer');
    assert.equal(manifest.short_name, 'Glimmer');
    assert.equal(manifest.start_url, '/');
    assert.equal(manifest.scope, '/');
    assert.equal(manifest.display, 'standalone');
    assert.match(manifest.theme_color, /^#[0-9a-fA-F]{6}$/);
    assert.match(manifest.background_color, /^#[0-9a-fA-F]{6}$/);
  });

  it('ships the whole house set, each file at the size it claims', () => {
    for (const icon of manifest.icons) {
      const bytes = fileFor(icon.src);
      assert.match(icon.sizes, /^(any|\d+x\d+)$/, `${icon.src} declares a size`);
      if (icon.sizes === 'any') continue;
      const [w, h] = icon.sizes.split('x').map(Number);
      const { width, height } = png(bytes);
      assert.equal(width, w, `${icon.src} is ${icon.sizes}`);
      assert.equal(height, h, `${icon.src} is ${icon.sizes}`);
    }
    for (const name of ['favicon.svg', 'favicon-32.png', 'apple-touch-icon.png']) {
      fileFor(name);
    }
  });

  it('keeps any and maskable as separate entries, never one file marked both', () => {
    // A launcher crops a maskable icon to its own shape, so the cropped art is its own file and its own
    // entry. "any maskable" on one file is how an icon loses its glyph to the crop.
    const purposes = new Set<string>();
    for (const icon of manifest.icons) {
      assert.ok(
        icon.purpose === 'any' || icon.purpose === 'maskable',
        `${icon.src} has one purpose`,
      );
      purposes.add(icon.purpose);
    }
    assert.ok(purposes.has('any'), 'there is an ordinary icon');
    assert.ok(purposes.has('maskable'), 'there is a maskable icon');
    const maskable = manifest.icons.filter((i) => i.purpose === 'maskable').map((i) => i.sizes);
    assert.deepEqual(maskable.sort(), ['192x192', '512x512']);
  });

  it('the head links the manifest and an opaque 180 touch icon, and agrees on the colour', () => {
    assert.match(appHtml, /<link[^>]+rel="manifest"[^>]+href="[^"]*manifest\.webmanifest"/);
    assert.match(
      appHtml,
      /<link[^>]+rel="apple-touch-icon"[^>]+sizes="180x180"[^>]+href="[^"]*apple-touch-icon\.png"/,
    );
    const touch = png(fileFor('apple-touch-icon.png'));
    assert.deepEqual(
      touch,
      { width: 180, height: 180, opaque: true },
      'iOS ignores alpha, so it is opaque',
    );
    assert.match(appHtml, new RegExp(`<meta name="theme-color" content="${manifest.theme_color}"`));
  });
});
