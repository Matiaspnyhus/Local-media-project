// Photographs every screen of the app, at the size of a PC, a phone and a
// TV, so that two versions of its design can be compared side by side.
//
//   make build
//   node e2e/look.mjs --port 18601 --out /some/folder
//
//   --port <n>       the port to run the program on (18600)
//   --out <folder>   where the pictures go (a new folder, whose name is said)
//   --only <a,b>     only these screens; --list says which there are
//   --size <a,b>     only these sizes: pc, phone, tv
//   --scheme <s>     light (the default) or dark: what the device asks for
//   --agent <name>   what the browser calls itself, such as SMART-TV
//   --browser <b>    chromium (the default) or webkit, which is Safari's engine
//   --old            as Chromium 87 would show it, the oldest browser that has
//                    to work: without what that one does not know (older.mjs)
//   --bin <file>     another build of the program (./localmedia, or LOCALMEDIA_BIN)
//   --list           say which screens there are, and stop
//
// The pictures are called <size>-<screen>.png. The program is started with
// a data folder of its own and a made-up library (look-library.mjs), which
// is made once, in the system's folder for temporary files, and used again
// by later runs. Nothing is deleted: the pictures and data folders stay
// until the system clears its temporary files. TMPDIR says where that is.
//
// The program really runs, but a few of its answers are replaced on their
// way to the page, so that the pictures look like a home and say nothing
// about this machine: the folders listed during setup, the address and QR
// code for other devices, the link for another player, the version, and a
// new version that is ready to install. And what the page wants to
// remember (how far a film was watched, which sound was picked) is not
// passed on, so every picture is taken from the same state.
//
// A screen that cannot be photographed is reported and the rest go on; the
// run then ends with an error. A page that can be scrolled sideways, and an
// error in the page's own program, are reported as warnings.
import { spawn } from 'node:child_process'
import { existsSync, mkdirSync, mkdtempSync } from 'node:fs'
import { tmpdir, networkInterfaces } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { createRequire } from 'node:module'
import { parseArgs } from 'node:util'
import { films, makeLibrary } from './look-library.mjs'
import { olderCss, olderProgram } from './older.mjs'

const playwright = createRequire(import.meta.url)('playwright')
const here = dirname(fileURLToPath(import.meta.url))

const sizes = {
  pc: { viewport: { width: 1440, height: 900 } },
  phone: { viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true },
  tv: { viewport: { width: 1920, height: 1080 } },
}

// Every screen, in the order they are taken. "state" is what the program
// has to be in: new (nobody has set it up), empty (set up, no films) or
// full. "guest" is a browser that has not signed in.
const screens = {
  'setup': { state: 'new', guest: true, about: 'first-time setup as it opens', take: async (p) => { await setupOpens(p); return 'whole' } },
  'setup-filled': { state: 'new', guest: true, about: 'first-time setup, filled in and ready to finish', take: async (p) => {
    await setupOpens(p)
    await p.fill('#name', 'owner')
    await p.fill('#password', 'a good password')
    await p.locator('button', { hasText: 'Drive D:' }).click()
    await p.locator('button', { hasText: 'Films and shows' }).click()
    await p.waitForFunction(() => document.querySelector('#folder').value.endsWith('Films and shows'))
    return 'whole'
  } },
  'empty': { state: 'empty', about: 'the library when no films were found', take: (p) => p.waitForSelector('text=No video files were found') },
  'signin': { state: 'full', guest: true, about: 'sign-in', take: (p) => p.waitForSelector('text=Sign in to Local Media') },
  'signin-wrong': { state: 'full', guest: true, about: 'sign-in after a wrong password', take: async (p) => {
    await p.fill('#name', 'owner')
    await p.fill('#password', 'not the password')
    await p.locator('button[type=submit]').click()
    await p.waitForSelector('[role=alert]')
  } },
  'home': { state: 'full', about: 'the library as it opens', take: libraryOpens },
  'home-scrolled': { state: 'full', about: 'the library, one screen further down', take: async (p) => {
    await libraryOpens(p)
    await p.evaluate(() => window.scrollBy({ top: window.innerHeight * 0.9, behavior: 'instant' }))
  } },
  'home-whole': { state: 'full', about: 'the library from top to bottom in one picture', take: async (p) => { await libraryOpens(p); return 'whole' } },
  'home-keyboard': { state: 'full', about: 'the library with the keyboard (or a TV remote) on a film', take: async (p) => {
    await libraryOpens(p)
    await p.keyboard.press('Tab') // from here on the browser shows where the keyboard is
    await p.locator('button, a', { hasText: 'Cartographers in the Rain' }).first().focus()
    await p.evaluate(() => document.activeElement.scrollIntoView({ block: 'center', behavior: 'instant' }))
  } },
  'connect': { state: 'full', about: 'the panel "Open on another device"', take: async (p) => {
    await libraryOpens(p)
    await p.locator('button', { hasText: 'Open on another device' }).click()
    await p.waitForSelector('[data-testid=connect]')
  } },
  'shows': { state: 'full', about: 'the list of shows', take: async (p) => {
    await libraryOpens(p)
    await p.locator('button, a', { hasText: /^Shows \(\d+\)/ }).click()
    await p.locator('button, a', { hasText: 'Allotment Wars' }).first().waitFor()
    await p.evaluate(() => {
      const tab = Array.from(document.querySelectorAll('button, a')).find((e) => /^Shows \(/.test(e.textContent))
      window.scrollBy({ top: tab.getBoundingClientRect().top - 90, behavior: 'instant' })
    })
  } },
  'show': { state: 'full', about: "a show's own page", take: async (p) => {
    await p.goto(new URL('/show/' + (await idOf(p, 'shows', 'The Tide Office')), p.url()).href)
    await p.waitForSelector('text=The Man from the Ministry')
    return 'whole'
  } },
  'show-plain': { state: 'full', about: 'the page of a show without a poster or a description', take: async (p) => {
    await p.goto(new URL('/show/' + (await idOf(p, 'shows', 'Allotment Wars')), p.url()).href)
    await p.waitForSelector('text=Season 2')
  } },
  'search': { state: 'full', about: 'search with results', take: (p) => search(p, 'the') },
  'search-none': { state: 'full', about: 'search that finds nothing', take: (p) => search(p, 'submarine') },
  'player': { state: 'full', about: 'a film, paused, with sound and subtitles to choose', take: async (p) => { await playing(p, 'Everyone at the Table Is Lying', 2832, true) } },
  'player-how': { state: 'full', about: 'the same, whole page, with "Why is this converting?" open', take: async (p) => {
    await playing(p, 'Everyone at the Table Is Lying', 2832, true)
    await p.locator('[data-testid=how-playing] summary').click()
    return 'whole'
  } },
  'player-how-original': { state: 'full', about: 'a film sent as it is, whole page, with "How is this playing?" open', take: async (p) => {
    await playing(p, 'The Last Ferry to Skarholm', 1500)
    await p.locator('[data-testid=how-playing] summary').click()
    return 'whole'
  } },
  'player-elsewhere': { state: 'full', about: 'a film, whole page, with "Open in another player" pressed', take: async (p) => {
    await playing(p, 'The Last Ferry to Skarholm', 1500)
    await p.locator('[data-testid=open-elsewhere]').click()
    await p.waitForFunction(() => document.querySelector('[data-testid=elsewhere-offer]') || /Opened/.test(document.querySelector('[data-testid=elsewhere-said]').textContent))
    return 'whole'
  } },
  'unplayable': { state: 'full', about: 'a film this device cannot play and this PC cannot convert, as it does not say how long it is', take: async (p) => {
    await watch(p, 'The Glass Orchard')
    await p.waitForSelector('div[data-testid=play-problem]')
  } },
  'settings': { state: 'full', about: 'the settings as they open', take: settingsOpen },
  'settings-whole': { state: 'full', about: 'all of the settings in one picture', take: async (p) => {
    await settingsOpen(p)
    await p.locator('[data-testid=diagnostics] summary').click()
    return cards.map((c) => `[data-testid=${c}]`)
  } },
}
const cards = ['playback-card', 'settings', 'updates']

const { values: opt } = parseArgs({ options: {
  port: { type: 'string', default: '18600' }, out: { type: 'string' }, only: { type: 'string' }, size: { type: 'string' },
  scheme: { type: 'string', default: 'light' }, agent: { type: 'string' }, browser: { type: 'string', default: 'chromium' },
  bin: { type: 'string', default: process.env.LOCALMEDIA_BIN || join(here, '..', process.platform === 'win32' ? 'localmedia.exe' : 'localmedia') },
  list: { type: 'boolean' }, old: { type: 'boolean' },
} })
if (opt.list) {
  for (const [name, s] of Object.entries(screens)) console.log(name.padEnd(22) + s.about)
  process.exit(0)
}
const chosen = (given, from, what) => {
  const names = given ? given.split(',').map((s) => s.trim()).filter(Boolean) : Object.keys(from)
  for (const n of names) if (!from[n]) stop(`There is no ${what} called "${n}". There are: ${Object.keys(from).join(', ')}.`)
  return Object.keys(from).filter((n) => names.includes(n))
}
function stop(why) {
  console.error(why)
  process.exit(2)
}
const wantedScreens = chosen(opt.only, screens, 'screen')
const wantedSizes = chosen(opt.size, sizes, 'size')
if (!['chromium', 'webkit'].includes(opt.browser)) stop('--browser must be chromium or webkit.')
const port = Number(opt.port)
if (!Number.isInteger(port) || port < 1024 || port > 65535) stop('--port must be a number from 1024 to 65535.')
const bin = resolve(opt.bin)
if (!existsSync(bin)) stop(`The program is not at ${bin}. Build it first with "make build".`)
const out = opt.out ? resolve(opt.out) : mkdtempSync(join(tmpdir(), 'localmedia-look-'))
mkdirSync(out, { recursive: true })

const local = `http://localhost:${port}`
const lan = Object.values(networkInterfaces()).flat().find((a) => a && a.family === 'IPv4' && !a.internal)
// A phone and a TV reach the PC over the network, and the page is not quite
// the same there.
const addressOf = (size, state) => (size === 'pc' || state === 'new' || !lan ? local : `http://${lan.address}:${port}`)

// --- how each screen is reached -------------------------------------------

async function setupOpens(p) {
  await p.waitForSelector('#name')
  await p.locator('button', { hasText: 'Drive D:' }).waitFor()
}
async function libraryOpens(p) {
  await p.waitForSelector('text=Continue watching')
  await p.locator('button, a', { hasText: 'Quarry Road' }).first().waitFor()
}
async function search(p, words) {
  await libraryOpens(p)
  await p.fill('#search', words)
  await p.locator(words === 'the' ? 'text=Search results' : 'text=Nothing found for').waitFor()
}
async function settingsOpen(p) {
  await libraryOpens(p)
  await p.locator('button, a', { hasText: /^Settings$/ }).click()
  for (const c of cards) await p.waitForSelector(`[data-testid=${c}]`)
}
async function idOf(p, kind, title) {
  const got = await (await p.request.get(new URL('/api/' + kind, p.url()).href)).json()
  const it = (got.items || got.shows).find((x) => x.title === title)
  if (!it) throw new Error(`"${title}" is not in the library`)
  return it.id
}
async function watch(p, title) {
  await p.goto(new URL('/watch/' + (await idOf(p, 'movies', title)), p.url()).href)
}
// playing opens a film, waits until its picture is there, and stops it at
// one exact second.
async function playing(p, title, at, subtitles = false) {
  await watch(p, title)
  // Chromium is started with leave to play by itself. Safari's engine has
  // no such switch: it lets a film start without a press only in silence.
  const plays = () => p.waitForFunction((silent) => {
    const v = document.querySelector('video')
    if (!v || v.readyState < 1) return false
    if (silent) v.muted = true
    if (v.paused) v.play().catch(() => {})
    return v.readyState >= 3 && !v.seeking && v.currentTime > 0
  }, opt.browser === 'webkit', { timeout: 30000, polling: 200 })
  await plays()
  if (subtitles) await p.locator('[data-testid=pick-subtitles]').selectOption({ index: 1 })
  await p.evaluate((t) => {
    const v = document.querySelector('video')
    v.pause()
    v.muted = false
    v.currentTime = t
  }, at)
  await p.waitForFunction((t) => {
    const v = document.querySelector('video')
    return v.paused && !v.seeking && v.readyState >= 2 && Math.abs(v.currentTime - t) < 1 && v.videoWidth > 0
  }, at, { timeout: 30000 })
  if (subtitles)
    await p.waitForFunction(() => Array.from(document.querySelector('video').textTracks).some((t) => t.mode === 'showing' && t.activeCues && t.activeCues.length), null, { timeout: 15000 })
}

// --- answers that are replaced --------------------------------------------

const drive = (path, names) => ({ path, parent: path === 'D:\\' ? '' : 'D:\\', dirs: names.map((n) => ({ name: n, path: path.replace(/\\$/, '') + '\\' + n })) })
const pretendFolders = {
  '': { path: '', parent: '', dirs: [{ name: 'Home (owner)', path: 'C:\\Users\\owner' }, { name: 'Drive C:', path: 'C:\\' }, { name: 'Drive D:', path: 'D:\\' }] },
  'D:\\': drive('D:\\', ['Backups', 'Films and shows', 'Music', 'Photos']),
  'D:\\Films and shows': drive('D:\\Films and shows', ['Films', 'Home videos', 'Shows']),
}
const VERSION = 'v0.4.0'
const HOME_ADDRESS = 'http://192.168.1.20:8177'
// A drawing in the shape of a QR code. It is not one: it leads nowhere.
function qrPicture() {
  const n = 25
  const cells = []
  const corner = (x, y) => [[0, 0], [n - 7, 0], [0, n - 7]].find(([a, b]) => x >= a - 1 && x < a + 8 && y >= b - 1 && y < b + 8)
  for (let y = 0; y < n; y++)
    for (let x = 0; x < n; x++) {
      const c = corner(x, y)
      const d = c && Math.max(Math.abs(x - c[0] - 3), Math.abs(y - c[1] - 3))
      if (c ? d === 3 || d < 2 : (x * 7 + y * 13 + x * y * 3 + (x ^ y) * 5) % 7 < 3) cells.push(`M${x} ${y}h1v1h-1z`)
    }
  return `<svg xmlns="http://www.w3.org/2000/svg" width="250" height="250" viewBox="-2 -2 ${n + 4} ${n + 4}"><path fill="#fff" d="M-2-2h${n + 4}v${n + 4}h-${n + 4}z"/><path shape-rendering="crispEdges" d="${cells.join('')}"/></svg>`
}

// The coming Friday at 23:30. The page says when a link stops working, and
// two runs on different days should say the same.
function friday() {
  const d = new Date(Date.now() + 86400000)
  while (d.getUTCDay() !== 5) d.setTime(d.getTime() + 86400000)
  return d.setUTCHours(23, 30, 30, 0)
}

async function replaceAnswers(context, size) {
  const json = (path, answer) => context.route((u) => path.test(u.pathname), async (route) => {
    const body = await answer(route)
    return body === undefined ? route.continue() : route.fulfill({ json: body })
  })
  await json(/^\/api\/setup\/folders$/, (r) => pretendFolders[new URL(r.request().url()).searchParams.get('path') || ''] || drive('D:\\', []))
  await json(/^\/api\/state$/, async (r) => ({ ...(await (await r.fetch()).json()), version: VERSION }))
  await json(/^\/api\/connect$/, () => ({ urls: [HOME_ADDRESS] }))
  await context.route('**/api/connect/qr.png*', (r) => r.fulfill({ contentType: 'image/svg+xml', body: qrPicture() }))
  await json(/^\/api\/update$/, () => ({ supported: true, current: VERSION, available: 'v0.4.1', checking: false, installing: false, auto: true, canUndo: true,
    waiting: true, watching: ['Anna on an iPhone'], lastFrom: 'v0.3.1', lastTo: VERSION, lastResult: 'ok' }))
  await json(/^\/api\/diagnostics$/, async (r) => ({ ...(await (await r.fetch()).json()), running: 0 })) // what an earlier picture left behind
  await json(/^\/api\/items\/[^/]+\/(progress|choice)$/, () => ({ ok: true }))
  await json(/^\/api\/client-events$/, () => ({ ok: true }))
  await json(/^\/api\/items\/[^/]+\/handoff$/, () => ({ url: `${HOME_ADDRESS}/stream/5f0c2a9e41d7b8036c1e92fa07d3b64c?e=1794000000&s=0b7e4d1fa2c85936e0174cbd982f63a5&g=e4a1907c5bd2f8360c9e71a4d85b2f3e6071c9da48b5f2036e17ad94c0825bf6`, thisPC: size === 'pc', validSeconds: Math.floor((friday() - Date.now()) / 1000), expiresAt: Math.floor(friday() / 1000) }))
  await json(/^\/api\/items\/[^/]+\/open-local$/, () => ({ ok: true })) // no player may start on this machine
}

// --- the program ----------------------------------------------------------

let server = null
let serverLog = ''
async function start() {
  const data = mkdtempSync(join(tmpdir(), 'localmedia-look-data-'))
  const p = spawn(bin, ['--data', data, '--port', String(port), '--no-browser', '--no-tray', '--no-update'], {
    stdio: ['ignore', 'pipe', 'pipe'],
    env: { ...process.env, LOCALMEDIA_OPEN_RECORD: join(data, 'opened-in-player.txt') },
  })
  server = p
  let gone = false
  p.on('error', (e) => ((gone = true), (serverLog += e)))
  p.on('exit', () => (gone = true))
  for (const s of [p.stdout, p.stderr]) s.on('data', (d) => (serverLog += d))
  for (let i = 0; ; i++) {
    // If the port is taken, the answer below would be somebody else's.
    if (gone || i > 150) throw new Error(`the program did not start on port ${port} (is the port taken?)\n${serverLog}`)
    await wait(100)
    if (!gone && /ok/.test(await fetch(local + '/health').then((r) => (r.ok ? r.text() : ''), () => ''))) {
      await wait(200)
      if (!gone) break
    }
  }
}
async function halt() {
  const p = server
  server = null
  if (!p || p.exitCode !== null) return
  const ended = new Promise((r) => p.once('exit', r))
  p.kill()
  await Promise.race([ended, wait(5000)])
}
const wait = (ms) => new Promise((r) => setTimeout(r, ms))

async function api(session, method, path, body) {
  const res = await session.fetch(local + path, { method, headers: { 'X-Requested-With': 'localmedia' }, ...(body ? { data: body } : {}) })
  if (!res.ok()) throw new Error(`${method} ${path}: ${res.status()} ${await res.text()}`)
  return res.json()
}
const who = { name: 'owner', password: 'a good password' }

// setUp claims the program for a folder. With films in it, it waits until
// all of them have been inspected and leaves some of them part-watched.
async function setUp(folder) {
  const session = await playwright.request.newContext()
  await api(session, 'POST', '/api/setup', { ...who, folder })
  await api(session, 'POST', '/api/login', who)
  if (folder === emptyFolder) return session.dispose()
  for (let i = 0; ; i++) {
    const { inspection } = await api(session, 'GET', '/api/home')
    if (!inspection.available) throw new Error('ffprobe is needed: put it on the PATH, or set LOCALMEDIA_FFPROBE')
    if (!inspection.pending) {
      if (inspection.unreadable) throw new Error(`${inspection.unreadable} of the made-up files could not be read`)
      break
    }
    if (i > 240) throw new Error('the made-up files are still being inspected after two minutes')
    await wait(500)
  }
  const movies = (await api(session, 'GET', '/api/movies')).items
  const shows = (await api(session, 'GET', '/api/shows')).shows
  if (movies.length !== films.length || shows.length !== 3) throw new Error(`expected ${films.length} films and 3 shows, found ${movies.length} and ${shows.length}`)
  const watched = async (it, part) => {
    await api(session, 'PUT', `/api/items/${it.id}/progress`, { positionMs: Math.round(it.durationMs * part), durationMs: it.durationMs })
    await wait(1100) // the order is kept to the second
  }
  const film = (title) => movies.find((m) => m.title === title)
  const episodes = async (title) => (await api(session, 'GET', '/api/shows/' + shows.find((s) => s.title === title).id)).seasons.flatMap((s) => s.episodes)
  await watched(film('Nine Winters'), 1)
  await watched(film('Paper Harbour'), 1)
  const plain = await episodes('Allotment Wars')
  await watched(plain[0], 1)
  const tide = await episodes('The Tide Office')
  for (const e of tide.slice(0, 3)) await watched(e, 1)
  await watched(film('Kestrel Down'), 0.12)
  await watched(film("The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice"), 0.64)
  const north = await episodes('Northbound')
  await watched(north[0], 1)
  await watched(north[1], 0.35)
  await watched(film('Everyone at the Table Is Lying'), 0.4)
  await session.dispose()
}

async function growOld(context) {
  await context.addInitScript(olderProgram)
  await context.route('**/*.css', async (route) => {
    const response = await route.fetch()
    return route.fulfill({ response, body: olderCss(await response.text()).css })
  })
}

// --- taking the pictures --------------------------------------------------

// settle waits until nothing on the page is still arriving. Pictures that
// load only when they come into view are made to load now when the whole
// page is photographed.
async function settle(p, whole) {
  if (whole) await p.evaluate(() => document.querySelectorAll('img[loading=lazy]').forEach((i) => (i.loading = 'eager')))
  await p.evaluate(() => document.fonts.ready)
  await p.waitForFunction((all) => Array.from(document.images).every((i) => {
    const r = i.getBoundingClientRect()
    return i.complete || (!all && (r.bottom < 0 || r.top > innerHeight || r.right < 0 || r.left > innerWidth))
  }), whole, { timeout: 15000 })
  // A poster is the background of its cover, and of a background nobody can
  // ask whether it is there yet: so the same picture is asked for once more.
  await p.evaluate(() => Promise.all(Array.from(document.querySelectorAll('.cover'), (c) => {
    const [, src] = getComputedStyle(c).backgroundImage.match(/^url\("(.+)"\)$/) || []
    if (!src) return
    const i = new Image()
    i.src = src
    return i.decode().catch(() => {})
  })))
  await p.mouse.move(0, 0)
  await wait(350)
}

// photograph takes the picture a screen asked for: what is in view; the
// "whole" page; or the page down to the end of the parts that are named.
// If those sit in a box that scrolls by itself, the window is first made
// tall enough to show all of it.
async function photograph(p, wanted, path) {
  const parts = Array.isArray(wanted) ? wanted : null
  await settle(p, !!parts || wanted === 'whole')
  const more = { path, animations: 'disabled' }
  if (wanted === 'whole') return p.screenshot({ ...more, fullPage: true })
  if (!parts) return p.screenshot(more)
  const hidden = await p.evaluate((sel) => {
    let extra = 0
    for (let e = document.querySelector(sel).parentElement; e && e !== document.body; e = e.parentElement)
      if (/auto|scroll/.test(getComputedStyle(e).overflowY)) extra = Math.max(extra, e.scrollHeight - e.clientHeight)
    return extra
  }, parts[0])
  if (hidden > 0) {
    const v = p.viewportSize()
    await p.setViewportSize({ width: v.width, height: Math.ceil((v.height + hidden) * 1.15) })
    await settle(p, true)
    return p.screenshot(more)
  }
  const [bottom, width] = await p.evaluate((all) => [Math.max(...all.map((s) => document.querySelector(s).getBoundingClientRect().bottom)) + scrollY, document.documentElement.clientWidth], parts)
  return p.screenshot({ ...more, fullPage: true, clip: { x: 0, y: 0, width, height: Math.ceil(bottom + 24) } })
}

const work = join(tmpdir(), 'localmedia-look')
const emptyFolder = join(work, 'empty')
const failures = []
let taken = 0
let browser
try {
  browser = await playwright[opt.browser].launch(opt.browser === 'chromium' ? { args: ['--autoplay-policy=no-user-gesture-required'] } : {})
  mkdirSync(emptyFolder, { recursive: true })
  const states = ['new', 'empty', 'full'].filter((s) => wantedScreens.some((n) => screens[n].state === s))
  let library
  if (states.includes('full')) {
    const t = Date.now()
    library = await makeLibrary(browser, work, process.env.LOCALMEDIA_FFMPEG || 'ffmpeg')
    console.log(`the made-up library is ready (${Math.round((Date.now() - t) / 1000)} s)`)
  }
  for (const state of states) {
    if (!server) await start()
    if (state === 'empty') await setUp(emptyFolder)
    if (state === 'full') {
      if (states.length > 1) {
        await halt()
        await start()
      }
      await setUp(library)
    }
    for (const size of wantedSizes) {
      const base = addressOf(size, state)
      let session // signed in once for each size
      for (const name of wantedScreens.filter((n) => screens[n].state === state)) {
        const screen = screens[name]
        const context = await browser.newContext({ ...sizes[size], colorScheme: opt.scheme === 'dark' ? 'dark' : 'light', ...(opt.agent ? { userAgent: opt.agent } : {}), locale: 'en-GB', timezoneId: 'UTC', ...(screen.guest ? {} : { storageState: session }) })
        await replaceAnswers(context, size)
        if (opt.old) await growOld(context)
        const errors = []
        try {
          if (!screen.guest && !session) {
            const res = await context.request.post(base + '/api/login', { data: who, headers: { 'X-Requested-With': 'localmedia' } })
            if (!res.ok()) throw new Error('could not sign in: ' + (await res.text()))
            session = await context.storageState()
          }
          const p = await context.newPage()
          p.setDefaultTimeout(20000)
          p.on('pageerror', (e) => errors.push(e.message))
          p.on('console', (m) => m.type() === 'error' && !/401|Failed to load resource/.test(m.text()) && errors.push(m.text()))
          await p.goto(base)
          const wanted = await screen.take(p)
          const wide = await p.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
          await photograph(p, wanted, join(out, `${size}-${name}.png`))
          taken++
          console.log(`  ${size}-${name}.png`)
          if (wide > 0) console.log(`      warning: the page can be scrolled ${wide} px sideways`)
          // Leaving the page tells the program to stop converting its film.
          await p.goto('about:blank')
          for (const e of errors) console.log(`      warning: error in the page: ${e}`)
        } catch (e) {
          failures.push(`${size}-${name}`)
          console.log(`  FAILED ${size}-${name}: ${e.message}`)
        } finally {
          await context.close()
        }
      }
    }
  }
} catch (e) {
  failures.push('the run itself')
  console.error(e)
} finally {
  if (browser) await browser.close()
  await halt()
}
console.log(`\n${taken} pictures are in ${out}`)
if (failures.length) console.log(`Could not be taken: ${failures.join(', ')}`)
process.exit(failures.length ? 1 : 0)
