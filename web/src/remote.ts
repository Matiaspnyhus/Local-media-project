// Moving with a TV remote (or the arrow keys): from the control that has
// the keyboard's place to the nearest one in the direction pressed. Tab
// goes on working as ever. Controls that need the arrow keys themselves
// (lists, the video, text boxes sideways) keep them, and with nothing
// chosen the arrows scroll the page as usual, except on a TV.
const STOPS = 'button, a[href], input, select, summary, textarea, video'

type Way = 'ArrowLeft' | 'ArrowRight' | 'ArrowUp' | 'ArrowDown'

const isTv = () => document.documentElement.classList.contains('tv')

export function markTv() {
  if (/Tizen|Web0S|WebOS|SMART-TV|SmartTV|BRAVIA|AFT[A-Z]|GoogleTV|Android TV|HbbTV|CrKey/i.test(navigator.userAgent))
    document.documentElement.classList.add('tv')
}

// gap says how far a control is from here in one direction, or -1 when it
// does not lie that way. Being off to the side counts as well.
function gap(from: DOMRect, to: DOMRect, way: Way): number {
  const across = way === 'ArrowLeft' || way === 'ArrowRight'
  const ahead =
    way === 'ArrowRight' ? to.left - from.right : way === 'ArrowLeft' ? from.left - to.right : way === 'ArrowDown' ? to.top - from.bottom : from.top - to.bottom
  if (ahead < -4) return -1
  const [a1, a2, b1, b2] = across ? [from.top, from.bottom, to.top, to.bottom] : [from.left, from.right, to.left, to.right]
  const aside = Math.max(0, b1 - a2, a1 - b2)
  const middles = Math.abs(a1 + a2 - b1 - b2) / 2
  // Sideways stays on the same row. A nearest neighbour on another row is
  // never what was meant.
  if (across && aside > 0 && to.width < window.innerWidth) return 5000 + aside * 8 + Math.max(0, ahead)
  return Math.max(0, ahead) + aside * (across ? 3 : 1) + middles * 0.2
}

function onKey(e: KeyboardEvent) {
  if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
  const way = e.key as Way
  if (!/^Arrow(Left|Right|Up|Down)$/.test(way)) return
  const at = document.activeElement as HTMLElement | null
  // A page that has just opened has the keyboard on its heading, and the
  // arrows go on from there.
  const nowhere = !at || at === document.body || !at.matches(STOPS + ', h1, h2')
  if (nowhere && !isTv()) return
  // On a TV the arrows are the only way on, so they also leave a list
  // (OK opens it) and leave the film upwards and downwards.
  if (!nowhere && at.matches('select, textarea') && !isTv()) return
  if (!nowhere && at.matches('video') && !(isTv() && (way === 'ArrowUp' || way === 'ArrowDown'))) return
  if (!nowhere && at.matches('input[type=text], input[type=password]') && (way === 'ArrowLeft' || way === 'ArrowRight')) return

  const sheet = document.querySelector('.sheet')
  const stops = Array.from(document.querySelectorAll<HTMLElement>(STOPS)).filter((el) => {
    if (el === at || el.hasAttribute('disabled') || el.offsetParent === null && getComputedStyle(el).position !== 'fixed') return false
    // What lies under an open sheet cannot be seen, so it cannot be reached.
    if (sheet && !sheet.contains(el) && !el.closest('.nav')) return false
    const r = el.getBoundingClientRect()
    return r.width > 0 && r.height > 0
  })
  let best: HTMLElement | null = null
  if (nowhere) best = stops.find((el) => el.closest('main') && el.id !== 'search') || stops[0] || null
  else {
    const from = at.getBoundingClientRect()
    const fromNav = !!at.closest('.nav')
    let least = Infinity
    for (const el of stops) {
      // The menu stays where it is while the page moves, so it is only
      // reached by going towards it, never up or down past the page's end.
      const wide = window.innerWidth >= 900
      if (!!el.closest('.nav') !== fromNav && wide && (way === 'ArrowUp' || way === 'ArrowDown')) continue
      if (fromNav && wide && way === 'ArrowRight' && !el.closest('.nav') && el.getBoundingClientRect().top > window.innerHeight) continue
      const g = gap(from, el.getBoundingClientRect(), way)
      if (g >= 0 && g < least) {
        least = g
        best = el
      }
    }
  }
  if (!best) return
  e.preventDefault()
  best.focus({ preventScroll: true })
  best.scrollIntoView({ block: 'nearest', inline: 'nearest' })
}

export function listenToRemote() {
  document.addEventListener('keydown', onKey)
  return () => document.removeEventListener('keydown', onKey)
}
