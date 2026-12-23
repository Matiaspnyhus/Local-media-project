// A phone on its side: the player (short and long name), the show page, the
// first screen and the "does not play" page. And the player in low windows.
import { open, local, remote, settle, rect, sideways, shots, phone, wait } from './h.mjs'
const b = await open()
const LONG = "The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice"
const c0 = await b.context({})
const get = async (path) => (await c0.request.get(local + path)).json()
const movies = (await get('/api/movies')).items
const shows = (await get('/api/shows')).shows
const film = (t) => movies.find((m) => m.title === t).id
const show = (t) => shows.find((m) => m.title === t).id
const part = process.argv[2] || 'all'
const sizes = [[844, 338], [844, 340], [844, 390], [667, 325], [667, 331], [740, 360], [812, 325], [852, 341], [932, 378], [932, 380], [568, 280], [568, 320]]
if (part === 'all' || part === 'player') {
  console.log('PLAYER on its side (title bar .. picture .. end), window height')
  for (const [t, name] of [['short', 'The Last Ferry to Skarholm'], ['mid', 'Everyone at the Table Is Lying'], ['long', LONG]]) {
    const c = await b.context({ base: remote, viewport: { width: 390, height: 664 }, ...phone })
    const p = await c.newPage()
    await p.goto(`${remote}/watch/${film(name)}`)
    await p.waitForSelector('video')
    await settle(p)
    for (const [width, height] of sizes) {
      await p.setViewportSize({ width, height })
      await wait(120)
      const s = await rect(p, '.screen')
      const y = await p.evaluate(() => scrollY)
      const v = await p.evaluate(() => { const v = document.querySelector('video'); const r = v.getBoundingClientRect(); const k = Math.min(r.width / v.videoWidth, r.height / v.videoHeight); return `${Math.round(v.videoWidth * k)}x${Math.round(v.videoHeight * k)}` })
      console.log(`${t.padEnd(5)} ${width}x${height}: picture ${s.y + y}..${s.bottom + y} of ${height} ${s.bottom + y <= height ? 'ok' : 'CUT ' + Math.round(s.bottom + y - height)}, drawn ${v}, sideways ${await sideways(p)}`)
    }
    await c.close()
  }
}
if (part === 'all' || part === 'show') {
  console.log('SHOW page on its side: gap between cover and board; wash')
  for (const t of ['The Tide Office', 'Northbound', 'Allotment Wars'])
    for (const [width, height] of [[667, 325], [667, 375], [740, 360], [844, 338], [844, 390], [932, 378], [956, 440], [390, 664], [768, 1024], [1440, 900]]) {
      const c = await b.context({ base: remote, viewport: { width, height }, ...phone })
      const p = await c.newPage()
      await p.goto(`${remote}/show/${show(t)}`)
      await p.waitForSelector('.show-page')
      await settle(p)
      const r = await p.evaluate(() => {
        const cover = document.querySelector('.show-cover > .cover').getBoundingClientRect()
        const box = document.querySelector('.show-cover')
        const board = getComputedStyle(box, '::after')
        const br = box.getBoundingClientRect()
        const play = document.querySelector('.play-next').getBoundingClientRect()
        const wash = document.querySelector('.wash').getBoundingClientRect()
        const words = document.querySelector('.show-words').getBoundingClientRect()
        return { gap: +(br.bottom - cover.bottom).toFixed(1), board: [Math.round(br.left + parseFloat(board.left)), Math.round(br.right - parseFloat(board.right))], play: [Math.round(play.top), Math.round(play.bottom)], wash: [Math.round(wash.left), Math.round(wash.right), Math.round(wash.top), Math.round(wash.bottom)], words: Math.round(words.left) }
      })
      console.log(`${t.padEnd(16)} ${width}x${height}: gap ${r.gap}, board ${r.board}, words from ${r.words}, wash ${r.wash}, play ${r.play} ${r.play[1] <= height ? 'in view' : 'BELOW'}; sideways ${await sideways(p)}`)
      if ((width === 844 && height === 338) || (width === 667 && height === 325)) await p.screenshot({ path: `${shots}/side-show-${t.split(' ')[0]}-${width}.png` })
      await c.close()
    }
}
if (part === 'all' || part === 'home') {
  console.log('FIRST SCREEN on its side')
  for (const [width, height] of [[844, 338], [852, 341], [932, 378], [812, 325], [667, 325], [667, 375], [568, 280], [568, 320], [740, 360], [915, 412]]) {
    const c = await b.context({ base: remote, viewport: { width, height }, ...phone })
    const p = await c.newPage()
    await p.goto(remote)
    await p.waitForSelector('.switch-bar')
    await settle(p)
    const r = await p.evaluate(() => {
      const go = document.querySelector('.go').getBoundingClientRect()
      const tops = Array.from(document.querySelectorAll('.now section:first-child .cover'), (e) => Math.round(e.getBoundingClientRect().top))
      const edge = (s) => { const e = document.querySelector(s); return e && Math.round(e.getBoundingClientRect().right) }
      const small = Array.from(document.querySelectorAll('button, a, input, select')).filter((e) => { const r = e.getBoundingClientRect(); return r.width && (r.height < 43.5 || r.width < 43.5) && r.top < 2000 }).map((e) => `${e.textContent.slice(0, 20)} ${Math.round(e.getBoundingClientRect().width)}x${Math.round(e.getBoundingClientRect().height)}`)
      return { go: [Math.round(go.top), Math.round(go.bottom), Math.round(go.width)], tops, search: edge('.search'), tools: edge('.tools'), cover: Math.round(document.querySelector('.now .cover').getBoundingClientRect().width), page: document.documentElement.scrollHeight, small }
    })
    console.log(`${width}x${height}: Carry on ${r.go[0]}-${r.go[1]} ${r.go[1] <= height ? 'in view' : 'BELOW'} (${r.go[2]} wide), covers ${r.cover} at ${r.tops}, search ends ${r.search}, tools end ${r.tools}, page ${r.page}, sideways ${await sideways(p)}, small: ${r.small}`)
    await p.screenshot({ path: `${shots}/side-home-${width}x${height}.png` })
    await c.close()
  }
  console.log('DOES NOT PLAY page on its side')
  for (const [width, height] of [[667, 325], [844, 338], [568, 280]]) {
    const c = await b.context({ base: remote, viewport: { width, height }, ...phone })
    const p = await c.newPage()
    await p.goto(`${remote}/watch/${film('The Glass Orchard')}`)
    await p.waitForSelector('.unplayable')
    await settle(p)
    const r = await rect(p, '[data-testid=open-elsewhere]')
    console.log(`${width}x${height}: main button ${r.y}-${r.bottom} ${r.bottom <= height ? 'in view' : 'BELOW'}, sideways ${await sideways(p)}`)
    await p.screenshot({ path: `${shots}/side-unplayable-${width}.png` })
    await c.close()
  }
}
if (part === 'all' || part === 'low') {
  console.log('PLAYER in laptop windows and tablets')
  for (const [name, t] of [['Everyone at the Table Is Lying', 'mid'], [LONG, 'long']])
    for (const [width, height] of [[1280, 580], [1366, 625], [1536, 730], [1440, 900], [1920, 950], [1024, 700], [1024, 768], [768, 1024], [820, 1180], [1280, 720], [1100, 500], [1920, 1080]]) {
      const c = await b.context({ viewport: { width, height } })
      const p = await c.newPage()
      await p.goto(`${local}/watch/${film(name)}`)
      await p.waitForSelector('video')
      await settle(p)
      const s = await rect(p, '.screen')
      const f = await rect(p, '.controls')
      const lists = await p.evaluate(() => Array.from(document.querySelectorAll('.picked-words'), (e) => `${Math.round(e.getBoundingClientRect().width)}x${Math.round(e.getBoundingClientRect().height)}`))
      console.log(`${t.padEnd(4)} ${width}x${height}: picture ${Math.round(s.w)}x${Math.round(s.h)} (${Math.round((s.w * s.h) / (width * height) * 100)} % of window), ${s.y}..${s.bottom} ${s.bottom <= height ? 'ok' : 'CUT'}, controls end ${f.bottom} ${f.bottom <= height ? 'in view' : 'below'}, lists ${lists}, sideways ${await sideways(p)}`)
      if (t === 'mid' && width === 1280 && height === 580) await p.screenshot({ path: `${shots}/low-player-1280x580.png` })
      await c.close()
    }
}
await b.close()
