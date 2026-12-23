// A page of another origin plays our films in a real Chromium: the nearest
// thing here to the page a Cast device runs, which is Chromium too.
import http from 'node:http'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
const require = createRequire('/home/user/Local-media-project/e2e/run.mjs')
const { chromium } = require('playwright')
const hlsjs = readFileSync('/home/user/Local-media-project/web/node_modules/hls.js/dist/hls.min.js')
const W = '/tmp/claude-0/s/468649698126/scratchpad/casting-own-side'

const asked = [] // what the server is asked, seen by a relay in between
function relay(to) {
  return new Promise((done) => {
    const s = http.createServer((q, a) => {
      asked.push(`${q.method} ${q.url.split('?')[0].replace(/[0-9a-f]{32}/g, '...')}${q.headers.range ? ' (' + q.headers.range + ')' : ''}`)
      const r = http.request({ host: '127.0.0.1', port: to, path: q.url, method: q.method, headers: { ...q.headers, host: '127.0.0.1:' + to } }, (b) => { a.writeHead(b.statusCode, b.headers); b.pipe(a) })
      r.on('error', () => a.destroy()); q.pipe(r)
    }).listen(0, '127.0.0.1', () => done(s))
  })
}
async function signedIn(port, setup) {
  let cookie = ''
  const ask = (method, path, body) => new Promise((done, bad) => {
    const r = http.request({ host: '127.0.0.1', port, path, method, headers: { 'X-Requested-With': 'localmedia', 'Content-Type': 'application/json', cookie } }, (a) => {
      for (const c of a.headers['set-cookie'] || []) cookie = c.split(';')[0]
      let t = ''; a.on('data', (d) => (t += d)); a.on('end', () => done(JSON.parse(t || 'null')))
    }); r.on('error', bad); r.end(body ? JSON.stringify(body) : undefined)
  })
  if (setup) await ask('POST', '/api/setup', { name: 'tester', password: 'a long test password', folder: W + '/films/Films' })
  await ask('POST', '/api/login', { name: 'tester', password: 'a long test password' })
  await ask('POST', '/api/capabilities', { hls: true, containers: { mp4: true }, video: { h264: true }, audio: { aac: true, mp3: true } })
  const items = (await ask('GET', '/api/movies')).items
  return (title) => ask('POST', `/api/items/${items.find((i) => i.title === title).id}/play`, {})
}
const site = http.createServer((q, a) => {
  if (q.url === '/hls.js') { a.writeHead(200, { 'Content-Type': 'text/javascript' }); a.end(hlsjs); return }
  a.writeHead(200, { 'Content-Type': 'text/html' }); a.end('<!doctype html><script src="/hls.js"></script><body>receiver')
}).listen(0, '127.0.0.1')
await new Promise((r) => site.once('listening', r))
const browser = await chromium.launch()
console.log('Chromium', browser.version())
for (const [name, port, setup] of [['the program as it is', 18391, false], ['with the changes', 18392, true]]) {
  const play = await signedIn(port, setup)
  await new Promise((r) => setTimeout(r, setup ? 5000 : 0))
  const s = await relay(port), base = `http://127.0.0.1:${s.address().port}`
  const page = await browser.newPage()
  await page.goto(`http://127.0.0.1:${site.address().port}/`)
  console.log('\n' + name)
  for (const title of ['Repackaged Film', 'Old Film', 'Direct Film']) {
    const p = await play(title); asked.length = 0
    const got = await page.evaluate(async ({ url, chunks, track }) => {
      const v = document.createElement('video'); v.muted = true; document.body.append(v)
      const errors = []
      if (track) { v.crossOrigin = 'anonymous'; const t = document.createElement('track'); t.src = track; t.default = true; t.kind = 'subtitles'; t.onerror = () => errors.push('subtitle refused'); v.append(t) }
      v.onerror = () => errors.push('film: ' + v.error?.message)
      if (chunks) { const h = new Hls(); h.on(Hls.Events.ERROR, (_, d) => errors.push(d.details + (d.fatal ? ' (fatal)' : ''))); h.loadSource(url); h.attachMedia(v) } else v.src = url
      const until = (f) => new Promise((r) => { const b = Date.now(); const i = setInterval(() => { if (f() || Date.now() - b > 8000) { clearInterval(i); r() } }, 50) })
      v.play().catch(() => {}); await until(() => v.currentTime > 1 || errors.some((e) => /fatal|film/.test(e)))
      const first = v.currentTime
      if (first > 1) { v.currentTime = 45; await until(() => v.currentTime > 46) }
      const out = { playsFrom0: first > 1, playsAfterJumpTo45: v.currentTime > 46, size: `${v.videoWidth}x${v.videoHeight}`, lines: v.textTracks[0]?.cues?.length ?? null, errors: [...new Set(errors)] }
      v.pause(); v.removeAttribute('src'); v.remove(); return out
    }, { url: base + p.url, chunks: !!p.hls, track: p.subtitles[0] && base + (p.subtitles[0].tvUrl || p.subtitles[0].url) })
    console.log(' ', title, p.plan.method, JSON.stringify(got)); console.log('     asked:', [...new Set(asked)].slice(0, 7).join(', '))
  }
  const u = (await play('Direct Film')).url; asked.length = 0
  console.log('  a part asked for by a page elsewhere:', await page.evaluate((u) => fetch(u, { headers: { Range: 'bytes=0-9' } }).then((r) => r.status + ' ' + r.headers.get('Content-Range'), (e) => 'refused: ' + e.message), base + u), '| asked:', asked.join(', '))
  asked.length = 0
  console.log('  the same with a range older rules ask leave for:', await page.evaluate((u) => fetch(u, { headers: { Range: 'bytes=0-9,20-29' } }).then((r) => r.status, (e) => 'refused: ' + e.message), base + u), '| asked:', asked.join(', '))
  await page.close(); s.close()
}
await browser.close(); site.close()
