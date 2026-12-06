// Renders deej.svg to PNGs and logo.ico (Windows only: uses headless Edge).
// usage: node build-icon.js   (run from this folder)
const fs = require('fs'), path = require('path'), { execFileSync } = require('child_process'), os = require('os');
const EDGE = 'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe';
const SIZES = [16, 20, 24, 32, 40, 48, 64, 256];
// deej-<size>.svg, when present, is a pixel-tuned source for that size
const srcFor = n => fs.existsSync(`deej-${n}.svg`) ? `deej-${n}.svg` : 'deej.svg';
const srcs = Object.fromEntries(SIZES.map(n => [n, 'data:image/svg+xml;base64,' + fs.readFileSync(srcFor(n)).toString('base64')]));
const html = `<!doctype html><body><pre id=o></pre><script>
const srcs=${JSON.stringify(srcs)};const load=u=>new Promise(r=>{const i=new Image();i.onload=()=>r(i);i.src=u});
(async()=>{const out={};for(const s of ${JSON.stringify(SIZES)}){const img=await load(srcs[s]);
const c=document.createElement('canvas');c.width=c.height=s;const x=c.getContext('2d');x.imageSmoothingQuality='high';x.drawImage(img,0,0,s,s);
out[s]={png:c.toDataURL('image/png').split(',')[1]};
const d=x.getImageData(0,0,s,s).data;let b='';for(let i=0;i<d.length;i+=8192)b+=String.fromCharCode(...d.subarray(i,i+8192));out[s].rgba=btoa(b);}
document.getElementById('o').textContent='@@'+JSON.stringify(out)+'@@';})();</script></body>`;
const tmp = path.join(os.tmpdir(), 'deej-icon-render.html');
fs.writeFileSync(tmp, html);
const dom = execFileSync(EDGE, ['--headless=new', '--disable-gpu', '--virtual-time-budget=5000', '--dump-dom', 'file:///' + tmp.split(path.sep).join('/')], { maxBuffer: 1 << 28 }).toString();
const data = JSON.parse(dom.split('@@')[1].replace(/&quot;/g, '"'));
fs.mkdirSync('png', { recursive: true });
const entries = [];
for (const s of SIZES) {
  const png = Buffer.from(data[s].png, 'base64');
  fs.writeFileSync(`png/deej-${s}.png`, png);
  if (s >= 256) { entries.push({ s, buf: png }); continue; }
  // classic 32-bit DIB entry (best compatibility for tray/LoadImage at small sizes)
  const rgba = Buffer.from(data[s].rgba, 'base64');
  const maskRow = Math.ceil(s / 32) * 4;
  const hdr = Buffer.alloc(40);
  hdr.writeUInt32LE(40, 0); hdr.writeInt32LE(s, 4); hdr.writeInt32LE(s * 2, 8);
  hdr.writeUInt16LE(1, 12); hdr.writeUInt16LE(32, 14); hdr.writeUInt32LE(s * s * 4 + maskRow * s, 20);
  const px = Buffer.alloc(s * s * 4), mask = Buffer.alloc(maskRow * s);
  for (let y = 0; y < s; y++) for (let x = 0; x < s; x++) {
    const i = ((s - 1 - y) * s + x) * 4, o = (y * s + x) * 4; // bottom-up, BGRA
    px[o] = rgba[i + 2]; px[o + 1] = rgba[i + 1]; px[o + 2] = rgba[i]; px[o + 3] = rgba[i + 3];
    if (rgba[i + 3] === 0) mask[(s - 1 - y) * maskRow + (x >> 3)] |= 0x80 >> (x & 7);
  }
  entries.push({ s, buf: Buffer.concat([hdr, px, mask]) });
}
function writeIco(file, list) {
  const head = Buffer.alloc(6 + 16 * list.length);
  head.writeUInt16LE(1, 2); head.writeUInt16LE(list.length, 4);
  let off = head.length;
  list.forEach((e, k) => {
    const p = 6 + 16 * k;
    head[p] = e.s >= 256 ? 0 : e.s; head[p + 1] = e.s >= 256 ? 0 : e.s;
    head.writeUInt16LE(1, p + 4); head.writeUInt16LE(32, p + 6);
    head.writeUInt32LE(e.buf.length, p + 8); head.writeUInt32LE(off, p + 12); off += e.buf.length;
  });
  fs.writeFileSync(file, Buffer.concat([head, ...list.map(e => e.buf)]));
  console.log('wrote', file, 'sizes', list.map(e => e.s).join(','));
}
writeIco('../logo.ico', entries);                                    // main icon: exe, installer, deej.ico
writeIco('../logo-small.ico', entries.filter(e => e.s === 16 || e.s === 32)); // mini icon: deej-small.ico
