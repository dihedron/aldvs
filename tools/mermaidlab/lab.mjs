// Draws every Mermaid diagram (.mmd) under the given directories with
// mermaid.js in headless Chrome and with internal/mermaid, and ranks the
// differences in OUT/report.html (OUT/results.json for scripts).
//
//   cd tools/mermaidlab && npm install --ignore-scripts
//   node lab.mjs [--out DIR] [--filter REGEX] [--chrome PATH] [DIR...]
//
// Both sides measure and draw text with Noto Sans (it answers to the names
// the Mermaid themes use, as in aldvs), so text widths do not differ by font.
// Chrome may fetch nothing but the lab's own local server.
import { execFileSync } from 'node:child_process'
import { createServer } from 'node:http'
import { mkdirSync, readdirSync, readFileSync, statSync, writeFileSync, existsSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import puppeteer from 'puppeteer-core'

const here = dirname(fileURLToPath(import.meta.url))
const root = resolve(here, '../..')
const fontDir = join(root, 'pkg/theme/builtin/default/fonts')

const args = process.argv.slice(2)
let out = join(root, 'build/mermaidlab')
let filter = null
let chrome = process.env.CHROME || '/usr/bin/google-chrome'
const roots = []
for (let i = 0; i < args.length; i++) {
  if (args[i] === '--out') out = resolve(args[++i])
  else if (args[i] === '--filter') filter = new RegExp(args[++i])
  else if (args[i] === '--chrome') chrome = args[++i]
  else roots.push(resolve(args[i]))
}
if (roots.length === 0) roots.push(join(root, 'internal/mermaid'))

function find(dir) {
  const found = []
  for (const name of readdirSync(dir).sort()) {
    if (name === 'node_modules' || name === '.git') continue
    const p = join(dir, name)
    if (statSync(p).isDirectory()) found.push(...find(p))
    else if (name.endsWith('.mmd')) found.push(p)
  }
  return found
}

// kind is the diagram's keyword: the first word after the front matter,
// directives and comments.
function kind(src) {
  const body = src.replace(/^\s*---\n[\s\S]*?\n\s*---\s*\n/, '')
  for (const line of body.split('\n')) {
    const l = line.trim()
    if (l === '' || l.startsWith('%%')) continue
    return l.split(/[\s:]/)[0]
  }
  return '?'
}

// The same source in two places is drawn once.
const seen = new Set()
const files = roots
  .flatMap(find)
  .filter((f) => !filter || filter.test(relative(root, f)))
  .filter((f) => {
    const src = readFileSync(f, 'utf8')
    return !seen.has(src) && seen.add(src)
  })
if (files.length === 0) {
  console.error('no .mmd files')
  process.exit(1)
}
for (const d of ['go', 'js', 'png']) mkdirSync(join(out, d), { recursive: true })
writeFileSync(join(out, 'files.txt'), files.join('\n') + '\n')

console.error(`${files.length} diagrams: internal/mermaid`)
execFileSync('go', ['run', './tools/mermaidlab/gorender', '-list', join(out, 'files.txt'), '-out', join(out, 'go')], {
  cwd: root,
  stdio: 'inherit',
})
const goIndex = JSON.parse(readFileSync(join(out, 'go/index.json'), 'utf8'))

// The page, mermaid.js, the fonts and the Go SVGs, from 127.0.0.1 only.
const page = `<!DOCTYPE html><html><head><meta charset="utf-8"><style>
${['trebuchet ms', 'verdana', 'arial', 'open sans']
  .flatMap((fam) =>
    [
      ['Regular', 'normal', 'normal'],
      ['Bold', 'bold', 'normal'],
      ['Italic', 'normal', 'italic'],
      ['BoldItalic', 'bold', 'italic'],
    ].map(([f, w, s]) => `@font-face{font-family:"${fam}";src:url(/fonts/NotoSans-${f}.ttf);font-weight:${w};font-style:${s}}`),
  )
  .join('\n')}
body{margin:0;background:#fff;font-family:"trebuchet ms"}
#stage{display:inline-block;background:#fff;line-height:0}
/* line-height:0 keeps the SVG off the text baseline; HTML labels get the page default back. */
#stage foreignObject{line-height:normal}
</style><script src="/mermaid.min.js"></script></head><body><div id="stage"></div><script>
mermaid.initialize({startOnLoad: false})
// texts are the words of the drawing's text, sorted: lines are split in
// <tspan>s, <text>s or HTML labels depending on the renderer.
function texts(svg) {
  const out = []
  const walk = document.createTreeWalker(svg, NodeFilter.SHOW_TEXT)
  for (let n = walk.nextNode(); n; n = walk.nextNode()) {
    if (n.parentElement.closest('style, title, desc')) continue
    out.push(...n.data.split(/\\s+/).filter(Boolean))
  }
  return out.sort()
}
// show puts an SVG on the stage at width w (its own when 0) and returns its view box.
function show(markup, w) {
  const stage = document.getElementById('stage')
  // Markup from mermaid.js (strict) or internal/mermaid, in a tab that can
  // reach nothing but this server.
  stage.innerHTML = markup
  const svg = stage.querySelector('svg')
  if (!svg) return null
  const vb = (svg.getAttribute('viewBox') || '').trim().split(/[\\s,]+/).map(Number)
  if (vb.length !== 4 || !(vb[2] > 0) || !(vb[3] > 0)) return null
  const width = w || Math.min(vb[2], 1600)
  svg.removeAttribute('style')
  svg.setAttribute('width', width)
  svg.setAttribute('height', width * vb[3] / vb[2])
  return { w: vb[2], h: vb[3], texts: texts(svg) }
}
async function renderJS(src) {
  try {
    const r = await mermaid.render('mermaid-svg', src)
    return { svg: r.svg }
  } catch (e) {
    return { err: String(e && e.message || e).slice(0, 500) }
  }
}
// compare paints two PNGs on a white canvas and counts the 4x4 blocks whose
// grey level differs by more than 24, of the blocks with ink in either.
async function compare(a, b) {
  const load = (src) => new Promise((ok, fail) => { const i = new Image(); i.onload = () => ok(i); i.onerror = fail; i.src = src })
  const [ia, ib] = await Promise.all([load(a), load(b)])
  const W = Math.max(ia.width, ib.width), H = Math.max(ia.height, ib.height)
  const grey = (img) => {
    const c = new OffscreenCanvas(W, H), x = c.getContext('2d')
    x.fillStyle = '#fff'; x.fillRect(0, 0, W, H); x.drawImage(img, 0, 0)
    const d = x.getImageData(0, 0, W, H).data, g = new Float32Array(W * H)
    for (let i = 0; i < W * H; i++) g[i] = (d[4*i] + d[4*i+1] + d[4*i+2]) / 3
    return g
  }
  const ga = grey(ia), gb = grey(ib)
  const bw = Math.ceil(W / 4), bh = Math.ceil(H / 4)
  const c = new OffscreenCanvas(W, H), x = c.getContext('2d')
  x.globalAlpha = 0.25; x.drawImage(ia, 0, 0); x.globalAlpha = 1; x.fillStyle = 'rgba(255,0,0,0.6)'
  let inked = 0, differ = 0
  for (let by = 0; by < bh; by++) for (let bx = 0; bx < bw; bx++) {
    let sa = 0, sb = 0, n = 0
    for (let y = by*4; y < Math.min(H, by*4+4); y++) for (let xx = bx*4; xx < Math.min(W, bx*4+4); xx++) { sa += ga[y*W+xx]; sb += gb[y*W+xx]; n++ }
    sa /= n; sb /= n
    if (sa < 250 || sb < 250) {
      inked++
      if (Math.abs(sa - sb) > 24) { differ++; x.fillRect(bx*4, by*4, 4, 4) }
    }
  }
  const blob = await c.convertToBlob()
  const diff = await new Promise((ok) => { const r = new FileReader(); r.onload = () => ok(r.result); r.readAsDataURL(blob) })
  return { pixel: inked ? differ / inked : 0, diff }
}
</script></body></html>`

const types = { '.js': 'text/javascript', '.ttf': 'font/ttf', '.svg': 'image/svg+xml', '.html': 'text/html' }
const server = createServer((req, res) => {
  const url = new URL(req.url, 'http://x')
  let file = null
  if (url.pathname === '/') {
    res.writeHead(200, { 'content-type': 'text/html' })
    return res.end(page)
  }
  if (url.pathname === '/mermaid.min.js') file = join(here, 'node_modules/mermaid/dist/mermaid.min.js')
  else if (/^\/fonts\/NotoSans-\w+\.ttf$/.test(url.pathname)) file = join(fontDir, url.pathname.slice(7))
  else if (/^\/go\/\d+\.svg$/.test(url.pathname)) file = join(out, url.pathname)
  if (!file || !existsSync(file)) {
    res.writeHead(404)
    return res.end()
  }
  res.writeHead(200, { 'content-type': types[file.slice(file.lastIndexOf('.'))] })
  res.end(readFileSync(file))
})
await new Promise((ok) => server.listen(0, '127.0.0.1', ok))
const origin = `http://127.0.0.1:${server.address().port}`

const browser = await puppeteer.launch({ executablePath: chrome, headless: true })
const tab = await browser.newPage()
await tab.setRequestInterception(true)
tab.on('request', (r) => (r.url().startsWith(origin + '/') || r.url().startsWith('data:') ? r.continue() : r.abort()))
// mermaid.js sizes a gantt to its container, the page: 1600 px, the width
// internal/mermaid gives one (gantt.defaultWidth).
await tab.setViewport({ width: 1600, height: 1200 })
await tab.goto(origin + '/')
await tab.evaluate(() => Promise.all([...document.fonts].map((f) => f.load())))

const withTimeout = (p, ms) => Promise.race([p, new Promise((ok) => setTimeout(() => ok({ err: `timeout after ${ms} ms` }), ms))])
async function shoot(markup, w, name) {
  const box = await tab.evaluate((m, w) => show(m, w), markup, w)
  if (!box) return null
  await tab.evaluate(() => document.fonts.ready)
  const el = await tab.$('#stage')
  const png = await el.screenshot({ encoding: 'base64' })
  writeFileSync(join(out, 'png', name), Buffer.from(png, 'base64'))
  return { ...box, png: 'data:image/png;base64,' + png }
}

const results = []
for (let i = 0; i < files.length; i++) {
  const src = readFileSync(files[i], 'utf8')
  const r = { file: relative(root, files[i]), kind: kind(src), goErr: goIndex[i].err || '', goMs: goIndex[i].Ms ?? goIndex[i].ms }
  const t0 = Date.now()
  const js = await withTimeout(tab.evaluate((s) => renderJS(s), src), 30000)
  r.jsMs = Date.now() - t0
  r.jsErr = js.err || ''
  let a = null
  let b = null
  if (js.svg) writeFileSync(join(out, 'js', `${i}.svg`), js.svg)
  if (js.svg) a = await shoot(js.svg, 0, `${i}.js.png`)
  if (!r.goErr) b = await shoot(readFileSync(join(out, 'go', `${i}.svg`), 'utf8'), a ? Math.min(a.w, 1600) : 0, `${i}.go.png`)
  if (js.svg && !a) r.jsErr = 'no view box'
  if (!r.goErr && !b) r.goErr = 'no view box'
  if (a && b) {
    const c = await tab.evaluate((x, y) => compare(x, y), a.png, b.png)
    writeFileSync(join(out, 'png', `${i}.diff.png`), Buffer.from(c.diff.split(',')[1], 'base64'))
    r.pixel = c.pixel
    r.size = Math.max(Math.abs(a.w - b.w) / a.w, Math.abs(a.h - b.h) / a.h)
    r.js = [a.w, a.h]
    r.go = [b.w, b.h]
    const left = [...a.texts]
    r.extraTexts = []
    for (const t of b.texts) {
      const k = left.indexOf(t)
      if (k >= 0) left.splice(k, 1)
      else r.extraTexts.push(t)
    }
    r.missingTexts = left
  }
  r.status = a && b ? 'both' : !a && !b ? 'neither' : a ? 'only mermaid.js' : 'only ours'
  r.score = r.status === 'both' ? Math.max(r.pixel, r.size) : r.status === 'neither' ? 0 : 1
  r.index = i
  results.push(r)
  if (i % 50 === 49) console.error(`${i + 1}/${files.length}`)
}
await browser.close()
server.close()

writeFileSync(join(out, 'results.json'), JSON.stringify(results, null, 1))
writeFileSync(join(out, 'report.html'), report(results))
console.error(`report: ${join(out, 'report.html')}`)

function esc(s) {
  return String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c])
}
function pct(x) {
  return x === undefined ? '' : (100 * x).toFixed(1) + '%'
}
function report(rs) {
  const byKind = {}
  for (const r of rs) (byKind[r.kind] ??= []).push(r)
  const summary = Object.entries(byKind)
    .sort()
    .map(([k, l]) => {
      const both = l.filter((r) => r.status === 'both')
      const mean = both.length ? both.reduce((s, r) => s + r.score, 0) / both.length : undefined
      const n = (s) => l.filter((r) => r.status === s).length
      return `<tr><td>${esc(k)}</td><td>${l.length}</td><td>${both.length}</td><td>${n('only mermaid.js')}</td><td>${n('only ours')}</td><td>${n('neither')}</td><td>${pct(mean)}</td></tr>`
    })
    .join('\n')
  const rows = [...rs]
    .sort((a, b) => b.score - a.score)
    .map(
      (r) => `<tr id="d${r.index}"><td><b>${esc(r.file)}</b><br>${esc(r.kind)} · ${r.status}<br>score ${pct(r.score)} (pixels ${pct(r.pixel)}, size ${pct(r.size)})
${r.js ? `<br>mermaid.js ${r.js.map((v) => v.toFixed(1)).join('×')}, ours ${r.go.map((v) => v.toFixed(1)).join('×')}` : ''}
${r.jsErr ? `<br><i>mermaid.js: ${esc(r.jsErr)}</i>` : ''}${r.goErr ? `<br><i>ours: ${esc(r.goErr)}</i>` : ''}
${r.missingTexts?.length ? `<br>words only in mermaid.js: ${esc(r.missingTexts.slice(0, 12).join(' '))}` : ''}
${r.extraTexts?.length ? `<br>words only in ours: ${esc(r.extraTexts.slice(0, 12).join(' '))}` : ''}
<br>${r.jsMs} ms / ${r.goMs?.toFixed?.(1) ?? ''} ms</td>
<td>${r.status !== 'only ours' && r.status !== 'neither' ? `<img loading="lazy" src="png/${r.index}.js.png">` : ''}</td>
<td>${r.status !== 'only mermaid.js' && r.status !== 'neither' ? `<img loading="lazy" src="png/${r.index}.go.png">` : ''}</td>
<td>${r.status === 'both' ? `<img loading="lazy" src="png/${r.index}.diff.png">` : ''}</td></tr>`,
    )
    .join('\n')
  return `<!DOCTYPE html><html><head><meta charset="utf-8"><title>mermaidlab</title><style>
body{font:13px sans-serif;margin:1em}table{border-collapse:collapse}td,th{border:1px solid #ccc;padding:4px;vertical-align:top}
td img{max-width:420px;max-height:420px}td:first-child{max-width:320px;word-break:break-word}</style></head><body>
<h1>internal/mermaid against mermaid.js 12.2.0</h1>
<p>${rs.length} diagrams. Score: the larger of the share of inked 4×4 blocks that differ (both drawn at mermaid.js's width) and the relative difference of the view boxes. Columns: mermaid.js, ours, differences in red over mermaid.js.</p>
<table><tr><th>kind</th><th>diagrams</th><th>both drew</th><th>only mermaid.js</th><th>only ours</th><th>neither</th><th>mean score</th></tr>${summary}</table>
<h2>Worst first</h2><table>${rows}</table></body></html>`
}
