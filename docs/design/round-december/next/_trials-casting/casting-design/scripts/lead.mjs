// Own check: do today's real chunks, behind ONE main list with subtitles in it,
// play in both kinds of player that a page on another address uses (Shaka
// 4.15.56, which Google Cast's player uses now, and hls.js), and are picture
// and subtitles in step there? The film is black with a white flash at 7, 19
// and 31 s, and its subtitles start at the same moments.
import http from 'node:http'
import { readFileSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
const require = createRequire('/home/user/Local-media-project/e2e/run.mjs')
const { chromium } = require('playwright')
const S = '/tmp/claude-0/s/468649698126/scratchpad'
const SHAKA = readFileSync(S + '/cast-by-pc/exp-shaka/pkg/package/dist/shaka-player.compiled.js')
const HLS = readFileSync('/home/user/Local-media-project/.claude/worktrees/jump/web/node_modules/hls.js/dist/hls.min.js')
const ONE = '/home/user/Local-media-project/.claude/worktrees/jump/web/node_modules/hls.js/package.json'
const APP = 28601, WAY = 28602, SITE = 28603
let cookie = ''
const raw = (method, path, body, more = {}) => new Promise((done, bad) => {
  const r = http.request({ host: '127.0.0.1', port: APP, path, method, headers: { ...(method === 'GET' ? {} : { 'X-Requested-With': 'localmedia', 'Content-Type': 'application/json' }), cookie, ...more } }, (a) => {
    for (const c of a.headers['set-cookie'] || []) cookie = c.split(';')[0]
    const t = []; a.on('data', (d) => t.push(d)); a.on('end', () => done({ status: a.statusCode, headers: a.headers, body: Buffer.concat(t) }))
  }); r.on('error', bad); r.end(body ? JSON.stringify(body) : undefined)
})
const ask = async (...a) => JSON.parse((await raw(...a)).body.toString() || 'null')
const wait = (ms) => new Promise((r) => setTimeout(r, ms))
const who = { name: 'tester', password: 'a long test password' }
if ((await raw('POST', '/api/login', who)).status !== 200) {
  console.log('setup', JSON.stringify(await ask('POST', '/api/setup', { ...who, folder: S + '/casting-design/lead/Films' })))
  await raw('POST', '/api/login', who); await wait(6000)
}
await raw('POST', '/api/capabilities', { hls: true, containers: { mp4: true }, video: { h264: true }, audio: { aac: true }, tall: {} })
const items = (await ask('GET', '/api/movies')).items
const film = items.find((i) => i.title === 'Trimmed Clip')
const p = await ask('POST', `/api/items/${film.id}/play`, {})
console.log('plan', p.plan.method, '| address', p.url.replace(/[0-9a-f]{20,}/, '...'), '| ahead', p.clockAheadMs, '| subtitles', JSON.stringify(p.subtitles.map((s) => ({ ...s, url: s.url.replace(/[0-9a-f]{20,}/g, '...') }))))
const base = p.url.replace(/index\.m3u8$/, '')
const init = (await raw('GET', base + 'init.mp4')).body
const at = init.indexOf('avcC'), codec = 'avc1.' + init.subarray(at + 5, at + 8).toString('hex')
console.log('named in the header:', codec)
const plain = (await raw('GET', p.subtitles[0].url.replace(/\?.*$/, ''))).body.toString()
const seg0 = (await raw('GET', base + 'seg-0.m4s')).body
const box = (b, n, k) => { let i = -1; for (let j = 0; j <= k; j++) i = b.indexOf(n, i + 1); return i }
const scale = init.readUInt32BE(box(init, 'mdhd', 0) + 4 + 4 + (init[box(init, 'mdhd', 0) + 4] ? 16 : 8))
const f = box(seg0, 'tfdt', 0), first = seg0[f + 4] ? Number(seg0.readBigUInt64BE(f + 8)) : seg0.readUInt32BE(f + 8)
const shift = 1000 * first / scale
console.log('the first picture stands at', shift.toFixed(1), 'ms on the chunks\' own clock; edit list', init.indexOf('elst') > 0)
const moved = (await raw('GET', p.subtitles[0].url)).body.toString()
const ahead = p.clockAheadMs
console.log('first caption, unmoved:', (plain.match(/[0-9:.]+ --> [0-9:.]+/)||[])[0], '| moved for a player whose clock runs ahead:', (moved.match(/[0-9:.]+ --> [0-9:.]+/)||[])[0])
const clocked = plain.replace(/^WEBVTT[^\n]*\n/, (l) => l + `X-TIMESTAMP-MAP=MPEGTS:${Math.round(90 * (1000 + ahead))},LOCAL:00:00:00.000\n`)
const long = (await raw('GET', p.url)).body.toString()
const total = [...long.matchAll(/#EXTINF:([\d.]+)/g)].reduce((a, m) => a + Number(m[1]), 0)
const main = (o = {}) => '#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-INDEPENDENT-SEGMENTS\n' +
  (o.noText ? '' : '#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID="subs",NAME="English",LANGUAGE="en",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO,URI="sub-1.m3u8"\n') +
  `#EXT-X-STREAM-INF:BANDWIDTH=2000000,CODECS="${codec},mp4a.40.2",RESOLUTION=640x360,FRAME-RATE=24.000${o.noText ? '' : ',SUBTITLES="subs"'},CLOSED-CAPTIONS=NONE\nindex.m3u8\n`
const asked = []
const way = http.createServer(async (q, a) => {
  const u = new URL(q.url, 'http://x'), name = u.pathname.split('/').pop(), dir = u.pathname.split('/')[1]
  asked.push(`${q.method} ${name}${q.headers.range ? ' ' + q.headers.range : ''}`)
  const h = { 'Access-Control-Allow-Origin': '*', 'Cache-Control': 'no-store' }
  const say = (type, b) => { a.writeHead(200, { ...h, 'Content-Type': type, 'Content-Length': Buffer.byteLength(b) }); a.end(b) }
  if (name === 'main.m3u8') return say('application/vnd.apple.mpegurl', main({ noText: dir === 'bare' }))
  if (name === 'sub-1.m3u8') return say('application/vnd.apple.mpegurl', `#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:${Math.ceil(total)}\n#EXT-X-MEDIA-SEQUENCE:0\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXTINF:${total.toFixed(3)},\nsub-1.vtt?clock=1\n#EXT-X-ENDLIST\n`)
  if (name === 'sub-1.vtt') return say('text/vtt; charset=utf-8', u.searchParams.get('clock') ? clocked : moved)
  const b = await raw('GET', base + name)
  a.writeHead(b.status, { ...h, 'Content-Type': b.headers['content-type'], 'Content-Length': b.body.length }); a.end(b.body)
}).listen(WAY, '127.0.0.1')
const site = http.createServer((q, a) => {
  const js = { '/shaka.js': SHAKA, '/hls.js': HLS }[q.url]
  a.writeHead(200, { 'Content-Type': js ? 'text/javascript' : 'text/html' })
  a.end(js || '<!doctype html><video id=v muted playsinline width=320></video><script src=/shaka.js></script><script src=/hls.js></script>')
}).listen(SITE, '127.0.0.1')
await wait(200)
const browser = await chromium.launch({ args: ['--autoplay-policy=no-user-gesture-required'] })
console.log('Chromium', browser.version(), '| hls.js', JSON.parse(readFileSync(ONE)).version)
const look = async (kind, opt) => {
  asked.length = 0
  const page = await browser.newPage()
  await page.goto(`http://127.0.0.1:${SITE}/`)
  const got = await page.evaluate(async ({ kind, opt }) => {
    const v = document.getElementById('v'), out = { errors: [] }, wait = (ms) => new Promise((r) => setTimeout(r, ms))
    const until = async (f, ms) => { const b = performance.now(); while (!f() && performance.now() - b < ms) await wait(40); return Math.round(performance.now() - b) }
    let pl, h
    if (kind === 'shaka') {
      out.version = shaka.Player.version
      pl = new shaka.Player(); await pl.attach(v)
      pl.addEventListener('error', (e) => out.errors.push([e.detail.category, e.detail.code]))
      try { await Promise.race([pl.load(opt.url, opt.from), new Promise((_, no) => setTimeout(() => no({ category: 'no answer', code: '12 s' }), 12000))]) } catch (e) { out.errors.push([e.category, e.code]); return out }
      if (opt.outside) { const t = await pl.addTextTrackAsync(opt.outside, 'en', 'subtitles', 'text/vtt'); pl.selectTextTrack(t) }
      else if (pl.getTextTracks().length) pl.selectTextTrack(pl.getTextTracks()[0])
      if (pl.setTextTrackVisibility) await pl.setTextTrackVisibility(true)
      out.offered = pl.getTextTracks().map((t) => t.label || t.originalTextId || t.language)
    } else {
      h = new Hls({ enableWorker: false }); h.on(Hls.Events.ERROR, (_, d) => out.errors.push(d.details + (d.fatal ? ' fatal' : '')))
      h.loadSource(opt.url); h.attachMedia(v); if (opt.from) h.config.startPosition = opt.from
      await until(() => v.readyState >= 3 || out.errors.some((e) => /fatal/.test(e)), 9000)
      if (h.subtitleTracks.length) { h.subtitleDisplay = true; h.subtitleTrack = 0 }
      out.offered = h.subtitleTracks.map((s) => s.name)
    }
    out.startsAt = +v.currentTime.toFixed(2)
    if (v.readyState < 2 && out.errors.length) return out
    await Promise.race([v.play(), wait(12000)]).catch((e) => out.errors.push('play: ' + e.message)); out.toPictureMs = await until(() => v.currentTime > (opt.from || 0) + 0.3, 8000)
    v.pause()
    const c = document.createElement('canvas'); c.width = 32; c.height = 18; const g = c.getContext('2d', { willReadFrequently: true })
    const white = async (t) => { const s = new Promise((r) => v.addEventListener('seeked', r, { once: true })); v.currentTime = t; await Promise.race([s, wait(6000)]); await wait(60); g.drawImage(v, 0, 0, 32, 18); const d = g.getImageData(0, 0, 32, 18).data; let n = 0; for (let i = 0; i < d.length; i += 4) n += d[i]; return n / (d.length / 4) > 128 }
    // Where the flash at 19 s begins and ends on this player's clock.
    let from = null, to = null; for (let t = 18.9; t < 19.75; t += 0.025) { const w = await white(t); if (w && from === null) from = +t.toFixed(3); if (!w && from !== null) { to = +t.toFixed(3); break } } out.whiteFrom = from; out.whiteTo = to
    await until(() => [...v.textTracks].some((t) => t.cues?.length) || (pl && document.querySelector('.shaka-text-container')), 1500)
    out.cues = [...v.textTracks].flatMap((t) => [...(t.cues || [])].map((q) => [+q.startTime.toFixed(3), +q.endTime.toFixed(3), q.text]))
    out.length = +v.duration.toFixed(3); out.size = v.videoWidth + 'x' + v.videoHeight
    return out
  }, { kind, opt })
  console.log(`\n== ${opt.name}`); console.log(JSON.stringify(got)); console.log('   asked for:', [...new Set(asked)].join(', '))
  await page.close()
}
const u = `http://127.0.0.1:${WAY}`
try {
  await look('shaka', { name: 'Shaka: the main list, its own subtitles (clock line 90 x (1000 + lead))', url: `${u}/with/main.m3u8` })
  await look('shaka', { name: 'Shaka: subtitles named outside, moved by the lead, start at 13 s', url: `${u}/with/main.m3u8`, outside: `${u}/with/sub-1.vtt`, from: 13 })
  await look('hls', { name: 'hls.js: the main list, its own subtitles', url: `${u}/with/main.m3u8` })
} finally { await browser.close(); way.close(); site.close(); way.closeAllConnections(); site.closeAllConnections() }
