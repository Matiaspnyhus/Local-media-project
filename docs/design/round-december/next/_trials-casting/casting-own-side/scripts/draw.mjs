import { createRequire } from 'node:module'
const require = createRequire('/home/user/Local-media-project/e2e/run.mjs')
const { chromium } = require('playwright')
const L = '/tmp/claude-0/s/468649698126/scratchpad/casting-own-side/look/'
const b = await chromium.launch()
for (const [size, w, h, s] of [['phone', 390, 844, 2], ['pc', 1280, 800, 1]])
  for (const [view, look] of [['list', 'dark'], ['remote', 'dark'], ['strip', 'light'], ['strip', 'dark']]) {
    const p = await b.newPage({ viewport: { width: w, height: h }, deviceScaleFactor: s })
    await p.goto(`file://${L}tv.html?view=${view}&look=${look}`); await p.evaluate(() => document.fonts.ready); await p.waitForTimeout(150)
    const wide = await p.evaluate(() => document.documentElement.scrollWidth), tall = await p.evaluate(() => document.documentElement.scrollHeight)
    await p.screenshot({ path: `${L}${size}-${view}-${look}.png`, fullPage: view !== 'strip' })
    console.log(size, view, look, 'page', wide + 'x' + tall, 'window', w + 'x' + h); await p.close()
  }
await b.close()
