import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { api, type ApiError, type Home, type Item, type Show, type State } from './api'
import { episodeNumber, episodeTitle, formatLength, formatTime } from './format'
import { Art, Light, Mark, Message, pictureOf, Progress, Sign, useNarrow } from './Look'
import { memory, sessionStorageGet, sessionStorageSet } from './memory'
import { Connect, SettingsSheet } from './Settings'

const NEEDS = 'Does not play on this device'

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
  const [home, setHome] = useState<Home | null>(memory.home)
  const [movies, setMovies] = useState<Item[] | null>(memory.movies)
  const [shows, setShows] = useState<Show[] | null>(memory.shows)
  const [tab, setTab] = useState<'films' | 'shows'>(() => (sessionStorageGet('tab') === 'shows' ? 'shows' : 'films'))
  const [query, setQuery] = useState(memory.query)
  const [found, setFound] = useState(memory.found)
  const [error, setError] = useState('')
  const [note, setNote] = useState('')
  const [sheet, setSheet] = useState<'' | 'settings' | 'connect'>('')
  const searchBox = useRef<HTMLInputElement | null>(null)
  const collection = useRef<HTMLElement | null>(null)
  const openers = useRef<Record<string, HTMLButtonElement | null>>({})
  const narrow = useNarrow()
  const isOwner = state.user?.role === 'owner'

  const load = useCallback(() => {
    const fail = (e: ApiError) => (e.status === 401 ? onSignedOut() : setError(e.message))
    api.home().then((h) => setHome((memory.home = h))).catch(fail)
    api.movies().then((r) => setMovies((memory.movies = r.items))).catch(fail)
    api.shows().then((r) => setShows((memory.shows = r.shows))).catch(fail)
  }, [onSignedOut])
  useEffect(load, [load])
  // While files are still being inspected, look again every few seconds.
  const pending = (home?.inspection.available ? home.inspection.pending : 0) + (home?.lookups.on ? home.lookups.pending : 0)
  useEffect(() => {
    if (!pending) return
    const t = window.setTimeout(load, 4000)
    return () => window.clearTimeout(t)
  }, [pending, home, load])

  useEffect(() => {
    const q = query.trim()
    memory.query = query
    if (!q) return setFound((memory.found = null))
    const t = window.setTimeout(() => {
      api.search(q).then((r) => setFound((memory.found = r))).catch(() => undefined)
    }, 200)
    return () => window.clearTimeout(t)
  }, [query])

  // Coming back from a film or a show: to the same place on the page, with
  // the keyboard on what was opened.
  useLayoutEffect(() => {
    const { opened, scroll } = memory
    memory.opened = ''
    window.scrollTo(0, opened ? scroll : 0)
    if (opened) document.querySelector<HTMLElement>(`[data-place="${opened}"]`)?.focus({ preventScroll: true })
  }, [])
  const leave = (place: string, go: () => void) => {
    memory.opened = place
    memory.scroll = window.scrollY
    go()
  }
  const playFrom = (section: string) => (id: string) => leave(section + id, () => onPlay(id))
  const showFrom = (section: string) => (id: string) => leave(section + id, () => onShow(id))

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
  const signOut = () => api.logout().then(onSignedOut, onSignedOut)
  const pickTab = (t: 'films' | 'shows') => {
    setTab(t)
    sessionStorageSet('tab', t)
    // Picked while the switch is held at the top of the screen: the new
    // list starts at its beginning.
    const el = collection.current
    if (el && el.getBoundingClientRect().top < 0) el.scrollIntoView()
  }
  const closeSheet = useCallback((byHand: boolean) => {
    setSheet((was) => {
      if (byHand && was) window.setTimeout(() => openers.current[was]?.focus(), 0)
      return ''
    })
  }, [])
  const clearSearch = () => {
    setQuery('')
    searchBox.current?.focus()
  }
  const empty = movies && shows && movies.length === 0 && shows.length === 0

  const opener = (which: 'settings' | 'connect', words: string, className: string) => (
    <button className={className} ref={(el) => { openers.current[which] = el }} onClick={() => setSheet(which)} aria-expanded={sheet === which}>
      {words}
    </button>
  )
  const lookForFiles = (className: string) => (
    <button className={className} onClick={rescan}>
      Look for new files
    </button>
  )
  const said = (
    <div role="status" className="said">
      {note && <Message>{note}</Message>}
    </div>
  )
  const films = found?.items.filter((i) => i.kind !== 'episode') || []
  const episodes = found?.items.filter((i) => i.kind === 'episode') || []

  return (
    <main className="library">
      <a className="skip" href="#films" onClick={(e) => { e.preventDefault(); document.getElementById('films')?.focus() }}>
        Skip to your films
      </a>
      <header className="top">
        <h1>
          <Mark /> Local Media
        </h1>
        {!empty && (
          <div className="search" role="search">
            <label htmlFor="search" className="visually-hidden">
              Search
            </label>
            <Sign name="search" />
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
          </div>
        )}
        <nav aria-label="Tools">
          {!narrow && opener('connect', 'Open on another device', 'quiet')}
          {opener('settings', 'Settings', 'quiet')}
          {!narrow && <button className="quiet" onClick={signOut}>Sign out</button>}
        </nav>
      </header>

      {sheet === 'settings' && <SettingsSheet isOwner={isOwner} onChanged={load} onClose={closeSheet} />}
      {sheet === 'connect' && <Connect onClose={closeSheet} />}

      {error && <Message kind="error" role="alert">{error}</Message>}
      {home && home.inspection.available && home.inspection.pending > 0 && (
        <Message role="status">
          Inspecting your files: {home.inspection.pending} to go. Until a file has been inspected, the app cannot say
          whether this browser can play it.
        </Message>
      )}
      {home && !home.inspection.available && (
        <Message>
          This copy of Local Media has no file inspector beside it, so it cannot tell in advance which files this
          browser can play.
        </Message>
      )}

      <div id="films" tabIndex={-1} className="contents">
        {found ? (
          <section aria-label="Search results">
            {found.items.length + found.shows.length === 0 ? (
              <div className="nothing">
                <h2>Nothing found for "{query.trim()}"</h2>
                <p>Check the spelling, or try just one word of the title.</p>
                <button onClick={clearSearch}>Clear search</button>
              </div>
            ) : (
              <>
                <h2 className="page">Search results</h2>
                {narrow ? (
                  <div className="results">
                    <ShowStrips shows={found.shows} at="f" onShow={showFrom('f')} />
                    <Strips items={films} shows={shows} at="f" onPlay={playFrom('f')} />
                  </div>
                ) : (
                  <div className="results">
                    <ShowTiles shows={found.shows} at="f" onShow={showFrom('f')} />
                    <FilmTiles items={films} at="f" onPlay={playFrom('f')} />
                  </div>
                )}
                {episodes.length > 0 && (
                  <>
                    <h3 className="eyebrow">Episodes</h3>
                    <div className={narrow ? 'results' : undefined}>
                      <Strips items={episodes} shows={shows} at="f" onPlay={playFrom('f')} />
                    </div>
                  </>
                )}
              </>
            )}
          </section>
        ) : (
          <>
            {home && home.continue.length > 0 && (
              <section>
                <h2 className="eyebrow">Continue watching</h2>
                <div className={home.continue.length > 1 ? 'resume' : 'resume alone'}>
                  <Feature it={home.continue[0]} shows={shows} onPlay={playFrom('c')} />
                  {home.continue.length > 1 && <Strips items={home.continue.slice(1, 4)} shows={shows} at="c" onPlay={playFrom('c')} beside />}
                </div>
                {home.continue.length > 4 && <Strips items={home.continue.slice(4)} shows={shows} at="c" onPlay={playFrom('c')} />}
              </section>
            )}
            {home && home.nextUp.length > 0 && (
              <section>
                <h2 className="eyebrow">Next up</h2>
                <Strips items={home.nextUp} shows={shows} at="n" onPlay={playFrom('n')} />
              </section>
            )}
            {empty && (
              <div className="nothing first">
                <Mark className="big out" />
                <h2>Your library is empty</h2>
                <p>No video files were found in your folder yet.</p>
                {isOwner ? (
                  <>
                    <p className="dim">Copy a video into the folder and press "Look for new files".</p>
                    {lookForFiles('primary')}
                    {said}
                  </>
                ) : (
                  <p className="dim">Ask the owner of this PC to add some.</p>
                )}
              </div>
            )}
            {!movies || !shows ? (
              <ul className="tiles waiting-tiles" aria-hidden="true">
                {Array.from({ length: 14 }, (_, i) => (
                  <li key={i}><span className="art art-tile" /></li>
                ))}
              </ul>
            ) : (
              !empty && (
                <section ref={collection} className="collection">
                  <h2 className="visually-hidden">Your library</h2>
                  <div className="shelf">
                    <div className="tabs" role="group" aria-label="What to show">
                      <button aria-pressed={tab === 'films'} onClick={() => pickTab('films')}>
                        Films <span>({movies.length})</span>
                      </button>
                      <button aria-pressed={tab === 'shows'} onClick={() => pickTab('shows')}>
                        Shows <span>({shows.length})</span>
                      </button>
                    </div>
                    {!narrow && isOwner && lookForFiles('quiet')}
                  </div>
                  {!narrow && said}
                  {tab === 'films' ? <FilmTiles items={movies} at="l" onPlay={playFrom('l')} /> : <ShowTiles shows={shows} at="l" onShow={showFrom('l')} />}
                  {tab === 'films' && movies.length === 0 && <p className="dim">No films found.</p>}
                  {tab === 'shows' && shows.length === 0 && <p className="dim">No shows found.</p>}
                </section>
              )
            )}
          </>
        )}
      </div>

      {narrow && (
        <div className="chores">
          {opener('connect', 'Open on another device', '')}
          {isOwner && !empty && lookForFiles('')}
          {!empty && said}
          {isOwner && <SupportBundle className="button" />}
          <button onClick={signOut}>Sign out</button>
        </div>
      )}
      <footer>
        <div className="foot-line">
          <span>Local Media {state.version}</span>
          {!narrow && isOwner && <SupportBundle className="button quiet" />}
        </div>
        <p>
          Files this device cannot play as they are get repackaged while you watch, with their sound or picture converted
          if need be.
        </p>
        <p>
          Posters and descriptions come from TMDB: this product uses the TMDB API but is not endorsed or certified by
          TMDB.
        </p>
      </footer>
    </main>
  )
}

const SupportBundle = ({ className }: { className: string }) => (
  <a className={className} href="/api/support-bundle" download>
    Export support bundle
  </a>
)

// What a film or an episode is called. The parts of an episode's name are
// one line of text ("The Tide Office · Season 1 · Episode 4") that is laid
// out as two.
function Name({ it }: { it: Item }) {
  if (it.kind !== 'episode') return <span className="name">{it.title}</span>
  return (
    <span className="name">
      <span className="name-show">{it.showTitle}</span>
      <span className="visually-hidden"> · </span>
      <span className="name-episode">
        Season {it.season} · {episodeNumber(it)}
      </span>
    </span>
  )
}

const Needs = () => (
  <span className="needs">
    <Sign name="attention" /> {NEEDS}
  </span>
)
const Watched = () => (
  <span className="watched">
    <Sign name="tick" /> Watched
  </span>
)

// Feature is the film to go on with: the last one that was being watched.
function Feature({ it, shows, onPlay }: { it: Item; shows: Show[] | null; onPlay: (id: string) => void }) {
  const picture = pictureOf(it, shows)
  const left = it.durationMs - it.positionMs
  const name = it.kind === 'episode' ? it.showTitle || '' : it.title
  return (
    <button className="feature" data-place={'c' + it.id} onClick={() => onPlay(it.id)}>
      <Light of={picture} />
      <Art of={picture} size="large" />
      <span className="feature-body">
        <span className={name.length > 40 ? 'feature-title long' : 'feature-title'}>
          <Name it={it} />
        </span>
        <span className="facts">
          {it.kind === 'episode' ? episodeTitle(it) && <span>{episodeTitle(it)}</span> : it.year ? <span>{it.year}</span> : null}
          {it.durationMs > 0 && <span>{formatLength(it.durationMs)}</span>}
        </span>
        {it.overview && <span className="overview">{it.overview}</span>}
        {it.playable === 'no' && <Needs />}
        <span className="feature-go">
          <span className="go">
            <Sign name="play" /> Continue
          </span>
          <span className="feature-place">
            <Progress it={it} />
            <span className="facts">
              <span className="stopped">Stopped at {formatTime(it.positionMs)}</span>
              {left > 0 && it.durationMs > 0 && <span>{formatLength(left)} left</span>}
            </span>
          </span>
        </span>
      </span>
    </button>
  )
}

// Strips are the small cards: a little poster with the words beside it.
function Strips({ items, shows, at, onPlay, beside }: { items: Item[]; shows: Show[] | null; at: string; onPlay: (id: string) => void; beside?: boolean }) {
  return (
    <ul className={beside ? 'strips beside' : 'strips'}>
      {items.map((it) => (
        <li key={it.id}>
          <button className="strip" data-place={at + it.id} onClick={() => onPlay(it.id)}>
            <Art of={pictureOf(it, shows)} size="mini" />
            <span className="strip-body">
              <Name it={it} />
              {it.kind === 'episode' && episodeTitle(it) && <span className="episode-title">{episodeTitle(it)}</span>}
              <span className="facts">
                {it.positionMs > 0 && !it.played ? (
                  <span className="stopped">Stopped at {formatTime(it.positionMs)}</span>
                ) : (
                  <>
                    {it.kind !== 'episode' && it.year ? <span>{it.year}</span> : null}
                    {it.durationMs > 0 && <span>{formatLength(it.durationMs)}</span>}
                  </>
                )}
                {it.played && <Watched />}
              </span>
              {it.playable === 'no' && <Needs />}
              <Progress it={it} />
            </span>
          </button>
        </li>
      ))}
    </ul>
  )
}

function FilmTiles({ items, at, onPlay }: { items: Item[]; at: string; onPlay: (id: string) => void }) {
  return (
    <ul className="tiles">
      {items.map((it) => (
        <li key={it.id}>
          <button className="tile" data-place={at + it.id} onClick={() => onPlay(it.id)}>
            <Art of={pictureOf(it, null)} size="tile">
              <Progress it={it} />
            </Art>
            <span className="tile-name" title={it.title}>
              <Name it={it} />
            </span>
            <span className="facts">
              {it.year ? <span>{it.year}</span> : null}
              {it.durationMs > 0 && <span>{formatLength(it.durationMs)}</span>}
            </span>
            {it.played ? (
              <span className="facts"><Watched /></span>
            ) : it.positionMs > 0 ? (
              <span className="facts"><span className="stopped">Stopped at {formatTime(it.positionMs)}</span></span>
            ) : null}
            {it.playable === 'no' && <Needs />}
          </button>
        </li>
      ))}
    </ul>
  )
}

const showPicture = (sh: Show) => ({ id: sh.id, title: sh.title, year: sh.year, has: sh.poster })
const EpisodeCount = ({ of }: { of: Show }) => (
  <span className="facts">
    <span>
      {of.episodes} {of.episodes === 1 ? 'episode' : 'episodes'}
      {of.watched > 0 ? ` · ${of.watched} watched` : ''}
    </span>
  </span>
)

function ShowStrips({ shows, at, onShow }: { shows: Show[]; at: string; onShow: (id: string) => void }) {
  return (
    <ul className="strips">
      {shows.map((sh) => (
        <li key={sh.id}>
          <button className="strip" data-place={at + sh.id} onClick={() => onShow(sh.id)}>
            <Art of={showPicture(sh)} size="mini" />
            <span className="strip-body">
              <span className="name">{sh.title}</span>
              {sh.year ? <span className="facts"><span>{sh.year}</span></span> : null}
              <EpisodeCount of={sh} />
            </span>
          </button>
        </li>
      ))}
    </ul>
  )
}

function ShowTiles({ shows, at, onShow }: { shows: Show[]; at: string; onShow: (id: string) => void }) {
  return (
    <ul className="tiles">
      {shows.map((sh) => (
        <li key={sh.id}>
          <button className="tile" data-place={at + sh.id} onClick={() => onShow(sh.id)}>
            <Art of={showPicture(sh)} size="tile" />
            <span className="tile-name" title={sh.title}>
              <span className="name">{sh.title}</span>
            </span>
            {sh.year ? <span className="facts"><span>{sh.year}</span></span> : null}
            <EpisodeCount of={sh} />
          </button>
        </li>
      ))}
    </ul>
  )
}
