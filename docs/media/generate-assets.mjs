// Regenerate all logo-derived assets from docs/media/logo.svg (source of truth).
// Run from the repo root with sharp available (one-off, not a repo dependency):
//   mkdir -p /tmp/logo-tools && cd /tmp/logo-tools && npm init -y >/dev/null && npm install sharp
//   node docs/media/generate-assets.mjs
// Outputs: frontend/public/favicon.svg + logo.svg (byte-identical copies of
// docs/media/logo.svg), favicon PNG set + favicon.ico + og.png in
// frontend/public/, docs/media/og.png, assets/icon.png (512x512).
import { createRequire } from 'node:module';
import { readFileSync, writeFileSync, copyFileSync, mkdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

// sharp is not a repo dependency: `mise run media` installs it in a temp dir
// and points SHARP_MODULE at it.
const require = createRequire(import.meta.url);
function loadSharp() {
  for (const p of [process.env.SHARP_MODULE, 'sharp']) {
    if (!p) continue;
    try {
      return require(p);
    } catch {}
  }
  console.error('sharp not found - run: mise run media');
  process.exit(1);
}
const sharp = loadSharp();

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const logo = readFileSync(join(repo, 'docs/media/logo.svg'));
const pub = join(repo, 'frontend/public');
mkdirSync(join(repo, 'assets'), { recursive: true });

copyFileSync(join(repo, 'docs/media/logo.svg'), join(pub, 'favicon.svg'));
copyFileSync(join(repo, 'docs/media/logo.svg'), join(pub, 'logo.svg'));

async function png(size, out) {
  await sharp(logo).resize(size, size).png().toFile(out);
  console.log('wrote', out);
}
await png(32, join(pub, 'favicon-32x32.png'));
await png(64, join(pub, 'favicon.png'));
await png(180, join(pub, 'apple-touch-icon.png'));
await png(192, join(pub, 'favicon-192x192.png'));
await png(512, join(pub, 'favicon-512x512.png'));
await png(512, join(repo, 'assets/icon.png'));

const logoB64 = logo.toString('base64');
const ogSvg = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630" viewBox="0 0 1200 630">
  <rect width="1200" height="630" fill="#09090b"/>
  <rect x="0.5" y="0.5" width="1199" height="629" fill="none" stroke="#27272a" stroke-width="1"/>
  <image href="data:image/svg+xml;base64,${logoB64}" x="90" y="195" width="240" height="240"/>
  <text x="380" y="290" font-family="sans-serif" font-size="62" font-weight="bold" fill="#fafafa">process-compose-webui</text>
  <text x="380" y="350" font-family="sans-serif" font-size="27" fill="#a1a1aa">Web UI for process-compose — multi-instance</text>
  <text x="380" y="390" font-family="sans-serif" font-size="27" fill="#a1a1aa">homelab dashboard, configured as code.</text>
</svg>`;
for (const out of [join(repo, 'docs/media/og.png'), join(pub, 'og.png')]) {
  await sharp(Buffer.from(ogSvg)).png().toFile(out);
  console.log('wrote', out);
}

// favicon.ico: ICO container holding the 32x32 PNG payload.
const png32 = await sharp(logo).resize(32, 32).png().toBuffer();
const header = Buffer.alloc(6);
header.writeUInt16LE(0, 0);
header.writeUInt16LE(1, 2);
header.writeUInt16LE(1, 4);
const entry = Buffer.alloc(16);
entry[0] = 32;
entry[1] = 32;
entry.writeUInt16LE(1, 4);
entry.writeUInt16LE(32, 6);
entry.writeUInt32LE(png32.length, 8);
entry.writeUInt32LE(22, 12);
writeFileSync(join(pub, 'favicon.ico'), Buffer.concat([header, entry, png32]));
console.log('wrote', join(pub, 'favicon.ico'));
