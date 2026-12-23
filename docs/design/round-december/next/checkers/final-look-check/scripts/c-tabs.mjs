// Films and Shows: what is seen after the switch, far down and near the top;
// is each list's place kept; does the keyboard stay on the button.
import { open, remote, local, phone, film, show, episode, manyFilms, manyShows, library, wait, shots } from './h.mjs'
const b = await open()
const sh = manyShows(75)
const begun = [film('Everyone at the Table Is Lying', { year: 2022, positionMs: 2869000, durationMs: 7174000 }), film('Kestrel Down', { year: 1979, positionMs: 700000, durationMs: 5760000 })]
const seen = (p) => p.evaluate(() => {
  const bar = document.querySelector('.switch-bar'), under = bar.getBoundingClientRect().bottom
  const list = document.querySelector('.switch-bar ~ ul')
  const all = Array.from(list.children)
  const i = all.findIndex((e) => e.querySelector('.cover').getBoundingClientRect().bottom > under + 4)
  const c = i >= 0 ? all[i].querySelector('.cover').getBoundingClientRect() : null
  const inView = all.filter((e) => { const r = e.querySelector('.cover').getBoundingClientRect(); return r.bottom > under && r.top < innerHeight }).length
  return { tab: document.querySelector('.switch button[aria-pressed=true]').textContent.replace(/\s+/g, ' '), y: Math.round(scrollY), max: document.documentElement.scrollHeight - innerHeight, bar: Math.round(bar.getBoundingClientRect().top), under: Math.round(under), first: i, top: c ? Math.round(c.top) : null, name: i >= 0 ? all[i].querySelector('[data-key]').getAttribute('data-key') : '', inView, on: document.activeElement.textContent.slice(0, 5) }
})
const press = async (p, name) => { await p.evaluate((n) => { const b = Array.from(document.querySelectorAll('.switch button')).find((x) => x.textContent.startsWith(n)); b.focus({ preventScroll: true }); b.click() }, name); await wait(60) }
const say = (r) => `y ${r.y}/${r.max} bar at ${r.bar}, first in view no ${r.first + 1} at ${r.top} (bar ends ${r.under}), ${r.inView} in view, keyboard on ${r.on}`
const libs = { '1000/75': [manyFilms(1000), sh], '1000/20': [manyFilms(1000), sh.slice(0, 20)], '18/3': [manyFilms(18), sh.slice(0, 3)], '200/3': [manyFilms(200), sh.slice(0, 3)] }
const part = process.argv[2]
for (const [size, o] of Object.entries({ '390x664': { viewport: { width: 390, height: 664 }, ...phone }, '844x340': { viewport: { width: 844, height: 340 }, ...phone }, '320x568': { viewport: { width: 320, height: 568 }, ...phone }, '768x1024': { viewport: { width: 768, height: 1024 } }, '1440x900': { viewport: { width: 1440, height: 900 } } })) {
  if (part && size !== part) continue
  for (const [lib, [movies, shows]] of Object.entries(libs)) {
    const c = await b.context({ base: remote, ...o, mock: { movies, shows, home: { continue: begun, nextUp: [] } } })
    const p = await c.newPage()
    for (const depth of lib === '18/3' ? [0, 300, 900, 1900] : [5000, 20000]) {
      await p.evaluate(() => sessionStorage.clear()).catch(() => 0)
      await p.goto(remote); await library(p)
      await p.evaluate((y) => window.scrollTo(0, y), depth); await wait(80)
      const a = await seen(p)
      await press(p, 'Shows'); const s1 = await seen(p)
      await press(p, 'Films'); const a2 = await seen(p)
      await press(p, 'Shows'); const s2 = await seen(p)
      await p.evaluate(() => window.scrollBy(0, 300)); await wait(60)
      const s3 = await seen(p)
      await press(p, 'Films'); const a3 = await seen(p)
      await press(p, 'Shows'); const s4 = await seen(p)
      const good = (x, y) => (x.name === y.name && Math.abs(x.top - y.top) <= 2 ? 'same place' : `MOVED (${y.first + 1} at ${y.top}, was ${x.first + 1} at ${x.top})`)
      console.log(`${size} ${lib} down ${depth}: films ${say(a)}`)
      console.log(`     Shows: ${say(s1)}${depth > 900 && (s1.first !== 0 || s1.top < s1.under - 1) ? ' <<< NOT AT ITS BEGINNING' : ''}`)
      console.log(`     back to Films: ${good(a, a2)}; Shows again: ${good(s1, s2)}; 300 further: no ${s3.first + 1} at ${s3.top}; Films: ${good(a, a3)}; Shows: ${good(s3, s4)}`)
      if (lib === '18/3' && depth === 1900) { await press(p, 'Films'); await press(p, 'Shows'); await p.screenshot({ path: `${shots}/tabs-${size}-short.png` }) }
    }
    await c.close()
  }
}
await b.close()
