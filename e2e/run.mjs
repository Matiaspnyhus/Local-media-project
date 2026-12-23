// End-to-end check of M0, driven with the keyboard only, against the real
// program. The owner's journey: set up on the PC, then sign in from another
// device over plain HTTP, play a file, leave, and resume.
//
//   node e2e/run.mjs            (Chromium)
//   E2E_BROWSER=webkit node e2e/run.mjs
//
// Needs the program built at ./localmedia (or LOCALMEDIA_BIN).
import { spawn, spawnSync } from 'node:child_process'
import { request as httpRequest } from 'node:http'
import { mkdtempSync, realpathSync, cpSync, rmSync, existsSync, mkdirSync, copyFileSync, writeFileSync, readFileSync } from 'node:fs'
import { tmpdir, networkInterfaces } from 'node:os'
import { join, dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const playwright = require('playwright')
const here = dirname(fileURLToPath(import.meta.url))
const exe = process.platform === 'win32' ? 'localmedia.exe' : 'localmedia'
const bin = resolve(process.env.LOCALMEDIA_BIN || join(here, '..', exe))
const browserName = process.env.E2E_BROWSER || 'chromium'
const port = Number(process.env.E2E_PORT) || 18177 // E2E_PORT lets two runs share a machine
// Safari's engine on a Mac moves focus to buttons with Option+Tab, not Tab.
const TAB = browserName === 'webkit' ? 'Alt+Tab' : 'Tab'

function lanAddress() {
  for (const list of Object.values(networkInterfaces()))
    for (const a of list || []) if (a.family === 'IPv4' && !a.internal) return a.address
  return null
}

const steps = []
async function step(name, fn) {
  const t = Date.now()
  await fn()
  steps.push(name)
  console.log(`  ok  ${name} (${Date.now() - t} ms)`)
}

async function pressUntilFocused(page, selector, key = TAB, max = 80) {
  for (let i = 0; i < max; i++) {
    if (await page.evaluate((s) => document.activeElement === document.querySelector(s), selector)) return
    await page.keyboard.press(key)
  }
  throw new Error(`keyboard could not reach ${selector}`)
}

async function focusByText(page, text, max = 80) {
  for (let i = 0; i < max; i++) {
    const t = await page.evaluate(() => {
      const el = document.activeElement
      return el && (el.tagName === 'BUTTON' || el.tagName === 'A') ? el.textContent || '' : ''
    })
    if (t.includes(text)) return
    await page.keyboard.press(TAB)
  }
  throw new Error(`keyboard could not reach "${text}"`)
}

async function waitPlaying(page, beyond) {
  // Autoplay with sound may be refused when nobody has touched the page;
  // muted playback is always allowed, and is enough for this check.
  await page.waitForSelector('video')
  await page.waitForFunction(() => document.querySelector('video').readyState >= 1, null, { timeout: 15000 })
  await page.evaluate(() => {
    const v = document.querySelector('video')
    if (v.paused) {
      v.muted = true
      v.play().catch(() => {})
    }
  })
  await page.waitForFunction((b) => document.querySelector('video').currentTime > b, beyond, { timeout: 20000 })
}

// Waits until the film is playing on beyond a given second. Used where the
// film is handed to the player afresh while it is open (a change of sound,
// a jump): the nudge that waitPlaying gives once is given until it takes.
async function playsBeyond(page, beyond, why) {
  await page.waitForFunction((b) => {
    const v = document.querySelector('video')
    if (!v) return false
    if (v.paused && v.readyState >= 1) {
      v.muted = true
      v.play().catch(() => {})
    }
    return !v.seeking && v.currentTime > b
  }, beyond, { timeout: 20000, polling: 200 }).catch(async () => {
    const t = await page.evaluate(() => document.querySelector('video')?.currentTime)
    assert.fail(`${why}: after 20 seconds the film is at ${t} s, not playing beyond ${beyond} s`)
  })
}

// Keeps a record of what the player goes through and what is asked of the
// PC, from now until the function it returns is called; that function gives
// the record back, ready to print. It is for a step that took far longer in
// one run than in another, with nothing to say where the time went. Every
// time in it is in milliseconds since the record was started.
//
// The player's part reads "seeking+12 seeked+40": the events of the video
// element and when they came. The PC's part reads "new2/seg-10.m4s+659..1155":
// what was asked for, when, and when the answer was complete ("..?" if it
// never was, "(given up)" if the player dropped the request, "(409)" for an
// answer other than a plain yes). "open" is the request a pick of sound
// sends. "stop" is the request to stop converting a film, with only the
// time it was sent: it is sent so as to outlive the page, and a test is not
// told when such a request is answered. "old" is the film that was already
// playing, "new1", "new2" and so on the films the PC opened for the first
// "open", the second and so on.
async function record(page) {
  const t0 = Date.now()
  const asked = []
  const answers = []
  const onRequest = (r) => {
    const m = /\/hls\/([0-9a-f]+)\/([^/]+)$/.exec(r.url())
    if (m) asked.push({ r, at: Date.now() - t0, film: m[1], what: m[2] })
    else if (/\/api\/items\/[^/]+\/play$/.test(r.url())) asked.push({ r, at: Date.now() - t0, film: '', what: 'open' })
  }
  const answered = async (r, givenUp) => {
    const e = asked.find((x) => x.r === r)
    if (!e) return
    e.ms = Date.now() - t0 - e.at
    e.givenUp = givenUp
    const res = givenUp ? null : await r.response().catch(() => null)
    e.status = res ? res.status() : 0
    if (e.what === 'open' && res) e.opened = (await res.json().catch(() => null))?.hls
  }
  const onFinished = (r) => answers.push(answered(r, false).catch(() => {}))
  const onFailed = (r) => answers.push(answered(r, true).catch(() => {}))
  page.on('request', onRequest)
  page.on('requestfinished', onFinished)
  page.on('requestfailed', onFailed)
  await page.evaluate(() => {
    const from = performance.now()
    const went = []
    const stop = new AbortController()
    for (const name of ['emptied', 'loadstart', 'loadedmetadata', 'loadeddata', 'canplay', 'seeking', 'seeked', 'waiting', 'stalled', 'playing', 'pause', 'error'])
      document.querySelector('video').addEventListener(name, () => went.push(`${name}+${Math.round(performance.now() - from)}`), { signal: stop.signal })
    window.playerRecord = () => {
      stop.abort()
      return went
    }
  })
  return async () => {
    page.off('request', onRequest)
    page.off('requestfinished', onFinished)
    page.off('requestfailed', onFailed)
    // The record is asked for when a step has failed, too, and the page may
    // then be past answering: nothing here may wait for it without end, or
    // fail in the place of what really went wrong.
    const within = (ms, promise, otherwise) => Promise.race([promise.catch(() => otherwise), new Promise((r) => setTimeout(() => r(otherwise), ms))])
    await within(3000, Promise.all(answers))
    const went = await within(5000, page.evaluate(() => window.playerRecord()), ['(the page did not answer)'])
    const opens = asked.filter((e) => e.what === 'open')
    const film = (e) => {
      const n = opens.findIndex((o) => o.opened === e.film)
      return n < 0 ? 'old' : `new${n + 1}`
    }
    const one = (e) => {
      if (e.what === 'stop') return `stop:${film(e)}+${e.at}`
      const what = e.what === 'open' ? 'open' : `${film(e)}/${e.what}`
      const until = e.ms === undefined ? '..?' : `..${e.at + e.ms}`
      return `${what}+${e.at}${until}${e.givenUp ? '(given up)' : e.status && e.status !== 200 ? `(${e.status})` : ''}`
    }
    const lists = asked.filter((e) => e.what === 'index.m3u8')
    return {
      lists: lists.length,
      films: new Set(lists.map((e) => e.film)).size,
      player: went.slice(0, 90).join(' ') || '(nothing)',
      asked: asked.slice(0, 90).map(one).join(' ') || '(nothing)',
    }
  }
}

assert.ok(existsSync(bin), `program not found at ${bin}; build it first`)
const data = mkdtempSync(join(tmpdir(), 'lm-data-'))
// (Where it really is, as the program stores it: a Mac's folder for temporary
// files is reached through a link.)
const media = realpathSync(mkdtempSync(join(tmpdir(), 'lm-media-')))
cpSync(join(here, 'fixtures'), media, { recursive: true })
// A small show, made from the same clip, laid out the way shows usually are.
const season = join(media, 'TV', 'Good Show', 'Season 01')
mkdirSync(season, { recursive: true })
for (const n of [1, 2]) copyFileSync(join(here, 'fixtures', 'Test Clip.mp4'), join(season, `Good Show - S01E0${n}.mp4`))
// From M3 the film with Dolby sound is played through the converter, so the
// test needs ffmpeg, and a film long enough to jump around in: 40 seconds,
// with subtitles in a file beside it. In Chromium, which cannot play Dolby
// sound and is sent stereo instead, it has surround sound: something a
// viewer loses, and is told about.
const ffmpeg = process.env.LOCALMEDIA_FFMPEG || 'ffmpeg'
const surround = browserName === 'chromium' ? ['-ac', '6', '-b:a', '192k'] : ['-b:a', '96k']
const made = spawnSync(ffmpeg, ['-hide_banner', '-loglevel', 'error', '-y',
  '-f', 'lavfi', '-i', 'testsrc2=size=320x180:rate=24:duration=40', '-f', 'lavfi', '-i', 'sine=frequency=440:duration=40',
  '-c:v', 'libx264', '-preset', 'ultrafast', '-g', '48', '-pix_fmt', 'yuv420p', '-c:a', 'ac3', ...surround,
  join(media, 'Dolby.Sound.Test.mkv')], { encoding: 'utf8' })
assert.equal(made.status, 0, `ffmpeg is needed for this test (set LOCALMEDIA_FFMPEG and LOCALMEDIA_FFPROBE, or put both on the PATH): ${made.error || made.stderr}`)
writeFileSync(join(media, 'Dolby.Sound.Test.en.srt'),
  '1\n00:00:00,500 --> 00:00:20,000\nThe subtitle is showing\n\n2\n00:00:20,000 --> 00:00:39,000\nStill in step after a jump\n')
// A longer film with three sound tracks to switch between and subtitles
// stored inside it: 90 seconds, more than a player keeps ready at once.
writeFileSync(join(media, 'three-sounds-subtitles.txt'),
  '1\n00:00:00,500 --> 00:00:45,000\nSaid in the first half\n\n2\n00:00:45,000 --> 00:01:29,000\nSaid in the second half\n')
const made3 = spawnSync(ffmpeg, ['-hide_banner', '-loglevel', 'error', '-y',
  '-f', 'lavfi', '-i', 'testsrc2=size=320x180:rate=24:duration=90', '-f', 'lavfi', '-i', 'sine=frequency=440:duration=90',
  '-f', 'srt', '-i', join(media, 'three-sounds-subtitles.txt'), '-map', '0:v', '-map', '1:a', '-map', '1:a', '-map', '1:a', '-map', '2:s',
  '-c:v', 'libx264', '-preset', 'ultrafast', '-crf', '34', '-g', '48', '-pix_fmt', 'yuv420p', '-c:a', 'ac3', '-b:a', '96k', '-c:s', 'srt',
  '-metadata:s:a', 'language=eng', '-metadata:s:s:0', 'language=eng', '-disposition:a:0', 'default', '-disposition:a:1', '0', '-disposition:a:2', '0',
  join(media, 'Three.Sounds.Test.mkv')], { encoding: 'utf8' })
assert.equal(made3.status, 0, `ffmpeg could not make the film with three sound tracks: ${made3.error || made3.stderr}`)

// A film in a format no browser plays: MPEG-4 Part 2, the format of DivX and
// Xvid films, with MP3 sound. From M4 its picture is converted as it plays.
const madeOld = spawnSync(ffmpeg, ['-hide_banner', '-loglevel', 'error', '-y',
  '-f', 'lavfi', '-i', 'testsrc2=size=320x180:rate=25:duration=30', '-f', 'lavfi', '-i', 'sine=frequency=440:duration=30',
  '-c:v', 'mpeg4', '-q:v', '6', '-g', '100', '-c:a', 'libmp3lame', '-b:a', '96k',
  join(media, 'Old.Format.Test.mkv')], { encoding: 'utf8' })
assert.equal(madeOld.status, 0, `ffmpeg could not make the film in an old format: ${madeOld.error || madeOld.stderr}`)

// "Open in another player" on the PC starts the PC's own video player. No
// player must start on the machine running this test, so the program is
// told to write down what it would have opened instead.
const openedInPlayer = join(data, 'opened-in-player.txt')
const server = spawn(bin, ['--data', data, '--port', String(port), '--no-browser'], {
  stdio: ['ignore', 'pipe', 'pipe'],
  env: { ...process.env, LOCALMEDIA_OPEN_RECORD: openedInPlayer },
})
let serverLog = ''
server.stdout.on('data', (d) => (serverLog += d))
server.stderr.on('data', (d) => (serverLog += d))

const local = `http://localhost:${port}`
const lan = lanAddress()
const remote = lan ? `http://${lan}:${port}` : null
let browser
let failed = false
try {
  for (let i = 0; ; i++) {
    try {
      if ((await fetch(local + '/health')).ok) break
    } catch {}
    if (i > 100) throw new Error('server did not start:\n' + serverLog)
    await new Promise((r) => setTimeout(r, 100))
  }
  console.log(`browser: ${browserName}; PC address ${local}; other-device address ${remote || '(none found, using localhost)'}`)
  browser = await playwright[browserName].launch()

  if (remote) {
    await step('before setup, another device is turned away', async () => {
      const res = await fetch(remote + '/')
      assert.equal(res.status, 403)
      assert.match(await res.text(), /Setup is not finished/)
      assert.equal((await fetch(remote + '/api/movies')).status, 403)
    })
  }

  // A website somewhere else can make a name of its own point at this
  // computer once its page is open in a browser here. Its requests then
  // arrive from the PC itself, but under that name, which the browser
  // sends along.
  const underName = (name, path, method = 'GET') => new Promise((resolve, reject) => {
    const req = httpRequest({ host: '127.0.0.1', port, path, method, headers: { Host: `${name}:${port}`, Origin: `http://${name}:${port}`, 'X-Requested-With': 'localmedia', 'Content-Type': 'application/json' } }, (res) => {
      let body = ''
      res.on('data', (d) => (body += d))
      res.on('end', () => resolve({ status: res.statusCode, body }))
    })
    req.on('error', reject)
    req.end(method === 'GET' ? undefined : JSON.stringify({ name: 'someone', password: 'someone else 1', folder: media }))
  })
  await step('before setup, a page under a name that is not the PC\'s gets nothing, even from the PC itself', async () => {
    for (const name of ['evil.example', 'localhost.evil.example']) {
      const page = await underName(name, '/')
      assert.equal(page.status, 403)
      assert.match(page.body, /does not answer to this address/)
      assert.equal((await underName(name, '/api/setup/folders?path=/')).status, 403, 'the folders of the PC are not listed')
      assert.equal((await underName(name, '/api/setup', 'POST')).status, 403, 'the server cannot be claimed')
    }
    assert.equal((await (await fetch(local + '/api/state')).json()).setupDone, false)
    // The PC's own address for itself is still answered.
    assert.equal((await underName('localhost', '/api/setup/folders')).status, 200)
  })

  const pc = await browser.newContext()
  const setupPage = await pc.newPage()
  await step('setup on the PC, keyboard only', async () => {
    await setupPage.goto(local)
    await setupPage.waitForSelector('#name')
    await pressUntilFocused(setupPage, '#name')
    await setupPage.keyboard.type('owner')
    await pressUntilFocused(setupPage, '#password')
    await setupPage.keyboard.type('a good password')
    await pressUntilFocused(setupPage, '#folder')
    await setupPage.keyboard.press(process.platform === 'darwin' ? 'Meta+A' : 'Control+A')
    await setupPage.keyboard.type(media)
    await setupPage.keyboard.press('Enter')
    await setupPage.waitForSelector('text=Films (4)')
  })

  await step('the PC shows the address and a QR code for other devices', async () => {
    await focusByText(setupPage, 'Open on another device')
    await setupPage.keyboard.press('Enter')
    await setupPage.waitForSelector('[data-testid=connect]')
    const res = await setupPage.request.get(local + '/api/connect/qr.png?i=0')
    if (remote) {
      assert.equal(res.status(), 200)
      assert.equal(res.headers()['content-type'], 'image/png')
      assert.ok((await setupPage.textContent('[data-testid=connect]')).includes(remote))
    }
  })

  // Everything from here runs the way a phone would reach it: a fresh
  // browser with no sign-in, over plain HTTP at a network address.
  const base = remote || local
  const phone = await browser.newContext({ viewport: { width: 390, height: 844 } })
  const page = await phone.newPage()
  const consoleErrors = []
  page.on('console', (m) => m.type() === 'error' && consoleErrors.push(m.text()))

  await step('another device must sign in; a wrong password is refused', async () => {
    assert.equal((await page.request.get(base + '/api/movies')).status(), 401)
    await page.goto(base)
    await page.waitForSelector('text=Sign in to Local Media')
    await pressUntilFocused(page, '#name')
    await page.keyboard.type('owner')
    await pressUntilFocused(page, '#password')
    await page.keyboard.type('not the password')
    await page.keyboard.press('Enter')
    await page.waitForSelector('text=Wrong user name or password')
    await pressUntilFocused(page, '#password')
    await page.keyboard.press(process.platform === 'darwin' ? 'Meta+A' : 'Control+A')
    await page.keyboard.type('a good password')
    await page.keyboard.press('Enter')
    await page.waitForSelector('text=Films (4)')
    // The line at the foot of the page describes this version, not the
    // first one, which played only what a browser plays by itself.
    const foot = await page.textContent('main')
    assert.match(foot, /repackaged while you watch/)
    assert.doesNotMatch(foot, /plays only files your browser can play by itself/)
  })

  await step('the page tells the PC whether this device plays 10-bit H.264, and HEVC in which labelling', async () => {
    const r = await page.evaluate(async () => {
      const can = (...types) => types.some((t) => document.createElement('video').canPlayType(t) !== '')
      return {
        told: (await (await fetch('/api/diagnostics')).json()).device.video,
        h264in10bit: can('video/mp4; codecs="avc1.6E0033"'),
        hevc: can('video/mp4; codecs="hvc1.1.6.L120.90"', 'video/mp4; codecs="hev1.1.6.L120.90"'),
        hev1: can('video/mp4; codecs="hev1.1.6.L120.90"', 'video/mp4; codecs="hev1.2.4.L120.90"'),
        apple: /Apple/.test(navigator.vendor || ''),
      }
    })
    console.log(`      (told the PC: ${Object.keys(r.told).filter((k) => r.told[k]).join(', ')})`)
    // The PC looks these up by name when it decides how to play a file. A
    // name the page never sends counts as "cannot play".
    assert.equal(r.told['hevc-hev1'], r.hev1, 'HEVC labelled hev1: what the page told the PC against what the browser says')
    assert.equal(r.told.hevc, r.hevc, 'HEVC is still reported when either labelling plays')
    // Apple's browsers say they play 10-bit H.264 but are not known to show
    // its picture, so from them the page must not pass that answer on.
    if (r.apple) {
      assert.equal(r.told['h264-10'], false, `10-bit H.264 in an Apple browser (which itself says: ${r.h264in10bit}) must be reported as not playing`)
      return
    }
    assert.equal(r.told['h264-10'], r.h264in10bit, '10-bit H.264: what the page told the PC against what the browser says')
    if (browserName === 'chromium') assert.equal(r.told['h264-10'], true, 'Chromium plays 10-bit H.264, and must not be told it cannot')
    // The same rule where this test runs in another engine: a device that
    // differs from this one only in calling itself Apple's.
    const apple = await browser.newContext()
    await apple.addInitScript(() => Object.defineProperty(Navigator.prototype, 'vendor', { configurable: true, get: () => 'Apple Computer, Inc.' }))
    const iphone = await apple.newPage()
    await iphone.goto(base)
    await iphone.fill('#name', 'owner')
    await iphone.fill('#password', 'a good password')
    const reported = iphone.waitForResponse((res) => /\/api\/capabilities$/.test(res.url()))
    await iphone.press('#password', 'Enter')
    assert.equal((await reported).status(), 200, 'the device calling itself Apple\'s reported what it plays')
    const a = await iphone.evaluate(async () => ({
      told: (await (await fetch('/api/diagnostics')).json()).device.video,
      itself: document.createElement('video').canPlayType('video/mp4; codecs="avc1.6E0033"') !== '',
    }))
    await apple.close()
    assert.equal(a.told['h264-10'], false, `10-bit H.264 on a device calling itself Apple's (its browser itself says: ${a.itself}) must be reported as not playing`)
    assert.equal(a.told.h264, true, 'ordinary H.264 is still reported from that device')
  })

  await step('the page tells the PC whether this device plays 4K smoothly, shows Dolby Vision, and can fill the screen', async () => {
    // Each of these decides between sending a film as it is and converting
    // it. Each is held against what the browser itself says: whether it
    // plays a 4K picture smoothly, whether it shows the kind of Dolby Vision
    // (profile 5) that needs a device made for it, and whether the whole
    // page can fill the screen, not only the video in it.
    const saysOf = (p) => p.evaluate(async () => {
      // A browser that cannot be asked about 4K is taken to play it.
      const asked = navigator.mediaCapabilities
      const fourK = !asked ? { supported: true, smooth: true } : await asked.decodingInfo({
        type: 'file',
        video: { contentType: 'video/mp4; codecs="avc1.640033"', width: 3840, height: 2160, bitrate: 25_000_000, framerate: 24 },
      })
      return {
        told: (await (await fetch('/api/diagnostics')).json()).device,
        smooth: fourK.supported && fourK.smooth,
        dolbyVision: document.createElement('video').canPlayType('video/mp4; codecs="dvh1.05.06"') !== '',
        fullscreen: !!(document.fullscreenEnabled || document.webkitFullscreenEnabled),
      }
    })
    const check = (r, who) => {
      assert.equal(r.told.tall && r.told.tall.h264, r.smooth, `${who}: 4K H.264, what the page told the PC against what the browser says`)
      assert.equal(r.told.video.dovi5, r.dolbyVision, `${who}: Dolby Vision profile 5, what the page told the PC against what the browser says`)
      assert.equal(r.told.pageFullscreen, r.fullscreen, `${who}: filling the screen, what the page told the PC against what the browser says`)
    }
    const mine = await saysOf(page)
    check(mine, 'this browser')
    // And on a device that answers each question the other way, so that no
    // answer can be right by never changing.
    const context = await browser.newContext()
    await context.addInitScript((not) => {
      const decodingInfo = async () => ({ supported: true, smooth: !not.smooth, powerEfficient: false })
      Object.defineProperty(Navigator.prototype, 'mediaCapabilities', { configurable: true, get: () => ({ decodingInfo }) })
      const canPlayType = HTMLMediaElement.prototype.canPlayType
      HTMLMediaElement.prototype.canPlayType = function (type) {
        if (/dvh1\.05/.test(type)) return not.dolbyVision ? '' : 'probably'
        return canPlayType.call(this, type)
      }
      for (const name of ['fullscreenEnabled', 'webkitFullscreenEnabled'])
        Object.defineProperty(Document.prototype, name, { configurable: true, get: () => !not.fullscreen })
    }, mine)
    const contrary = await context.newPage()
    await contrary.goto(base)
    await contrary.fill('#name', 'owner')
    await contrary.fill('#password', 'a good password')
    const reported = contrary.waitForResponse((res) => /\/api\/capabilities$/.test(res.url()))
    await contrary.press('#password', 'Enter')
    assert.equal((await reported).status(), 200, 'the other device reported what it plays')
    const theirs = await saysOf(contrary)
    await context.close()
    assert.deepEqual([theirs.smooth, theirs.dolbyVision, theirs.fullscreen], [!mine.smooth, !mine.dolbyVision, !mine.fullscreen], 'the other device answers the other way')
    check(theirs, 'a device that answers the other way')
  })

  await step('play a file, keyboard only', async () => {
    await focusByText(page, 'Test Clip')
    await page.keyboard.press('Enter')
    await waitPlaying(page, 1)
    const w = await page.evaluate(() => document.querySelector('video').videoWidth)
    assert.equal(w, 320, 'the picture is decoded')
    assert.equal(await page.locator('[data-testid=play-problem]').count(), 0, `nothing is wrong, yet the page says: ${await page.locator('[data-testid=play-problem]').allTextContents()}`)
  })

  await step('seek, then leave', async () => {
    await page.evaluate(() => (document.querySelector('video').currentTime = 12))
    await page.waitForFunction(() => document.querySelector('video').currentTime > 12.5, null, { timeout: 20000 })
    await page.evaluate(() => document.querySelector('video').pause())
    await focusByText(page, '← Back')
    await page.keyboard.press('Enter')
    await page.waitForSelector('text=Continue watching')
    await page.waitForSelector('text=Stopped at 0:1')
  })

  await step('resume where it stopped', async () => {
    await focusByText(page, 'Test Clip')
    await page.keyboard.press('Enter')
    await waitPlaying(page, 11)
    const t = await page.evaluate(() => document.querySelector('video').currentTime)
    assert.ok(t >= 11 && t < 19, `resumed at ${t}`)
    await page.goBack()
    await page.waitForSelector('text=Films (4)')
  })

  // How many films the PC holds open for conversion.
  const converters = () => page.evaluate(async () => (await (await fetch('/api/diagnostics')).json()).open)

  await step('a film this browser cannot play as it is plays anyway: repackaged as it plays', async () => {
    await focusByText(page, 'Dolby Sound Test')
    await page.keyboard.press('Enter')
    await waitPlaying(page, 2)
    const v = await page.evaluate(() => {
      const el = document.querySelector('video')
      return { method: el.dataset.method, width: el.videoWidth, duration: el.duration, sound: el.webkitAudioDecodedByteCount }
    })
    // Chromium cannot play Dolby sound, so it is converted. Safari's engine
    // can, so there the file is only repackaged.
    assert.ok(v.method === 'audio' || v.method === 'remux', `played by method ${v.method}`)
    if (browserName === 'chromium') {
      assert.equal(v.method, 'audio')
      assert.ok(v.sound > 0, 'the converted sound is being decoded')
    }
    assert.equal(v.width, 320, 'the picture is decoded')
    assert.ok(Math.abs(v.duration - 40) < 0.5, `the timeline is the whole film: ${v.duration}`)
    const why = await page.textContent('[data-testid=how-text]')
    assert.match(why, /Repackaging the file/)
    // What the viewer does not get is listed; and where nothing is lost,
    // nothing is.
    const lost = await page.locator('[data-testid=how-lost]').allTextContents()
    if (v.method === 'audio' && browserName === 'chromium') assert.match(lost.join(' '), /Surround sound is played as stereo/, 'the panel lists what is different from the original')
    else assert.deepEqual(lost, [], 'nothing is lost, and nothing may be listed')
    assert.equal(await converters(), 1, 'the PC holds one film open for conversion')
    // Safari's engine learns the size of a repackaged film's picture a
    // moment after the film opens, which the page once took for "no picture".
    assert.equal(await page.locator('[data-testid=play-problem]').count(), 0, `nothing is wrong, yet the page says: ${await page.locator('[data-testid=play-problem]').allTextContents()}`)
  })

  await step('subtitles show, and are still in step after a jump far ahead', async () => {
    const choices = []
    const noteChoice = (r) => /\/choice$/.test(r.url()) && choices.push(r.postDataJSON())
    page.on('request', noteChoice)
    await pressUntilFocused(page, '[data-testid=pick-subtitles]')
    await page.keyboard.press('ArrowDown')
    if ((await page.inputValue('[data-testid=pick-subtitles]')) === '') await page.selectOption('[data-testid=pick-subtitles]', { index: 1 })
    // What is remembered is the track itself, not only its language: a
    // film can have two sound tracks in one language, and subtitles with
    // no language named at all.
    for (let i = 0; choices.length === 0; i++) {
      assert.ok(i < 50, 'the page did not tell the PC which subtitles were picked')
      await new Promise((r) => setTimeout(r, 100))
    }
    page.off('request', noteChoice)
    const picked = choices[choices.length - 1]
    assert.equal(picked.subKey, await page.inputValue('[data-testid=pick-subtitles]'), `the subtitles picked are named in what the PC is told to remember: ${JSON.stringify(picked)}`)
    assert.equal(picked.audioIndex, 0, `the sound track playing is named in what the PC is told to remember: ${JSON.stringify(picked)}`)
    const cue = () => page.evaluate(() => {
      const t = document.querySelector('video').textTracks[0]
      return t && t.mode === 'showing' && t.activeCues && t.activeCues.length ? t.activeCues[0].text : ''
    })
    await page.waitForFunction(() => {
      const t = document.querySelector('video').textTracks[0]
      return t && t.activeCues && t.activeCues.length > 0
    }, null, { timeout: 15000 })
    assert.equal(await cue(), 'The subtitle is showing')
    const before = Date.now()
    await page.evaluate(() => (document.querySelector('video').currentTime = 31))
    await page.waitForFunction(() => document.querySelector('video').currentTime > 31.5, null, { timeout: 20000 })
    console.log(`      (the jump took ${Date.now() - before} ms including half a second of playing)`)
    assert.equal(await cue(), 'Still in step after a jump')
    await page.evaluate(() => document.querySelector('video').pause())
  })

  await step('leaving the player stops the converter', async () => {
    await focusByText(page, '← Back')
    await page.keyboard.press('Enter')
    await page.waitForSelector('text=Continue watching')
    for (let i = 0; (await converters()) > 0; i++) {
      assert.ok(i < 50, 'the film is still held open for conversion 5 seconds after leaving')
      await new Promise((r) => setTimeout(r, 100))
    }
  })

  await step('a film in a format no browser plays has its picture converted as it plays, and survives a jump', async () => {
    await focusByText(page, 'Old Format Test')
    await page.keyboard.press('Enter')
    await waitPlaying(page, 2)
    const v = await page.evaluate(() => {
      const el = document.querySelector('video')
      return { method: el.dataset.method, rung: el.dataset.rung, width: el.videoWidth, height: el.videoHeight, duration: el.duration, sound: el.webkitAudioDecodedByteCount }
    })
    assert.equal(v.method, 'convert', `played by method ${v.method}`)
    assert.equal(v.rung, '1', 'an ordinary small film is converted at the best setting')
    assert.equal(`${v.width}x${v.height}`, '320x180', 'the converted picture is decoded, at the film\'s own size')
    assert.ok(Math.abs(v.duration - 30) < 0.5, `the timeline is the whole film: ${v.duration}`)
    if (browserName === 'chromium') assert.ok(v.sound > 0, 'the converted sound is being decoded')
    assert.match(await page.textContent('[data-testid=how-text]'), /Converting the picture/)
    assert.match(await page.textContent('[data-testid=how-playing]'), /MPEG-4/, 'the panel says which format stood in the way')
    assert.doesNotMatch(await page.textContent('[data-testid=how-playing]'), /later version|\(M\d\)/, 'the panel promises nothing')
    assert.equal(await page.locator('[data-testid=how-lost]').count(), 0, 'a small film with ordinary sound loses nothing by being converted')
    assert.equal(await page.locator('[data-testid=play-problem]').count(), 0, `nothing is wrong, yet the page says: ${await page.locator('[data-testid=play-problem]').allTextContents()}`)
    const before = Date.now()
    await page.evaluate(() => (document.querySelector('video').currentTime = 20))
    await page.waitForFunction(() => document.querySelector('video').currentTime > 20.5, null, { timeout: 20000 })
      .catch(() => assert.fail('the converted film did not carry on after a jump'))
    console.log(`      (the jump took ${Date.now() - before} ms including half a second of playing)`)
    await focusByText(page, '← Back')
    await page.keyboard.press('Enter')
    await page.waitForSelector('text=Continue watching')
    for (let i = 0; (await converters()) > 0; i++) {
      assert.ok(i < 50, 'the film is still held open for conversion 5 seconds after leaving')
      await new Promise((r) => setTimeout(r, 100))
    }
  })

  // "Show subtitles" in the settings, set with the keyboard.
  const showSubtitles = async (when) => {
    await focusByText(page, 'Settings')
    await page.keyboard.press('Enter')
    await page.waitForSelector('[data-testid=pref-when]')
    await pressUntilFocused(page, '[data-testid=pref-when]')
    await page.keyboard.press(when === 'always' ? 'ArrowDown' : 'ArrowUp')
    if ((await page.inputValue('[data-testid=pref-when]')) !== when) await page.selectOption('[data-testid=pref-when]', when)
    await page.waitForFunction(async (w) => (await (await fetch('/api/prefs')).json()).subs === w, when, { timeout: 10000 })
  }
  // Waits until the subtitles that are switched on show the given words.
  const subtitleShows = (words) => page.waitForFunction((w) => {
    const t = Array.from(document.querySelector('video').textTracks).find((x) => x.mode === 'showing')
    return !!t && !!t.activeCues && t.activeCues.length > 0 && t.activeCues[0].text.trim() === w
  }, words, { timeout: 15000 }).catch(() => assert.fail(`the subtitles did not come to show "${words}"`))

  await step('a film starts without waiting for its subtitles, and they join it when they arrive', async () => {
    await showSubtitles('always')
    // Subtitles stored inside a film take as long to arrive as the PC takes
    // to read the film through: minutes, for a long one. Here they are held
    // back until the film has been seen playing.
    let wanted = false
    let release
    const held = new Promise((r) => (release = r))
    await page.route('**/subtitles/**', async (route) => {
      wanted = true
      await held
      await route.continue()
    })
    await focusByText(page, 'Three Sounds Test')
    await page.keyboard.press('Enter')
    await waitPlaying(page, 1).catch(() => assert.fail('the film did not start while its subtitles were still on their way'))
    assert.notEqual(await page.inputValue('[data-testid=pick-subtitles]'), '', 'subtitles were chosen when the film opened')
    for (let i = 0; !wanted; i++) {
      assert.ok(i < 50, 'the chosen subtitles were not asked for once the film was playing')
      await new Promise((r) => setTimeout(r, 100))
    }
    release()
    await subtitleShows('Said in the first half')
    await page.unroute('**/subtitles/**')
    // Subtitles can also be switched in the browser's own menu, which the
    // page does not hear about. What was set there must be left alone when
    // the film stops and plays again, as it does after every jump: here
    // they are switched off that way, and must still be off afterwards.
    await page.evaluate(() => {
      const v = document.querySelector('video')
      window.switchedByHand = Array.from(v.textTracks).find((x) => x.mode === 'showing')
      window.switchedByHand.mode = 'disabled'
      v.currentTime = 50
    })
    await playsBeyond(page, 50.5, 'a jump to 50 seconds')
    const after = await page.evaluate(() => {
      const mode = window.switchedByHand.mode
      window.switchedByHand.mode = 'showing'
      return mode
    })
    assert.equal(after, 'disabled', 'subtitles switched off in the browser\'s own menu, after a jump')
  })

  await step('changing the sound twice in a row keeps the place in the film, and the subtitles', async () => {
    const subtitles = await page.inputValue('[data-testid=pick-subtitles]')
    // In Safari's engine this step once took 15 seconds where 4 are usual,
    // and nothing said which of its waits that was, or why. Until that is
    // known a record is kept and printed, whether the step passes or fails:
    // how long each wait took, what the player went through and what it
    // fetched.
    const waits = []
    let since = Date.now()
    const waited = (what) => {
      waits.push(`${what} ${Date.now() - since} ms`)
      since = Date.now()
    }
    const recorded = await record(page)
    // Picks twice and checks the film plays on from where it was, with the
    // sound picked last.
    const twice = async (how, last, pick) => {
      const place = await page.evaluate(() => document.querySelector('video').currentTime)
      since = Date.now()
      await pick()
      await playsBeyond(page, place + 0.5, `after two changes of sound, ${how}`)
      waited(`to play on with ${how}`)
      const v = await page.evaluate(() => {
        const el = document.querySelector('video')
        return { at: el.currentTime, sound: document.querySelector('[data-testid=pick-sound]').value, method: el.dataset.method }
      })
      assert.ok(v.at < place + 15, `${how}: the film was at ${place} s and is now at ${v.at} s`)
      assert.equal(v.sound, last, `${how}: the list shows the sound track picked last`)
      // The PC opened the film once for each pick. The one that was not used
      // must be closed again, leaving the one that is playing.
      for (let i = 0; (await converters()) !== 1; i++) {
        assert.ok(i < 50, `${how}: ${await converters()} films are held open for conversion 5 seconds after changing the sound; one is playing`)
        await new Promise((r) => setTimeout(r, 100))
      }
      waited('for the film not used to be closed')
      console.log(`      (${how}: was at ${place.toFixed(2)} s, plays on at ${v.at.toFixed(2)} s by method ${v.method})`)
    }
    try {
      await page.evaluate(() => (document.querySelector('video').currentTime = 60))
      await playsBeyond(page, 60.5, 'a jump to one minute')
      waited('for the jump')
      // The PC answers each pick by opening the film afresh. Its answer to
      // the first pick can come after the second pick or before it, and the
      // page has a different job in each case, so both are tried. Left to
      // chance, the same one came up nearly every time.
      //
      // First the second pick before the PC can have answered: the first
      // answer must then be left unused, and the film it opened closed. Not
      // with the keyboard for once: until the PC answers, the list goes
      // back to the track that is playing, so two key presses cannot be
      // aimed at the third track, nor be sure to beat the answer.
      await twice('the second pick ahead of the first answer', '2', () => page.evaluate(() => {
        const list = document.querySelector('[data-testid=pick-sound]')
        for (const track of ['1', '2']) {
          list.value = track
          list.dispatchEvent(new Event('change', { bubbles: true }))
        }
      }))
      // Then the second pick as soon as the first answer is in use (the list
      // then shows the first pick): the player is starting afresh at that
      // moment and its clock reads nothing.
      await twice('the second pick just after the first answer', '0', async () => {
        const answer = page.waitForResponse((res) => /\/api\/items\/[^/]+\/play$/.test(res.url()))
        await page.selectOption('[data-testid=pick-sound]', '1')
        await answer
        await page.waitForFunction(() => document.querySelector('[data-testid=pick-sound]').value === '1', null, { timeout: 10000 })
        await page.selectOption('[data-testid=pick-sound]', '0')
      })
    } finally {
      const r = await recorded()
      console.log(`      (waited ${waits.join(', ') || 'for nothing yet'}; lists of chunks asked for: ${r.lists}, for ${r.films} ${r.films === 1 ? 'film' : 'films'})`)
      console.log(`      (the player, with milliseconds since the step began: ${r.player})`)
      console.log(`      (asked of the PC, from when to when: ${r.asked})`)
    }
    // Changing the sound hands the film to the player afresh. The subtitles
    // are switched back on once it plays.
    assert.equal(await page.inputValue('[data-testid=pick-subtitles]'), subtitles, 'the same subtitles are still chosen')
    await subtitleShows('Said in the second half')
  })

  await step('a page the browser puts aside and brings back goes on playing', async () => {
    // When the viewer goes to another page in the same tab, a browser may
    // keep this one exactly as it is and bring it back on Back. It says so
    // with these two events. (A browser run by a test does not reliably do
    // this, so the events are sent by hand.)
    await page.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pagehide', { persisted: true })))
    await page.waitForTimeout(500) // time for a request to stop converting, had one been sent, to arrive
    assert.equal(await converters(), 1, 'the film is still open on the PC for the page that may come back')
    await page.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })))
    // A part of the film the player does not hold has to come from the PC.
    await page.evaluate(() => (document.querySelector('video').currentTime = 10))
    await playsBeyond(page, 10.5, 'the page came back and jumped to a part it had not fetched')
    const at = await page.evaluate(() => document.querySelector('video').currentTime)
    assert.ok(at < 20, `jumped to 10 s, now at ${at} s`)
    // A page that is closed for good still stops the conversion at once.
    await page.evaluate(() => {
      document.querySelector('video').pause()
      window.dispatchEvent(new PageTransitionEvent('pagehide', { persisted: false }))
    })
    for (let i = 0; (await converters()) > 0; i++) {
      assert.ok(i < 50, 'the film is still held open for conversion 5 seconds after its page was closed')
      await new Promise((r) => setTimeout(r, 100))
    }
    await focusByText(page, '← Back')
    await page.keyboard.press('Enter')
    await page.waitForSelector('text=Continue watching')
    // Back to how it was, so that the next film's subtitles are down to
    // what was chosen for that film.
    await showSubtitles('auto')
  })

  await step('a picture whose size is only known once the film plays raises no false alarm', async () => {
    // Safari's own chunk player does not know the size of the picture when
    // it first describes the film; the size follows a moment later. The
    // other engines know it at once, so the wait is imitated in all of
    // them: the size reads as nothing until the test says otherwise.
    const sizeUnknown = () => page.evaluate(() => {
      const real = Object.getOwnPropertyDescriptor(HTMLVideoElement.prototype, 'videoWidth')
      Object.defineProperty(HTMLVideoElement.prototype, 'videoWidth', { configurable: true, get: () => 0 })
      window.sizeBecomesKnown = () => {
        Object.defineProperty(HTMLVideoElement.prototype, 'videoWidth', real)
        document.querySelector('video').dispatchEvent(new Event('resize'))
      }
    })
    const alarm = () => page.evaluate(() => document.querySelector('[data-testid=play-problem]')?.textContent || '')
    await sizeUnknown()
    await focusByText(page, 'Three Sounds Test')
    await page.keyboard.press('Enter')
    await waitPlaying(page, 0.1)
    const from = await page.evaluate(() => document.querySelector('video').currentTime)
    await playsBeyond(page, from + 0.5, 'the film whose picture size is not known yet')
    const early = await page.evaluate(() => {
      const v = document.querySelector('video')
      let played = 0
      for (let i = 0; i < v.played.length; i++) played += v.played.end(i) - v.played.start(i)
      return { played, alarm: document.querySelector('[data-testid=play-problem]')?.textContent || '' }
    })
    // (On a machine so slow that seconds of film went by before this look,
    // the alarm may rightly be there already.)
    if (early.played < 2.5) assert.equal(early.alarm, '', 'no alarm while the film has only just begun to play')
    else console.log(`      (looked ${early.played.toFixed(1)} s into playing: too late to tell whether the alarm came too early)`)
    // If the size never comes, there really is no picture this browser can
    // show, and the viewer is told after a few seconds of playing.
    await page.waitForSelector('[data-testid=play-problem]', { timeout: 15000 }).catch(() => assert.fail('a film that plays on with no picture must be reported'))
    assert.match(await alarm(), /sound but not its picture/)
    await page.evaluate(() => window.sizeBecomesKnown())
    await page.waitForSelector('[data-testid=play-problem]', { state: 'detached', timeout: 5000 }).catch(() => assert.fail('the alarm must go once the size of the picture is known'))
    await page.evaluate(() => document.querySelector('video').pause())
    await focusByText(page, '← Back')
    await page.keyboard.press('Enter')
    await page.waitForSelector('text=Continue watching')
    // An ordinary file knows the size of its picture from the start. For
    // those, no size still means no picture, and is said at once.
    await sizeUnknown()
    await focusByText(page, 'Test Clip')
    await page.keyboard.press('Enter')
    await page.waitForSelector('[data-testid=play-problem]', { timeout: 15000 }).catch(() => assert.fail('an ordinary file with no picture must be reported as soon as it opens'))
    assert.match(await alarm(), /sound but not its picture/)
    await page.evaluate(() => window.sizeBecomesKnown())
    await page.evaluate(() => document.querySelector('video').pause())
    await focusByText(page, '← Back')
    await page.keyboard.press('Enter')
    await page.waitForSelector('text=Continue watching')
  })

  await step('a repackaged film resumes where it stopped, with its subtitles', async () => {
    const asked = []
    const note = (r) => /\/hls\//.test(r.url()) && asked.push(r.url().split('/').pop())
    page.on('request', note)
    await focusByText(page, 'Dolby Sound Test')
    await page.keyboard.press('Enter')
    await waitPlaying(page, 30)
    // Being put at the right place is not yet playing from it: wait for the
    // film to move on from wherever it resumed.
    const resumedAt = await page.evaluate(() => document.querySelector('video').currentTime)
    await page.waitForFunction((t) => document.querySelector('video').currentTime > t + 0.7, resumedAt, { timeout: 20000 })
    const v = await page.evaluate(() => {
      const el = document.querySelector('video')
      const held = Array.from({ length: el.buffered.length }, (_, i) => [el.buffered.start(i), el.buffered.end(i)])
      return {
        at: el.currentTime,
        from: held.length ? held[0][0] : -1,
        // A tenth of a second of slack, for an edge that falls a hair
        // beside the clock.
        covered: held.some(([a, b]) => a <= el.currentTime + 0.1 && el.currentTime <= b + 0.1),
        ranges: held.map(([a, b]) => `${a.toFixed(2)}-${b.toFixed(2)}`).join(' '),
        sub: document.querySelector('[data-testid=pick-subtitles]').value,
      }
    })
    assert.ok(resumedAt >= 30 && resumedAt < 38 && v.at < 39.5, `resumed at ${resumedAt}, now at ${v.at}`)
    page.off('request', note)
    console.log(`      (resumed at ${resumedAt.toFixed(2)} s and played on to ${v.at.toFixed(2)} s; asked for ${asked.join(' ')}; holding ${v.ranges})`)
    // In every engine: the player holds the part of the film it says it is
    // playing. Its clock alone only says where it was told to be.
    assert.ok(v.covered, `the player says it is at ${v.at} s but holds only: ${v.ranges || 'nothing'}`)
    // The first chunk fetched is the one from 30 seconds; the player must
    // place it exactly there, or everything after would be out of step.
    if (browserName === 'chromium') assert.ok(Math.abs(v.from - 30) < 0.25, `the chunk for 30 s was placed at ${v.from}`)
    assert.notEqual(v.sub, '', 'the subtitle choice was remembered')
    // The place is kept every ten seconds, and once more on leaving. Whoever
    // jumps and leaves at once must find the film where they left it.
    let told = []
    let unanswered = 0
    const listen = (r) => {
      if (!r.url().endsWith('/progress')) return
      told.push(r.postDataJSON().positionMs)
      unanswered++
      r.response().finally(() => unanswered--)
    }
    page.on('request', listen)
    await page.evaluate(() => (document.querySelector('video').currentTime = 12))
    await waitPlaying(page, 12.2)
    await page.goBack()
    await page.waitForSelector('text=Films (4)')
    await page.waitForTimeout(100)
    const kept = told[told.length - 1]
    assert.ok(kept >= 12000 && kept < 25000, `left at 12 s, but the PC was told ${told.join(', ') || 'nothing'}`)
    // Whoever pauses here, watches on with another device and then leaves the
    // film here must not be set back: a film that stood still says nothing.
    told = []
    await focusByText(page, 'Dolby Sound Test')
    await page.keyboard.press('Enter')
    await waitPlaying(page, 14)
    await page.evaluate(() => document.querySelector('video').pause())
    await page.waitForTimeout(300)
    for (let i = 0; unanswered && i < 100; i++) await page.waitForTimeout(50)
    assert.ok(told.length, 'the place where the film was paused was not kept')
    await page.waitForTimeout(100)
    told = []
    await page.goBack()
    await page.waitForSelector('text=Films (4)')
    page.off('request', listen)
    assert.deepEqual(told, [], 'a film that stood paused told the PC its place once more on leaving')
  })

  await step('a show: open it, finish episode 1, and episode 2 is next up', async () => {
    await focusByText(page, 'Shows (1)')
    await page.keyboard.press('Enter')
    await focusByText(page, 'Good Show')
    await page.keyboard.press('Enter')
    await page.waitForSelector('text=Season 1')
    await focusByText(page, 'Episode 1')
    await page.keyboard.press('Enter')
    await waitPlaying(page, 0.5)
    await page.evaluate(() => {
      const v = document.querySelector('video')
      v.currentTime = v.duration - 0.5
    })
    await page.waitForFunction(() => document.querySelector('video').ended, null, { timeout: 20000 })
    await page.waitForTimeout(300)
    await page.goto(base)
    await page.waitForSelector('text=Next up')
    await page.waitForSelector('text=Good Show · Season 1 · Episode 2')
  })

  await step('search finds the show without typing its whole name', async () => {
    await pressUntilFocused(page, '#search')
    await page.keyboard.type('goo')
    await page.waitForSelector('text=Search results')
    await page.waitForSelector('text=2 episodes · 1 watched')
    await page.keyboard.press(process.platform === 'darwin' ? 'Meta+A' : 'Control+A')
    await page.keyboard.press('Backspace')
    await page.waitForSelector('text=Films (4)')
  })

  // The way out for a film the browser cannot play well: a real video
  // player. Which way depends on where the browser is.
  const hasFocus = (p, selector) => p.evaluate((s) => document.activeElement === document.querySelector(s), selector)
  let handedLink
  // (Without a network address this whole run is on the PC's own address,
  // where there is no "other device" to be.)
  if (!remote) console.log('  --  no network address here: what another device is offered by "Open in another player" was not checked')
  else await step('another device is offered a file for VLC and a link to copy, keyboard only', async () => {
    await focusByText(page, 'Test Clip')
    await page.keyboard.press('Enter')
    await waitPlaying(page, 0.2)
    // Stopped at a known place, which the other player must start from: in
    // the eighth second. (The middle of it, as a browser may put the film a
    // hair beside where it was told to.)
    const stopAt = (seconds) => page.evaluate((s) => {
      const v = document.querySelector('video')
      v.pause()
      v.currentTime = s + 0.5
    }, seconds).then(() => page.waitForFunction((s) => {
      const v = document.querySelector('video')
      return v.paused && !v.seeking && Math.floor(v.currentTime) === s
    }, seconds, { timeout: 20000 }))
    await stopAt(7)
    await focusByText(page, 'Open in another player')
    // On another device the button opens and closes an offer, and says so
    // to a screen reader from the start, not only once it has been pressed.
    assert.equal(await page.getAttribute('[data-testid=open-elsewhere]', 'aria-expanded'), 'false', 'before it is pressed, the button says its offer is closed')
    await page.keyboard.press('Enter')
    await page.waitForSelector('[data-testid=elsewhere-offer]')
    assert.equal(await page.getAttribute('[data-testid=open-elsewhere]', 'aria-expanded'), 'true')
    assert.ok(await hasFocus(page, '[data-testid=open-elsewhere]'), 'the keyboard is still on the button that was pressed')
    assert.equal(await page.locator('[data-testid=elsewhere-problem]').count(), 0, `nothing went wrong, yet the page says: ${await page.locator('[data-testid=elsewhere-problem]').allTextContents()}`)

    // The next two stops of the keyboard are the file for VLC and the link.
    await page.keyboard.press(TAB)
    assert.ok(await hasFocus(page, '[data-testid=elsewhere-vlc]'), 'the keyboard goes on to the file for VLC')
    const file = await page.evaluate(() => ({ text: document.activeElement.textContent, href: document.activeElement.getAttribute('href'), download: document.activeElement.hasAttribute('download') }))
    assert.equal(file.text, 'Download a file for VLC')
    // The file is asked for from the eighth second, with a link that ends
    // when the link shown on the page does.
    assert.match(file.href, /^\/api\/items\/[0-9a-f]{32}\/handoff\.xspf\?at=7&until=\d+$/)
    const until = Number(file.href.replace(/.*until=/, ''))
    assert.ok(file.download, 'the file is offered as a download')
    await page.keyboard.press(TAB)
    assert.ok(await hasFocus(page, '[data-testid=elsewhere-link]'), 'the keyboard goes on to the link')
    // (Safari's engine selects a moment after the box takes the keyboard.)
    await page.waitForFunction(() => {
      const el = document.activeElement
      return el.selectionStart === 0 && el.selectionEnd === el.value.length
    }, null, { timeout: 3000 }).catch(() => {})
    const link = await page.evaluate(() => {
      const el = document.activeElement
      return { value: el.value, from: el.selectionStart, to: el.selectionEnd, readOnly: el.readOnly, label: el.labels[0]?.textContent || '' }
    })
    assert.ok(link.value.startsWith(base + '/stream/'), `the link is a whole address, at the address this device uses: ${link.value.replace(/[?].*/, '')}`)
    assert.ok(link.readOnly && link.from === 0 && link.to === link.value.length, 'reaching the link selects all of it, ready to copy')
    assert.match(link.label, /copy this link/)
    // What the link is good for is said, with the end the PC gave: a time
    // on the clock and a day, for the link and for the file alike.
    const life = await page.evaluate(async (path) => (await (await fetch(path)).json()).validSeconds, file.href.replace(/\.xspf.*/, ''))
    assert.equal(life, 12 * 3600, 'a link lasts twelve hours')
    assert.equal(new URL(link.value).searchParams.get('e'), String(until), 'the file is asked for with the end of the link that is shown')
    assert.ok(Math.abs(until - (Date.now() / 1000 + 12 * 3600)) < 600, 'and that end is twelve hours away')
    const terms = await page.textContent('[data-testid=elsewhere-terms]')
    const said = terms.match(/^The link and the downloaded file play this one film without signing in\. Both stop working at (.+) on (Sunday|Monday|Tuesday|Wednesday|Thursday|Friday|Saturday), or as soon as you sign out\. Until then, anyone who has them can watch the film with them\.$/)
    assert.ok(said, `what the page says about the link and the file: ${terms}`)
    // The time is this device's own way of writing the end. (A minute
    // either way: the page and the PC each looked at a clock.)
    const ways = await page.evaluate((end) => [end - 60, end, end + 60].map((s) => {
      const d = new Date(s * 1000)
      return d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }) + ' on ' + ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'][d.getDay()]
    }), until)
    assert.ok(ways.includes(`${said[1]} on ${said[2]}`), `the page says "${said[1]} on ${said[2]}"; the link ends at one of ${ways.join(' / ')}`)
    assert.equal((await fetch(link.value, { headers: { Range: 'bytes=0-9' } })).status, 206, 'the link plays with no sign-in')
    handedLink = link.value

    // The file for VLC: a playlist with the film's name, a link of the
    // same kind, and the place the film was stopped at.
    const res = await page.request.get(base + file.href)
    assert.equal(res.status(), 200)
    assert.match(res.headers()['content-type'], /^application\/xspf\+xml/)
    assert.match(res.headers()['content-disposition'], /^attachment; filename="Test Clip\.xspf"$/)
    const list = await res.text()
    assert.match(list, /<title>Test Clip<\/title>/)
    assert.match(list, /<vlc:option>start-time=7<\/vlc:option>/)
    const inList = (list.match(/<location>([^<]+)<\/location>/) || [])[1]?.replace(/&amp;/g, '&')
    assert.ok(inList && inList.startsWith(base + '/stream/'), 'the playlist holds a whole address')
    assert.equal(new URL(inList).searchParams.get('e'), String(until), 'the link in the playlist ends when the page says it does')
    assert.equal((await fetch(inList, { headers: { Range: 'bytes=0-9' } })).status, 206, 'the link in the playlist plays with no sign-in')
    assert.equal((await fetch(base + file.href)).status, 401, 'the playlist itself is only given to someone signed in')

    if (browserName === 'chromium') {
      // Pressed for real: the file that arrives starts the film where it
      // is at that moment, which is no longer where it was when the offer
      // opened.
      await stopAt(9)
      await pressUntilFocused(page, '[data-testid=elsewhere-vlc]', 'Shift+Tab')
      const [download] = await Promise.all([page.waitForEvent('download', { timeout: 20000 }), page.keyboard.press('Enter')])
      assert.equal(download.suggestedFilename(), 'Test Clip.xspf')
      assert.match(readFileSync(await download.path(), 'utf8'), /<vlc:option>start-time=9<\/vlc:option>/)
      assert.ok(await hasFocus(page, '[data-testid=elsewhere-vlc]'), 'the keyboard is still on the download after it was pressed')
      // It looks like a button, so Space presses it too, and does not
      // scroll the page as Space on an ordinary link would.
      await stopAt(11)
      const scrolled = () => page.evaluate(() => window.scrollY)
      const before = await scrolled()
      const [again] = await Promise.all([
        page.waitForEvent('download', { timeout: 20000 }).catch(() => assert.fail('Space on "Download a file for VLC" downloaded nothing')),
        page.keyboard.press('Space'),
      ])
      assert.equal(again.suggestedFilename(), 'Test Clip.xspf')
      assert.match(readFileSync(await again.path(), 'utf8'), /<vlc:option>start-time=11<\/vlc:option>/)
      assert.equal(await scrolled(), before, 'Space on the download did not scroll the page')
      assert.ok(await hasFocus(page, '[data-testid=elsewhere-vlc]'), 'the keyboard is still on the download after Space')
    }

    // Only the browser on the PC may start the PC's video player.
    const refused = await page.evaluate(async (path) => {
      const r = await fetch(path, { method: 'POST', headers: { 'X-Requested-With': 'localmedia', 'Content-Type': 'application/json' }, body: '{}' })
      return { status: r.status, error: (await r.json()).error }
    }, file.href.replace(/handoff\.xspf.*/, 'open-local'))
    assert.equal(refused.status, 403)
    assert.match(refused.error, /from the browser on that PC/)
    assert.ok(!existsSync(openedInPlayer), 'nothing was opened on the PC for another device')

    // A second press puts the offer away, and the keyboard stays put.
    await focusByText(page, 'Open in another player')
    await page.keyboard.press('Enter')
    await page.waitForSelector('[data-testid=elsewhere-offer]', { state: 'detached' })
    assert.ok(await hasFocus(page, '[data-testid=open-elsewhere]'))
    await focusByText(page, '← Back')
    await page.keyboard.press('Enter')
    await page.waitForSelector('text=Continue watching')
  })

  await step('on the PC, a film this browser cannot play is opened in the PC\'s own video player, keyboard only', async () => {
    // The browser on the PC is made out to play nothing at all, which is
    // how a film it cannot play looks to the PC.
    const say = (caps) => setupPage.evaluate(async (c) => (await fetch('/api/capabilities', {
      method: 'POST', headers: { 'X-Requested-With': 'localmedia', 'Content-Type': 'application/json' }, body: JSON.stringify(c),
    })).status, caps)
    assert.equal(await say({ containers: {}, video: {}, audio: {}, hls: false }), 200)
    await focusByText(setupPage, 'Test Clip')
    await setupPage.keyboard.press('Enter')
    // The page says the film does not play here, and shows no player.
    await setupPage.waitForSelector('[data-testid=play-problem]')
    assert.equal(await setupPage.locator('video').count(), 0, 'there is no player on the page')
    await focusByText(setupPage, 'Open in another player')
    // On the PC the button acts at once; it has no offer to open or close.
    assert.equal(await setupPage.getAttribute('[data-testid=open-elsewhere]', 'aria-expanded'), null)
    let asked = 0
    const count = (r) => { if (r.method() === 'POST' && r.url().endsWith('/open-local')) asked++ }
    setupPage.on('request', count)
    // Enter is pressed and held, as a hand resting on the key does: the
    // keyboard then repeats it many times a second. That is one press.
    const pressed = Date.now()
    for (let i = 0; i < 20; i++) {
      await setupPage.keyboard.down('Enter')
      await new Promise((r) => setTimeout(r, 25))
    }
    await setupPage.keyboard.up('Enter')
    await setupPage.waitForFunction(() => /Opened in this PC's video player/.test(document.querySelector('[data-testid=elsewhere-said]')?.textContent || ''), null, { timeout: 20000 })
      .catch(async () => assert.fail(`the page did not say the film was opened; it says: ${await setupPage.textContent('[data-testid=elsewhere]')}`))
    assert.match(await setupPage.textContent('[data-testid=elsewhere-said]'), /starts from the beginning/, 'the page says where the film starts in the other player')
    assert.ok(await hasFocus(setupPage, '[data-testid=open-elsewhere]'), 'the keyboard is still on the button that was pressed')
    // On the PC there is nothing to download or copy: the film is open.
    assert.equal(await setupPage.locator('[data-testid=elsewhere-offer]').count(), 0)
    // What the PC was asked to open: the film's own file, once, and
    // nothing else.
    assert.equal(asked, 1, `a held key asked the PC to open the film ${asked} times`)
    assert.equal(readFileSync(openedInPlayer, 'utf8'), join(media, 'Test Clip.mp4') + '\n')
    // A second press right away (this time with Space) opens nothing
    // more: a player takes a moment to appear, and the page says so.
    await setupPage.keyboard.press('Space')
    if (Date.now() - pressed < 4000) {
      await setupPage.waitForFunction(() => /was opened in this PC's video player a moment ago/.test(document.querySelector('[data-testid=elsewhere-said]')?.textContent || ''), null, { timeout: 20000 })
        .catch(async () => assert.fail(`pressed again at once, the page says: ${await setupPage.textContent('[data-testid=elsewhere]')}`))
      assert.equal(asked, 1, 'a second press right away asked the PC again')
      assert.equal(readFileSync(openedInPlayer, 'utf8'), join(media, 'Test Clip.mp4') + '\n')
    } else console.log('  --  this machine took over four seconds for one press, so what a second press right away does was not checked')
    setupPage.off('request', count)
    // Back to a browser that says what it really plays.
    await setupPage.goto(local)
    await setupPage.waitForSelector('text=Films (4)')
    await setupPage.waitForFunction(async () => Object.keys((await (await fetch('/api/diagnostics')).json()).device.containers).length > 0, null, { timeout: 10000 })
  })

  await step('the stream link stops working after signing out', async () => {
    const link = await page.evaluate(async () => {
      const items = (await (await fetch('/api/movies')).json()).items
      const play = async (title) => {
        const it = items.find((x) => x.title === title)
        const r = await fetch(`/api/items/${it.id}/play`, { method: 'POST', headers: { 'X-Requested-With': 'localmedia', 'Content-Type': 'application/json' }, body: '{}' })
        return (await r.json()).url
      }
      return { file: await play('Test Clip'), chunks: await play('Dolby Sound Test') }
    })
    assert.match(link.file, /^\/stream\//)
    assert.match(link.chunks, /^\/hls\//)
    assert.equal((await fetch(base + link.file, { headers: { Range: 'bytes=0-9' } })).status, 206, 'the file link works with no cookie')
    assert.equal((await fetch(base + link.chunks)).status, 200, 'the chunk list works with no cookie')
    await focusByText(page, 'Sign out')
    await page.keyboard.press('Enter')
    await page.waitForSelector('text=Sign in to Local Media')
    assert.equal((await fetch(base + link.file)).status, 403)
    assert.equal((await fetch(base + link.chunks)).status, 403)
    if (handedLink) assert.equal((await fetch(handedLink)).status, 403, 'the link given for another player ends with the sign-in too')
  })

  await step('the support bundle downloads for the owner', async () => {
    const res = await setupPage.request.get(local + '/api/support-bundle')
    assert.equal(res.status(), 200)
    const body = await res.body()
    assert.equal(body.subarray(0, 2).toString(), 'PK')
    assert.ok(!body.includes(Buffer.from('a good password')))
  })

  const longName = 'The Very Long Evening on Which Nobody Could Agree on What to Watch'

  // The letters of a long collection are worked out by the page, and the order
  // of the films by the PC. Here the two have to agree.
  await step('forty films have letters to jump to, in the order the PC keeps, keyboard only', async () => {
    const names = ['12 Lanterns', '7 Bridges', "'Til the Tide Turns", 'A', 'A Blue Door', 'An Open Window', 'The Amber Ferry', 'Amber Road', 'Anchor', 'the quiet Harbour', 'The Zither', 'Theatre Street', 'Åse on the Ice', 'Élan', longName]
    for (let i = 0; names.length < 36; i++) names.push(`${i % 3 ? '' : 'The '}${'Copper,Distant,Early,Hollow,Kestrel,Last,Midnight,Orchard,Paper,Silver,Winter'.split(',')[i % 11]} ${i % 2 ? 'Signal' : 'Kitchen'}`)
    // Exact copies of one file are one film to the PC, whatever they are called,
    // so each gets its name written into it, in a box that players skip.
    const clip = readFileSync(join(here, 'fixtures', 'Test Clip.mp4'))
    for (const n of names) {
      const box = Buffer.from('....free' + n)
      box.writeUInt32BE(box.length)
      writeFileSync(join(media, `${n} (2001).mp4`), Buffer.concat([clip, box]))
    }
    assert.equal(await setupPage.locator('.plates').count(), 0, 'four films need no letters')
    await focusByText(setupPage, 'Look for new files')
    await setupPage.keyboard.press('Enter')
    await setupPage.waitForSelector('text=Films (40)')
    const titles = await setupPage.evaluate(async () => (await (await fetch('/api/movies')).json()).items.map((it) => it.title))
    const letterOf = (title) => title.replace(/^(the|a|an) (?=.)/i, '')[0].toUpperCase().replace(/[^\p{L}]/u, '#')
    const wanted = titles.map(letterOf).filter((l, i, all) => l !== all[i - 1])
    assert.deepEqual(await setupPage.$$eval('.plates button', (all) => all.map((b) => b.textContent)), wanted, 'every letter once, in the order of the films: ' + titles.join(', '))
    const at = () => setupPage.evaluate(() => {
      const here = document.activeElement
      const film = Array.from(document.querySelectorAll('[data-key^="films:"]')).indexOf(here)
      return { film, inView: film >= 0 && here.getBoundingClientRect().top >= document.querySelector('.switch-bar').getBoundingClientRect().bottom, letter: here.textContent }
    })
    // One stop of the keyboard, the arrow keys along it, Enter to jump, and
    // Shift and Tab back to it. (On the way to the heading the keyboard runs
    // past all the films, and the letters follow the page: it has to have
    // come to rest at the top again first.)
    await focusByText(setupPage, 'Films (40)')
    await setupPage.waitForFunction((l) => document.querySelector('.plates [tabindex="0"]').textContent === l, wanted[0], { timeout: 5000 })
    await pressUntilFocused(setupPage, '.plates [tabindex="0"]')
    for (const [i, letter] of wanted.entries()) {
      if (i) await setupPage.keyboard.press('ArrowRight')
      assert.equal((await at()).letter, letter)
      await setupPage.keyboard.press('Enter')
      const now = await at()
      assert.equal(now.film, titles.findIndex((t) => letterOf(t) === letter), `${letter} leads to its first film`)
      assert.ok(now.inView, `the first film with ${letter} is not hidden below the bar`)
      if (i < wanted.length - 1) await setupPage.keyboard.press('Shift+' + TAB)
    }
    // Who opens a film from there comes back to it.
    const last = await at()
    await setupPage.keyboard.press('Enter')
    await setupPage.waitForSelector('video')
    await focusByText(setupPage, '← Back')
    await setupPage.keyboard.press('Enter')
    await setupPage.waitForSelector('.plates')
    await setupPage.waitForFunction(() => document.activeElement?.matches('[data-key^="films:"]'), null, { timeout: 5000 })
    assert.equal((await at()).film, last.film, 'back from a film, the keyboard is on the same film')
    // The PC is still looking into the new files; the folder is removed below.
    await setupPage.waitForFunction(async () => (await (await fetch('/api/home')).json()).inspection.pending === 0, null, { timeout: 60000, polling: 500 })
  })

  await step('films and shows keep a place of their own when one goes from one list to the other, keyboard only', async () => {
    const shown = (start) => setupPage.evaluate((s) => {
      const bar = document.querySelector('.switch-bar').getBoundingClientRect().bottom
      const all = Array.from(document.querySelectorAll(`[data-key^="${s}"]`)).map((e) => ({ name: e.textContent, top: Math.round(e.getBoundingClientRect().top - bar) }))
      return all.find((e) => e.top >= 0) || { name: '', top: NaN }
    }, start)
    // Far down among the films, by way of a letter.
    await pressUntilFocused(setupPage, '.plates [tabindex="0"]')
    for (let i = 0; i < 40 && (await setupPage.evaluate(() => document.activeElement.textContent)) !== 'T'; i++) await setupPage.keyboard.press('ArrowRight')
    await setupPage.keyboard.press('Enter')
    await setupPage.keyboard.press('Shift+' + TAB)
    for (let i = 0; i < 10 && !(await setupPage.evaluate(() => document.activeElement.textContent.startsWith('Shows'))); i++) await setupPage.keyboard.press('Shift+' + TAB)
    const before = await shown('films:')
    assert.ok(await setupPage.evaluate(() => window.scrollY > 600), 'the page is far down')
    await setupPage.keyboard.press('Enter')
    await setupPage.waitForSelector('[data-key^="shows:"]')
    const first = await shown('shows:')
    assert.match(first.name, /Good Show/)
    assert.ok(first.top < 300, `the first show stands ${first.top} below the bar, and not at the start of its list`)
    await setupPage.keyboard.press('Shift+' + TAB)
    await setupPage.keyboard.press('Enter')
    await setupPage.waitForSelector('[data-key^="films:"]')
    const after = await shown('films:')
    assert.equal(after.name, before.name, 'back among the films, the same film is the first below the bar')
    assert.ok(Math.abs(after.top - before.top) <= 2, `it stood ${before.top} below the bar and now stands ${after.top}`)
  })

  await step('letters to jump to can be read under the mouse too, by day and in the evening', async () => {
    const contrast = (selector) => setupPage.evaluate((s) => {
      const numbers = (c) => (c.match(/[\d.]+/g) || []).map(Number)
      const bright = (c) => {
        const [r, g, b] = c.map((v) => (v / 255 <= .04045 ? v / 255 / 12.92 : ((v / 255 + .055) / 1.055) ** 2.4))
        return .2126 * r + .7152 * g + .0722 * b
      }
      const el = document.querySelector(s)
      let ground = el
      while (ground.parentElement && numbers(getComputedStyle(ground).backgroundColor)[3] === 0) ground = ground.parentElement
      const [a, b] = [bright(numbers(getComputedStyle(el).color)), bright(numbers(getComputedStyle(ground).backgroundColor))]
      return (Math.max(a, b) + .05) / (Math.min(a, b) + .05)
    }, selector)
    for (const colorScheme of ['dark', 'light']) {
      await setupPage.emulateMedia({ colorScheme })
      for (const letter of ['.plates [aria-current]', '.plates button:not([aria-current])']) {
        await setupPage.hover(letter)
        await setupPage.waitForTimeout(300)
        const r = await contrast(letter)
        assert.ok(r >= 4.5, `${letter} under the mouse in the ${colorScheme} colours: ${r.toFixed(2)} to 1`)
      }
    }
    await setupPage.mouse.move(0, 0)
  })

  await step('the whole picture is in view on a phone turned on its side and in a low window, and no page runs off the side of a small phone', async () => {
    const was = setupPage.viewportSize()
    const ids = await setupPage.evaluate(async (long) => {
      const all = (await (await fetch('/api/movies')).json()).items
      return ['Test Clip', long].map((t) => all.find((it) => it.title === t).id)
    }, longName)
    const inside = async (what) => assert.ok(await setupPage.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${what} can be pushed sideways`)
    for (const id of ids) {
      await setupPage.goto(`${local}/watch/${id}`)
      await setupPage.waitForSelector('video')
      for (const [width, height] of [[844, 338], [667, 325], [568, 280], [1280, 580]]) {
        await setupPage.setViewportSize({ width, height })
        const at = await setupPage.evaluate(() => {
          const r = document.querySelector('.screen').getBoundingClientRect()
          return { top: Math.round(r.top + scrollY), bottom: Math.round(r.bottom + scrollY), width: Math.round(r.width) }
        })
        assert.ok(at.top >= 0 && at.bottom <= height && at.width >= 280, `in a window of ${width} by ${height} the picture goes from ${at.top} to ${at.bottom} and is ${at.width} wide`)
        await inside(`the player at ${width}`)
      }
      for (const width of [375, 320]) {
        await setupPage.setViewportSize({ width, height: 568 })
        await inside(`the player at ${width}`)
      }
    }
    // On a phone turned on its side the film one was watching can be carried
    // on with at once, whatever it is called.
    for (const id of ids) {
      const kept = await setupPage.evaluate(async (id) => (await fetch(`/api/items/${id}/progress`, { method: 'PUT', headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'localmedia' }, body: '{"positionMs":15000,"durationMs":40000}' })).status, id)
      assert.equal(kept, 200, 'the place in a film was not taken')
      await setupPage.goto(local)
      const go = await setupPage.waitForSelector('.lead .go')
      for (const [width, height] of [[932, 378], [844, 338], [812, 325], [667, 325]]) {
        await setupPage.setViewportSize({ width, height })
        const at = await go.boundingBox()
        assert.ok(at.y >= 0 && at.y + at.height <= height, `in a window of ${width} by ${height} "Carry on" goes from ${Math.round(at.y)} to ${Math.round(at.y + at.height)}`)
      }
    }
    await setupPage.waitForSelector('text=Films (40)')
    for (const width of [375, 320]) {
      await setupPage.setViewportSize({ width, height: 568 })
      await inside(`the library at ${width}`)
      await focusByText(setupPage, 'Settings')
      await setupPage.keyboard.press('Enter')
      await setupPage.waitForSelector('text=Posters and descriptions from the internet')
      await inside(`the settings at ${width}`)
      await setupPage.keyboard.press('Escape')
      await pressUntilFocused(setupPage, '#search')
      await setupPage.keyboard.type('good')
      await setupPage.waitForSelector('text=Search results', { state: 'attached' })
      await inside(`what was found at ${width}`)
      await setupPage.keyboard.press(process.platform === 'darwin' ? 'Meta+A' : 'Control+A')
      await setupPage.keyboard.press('Backspace')
      await setupPage.waitForSelector('text=Films (40)')
    }
    await setupPage.setViewportSize(was)
  })

  const real = consoleErrors.filter((e) => !/401|403|Failed to load resource/.test(e))
  assert.deepEqual(real, [], 'no script errors in the page')
  console.log(`\nAll ${steps.length} steps passed in ${browserName}.`)
} catch (err) {
  failed = true
  console.error('\nFAILED after: ' + (steps[steps.length - 1] || '(start)'))
  console.error(err)
  console.error('\n--- server log ---\n' + serverLog.replace(/\d+\.\d+\.\d+\.\d+/g, '[address]'))
} finally {
  if (browser) await browser.close()
  server.kill()
  await new Promise((r) => setTimeout(r, 300))
  for (const d of [data, media]) rmSync(d, { recursive: true, force: true })
}
process.exit(failed ? 1 : 0)
