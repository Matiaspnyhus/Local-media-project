// A shortened name shown whole under the keyboard: which words are broken in
// the middle, and how far does the page below move? With and without a repair.
import { open, remote, film, episode, manyFilms, manyShows, library, wait, shots } from './h.mjs'
const TV = 'Mozilla/5.0 (SMART-TV; Linux; Tizen 7.0) AppleWebKit/537.36 (KHTML, like Gecko) Version/7.0 Chrome/94.0.4606.31 TV Safari/537.36'
const b = await open()
const P = (it, ms = 1500000) => ({ ...it, positionMs: ms })
const shows = manyShows(8)
const names = ['Kestrel Down', "The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice", 'A Short History of Perfectly Reasonable Misunderstandings', 'The Last Summer Before the International Exhibition', 'My Grandmother and Her Extraordinary Greenhouse', 'The Day the Whole Village Learned to Swim Underwater']
const fix = process.env.CSS
for (const [name, o] of Object.entries({ tv: { viewport: { width: 1920, height: 1080 }, userAgent: TV }, pc: { viewport: { width: 1440, height: 900 } }, low: { viewport: { width: 1366, height: 625 } } })) {
  const c = await b.context({ ...o, base: remote, mock: { movies: [...names.slice(1).map((n) => film(n, { year: 2011 })), ...manyFilms(30)], shows, home: { continue: names.map((n) => P(film(n, { year: 2012 }))), nextUp: [episode(shows[1], 1, 4, 'Fog, Then More Fog')] } } })
  const p = await c.newPage()
  await p.goto(remote)
  await library(p)
  if (fix) { await p.addStyleTag({ content: fix }); await wait(150) }
  const r = await p.evaluate(async () => {
    const out = []
    const foot = () => document.querySelector('footer').getBoundingClientRect().top + scrollY
    for (const f of document.querySelectorAll('.film')) {
      if (!f.querySelector('.rest')) continue
      document.activeElement?.blur()
      await new Promise((r) => setTimeout(r, 40))
      const was = foot()
      f.focus({ preventScroll: true })
      await new Promise((r) => setTimeout(r, 40))
      const t = f.querySelector('.title')
      const cuts = []
      const w = document.createTreeWalker(t, NodeFilter.SHOW_TEXT)
      let n, last = null
      while ((n = w.nextNode())) for (let i = 0; i < n.data.length; i++) {
        const g = document.createRange(); g.setStart(n, i); g.setEnd(n, i + 1)
        const q = g.getClientRects()[0], ch = n.data[i]
        if (!q || !q.width || /\s/.test(ch)) { last = null; continue }
        if (last && q.top > last.q.top + last.q.height * 0.5 && !/[-/]/.test(last.ch)) cuts.push(last.word + '/' + n.data.slice(i).split(/\s/)[0])
        last = { q, ch, word: (last ? last.word : '') + ch }
      }
      out.push(`${f.getAttribute('data-key').split(':')[0]} "${t.textContent.slice(0, 18)}…" moves ${Math.round(foot() - was)}${cuts.length ? ', broken: ' + cuts.join(', ') : ''}`)
    }
    return out
  })
  console.log(process.env.PORT === '18781' ? 'BEFORE' : fix ? 'REPAIR' : 'NOW   ', name, '\n   ' + r.join('\n   '))
  await c.close()
}
await b.close()
