import { open, local, remote, phone, manyFilms, manyShows, library, wait, sideways, shots } from './h.mjs'
const b = await open()
const base = { movies: manyFilms(50), shows: manyShows(5), home: { continue: [], nextUp: [] } }
const where = (p) => p.evaluate(() => { const e = document.activeElement; return e === document.body ? 'BODY' : `${e.tagName.toLowerCase()} "${(e.textContent || e.id || '').replace(/\s+/g, ' ').slice(0, 40)}"` })
const said = (p) => p.evaluate(() => Array.from(document.querySelectorAll('.panel [role=status] .say, .panel [role=alert]'), (e) => `${e.getAttribute('role') || 'status'}: ${e.textContent}`).join(' / '))
async function pretendSettings(c, s) {
  const json = (r, v, status = 200) => r.fulfill({ status, json: v })
  await c.route((u) => u.pathname === '/api/settings', (r) => json(r, s.settings))
  await c.route((u) => u.pathname === '/api/settings/tmdb', async (r) => { await wait(300); const k = r.request().postDataJSON().key; if (!k) { s.settings.tmdbKeySaved = false; return json(r, { ok: true }) } if (k === 'good') { s.settings.tmdbKeySaved = true; return json(r, { ok: true }) } return json(r, { error: 'TMDB does not accept this key. Check that it was copied whole.' }, 400) })
  await c.route((u) => u.pathname === '/api/update', (r) => json(r, s.update))
  await c.route((u) => u.pathname === '/api/update/check', async (r) => { await wait(200); return json(r, { ...s.update, ...(s.check || {}) }) })
  await c.route((u) => u.pathname === '/api/update/install', async (r) => { await wait(200); if (/anyway/.test(r.request().url())) return json(r, { ok: true }); return json(r, { error: 'Someone is watching: Northbound on a phone. Installing now stops their film.' }, 409) })
  await c.route((u) => u.pathname === '/api/update/undo', async (r) => { await wait(200); return json(r, { error: 'Could not go back: the older version is gone.' }, 500) })
  await c.route((u) => u.pathname === '/api/settings/auto-update', (r) => json(r, { ok: true }))
}
const settings = () => ({ tmdbKeySaved: false, online: true, lookups: { on: true, running: false, pending: 0, found: 12, notFound: 3 } })
const update = (o = {}) => ({ supported: true, current: 'v0.3.1', available: 'v0.4.0', waiting: false, watching: [], auto: true, canUndo: true, lastFrom: 'v0.3.0', lastResult: 'ok', lastTo: 'v0.3.1', checking: false, installing: false, problem: '', ...o })
// F23: what Shift+Tab hides under the heading of the drawer
for (const [name, o] of [['320x568', { viewport: { width: 320, height: 568 }, base: local }], ['640x700', { viewport: { width: 640, height: 700 } }], ['320x256 (400 %)', { viewport: { width: 320, height: 256 } }], ['360x200 (400 %, low)', { viewport: { width: 360, height: 200 } }], ['390x844', { viewport: { width: 390, height: 844 } }], ['844x340', { viewport: { width: 844, height: 340 } }], ['1440x900', { viewport: { width: 1440, height: 900 } }], ['960x540 TV', { viewport: { width: 960, height: 540 }, deviceScaleFactor: 2, userAgent: 'Mozilla/5.0 (SMART-TV; Linux; Tizen 7.0) AppleWebKit/537.36 (KHTML, like Gecko) Version/7.0 Chrome/94.0.4606.31 TV Safari/537.36' }]]) {
  for (const saved of [false, true]) {
    const s = { settings: { ...settings(), tmdbKeySaved: saved }, update: update() }
    const c = await b.context({ ...o, mock: base }); await pretendSettings(c, s)
    const p = await c.newPage(); await p.goto(c.base); await library(p)
    await p.focus('#open-settings'); await p.keyboard.press('Enter'); await p.waitForSelector('[data-testid=updates]'); await wait(200)
    const list = []
    const see = () => p.evaluate(() => {
      const e = document.activeElement; if (e === document.body) return ['BODY', 0]
      const r = (e.closest('label') || e).getBoundingClientRect(), head = document.querySelector('.panel-head')
      const inside = e.closest('.panel') && !e.closest('.panel-head')
      let top = 0
      if (inside && getComputedStyle(head).position === 'sticky') top = Math.max(0, head.getBoundingClientRect().bottom)
      if (!e.closest('.panel') && document.querySelector('.switch-bar') && !e.closest('.switch-bar') && document.querySelector('.switch-bar').getBoundingClientRect().top <= 1) top = document.querySelector('.switch-bar').getBoundingClientRect().bottom
      const seen = Math.max(0, Math.min(r.bottom, innerHeight) - Math.max(r.top, top)) / Math.min(r.height, innerHeight - top)
      return [(e.textContent || e.id).replace(/\s+/g, ' ').slice(0, 22), Math.round(seen * 100), !!e.closest('.panel')]
    })
    let guard = 0
    do { await p.keyboard.press('Tab'); await wait(70); list.push(['down', ...(await see())]) } while (list[list.length - 1][3] !== false && guard++ < 40)
    for (let i = 0; i < guard + 2; i++) { await p.keyboard.press('Shift+Tab'); await wait(70); list.push(['up', ...(await see())]) }
    const bad = list.filter((x) => x[2] < 98)
    console.log(`${name}, key ${saved ? 'saved' : 'not saved'}: ${list.length} stops, ${bad.length ? '<<< hidden: ' + bad.map((x) => `${x[0]} "${x[1]}" ${x[2]} %`).join('; ') : 'all wholly in view'}; sideways ${await sideways(p)}`)
    await c.close()
  }
}
await b.close()
