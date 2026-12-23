import { Fragment, memo, useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { api, type ApiError, type Home, type Item, type Show, type State } from './api'
import { BareShelf, Name } from './brand'
import { Cover, tight } from './covers'
import { forget, kept, leavePlace, meet, sessionStorageGet, sessionStorageSet, useArrive } from './memory'
import { PlaybackCard, SettingsCard, UpdateCard } from './Settings'
import { NEEDS, count, episodeNumber, facts, formatLength, formatTime, hasOwnTitle, shorten, timeLeft } from './words'

type Panel = '' | 'settings' | 'connect'

// Whether the page is as narrow as a phone. There the rarer buttons stand
// at the foot of the page, really, and not only to the eye: the keyboard
// goes through them in the order they are seen.
const NARROW = '(max-width: 719px)'
function useNarrow(): boolean {
  const [narrow, setNarrow] = useState(() => window.matchMedia(NARROW).matches)
  useEffect(() => {
    const m = window.matchMedia(NARROW)
    const on = () => setNarrow(m.matches)
    m.addEventListener('change', on)
    return () => m.removeEventListener('change', on)
  }, [])
  return narrow
}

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
  const narrow = useNarrow()
  const top = useRef<HTMLHeadingElement>(null)
  const searchBox = useRef<HTMLInputElement>(null)

  const load = useCallback(() => {
    const fail = (e: ApiError) => (e.status === 401 ? onSignedOut() : setError(e.message))
    api
      .home()
      .then((h) => {
        kept.home = h
        meet(h.continue)
        meet(h.nextUp)
        setHome(h)
      })
      .catch(fail)
    api
      .movies()
      .then((r) => {
        kept.movies = r.items
        meet(r.items)
        setMovies(r.items)
      })
      .catch(fail)
    api
      .shows()
      .then((r) => {
        kept.shows = r.shows
        setShows(r.shows)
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

  const opener = (p: Panel, words: string, hint = '') => (
    <button className="quiet" id={`open-${p}`} onClick={() => setPanel(panel === p ? '' : p)} aria-haspopup="dialog" aria-expanded={panel === p}>
      {words}
      {hint && <span className="hint">{hint}</span>}
    </button>
  )
  const closePanel = () => {
    const button = document.getElementById(`open-${panel}`)
    setPanel('')
    button?.focus()
  }
  const connectButton = opener('connect', 'Open on another device', narrow ? 'Shows the address, and a code to scan' : '')
  const signOutButton = (
    <button className="quiet" onClick={signOut}>
      Sign out
      {narrow && <span className="hint">On this device only</span>}
    </button>
  )
  const scanButton = (look: string) =>
    isOwner && (
      <button className={look} onClick={rescan}>
        Look for new files
        {look === 'quiet' && <span className="hint">After copying films into your folder</span>}
      </button>
    )
  const scanNote = note && <p className="say" role="status">{note}</p>

  const clearSearch = () => {
    setQuery('')
    searchBox.current?.focus()
  }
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
        {!narrow && searchField}
        <nav className="tools" aria-label="Tools">
          {!narrow && connectButton}
          {opener('settings', 'Settings')}
          {!narrow && signOutButton}
        </nav>
        {narrow && searchField}
      </header>

      {panel === 'settings' && (
        <PanelFrame title="Settings" onClose={closePanel}>
          <div className={isOwner ? 'cards' : 'cards one'}>
            <PlaybackCard />
            {isOwner && <SettingsCard onChanged={load} />}
            {isOwner && <UpdateCard />}
          </div>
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
                  <ul className="slips">
                    {found.items.map((it) => (
                      <li key={it.id}>
                        <button className="slip" data-key={`found:${it.id}`} onClick={() => play(it.id, 'found')}>
                          <ItemCover it={it} shows={shows} />
                          <span className="slip-words">
                            <Title it={it} words={underlined} />
                            <span className="meta">{itemFacts(it)}</span>
                            <Needs it={it} />
                            {it.overview && <span className="overview">{it.overview}</span>}
                            <Progress it={it} />
                          </span>
                        </button>
                      </li>
                    ))}
                  </ul>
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
                {!narrow && scanButton('quiet')}
              </div>
              {!narrow && scanNote}
              {tab === 'films' ? (
                <Shelf items={movies} from="films" shows={shows} onPlay={play} letters />
              ) : (
                <ShowShelf shows={shows} onShow={show} />
              )}
              {tab === 'films' && movies.length === 0 && <p className="dim">No films found.</p>}
              {tab === 'shows' && shows.length === 0 && <p className="dim">No shows found.</p>}
            </section>
          )}
          {!movies && !error && <p className="loading" role="status">Loading…</p>}
        </>
      )}

      <footer className="foot">
        <div className="foot-tools">
          {narrow && connectButton}
          {narrow && !empty && scanButton('quiet')}
          {isOwner && (
            <a className="button quiet" href="/api/support-bundle" download>
              Export support bundle
              <span className="hint">A file to send along when something goes wrong</span>
            </a>
          )}
          {narrow && signOutButton}
        </div>
        {narrow && !empty && scanNote}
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

// sortLetter is where a title stands in the alphabet, by the PC's own
// rule: The, A and An at its beginning do not count.
function sortLetter(title: string): string {
  const first = title.trim().replace(/^(the|a|an) (?=.)/i, '').charAt(0).normalize('NFD').charAt(0).toUpperCase()
  return /[A-Z]/.test(first) ? first : /\d/.test(first) ? '#' : first
}

// Shelf is a row (or as many rows as it takes) of covers standing on a
// board, with what they are called written below it. With lead, the first
// has more to say and the button to carry on with. With letters, a long
// collection has the letter where each new one begins on the board.
const Shelf = memo(function Shelf({
  items,
  from,
  shows,
  onPlay,
  lead,
  letters,
}: {
  items: Item[]
  from: string
  shows: Show[] | null
  onPlay: (id: string, from: string) => void
  lead?: boolean
  letters?: boolean
}) {
  const lettered = letters && items.length > 40
  let before = ''
  return (
    <ul className={lettered ? 'shelf lettered' : 'shelf'}>
      {items.map((it, i) => {
        const letter = lettered ? sortLetter(it.title) : ''
        const starts = letter !== before
        before = letter
        const first = !!lead && i === 0
        const episode = it.kind === 'episode'
        const long = ((episode && it.showTitle) || it.title).length > 32
        return (
          <li key={it.id} className={first ? (long ? 'lead long' : 'lead') : undefined} data-letter={starts ? letter : undefined}>
            <button
              className="film"
              data-key={`${from}:${it.id}`}
              onClick={() => onPlay(it.id, from)}
              title={episode && it.showTitle ? `${it.showTitle} · ${it.title}` : it.title}
            >
              <span className="stand">
                <ItemCover it={it} shows={shows} eager={!!lead || i < 24}>
                  {!first && <Progress it={it} />}
                </ItemCover>
                {first && (
                  <span className="lead-words">
                    <Title it={it} words={(t) => <Short title={t} most={episode ? 44 : 60} />} />
                    {!episode && <span className="meta">{facts(it.year, it.durationMs > 0 && formatLength(it.durationMs))}</span>}
                    {it.overview && (!episode || items.length === 1) && <span className="overview">{it.overview}</span>}
                  </span>
                )}
                {starts && letter && <span className="letter" aria-hidden="true">{letter}</span>}
              </span>
              {first ? (
                <span className="caption carry-on">
                  <span className="go">
                    <span className="play-mark" aria-hidden="true" />
                    Carry on
                  </span>
                  <span className="stopped">
                    {stopped(it) && <span>{stopped(it)}</span>}
                    {stopped(it) && timeLeft(it) && '\u00a0· '}
                    <span>{timeLeft(it)}</span>
                    <Progress it={it} />
                    <Needs it={it} />
                  </span>
                </span>
              ) : (
                <span className="caption">
                  <Title it={it} words={(t) => <Short title={t} most={44} />} />
                  <span className="meta">{shelfFacts(it)}</span>
                  <Needs it={it} />
                </span>
              )}
            </button>
          </li>
        )
      })}
    </ul>
  )
})

const ShowShelf = memo(function ShowShelf({ shows, onShow }: { shows: Show[]; onShow: (id: string, from: string) => void }) {
  return (
    <ul className="shelf">
      {shows.map((sh, i) => (
        <li key={sh.id}>
          <button className="film" data-key={`shows:${sh.id}`} onClick={() => onShow(sh.id, 'shows')} title={sh.title}>
            <span className="stand">
              <Cover id={sh.id} title={sh.title} year={sh.year} has={sh.poster} eager={i < 24} />
            </span>
            <span className="caption">
              <span className="title" style={tight(sh.title)}>
                <Short title={sh.title} most={44} />
              </span>
              <span className="meta">{showFacts(sh)}</span>
            </span>
          </button>
        </li>
      ))}
    </ul>
  )
})

// Short is a title that stops after a whole word when it is very long. The
// rest of it is there for a screen reader, and is shown when the keyboard
// is on the film.
function Short({ title, most }: { title: string; most: number }) {
  const [start, rest] = shorten(title, most)
  if (!rest) return <>{title}</>
  return (
    <>
      <span className="cut">{start}</span>
      <span className="rest">{rest}</span>
    </>
  )
}

function Needs({ it }: { it: Item }) {
  return it.playable === 'no' ? <span className="needs">{NEEDS}</span> : null
}

function Title({ it, words }: { it: Item; words: Words }) {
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

// An episode wears its show's cover.
function ItemCover({ it, shows, eager, children }: { it: Item; shows: Show[] | null; eager?: boolean; children?: ReactNode }) {
  if (it.kind !== 'episode' || !it.showId)
    return (
      <Cover id={it.id} title={it.title} year={it.year} has={it.poster} eager={eager}>
        {children}
      </Cover>
    )
  const sh = shows?.find((s) => s.id === it.showId)
  if (!shows) return <span className="cover waiting" />
  return (
    <Cover id={it.showId} title={it.showTitle || it.title} year={sh?.year} has={!!sh?.poster} eager={eager}>
      {children}
    </Cover>
  )
}

function Progress({ it }: { it: Item }) {
  if (it.played || !(it.positionMs > 0) || !(it.durationMs > 0)) return null
  return (
    <span className="progress" aria-hidden="true">
      <span style={{ width: Math.min(100, (it.positionMs / it.durationMs) * 100) + '%' }} />
    </span>
  )
}
