import { Fragment, memo, useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type FocusEvent, type ReactNode } from 'react'
import { flushSync } from 'react-dom'
import { api, type ApiError, type Home, type Item, type Show, type State } from './api'
import { BareShelf, Name } from './brand'
import { Cover, blankCover, tight } from './covers'
import { LETTERS_FROM, Letters, letterStarts } from './Letters'
import { firstBelow, forget, kept, leavePlace, meet, redraw, renew, sessionStorageGet, sessionStorageSet, slideTo, useArrive, type Tab } from './memory'
import { useMessage } from './said'
import { PlaybackCard, SettingsCard, UpdateCard } from './Settings'
import { Wall, type WallHandle } from './Wall'
import { NEEDS, count, episodeNumber, facts, formatLength, formatTime, hasOwnTitle, seams, shorten, timeLeft } from './words'

type Panel = '' | 'settings' | 'connect'

function useMedia(query: string): boolean {
  const [is, setIs] = useState(() => window.matchMedia(query).matches)
  useEffect(() => {
    const m = window.matchMedia(query)
    const on = () => setIs(m.matches)
    on()
    m.addEventListener('change', on)
    return () => m.removeEventListener('change', on)
  }, [query])
  return is
}
// A phone, held upright or on its side. There the rarer buttons stand at the
// foot of the page and in the settings, really, and not only to the eye: the
// keyboard goes through them in the order they are seen.
const NARROW = '(max-width: 719px), (max-width: 960px) and (max-height: 500px) and (orientation: landscape)'
// The search does not fit between the name and the tools, and stands below
// them. (On a phone on its side it does, where every line counts.)
const SLIM = '(max-width: 840px) and (min-height: 501px), (max-width: 840px) and (orientation: portrait)'
// Wide enough for a row of letters beside Films and Shows, and with a mouse
// to point at one of them. (em is the size of letters the reader has asked for.)
const ROOMY = '(min-width: 75em) and (pointer: fine)'
// Wide enough for Look for new files on the same line as Films and Shows.
// (Where it is not, that stands in the settings only.)
const AMPLE = '(min-width: 36em)'
// A low window: a laptop with enlarged letters, or a phone on its side. What
// is written on the upper boards is kept short there, and on a television, or
// the films below them would be out of sight.
const LOW = '(min-width: 720px) and (max-height: 760px)'
const television = () => document.documentElement.classList.contains('tv')
// On a touch screen the keyboard covers what was found, until it is put away.
const touched = () => window.matchMedia('(pointer: coarse)').matches

export function Library({
  state,
  onPlay,
  onShow,
  onSignedOut,
}: {
  state: State
  onPlay: (id: string) => void
  onShow: (id: string) => void
  onSignedOut: () => void
}) {
  const [home, setHome] = useState<Home | null>(kept.home)
  const [movies, setMovies] = useState<Item[] | null>(kept.movies)
  const [shows, setShows] = useState<Show[] | null>(kept.shows)
  const [tab, setTab] = useState<Tab>(() => (sessionStorageGet('tab') === 'shows' ? 'shows' : 'films'))
  const [query, setQuery] = useState(kept.query)
  const [found, setFound] = useState(kept.found)
  const [error, setError] = useState('')
  const [, setNote, scanNote] = useMessage()
  const [, tell, told] = useMessage()
  const [urls, setUrls] = useState<string[]>([])
  const [panel, setPanel] = useState<Panel>('')
  const isOwner = state.user?.role === 'owner'
  const narrow = useMedia(NARROW)
  const slim = useMedia(SLIM)
  const roomy = useMedia(ROOMY) || television()
  const ample = useMedia(AMPLE)
  const brief = useMedia(LOW) || television()
  const top = useRef<HTMLHeadingElement>(null)
  const searchBox = useRef<HTMLInputElement>(null)
  const wall = useRef<WallHandle>(null)
  const bar = useRef<HTMLDivElement>(null)

  const load = useCallback(() => {
    const fail = (e: ApiError) => (e.status === 401 ? onSignedOut() : setError(e.message))
    api
      .home()
      .then((h) => {
        h.continue = renew(kept.home && kept.home.continue, h.continue)
        h.nextUp = renew(kept.home && kept.home.nextUp, h.nextUp)
        kept.home = h
        meet(h.continue)
        meet(h.nextUp)
        redraw(() => flushSync(() => setHome(h)), top)
      })
      .catch(fail)
    api
      .movies()
      .then((r) => {
        kept.movies = renew(kept.movies, r.items)
        meet(kept.movies)
        redraw(() => flushSync(() => setMovies(kept.movies)), top)
      })
      .catch(fail)
    api
      .shows()
      .then((r) => {
        kept.shows = renew(kept.shows, r.shows)
        redraw(() => flushSync(() => setShows(kept.shows)), top)
      })
      .catch(fail)
  }, [onSignedOut])
  useEffect(load, [load])
  useEffect(() => {
    api.connect().then((r) => setUrls(r.urls)).catch(() => undefined)
  }, [])
  // While files are still being inspected, look again every few seconds.
  const pending = (home?.inspection.available ? home.inspection.pending : 0) + (home?.lookups.on ? home.lookups.pending : 0)
  useEffect(() => {
    if (!pending) return
    const t = window.setTimeout(load, 4000)
    return () => window.clearTimeout(t)
  }, [pending, home, load])

  useEffect(() => {
    const q = query.trim()
    kept.query = query
    if (!q) {
      kept.found = null
      setFound(null)
      return
    }
    let current = true // an answer that comes after another letter was typed is not shown
    const t = window.setTimeout(() => {
      api
        .search(q)
        .then((r) => {
          if (!current) return
          meet(r.items)
          kept.found = { q, ...r }
          setFound(kept.found)
        })
        .catch(() => undefined)
    }, 200)
    return () => {
      current = false
      window.clearTimeout(t)
    }
  }, [query])
  // Whoever does not see the page is told what was found, once the typing
  // has stopped for a moment.
  const [known] = useState(found)
  useEffect(() => {
    if (!found || found === known || found.q !== query.trim()) return
    const t = window.setTimeout(() => tell(foundAll(found)), 800)
    return () => window.clearTimeout(t)
  }, [found, known, query, tell])

  const rescan = () => {
    setNote('Looking for new files…')
    api
      .scan()
      .then((r) => {
        const moved = r.scan.moved ? `, ${r.scan.moved} moved or renamed` : ''
        setNote(`Found ${r.scan.total} video files (${r.scan.added} new${moved}).`)
        load()
      })
      .catch((e: ApiError) => setNote(e.message))
  }
  const signOut = () => {
    const done = () => {
      forget()
      onSignedOut()
    }
    api.logout().then(done, done)
  }
  // Films and Shows keep their own places. Far down in one of them the bar
  // with their names is at the upper edge of the window; the other list then
  // begins just below it, or goes on where it was left. (stood is where the
  // page was put by this: if it is still there, a list too short to reach the
  // bar is no reason to forget the other one's place.)
  const stood = useRef(-1)
  const pickTab = (t: Tab) => {
    if (t === tab) return
    const strip = bar.current!
    const list = () => (tab === 'films' ? movies : shows) || []
    const begins = () => strip.parentElement!.getBoundingClientRect().top - strip.getBoundingClientRect().top
    const under = () => strip.getBoundingClientRect().bottom
    const deep = begins() < -1
    const back = deep || window.scrollY === stood.current ? kept.lists[t] : undefined
    const films = wall.current?.films()
    if (deep && films) {
      const i = firstBelow(films, under() - 1)
      if (films[i]) kept.lists[tab] = { id: list()[i].id, below: films[i].getBoundingClientRect().top - under() }
    } else if (window.scrollY !== stood.current) delete kept.lists[tab]
    flushSync(() => setTab(t))
    sessionStorageSet('tab', t)
    if (!deep && !back) return
    const i = back ? ((t === 'films' ? movies : shows) || []).findIndex((it) => it.id === back.id) : -1
    const film = i >= 0 ? wall.current?.film(i) : undefined
    // (Twice: the first may bring the bar up to the edge, or away from it.)
    for (let n = 0; n < 2; n++) window.scrollBy(0, film ? film.getBoundingClientRect().top - under() - back!.below : begins())
    stood.current = window.scrollY
  }
  const empty = !!movies && !!shows && movies.length === 0 && shows.length === 0
  const underlined = useMemo(() => underliner(query), [query])
  const ready = !!home && !!movies && !!shows && (!kept.query.trim() || !!found)
  useArrive(ready, top, '')

  // Opening something remembers where it stood, so that Back leads there.
  // These two stay the same from one drawing of the page to the next, so
  // that a message or a letter typed does not draw a thousand covers again.
  const open = useRef({ onPlay, onShow })
  open.current = { onPlay, onShow }
  const play = useCallback((id: string, from: string) => {
    leavePlace(`${from}:${id}`)
    open.current.onPlay(id)
  }, [])
  const show = useCallback((id: string, from: string) => {
    leavePlace(`${from}:${id}`)
    open.current.onShow(id)
  }, [])

  // The drawer gives the keyboard back to the button that opened it; if that
  // stood in another drawer, which is shut by then, to that one's button.
  const openedBy = useRef('')
  const opener = (p: Panel, words: string, hint = '', inDrawer = false) => (
    <button
      className="quiet"
      id={inDrawer ? undefined : `open-${p}`}
      onClick={() => {
        openedBy.current = inDrawer ? 'open-settings' : `open-${p}`
        setPanel(panel === p ? '' : p)
      }}
      aria-haspopup="dialog"
      aria-expanded={panel === p}
    >
      {words}
      {hint && <span className="hint">{hint}</span>}
    </button>
  )
  const closePanel = () => {
    setPanel('')
    document.getElementById(openedBy.current)?.focus()
  }
  const connectButton = (inDrawer = false) =>
    opener('connect', 'Open on another device', narrow ? 'Shows the address, and a code to scan' : '', inDrawer)
  const signOutButton = (
    <button className="quiet" onClick={signOut}>
      Sign out
      {narrow && <span className="hint">On this device only</span>}
    </button>
  )
  const scanButton = (look: string, hint = false) =>
    isOwner && (
      <button className={look} onClick={rescan}>
        Look for new files
        {hint && <span className="hint">After copying films into your folder</span>}
      </button>
    )
  // What is needed now and then. On a phone it all stands at the foot of the
  // page, and in the settings too: below a thousand films nobody would find it.
  const rareTools = (inDrawer: boolean) => (
    <div className={narrow ? 'rare rows' : 'rare'}>
      {narrow && connectButton(inDrawer)}
      {(narrow || inDrawer) && !empty && scanButton('quiet', true)}
      {isOwner && (
        <a className="button quiet" href="/api/support-bundle" download>
          Export support bundle
          <span className="hint">A file to send along when something goes wrong</span>
        </a>
      )}
      {narrow && signOutButton}
    </div>
  )

  const clearSearch = () => {
    setQuery('')
    searchBox.current?.focus()
  }

  // A long collection has letters: to jump to, and on the board where each begins.
  const collection = tab === 'films' ? movies : shows
  const starts = useMemo(() => (collection && collection.length >= LETTERS_FROM ? letterStarts(collection) : []), [collection])
  const letters = useMemo(() => new Map(starts.map((s) => [s.index, s.letter])), [starts])
  const wallLook = starts.length ? 'shelf lettered' : 'shelf'
  const letterBar = starts.length > 1 && <Letters key={tab} starts={starts} wall={wall} row={roomy} />
  const film = useCallback((it: Item, i: number) => <Film key={it.id} it={it} from="films" letter={letters.get(i)} onPlay={play} />, [letters, play])
  const showCard = useCallback((sh: Show, i: number) => <ShowCard key={sh.id} sh={sh} letter={letters.get(i)} onShow={show} />, [letters, show])
  const slip = useCallback(
    (it: Item) => (
      <li key={it.id}>
        <button className="slip" data-key={`found:${it.id}`} onClick={() => play(it.id, 'found')} aria-describedby={it.overview && `story-${it.id}`}>
          {itemCover(it, showOf(it, shows))}
          <span className="slip-words">
            {titleOf(it, Infinity, underlined)}
            <span className="meta facts">{itemFacts(it)}</span>
            {needs(it)}
            {story(it)}
            {progress(it)}
          </span>
        </button>
      </li>
    ),
    [play, shows, underlined],
  )
  const searchField = !empty && (
    <div className="search" role="search" key="search">
      <label htmlFor="search" className="visually-hidden">
        Search
      </label>
      <input
        id="search"
        ref={searchBox}
        type="text"
        placeholder="Search films and shows"
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !e.nativeEvent.isComposing && touched()) e.currentTarget.blur()
        }}
        autoComplete="off"
        autoCapitalize="none"
        autoCorrect="off"
        spellCheck={false}
        enterKeyHint="search"
      />
      {query && (
        <button className="clear" aria-label="Clear the search" title="Clear the search" onClick={clearSearch}>
          <svg viewBox="0 0 16 16" aria-hidden="true">
            <path d="M3 3l10 10M13 3L3 13" />
          </svg>
        </button>
      )}
    </div>
  )

  const tools = (
    <nav className="tools" aria-label="Tools" key="tools">
      {!narrow && connectButton()}
      {opener('settings', 'Settings')}
      {!narrow && signOutButton}
    </nav>
  )

  return (
    <main className="library">
      <header className="top">
        <h1 ref={top} tabIndex={-1}>
          <Name />
        </h1>
        {/* (With their keys the two change places when a phone is turned, and
            whoever was typing in the search still is.) */}
        {slim ? [tools, searchField] : [searchField, tools]}
      </header>
      <div className="visually-hidden">{told}</div>

      {panel === 'settings' && (
        <PanelFrame title="Settings" onClose={closePanel}>
          {narrow && rareTools(true)}
          {narrow && scanNote}
          <div className={isOwner ? 'cards' : 'cards one'}>
            <PlaybackCard />
            {isOwner && <SettingsCard onChanged={load} />}
            {isOwner && <UpdateCard />}
          </div>
          {!narrow && isOwner && rareTools(true)}
          {!narrow && scanNote}
        </PanelFrame>
      )}
      {panel === 'connect' && (
        <PanelFrame title="Open on a phone, tablet or another PC" onClose={closePanel}>
          <Connect urls={urls} />
        </PanelFrame>
      )}

      {error && <p className="say bad" role="alert">{error}</p>}
      {home && home.inspection.available && home.inspection.pending > 0 && (
        <p className="say" role="status">
          Inspecting your files: {home.inspection.pending} to go. Until a file has been inspected, the app cannot say
          whether this browser can play it.
        </p>
      )}
      {home && !home.inspection.available && (
        <p className="say warn">
          This copy of Local Media has no file inspector beside it, so it cannot tell in advance which files this
          browser can play.
        </p>
      )}

      {found ? (
        <section className="results" aria-label="Search results">
          {found.items.length + found.shows.length === 0 ? (
            <div className="bare">
              <BareShelf />
              <h2>Nothing found for "{query.trim()}"</h2>
              <p className="dim">Check the spelling, or try just one word of the title.</p>
              <button onClick={clearSearch}>Clear the search</button>
            </div>
          ) : (
            <>
              <h2>Search results</h2>
              {found.shows.length > 0 && (
                <>
                  <h3>{count(found.shows.length, 'show', 'shows')}</h3>
                  <ul className="slips" role="list">
                    {found.shows.map((sh) => (
                      <li key={sh.id}>
                        <button className="slip" data-key={`found:${sh.id}`} onClick={() => show(sh.id, 'found')} aria-describedby={sh.overview && `story-${sh.id}`}>
                          <Cover id={sh.id} title={sh.title} year={sh.year} has={sh.poster} show />
                          <span className="slip-words">
                            <span className="title" style={tight(sh.title)}>{underlined(sh.title)}</span>
                            <span className="meta facts">{showFacts(sh)}</span>
                            {story(sh)}
                          </span>
                        </button>
                      </li>
                    ))}
                  </ul>
                </>
              )}
              {found.items.length > 0 && (
                <>
                  <h3>{foundWords(found.items)}</h3>
                  <Wall items={found.items} className="slips" from="found" draw={slip} />
                </>
              )}
            </>
          )}
        </section>
      ) : (
        <>
          {home && home.continue.length + home.nextUp.length > 0 && (
            <div className={home.continue.length + home.nextUp.length === 1 ? 'now alone' : 'now'}>
              {home.continue.length > 0 && (
                <section style={{ '--halves': home.continue.length * 2 + 3 } as CSSProperties} aria-labelledby="continue">
                  <h2 id="continue">Continue watching</h2>
                  <Shelf items={home.continue} from="continue" shows={shows} onPlay={play} brief={brief} lead />
                </section>
              )}
              {home.nextUp.length > 0 && (
                <section style={{ '--halves': home.nextUp.length * 2 } as CSSProperties} aria-labelledby="next">
                  <h2 id="next">Next up</h2>
                  <Shelf items={home.nextUp} from="next" shows={shows} onPlay={play} brief={brief} />
                </section>
              )}
            </div>
          )}
          {empty && (
            <div className="bare">
              <BareShelf />
              <h2>No video files were found in your folder yet.</h2>
              <p className="dim">
                {isOwner
                  ? 'Copy a video into the folder and press "Look for new files".'
                  : 'The person who set up Local Media can add some.'}
              </p>
              {scanButton('primary')}
              {scanNote}
            </div>
          )}
          {movies && shows && !empty && (
            <section aria-labelledby="library-heading">
              <h2 id="library-heading" className="visually-hidden">Your library</h2>
              <div className="switch-bar" ref={bar}>
                <div className="switch" role="group" aria-label="What to show">
                  <button aria-pressed={tab === 'films'} onClick={() => pickTab('films')}>
                    Films <span className="number">({movies.length})</span>
                  </button>
                  <button aria-pressed={tab === 'shows'} onClick={() => pickTab('shows')}>
                    Shows <span className="number">({shows.length})</span>
                  </button>
                </div>
                {roomy && letterBar}
                {!narrow && ample && scanButton('quiet', !letterBar)}
                {!roomy && letterBar}
              </div>
              {!narrow && panel !== 'settings' && scanNote}
              {tab === 'films' ? (
                <Wall key="films" items={movies} className={wallLook} from="films" draw={film} handle={wall} />
              ) : (
                <Wall key="shows" items={shows} className={wallLook} from="shows" draw={showCard} handle={wall} />
              )}
              {tab === 'films' && movies.length === 0 && <p className="dim">No films found.</p>}
              {tab === 'shows' && shows.length === 0 && <p className="dim">No shows found.</p>}
            </section>
          )}
          {!movies && !error && <p className="loading" role="status">Loading…</p>}
        </>
      )}

      <footer className="foot">
        {rareTools(false)}
        {narrow && !empty && panel !== 'settings' && scanNote}
        <p>Local Media {state.version}</p>
        <p>
          Files this device cannot play as they are get repackaged while you watch, with their sound or picture
          converted if need be. Posters and descriptions come from TMDB: this product uses the TMDB API but is not endorsed or certified
          by TMDB.
        </p>
      </footer>
    </main>
  )
}

const showFacts = (sh: Show) => facts(sh.year, count(sh.episodes, 'episode', 'episodes'), sh.watched > 0 && `${sh.watched} watched`)
const stopped = (it: Item) => it.positionMs >= 1000 && `Stopped at ${formatTime(it.positionMs)}`
const started = (it: Item) => !it.played && it.positionMs > 0
const itemFacts = (it: Item) =>
  facts(
    it.kind !== 'episode' && it.year,
    started(it) ? stopped(it) : it.durationMs > 0 && formatLength(it.durationMs),
    started(it) && timeLeft(it),
    it.played && '✓ Watched',
  )

const filmsAndEpisodes = (items: Item[]) => {
  const episodes = items.filter((it) => it.kind === 'episode').length
  const films = items.length - episodes
  return [films && count(films, 'film', 'films'), episodes && count(episodes, 'episode', 'episodes')].filter(Boolean)
}
const foundWords = (items: Item[]) => filmsAndEpisodes(items).join(' and ')
const foundAll = (r: { q: string; items: Item[]; shows: Show[] }) => {
  const all = [r.shows.length && count(r.shows.length, 'show', 'shows'), ...filmsAndEpisodes(r.items)].filter(Boolean)
  const last = all.pop()
  return last ? `${all.length ? all.join(', ') + ' and ' : ''}${last} found` : `No films or shows were found for ${r.q}`
}

// Below a shelf there is room for little: when it was made, and how much of
// it is left or else how long it takes.
const shelfFacts = (it: Item) => {
  const year = it.kind !== 'episode' && it.year ? <span className="year">{it.year}</span> : null
  return it.played ? facts(year, '✓ Watched')
    : started(it) ? facts(year, timeLeft(it) || stopped(it))
    : facts(year, it.durationMs > 0 && formatLength(it.durationMs))
}

// inBrief is S2 E3 to the eye; whoever has the page read aloud hears it in full.
const inBrief = (it: Item) => (
  <>
    <span aria-hidden="true">{`S${it.season}\u00a0E${it.episode}${it.episodeEnd ? `–${it.episodeEnd}` : ''}`}</span>
    <span className="visually-hidden">Season {it.season}, {episodeNumber(it)}</span>
  </>
)

type Words = (title: string) => ReactNode

// underliner makes the words that were searched for stand out in a title.
// The PC finds words that begin with what was typed, accents or not, and
// this follows the same rule.
function underliner(query: string): Words {
  const plain = (s: string) => s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase()
  const wanted = plain(query).match(/[\p{L}\p{N}]+/gu) || []
  return (given) => {
    const title = given.normalize('NFC')
    const all: ReactNode[] = []
    let at = 0
    let done = 0
    for (const part of title.match(/[\p{L}\p{N}\p{M}]+|[^\p{L}\p{N}\p{M}]+/gu) || []) {
      const hit = Math.max(0, ...wanted.filter((w) => plain(part).startsWith(w)).map((w) => w.length))
      if (hit) {
        all.push(<Fragment key={at}>{seams(title, done, at)}<u>{seams(title, at, at + hit)}</u></Fragment>)
        done = at + hit
      }
      at += part.length
    }
    return [...all, <Fragment key="rest">{seams(title, done)}</Fragment>]
  }
}

// PanelFrame is a drawer that opens between the top of the page and the
// shelves. To a screen reader it is a dialog named by its heading, but not
// one that shuts off the rest of the page: Tab leads into the drawer, along
// it and out of it again, to the shelves below. Close and Escape put it
// away, wherever the keyboard is by then, and the keyboard back on the
// button that opened it.
function PanelFrame({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const heading = useRef<HTMLHeadingElement>(null)
  const frame = useRef<HTMLElement>(null)
  const close = useRef(onClose)
  close.current = onClose
  useEffect(() => {
    heading.current?.focus({ preventScroll: true })
    // On a phone the button may have been at the foot of the page.
    if (frame.current && frame.current.getBoundingClientRect().top < 0) frame.current.scrollIntoView()
    // (The sheet with letters, which can lie over all this, comes first.)
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !e.isComposing && !e.defaultPrevented) close.current()
    }
    document.addEventListener('keydown', key)
    return () => document.removeEventListener('keydown', key)
  }, [])
  return (
    <section className="panel" role="dialog" aria-labelledby="panel-title" tabIndex={-1} ref={frame}>
      <div className="panel-head">
        <h2 id="panel-title" ref={heading} tabIndex={-1}>
          {title}
        </h2>
        <button onClick={onClose}>Close</button>
      </div>
      {children}
    </section>
  )
}

function Connect({ urls }: { urls: string[] }) {
  return (
    <div data-testid="connect">
      {urls.length === 0 ? (
        <p className="say warn">No home network address was found. Is the PC with your films connected to your Wi-Fi or network?</p>
      ) : (
        <div className="connect">
          <ol className="steps" role="list">
            <li>Put the other device on the same Wi-Fi as the PC with your films.</li>
            <li>
              Scan the code with its camera, or type this address into its browser:
              {urls.map((u) => (
                <strong className="addr" key={u}>
                  {u.match(/^\w+:\/\/|[.:]?[^.:]+/g)?.map((part, i) => (
                    <Fragment key={i}>
                      {part}
                      <wbr />
                    </Fragment>
                  ))}
                </strong>
              ))}
            </li>
            <li>Sign in with the same user name and password.</li>
          </ol>
          <img className="qr" src="/api/connect/qr.png?i=0" alt="QR code for the address on this page" />
          <p className="dim">
            On an iPhone, the Share button in Safari has "Add to Home Screen", which gives Local Media its own icon.
          </p>
        </div>
      )}
    </div>
  )
}

// Shelf is a row (or as many rows as it takes) of covers standing on a
// board, with what they are called written below it. With lead, the first
// has more to say and the button to carry on with. On a phone the row can be
// pushed sideways, and it follows the keyboard: a browser leaves it where it
// is as soon as any part of a film can be seen.
const followKeyboard = (e: FocusEvent) => {
  try {
    if (!e.target.matches(':focus-visible')) return
  } catch {
    // The first Safari 15 does not know that question.
  }
  slideTo(e.target)
}
const Shelf = memo(function Shelf({
  items,
  from,
  shows,
  onPlay,
  brief,
  lead,
}: {
  items: Item[]
  from: string
  shows: Show[] | null
  onPlay: (id: string, from: string) => void
  brief?: boolean
  lead?: boolean
}) {
  return (
    <ul className="shelf" role="list" onFocus={followKeyboard}>
      {items.map((it, i) =>
        lead && i === 0 ? (
          <Lead key={it.id} it={it} show={showOf(it, shows)} from={from} alone={items.length === 1} onPlay={onPlay} />
        ) : (
          <Film key={it.id} it={it} show={showOf(it, shows)} from={from} onPlay={onPlay} brief={brief && it.kind === 'episode'} />
        ),
      )}
    </ul>
  )
})

// Film is one film on a board, or one episode. There may be a thousand of
// them, and most of the work of showing a page is the number of things on
// it: so these are few, and nothing about a film is drawn a second time
// before it has changed.
const Film = memo(function Film({
  it,
  show,
  from,
  letter,
  onPlay,
  brief,
}: {
  it: Item
  show?: Show | null // an episode's, undefined for as long as it is not known
  from: string
  letter?: string // which begins with this one
  onPlay: (id: string, from: string) => void
  brief?: boolean // an episode in two lines: its show, then S2 E3
}) {
  const most = longest(from)
  return (
    <li>
      <button className="film" data-key={`${from}:${it.id}`} onClick={() => onPlay(it.id, from)} title={hint(it, most, brief)}>
        {itemCover(it, show)}
        {progress(it)}
        <span className={letter ? 'caption begins' : 'caption'}>
          {letter && <span className="letter" aria-hidden="true">{letter}</span>}
          {brief ? titled(it.showTitle || it.title, most) : titleOf(it, most)}
          <span className="meta facts">{brief ? facts(inBrief(it), shelfFacts(it)) : shelfFacts(it)}</span>
          {needs(it)}
        </span>
      </button>
    </li>
  )
})

const Lead = memo(function Lead({
  it,
  show,
  from,
  alone,
  onPlay,
}: {
  it: Item
  show?: Show | null
  from: string
  alone: boolean
  onPlay: (id: string, from: string) => void
}) {
  const episode = it.kind === 'episode'
  const long = ((episode && it.showTitle) || it.title).length > 32
  const most = episode ? 44 : 60
  const told = !!it.overview && (!episode || alone)
  return (
    <li className={long ? 'lead long' : 'lead'}>
      <button
        className="film"
        data-key={`${from}:${it.id}`}
        onClick={() => onPlay(it.id, from)}
        title={hint(it, most)}
        aria-describedby={told ? `story-${it.id}` : undefined}
      >
        <span className="stand">
          {itemCover(it, show)}
          <span className="lead-words">
            {titleOf(it, most)}
            {!episode && <span className="meta facts">{facts(it.year, it.durationMs > 0 && formatLength(it.durationMs))}</span>}
            {told && story(it)}
          </span>
        </span>
        <span className="caption carry-on">
          <span className="go">
            <span className="play-mark" aria-hidden="true" />
            Carry on
          </span>
          <span className="stopped">
            <span className="facts">{facts(stopped(it), timeLeft(it))}</span>
            {progress(it)}
            {needs(it)}
          </span>
        </span>
      </button>
    </li>
  )
})

const ShowCard = memo(function ShowCard({ sh, letter, onShow }: { sh: Show; letter?: string; onShow: (id: string, from: string) => void }) {
  const most = longest('shows')
  return (
    <li>
      <button className="film" data-key={`shows:${sh.id}`} onClick={() => onShow(sh.id, 'shows')} title={hint(sh, most)}>
        <Cover id={sh.id} title={sh.title} year={sh.year} has={sh.poster} show />
        <span className={letter ? 'caption begins' : 'caption'}>
          {letter && <span className="letter" aria-hidden="true">{letter}</span>}
          {titled(sh.title, most)}
          <span className="meta facts">{showFacts(sh)}</span>
        </span>
      </button>
    </li>
  )
})

// (What follows are the parts of a film's place. They are plain functions
// and not components of their own, which would each cost a little more.)

// How many letters of a name are written below a board: some three lines of
// it, four at most.
const longest = (from: string) => (!television() ? 44 : from === 'continue' || from === 'next' ? 24 : 28)

// hint is what a mouse that rests on a film is told: its whole name where
// that is not all there to be seen, and what it is about.
function hint(it: Item | Show, most: number, brief?: boolean): string | undefined {
  const names = 'showTitle' in it && it.showTitle ? [it.showTitle, it.title] : [it.title]
  return [(brief || names.some((n) => shorten(n, most)[1])) && names.join(' · '), it.overview].filter(Boolean).join('\n\n') || undefined
}

// story is what a film is about. For a screen reader it is no part of the
// button's name but comes after it (aria-describedby).
const story = (it: Item | Show) =>
  it.overview && (
    <span className="overview" id={`story-${it.id}`} aria-hidden="true">
      {it.overview}
    </span>
  )

// short is a title that stops after a whole word when it is very long. The
// rest of it is there for a screen reader, and is shown when the keyboard
// is on the film.
function short(title: string, most: number): ReactNode {
  const [start, rest] = shorten(title, most)
  if (!rest) return seams(title)
  return (
    <>
      <span className="cut">{seams(title, 0, start.length)}</span>
      <span className="rest">{seams(title, start.length)}</span>
    </>
  )
}
const titled = (title: string, most: number) => (
  <span className="title" style={tight(shorten(title, most)[0])}>
    {short(title, most)}
  </span>
)

const needs = (it: Item) => it.playable === 'no' && <span className="needs">{NEEDS}</span>

function titleOf(it: Item, most = Infinity, words: Words = (t) => short(t, most)) {
  const style = (t: string) => tight(shorten(t, most)[0])
  const name = it.kind === 'episode' ? it.showTitle || '' : it.title
  if (it.kind !== 'episode')
    return (
      <span className="title" style={style(name)}>
        {words(name)}
      </span>
    )
  // Read out, copied or searched for, this is one line: "The Tide Office ·
  // Season 1 · Episode 4". On the page it is two.
  return (
    <span className="title" style={style(name)}>
      {words(name)}
      <span className="visually-hidden"> · </span>
      <span className="which">
        <span>Season {it.season} · </span>
        <span>{episodeNumber(it)}</span>
      </span>
      {hasOwnTitle(it) && <span className="own" style={style(it.title)}>{words(it.title)}</span>}
    </span>
  )
}

// An episode wears its show's cover, once the shows are known.
const showOf = (it: Item, shows: Show[] | null) => (it.kind === 'episode' && shows ? shows.find((s) => s.id === it.showId) || null : undefined)
function itemCover(it: Item, show?: Show | null) {
  if (it.kind !== 'episode' || !it.showId) return <Cover id={it.id} title={it.title} year={it.year} has={it.poster} show={it.kind === 'episode'} />
  if (show === undefined) return blankCover
  return <Cover id={it.showId} title={it.showTitle || it.title} year={show?.year} has={!!show?.poster} show />
}

function progress(it: Item) {
  if (it.played || !(it.positionMs > 0) || !(it.durationMs > 0)) return null
  return (
    <span className="progress" aria-hidden="true">
      <span style={{ width: Math.min(100, (it.positionMs / it.durationMs) * 100) + '%' }} />
    </span>
  )
}
