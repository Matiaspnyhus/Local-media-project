// The two pages the server writes itself, by day and in the evening, on a
// phone and a PC. Starts a program with nothing set up, and stops it again.
import { spawn } from 'node:child_process'
import { mkdirSync, writeFileSync } from 'node:fs'
import { open, S, wait, shots, sideways, phone } from './h.mjs'
import { networkInterfaces } from 'node:os'
const data = `${S}/data-nothing`
mkdirSync(data, { recursive: true })
const prog = spawn(`${S}/src/localmedia`, ['--data', data, '--port', '18781', '--no-browser', '--no-tray', '--no-update'], { stdio: 'ignore' })
writeFileSync(`${S}/nothing.pid`, String(prog.pid))
const lan = Object.values(networkInterfaces()).flat().find((a) => a && a.family === 'IPv4' && !a.internal).address
for (let i = 0; i < 60; i++) { await wait(100); if (await fetch('http://localhost:18781/health').then((r) => r.ok, () => false)) break }
const b = await open(['--host-resolver-rules=MAP films.example 127.0.0.1'])
try {
  for (const scheme of ['light', 'dark']) {
    for (const [name, o] of Object.entries({ phone: { viewport: { width: 390, height: 664 }, ...phone }, small: { viewport: { width: 320, height: 568 }, ...phone }, pc: { viewport: { width: 1440, height: 900 } } })) {
      const c = await b.browser.newContext({ ...o, colorScheme: scheme })
      const p = await c.newPage()
      const errors = []
      p.on('console', (m) => { if (m.type() === 'error') errors.push(m.text().slice(0, 160)) })
      for (const [what, url] of [['notyet', `http://${lan}:18781/`], ['name', 'http://films.example:18781/']]) {
        const r = await p.goto(url)
        const m = await p.evaluate(() => { const s = getComputedStyle(document.body), h = getComputedStyle(document.querySelector('h1')); return { bg: s.backgroundColor, ink: s.color, font: h.fontFamily, size: h.fontSize, htmlBg: getComputedStyle(document.documentElement).backgroundColor, text: document.body.innerText.replace(/\s+/g, ' ').slice(0, 260) } })
        console.log(scheme, name, what, r.status(), JSON.stringify(m), 'sideways', await sideways(p), errors.length ? 'ERRORS ' + errors.join(' | ') : '')
        await p.screenshot({ path: `${shots}/bare-${what}-${name}-${scheme}.png` })
      }
      await c.close()
    }
  }
} finally {
  await b.close()
  prog.kill()
}
