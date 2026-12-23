import { Fragment, memo, useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { api, type ApiError, type Home, type Item, type Show, type State } from './api'
import { BareShelf, Name } from './brand'
import { Cover, blankCover, tight } from './covers'
import { LETTERS_FROM, Letters, letterStarts } from './Letters'
import { forget, kept, leavePlace, meet, renew, sessionStorageGet, sessionStorageSet, useArrive } from './memory'
import { PlaybackCard, SettingsCard, UpdateCard } from './Settings'
import { Wall, type WallHandle } from './Wall'
import { NEEDS, count, episodeNumber, facts, formatLength, formatTime, hasOwnTitle, shorten, timeLeft } from './words'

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
// As narrow as a phone. There the rarer buttons stand at the foot of the
// page and in the settings, really, and not only to the eye: the keyboard
// goes through them in the order they are seen.
const NARROW = '(max-width: 719px)'
// The search does not fit between the name and the tools, and stands below them.
const SLIM = '(max-width: 719px), (max-width: 840px) and (min-height: 500px)'
// Wide enough for a row of letters beside Films and Shows, and with a mouse
// to point at one of them. (em is the size of letters the reader has asked for.)
const ROOMY = '(min-width: 75em) and (pointer: fine)'
// Wide enough for Look for new files on the same line as Films and Shows.
// (Where it is not, that stands in the settings only.)
const AMPLE = '(min-width: 36em)'
const television = () => document.documentElement.classList.contains('tv')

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
  const [tab, setTab] = useState<'films' | 'shows'>(() => (sessionStorageGet('tab') === 'shows' ? 'shows' : 'films'))
  const [query, setQuery] = useState(kept.query)
  const [found, setFound] = useState<{ items: Item[]; shows: Show[] } | null>(null)
  const [error, setError] = useState('')
  const [note, setNote] = useState('')
  const [urls, setUrls] = useState<string[]>([])
  const [panel, setPanel] = useState<Panel>('')
  const isOwner = state.user?.role === 'owner'
  const narrow = useMedia(NARROW)
  const slim = useMedia(SLIM)
  const roomy = useMedia(ROOMY) || television()
  const ample = useMedia(AMPLE)
  const top = useRef<HTMLHeadingElement>(null)
  const searchBox = useRef<HTMLInputElement>(null)
  const wall = useRef<WallHandle>(null)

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
        setHome(h)
      })
      .catch(fail)
    api
      .movies()
      .then((r) => {
        kept.movies = renew(kept.movies, r.items)
        meet(kept.movies)
        setMovies(kept.movies)
      })
      .catch(fail)
    api
      .shows()
      .then((r) => {
        kept.shows = renew(kept.shows, r.shows)
        setShows(kept.shows)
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
    if (!q) return setFound(null)
    const t = window.setTimeout(() => {
      api
        .search(q)
        .then((r) => {
          meet(r.items)
          setFound(r)
        })
        .catch(() => undefined)
    }, 200)
    return () => window.clearTimeout(t)
  }, [query])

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
  const pickTab = (t: 'films' | 'shows') => {
    setTab(t)
    sessionStorageSet('tab', t)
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
  const scanNote = note && <p className="say" role="status">{note}</p>
  // What is needed now and then. On a phone it all stands at the foot of the
  // page, and in the settings too: below a thousand films nobody would find it.
  const rareTools = (inDrawer: boolean) => (
    <div className="rare">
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
        <button className="slip" data-key={`found:${it.id}`} onClick={() => play(it.id, 'found')}>
          {itemCover(it, showOf(it, shows))}
          <span className="slip-words">
            {titleOf(it, underlined)}
            <span className="meta">{itemFacts(it)}</span>
            {needs(it)}
            {it.overview && <span className="overview">{it.overview}</span>}
            {progress(it)}
          </span>
        </button>
      </li>
    ),
    [play, shows, underlined],
  )
  const searchField = !empty && (
    <div className="search" role="search">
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

  return (
    <main className="library">
      <header className="top">
        <h1 ref={top} tabIndex={-1}>
          <Name />
        </h1>
        {!slim && searchField}
        <nav className="tools" aria-label="Tools">
          {!narrow && connectButton()}
          {opener('settings', 'Settings')}
          {!narrow && signOutButton}
        </nav>
        {slim && searchField}
      </header>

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
                  <ul className="slips">
                    {found.shows.map((sh) => (
                      <li key={sh.id}>
                        <button className="slip" data-key={`found:${sh.id}`} onClick={() => show(sh.id, 'found')}>
                          <Cover id={sh.id} title={sh.title} year={sh.year} has={sh.poster} />
                          <span className="slip-words">
                            <span className="title" style={tight(sh.title)}>{underlined(sh.title)}</span>
                            <span className="meta">{showFacts(sh)}</span>
                            {sh.overview && <span className="overview">{sh.overview}</span>}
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
                  <Shelf items={home.continue} from="continue" shows={shows} onPlay={play} lead />
                </section>
              )}
              {home.nextUp.length > 0 && (
                <section style={{ '--halves': home.nextUp.length * 2 } as CSSProperties} aria-labelledby="next">
                  <h2 id="next">Next up</h2>
                  <Shelf items={home.nextUp} from="next" shows={shows} onPlay={play} />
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
                  : 'The owner of this PC can add some.'}
              </p>
              {scanButton('primary')}
              {scanNote}
            </div>
          )}
          {movies && shows && !empty && (
            <section aria-labelledby="library-heading">
              <h2 id="library-heading" className="visually-hidden">Your library</h2>
              <div className="switch-bar">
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

const showFacts = (sh: Show) => facts(count(sh.episodes, 'episode', 'episodes'), sh.watched > 0 && `${sh.watched} watched`)
const stopped = (it: Item) => it.positionMs >= 1000 && `Stopped at ${formatTime(it.positionMs)}`
const started = (it: Item) => !it.played && it.positionMs > 0
const itemFacts = (it: Item) =>
  facts(
    it.kind !== 'episode' && it.year,
    started(it) ? stopped(it) : it.durationMs > 0 && formatLength(it.durationMs),
    started(it) && timeLeft(it),
    it.played && '✓ Watched',
  )

const foundWords = (items: Item[]) => {
  const episodes = items.filter((it) => it.kind === 'episode').length
  const films = items.length - episodes
  return [films && count(films, 'film', 'films'), episodes && count(episodes, 'episode', 'episodes')].filter(Boolean).join(' and ')
}

// Below a shelf there is room for one thing: how much of it is left, or
// else when it was made and how long it takes.
const shelfFacts = (it: Item) =>
  it.played ? '✓ Watched' : started(it) ? facts(timeLeft(it) || stopped(it)) : itemFacts(it)

type Words = (title: string) => ReactNode

// underliner makes the words that were searched for stand out in a title.
// The PC finds words that begin with what was typed, accents or not, and
// this follows the same rule.
function underliner(query: string): Words {
  const plain = (s: string) => s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase()
  const wanted = plain(query).match(/[\p{L}\p{N}]+/gu) || []
  return (title) =>
    (title.normalize('NFC').match(/[\p{L}\p{N}\p{M}]+|[^\p{L}\p{N}\p{M}]+/gu) || []).map((part, i) => {
      const hit = Math.max(0, ...wanted.filter((w) => plain(part).startsWith(w)).map((w) => w.length))
      return hit ? (
        <span key={i}>
          <u>{part.slice(0, hit)}</u>
          {part.slice(hit)}
        </span>
      ) : (
        part
      )
    })
}

// PanelFrame is a drawer that opens between the top of the page and the
// shelves. To a screen reader it is a dialog named by its heading, but not
// one that shuts off the rest of the page: Tab leads into the drawer, along
// it and out of it again, to the shelves below. Close and Escape put it
// away, and the keyboard back on the button that opened it.
function PanelFrame({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const heading = useRef<HTMLHeadingElement>(null)
  const frame = useRef<HTMLElement>(null)
  useEffect(() => {
    heading.current?.focus({ preventScroll: true })
    // On a phone the button may have been at the foot of the page.
    if (frame.current && frame.current.getBoundingClientRect().top < 0) frame.current.scrollIntoView()
  }, [])
  return (
    <section
      className="panel"
      role="dialog"
      aria-labelledby="panel-title"
      tabIndex={-1} // so that after a click between its buttons, Escape still finds it
      ref={frame}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && !e.nativeEvent.isComposing) onClose()
      }}
    >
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
        <p className="say warn">No home network address was found. Is this PC connected to your Wi-Fi or network?</p>
      ) : (
        <div className="connect">
          <ol className="steps">
            <li>Put the other device on the same Wi-Fi as this PC.</li>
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
// has more to say and the button to carry on with.
const Shelf = memo(function Shelf({
  items,
  from,
  shows,
  onPlay,
  lead,
}: {
  items: Item[]
  from: string
  shows: Show[] | null
  onPlay: (id: string, from: string) => void
  lead?: boolean
}) {
  return (
    <ul className="shelf">
      {items.map((it, i) =>
        lead && i === 0 ? (
          <Lead key={it.id} it={it} show={showOf(it, shows)} from={from} alone={items.length === 1} onPlay={onPlay} />
        ) : (
          <Film key={it.id} it={it} show={showOf(it, shows)} from={from} onPlay={onPlay} />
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
}: {
  it: Item
  show?: Show | null // an episode's, undefined for as long as it is not known
  from: string
  letter?: string // which begins with this one
  onPlay: (id: string, from: string) => void
}) {
  return (
    <li>
      <button className="film" data-key={`${from}:${it.id}`} onClick={() => onPlay(it.id, from)} title={fullTitle(it)}>
        {itemCover(it, show)}
        {progress(it)}
        <span className={letter ? 'caption begins' : 'caption'}>
          {letter && <span className="letter" aria-hidden="true">{letter}</span>}
          {titleOf(it, (t) => short(t, 44))}
          <span className="meta">{shelfFacts(it)}</span>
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
  return (
    <li className={long ? 'lead long' : 'lead'}>
      <button className="film" data-key={`${from}:${it.id}`} onClick={() => onPlay(it.id, from)} title={fullTitle(it)}>
        <span className="stand">
          {itemCover(it, show)}
          <span className="lead-words">
            {titleOf(it, (t) => short(t, episode ? 44 : 60))}
            {!episode && <span className="meta">{facts(it.year, it.durationMs > 0 && formatLength(it.durationMs))}</span>}
            {it.overview && (!episode || alone) && <span className="overview">{it.overview}</span>}
          </span>
        </span>
        <span className="caption carry-on">
          <span className="go">
            <span className="play-mark" aria-hidden="true" />
            Carry on
          </span>
          <span className="stopped">
            {stopped(it) && <span>{stopped(it)}</span>}
            {stopped(it) && timeLeft(it) && '\u00a0· '}
            <span>{timeLeft(it)}</span>
            {progress(it)}
            {needs(it)}
          </span>
        </span>
      </button>
    </li>
  )
})

const ShowCard = memo(function ShowCard({ sh, letter, onShow }: { sh: Show; letter?: string; onShow: (id: string, from: string) => void }) {
  return (
    <li>
      <button className="film" data-key={`shows:${sh.id}`} onClick={() => onShow(sh.id, 'shows')} title={sh.title}>
        <Cover id={sh.id} title={sh.title} year={sh.year} has={sh.poster} />
        <span className={letter ? 'caption begins' : 'caption'}>
          {letter && <span className="letter" aria-hidden="true">{letter}</span>}
          <span className="title" style={tight(sh.title)}>{short(sh.title, 44)}</span>
          <span className="meta">{showFacts(sh)}</span>
        </span>
      </button>
    </li>
  )
})

// (What follows are the parts of a film's place. They are plain functions
// and not components of their own, which would each cost a little more.)

const fullTitle = (it: Item) => (it.kind === 'episode' && it.showTitle ? `${it.showTitle} · ${it.title}` : it.title)

// short is a title that stops after a whole word when it is very long. The
// rest of it is there for a screen reader, and is shown when the keyboard
// is on the film.
function short(title: string, most: number): ReactNode {
  const [start, rest] = shorten(title, most)
  if (!rest) return title
  return (
    <>
      <span className="cut">{start}</span>
      <span className="rest">{rest}</span>
    </>
  )
}

const needs = (it: Item) => it.playable === 'no' && <span className="needs">{NEEDS}</span>

function titleOf(it: Item, words: Words) {
  const name = it.kind === 'episode' ? it.showTitle || '' : it.title
  if (it.kind !== 'episode')
    return (
      <span className="title" style={tight(name)}>
        {words(name)}
      </span>
    )
  // Read out, copied or searched for, this is one line: "The Tide Office ·
  // Season 1 · Episode 4". On the page it is two.
  return (
    <span className="title" style={tight(name)}>
      {words(name)}
      <span className="visually-hidden"> · </span>
      <span className="which">
        <span>Season {it.season} · </span>
        <span>{episodeNumber(it)}</span>
      </span>
      {hasOwnTitle(it) && <span className="own" style={tight(it.title)}>{words(it.title)}</span>}
    </span>
  )
}

// An episode wears its show's cover, once the shows are known.
const showOf = (it: Item, shows: Show[] | null) => (it.kind === 'episode' && shows ? shows.find((s) => s.id === it.showId) || null : undefined)
function itemCover(it: Item, show?: Show | null) {
  if (it.kind !== 'episode' || !it.showId) return <Cover id={it.id} title={it.title} year={it.year} has={it.poster} />
  if (show === undefined) return blankCover
  return <Cover id={it.showId} title={it.showTitle || it.title} year={show?.year} has={!!show?.poster} />
}

function progress(it: Item) {
  if (it.played || !(it.positionMs > 0) || !(it.durationMs > 0)) return null
  return (
    <span className="progress" aria-hidden="true">
      <span style={{ width: Math.min(100, (it.positionMs / it.durationMs) * 100) + '%' }} />
    </span>
  )
}
