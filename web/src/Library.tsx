import { memo, useCallback, useEffect, useMemo, useRef, useState, type MouseEvent, type ReactNode } from 'react'
import { api, type ApiError, type Home, type Item, type Show, type State } from './api'
import { ConnectPanel, SettingsPanel } from './Panels'
import { containerLabel, episodesInWords, formatTime, Hit, keep, lengthInWords, Mark, Name, NEEDS, PlaySign, Poster, recall, Say, Sign, Tally, tallyOf, Track, untitled } from './parts'
import { groupsOf, Scale, sorted, type Group, type Order } from './Scale'

type Open = (id: string, e: MouseEvent<HTMLElement>) => void
type Found = { items: Item[]; shows: Show[]; query: string }

// Where the library was left when a film or a show was opened, so that
// coming back finds the same place, the same search and the same card.
let left: { y: number; query: string; at: string } | null = null

export function useWide(query: string): boolean {
  const [is, setIs] = useState(() => window.matchMedia(query).matches)
  useEffect(() => {
    const m = window.matchMedia(query)
    const on = () => setIs(m.matches)
    on()
    // Safari only learned addEventListener for this in version 14.
    if (m.addEventListener) m.addEventListener('change', on)
    else m.addListener(on)
    return () => (m.removeEventListener ? m.removeEventListener('change', on) : m.removeListener(on))
  }, [query])
  return is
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
  const [home, setHome] = useState<Home | null>(null)
  const [movies, setMovies] = useState<Item[] | null>(null)
  const [shows, setShows] = useState<Show[] | null>(null)
  const [tab, setTab] = useState<'films' | 'shows'>(() => (recall('sessionStorage', 'tab') === 'shows' ? 'shows' : 'films'))
  const [order, setOrder] = useState<Order>(() => (['year', 'length'].find((o) => o === recall('localStorage', 'order')) as Order) || 'title')
  const [asList, setAsList] = useState(() => recall('localStorage', 'view') === 'list')
  const [query, setQuery] = useState(() => left?.query || '')
  const [found, setFound] = useState<Found | null>(null)
  const [error, setError] = useState('')
  const [note, setNote] = useState('')
  const [urls, setUrls] = useState<string[]>([])
  const [panel, setPanel] = useState<'' | 'settings' | 'connect'>('')
  const isOwner = state.user?.role === 'owner'
  // On a wide screen the rarer buttons stand in the header; on a narrow one
  // they come after the films, and only Settings stays at the top.
  const wide = useWide('(min-width: 1240px)')
  const search = useRef<HTMLInputElement | null>(null)
  const library = useRef<HTMLElement | null>(null)
  const opener = useRef<HTMLElement | null>(null)

  const load = useCallback(() => {
    const fail = (e: ApiError) => (e.status === 401 ? onSignedOut() : setError(e.message))
    api.home().then(setHome).catch(fail)
    api.movies().then((r) => setMovies(r.items)).catch(fail)
    api.shows().then((r) => setShows(r.shows)).catch(fail)
  }, [onSignedOut])
  useEffect(load, [load])
  useEffect(() => {
    document.title = 'Local Media'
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
    if (!q) return setFound(null)
    let late = false
    const t = window.setTimeout(() => {
      api.search(q).then((r) => late || setFound({ ...r, query: q })).catch(() => undefined)
    }, 200)
    return () => {
      late = true
      window.clearTimeout(t)
    }
  }, [query])

  // Back where it was, once there is something to stand on.
  const drawn = !!home && !!movies && !!shows && (!query.trim() || !!found)
  useEffect(() => {
    if (!drawn || !left) return
    const { y, at } = left
    left = null
    window.scrollTo(0, y)
    if (document.activeElement && document.activeElement !== document.body) return
    const el = document.querySelector<HTMLElement>(`[data-at="${at}"]`)
    el?.focus({ preventScroll: true })
  }, [drawn])
  const leaving = useCallback(
    (e: MouseEvent<HTMLElement>) => {
      left = { y: window.scrollY, query, at: e.currentTarget.getAttribute('data-at') || '' }
    },
    [query],
  )
  // The page hands down new functions each time it is drawn; the long lists
  // are only drawn again when what is in them changes.
  const act = useRef({ onPlay, onShow, leaving })
  act.current = { onPlay, onShow, leaving }
  const play: Open = useCallback((id, e) => {
    act.current.leaving(e)
    act.current.onPlay(id)
  }, [])
  const openShow: Open = useCallback((id, e) => {
    act.current.leaving(e)
    act.current.onShow(id)
  }, [])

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
    left = null
    api.logout().then(onSignedOut, onSignedOut)
  }
  const pickTab = (t: 'films' | 'shows') => {
    setTab(t)
    keep('sessionStorage', 'tab', t)
    toStart()
  }
  // Another list, or another order, chosen from far down: start at its top.
  const toStart = () =>
    window.requestAnimationFrame(() => {
      if (library.current && library.current.getBoundingClientRect().top < 0) library.current.scrollIntoView()
    })
  const toggle = (p: 'settings' | 'connect') => (e: MouseEvent<HTMLElement>) => {
    opener.current = e.currentTarget
    setPanel((now) => (now === p ? '' : p))
  }
  const closePanel = useCallback((giveBack: boolean) => {
    setPanel('')
    if (giveBack) window.setTimeout(() => opener.current?.focus(), 0)
  }, [])
  const clear = () => {
    setQuery('')
    search.current?.focus()
  }

  const empty = !!movies && !!shows && movies.length === 0 && shows.length === 0
  const showPoster = useCallback((it: Item) => (it.kind === 'episode' ? { id: it.showId || it.id, has: !!shows?.find((s) => s.id === it.showId)?.poster } : { id: it.id, has: it.poster }), [shows])
  const desk = !!home && (home.continue.length > 0 || home.nextUp.length > 0)

  const settingsButton = (
    <button className="quiet" onClick={toggle('settings')} aria-expanded={panel === 'settings'}>
      Settings
    </button>
  )
  const lookButton = isOwner && (
    <button className="quiet" onClick={rescan}>
      Look for new files
    </button>
  )
  const connectButton = (
    <button className="quiet" onClick={toggle('connect')} aria-expanded={panel === 'connect'}>
      Open on another device
    </button>
  )
  const signOutButton = (
    <button className="quiet" onClick={signOut}>
      Sign out
    </button>
  )
  const said = note && <Say kind="info" role="status">{note}</Say>

  return (
    <div className={panel ? 'app with-panel' : 'app'}>
      <header className="top">
        <a
          className="skip"
          href="#library"
          onClick={(e) => {
            e.preventDefault()
            library.current?.focus()
          }}
        >
          Skip to your library
        </a>
        <h1 className="brand">
          <Mark /> Local Media
        </h1>
        <div className="finder" role="search">
          <label htmlFor="search" className="visually-hidden">
            Search
          </label>
          <Sign of="search" />
          <input
            id="search"
            ref={search}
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
            <button className="icon" aria-label="Clear the search" onClick={clear}>
              <Sign of="close" />
            </button>
          )}
        </div>
        <nav className="tools" aria-label="Tools">
          {wide && connectButton}
          {wide && lookButton}
          {settingsButton}
          {wide && signOutButton}
        </nav>
      </header>

      {panel === 'settings' && <SettingsPanel isOwner={isOwner} onChanged={load} onClose={closePanel} />}
      {panel === 'connect' && <ConnectPanel urls={urls} onClose={closePanel} />}

      <main>
        <div className={desk ? (found ? 'desk searching' : 'desk') : 'desk bare'}>
          {desk && home && (
            <div className="now">
              {home.continue.length > 0 && (
                <section>
                  <h2>Continue watching</h2>
                  <ul className="resume">
                    {home.continue.map((it, i) => (
                      <li key={it.id} className={i === 0 ? 'lead' : ''}>
                        <Resume it={it} at={'c:' + it.id} poster={showPoster(it)} onPlay={play} />
                      </li>
                    ))}
                  </ul>
                </section>
              )}
              {home.nextUp.length > 0 && (
                <section>
                  <h2>Next up</h2>
                  <ul className="resume">
                    {home.nextUp.map((it) => (
                      <li key={it.id}>
                        <Resume it={it} at={'n:' + it.id} poster={showPoster(it)} onPlay={play} />
                      </li>
                    ))}
                  </ul>
                </section>
              )}
            </div>
          )}

          <section className="library" id="library" ref={library} tabIndex={-1} aria-label={found ? 'Search results' : 'Your library'}>
            {wide && said}
            {error && <Say kind="bad" role="alert">{error}</Say>}
            {home && home.inspection.available && home.inspection.pending > 0 && (
              <Say kind="info" role="status">
                Inspecting your files: {home.inspection.pending} to go. Until a file has been inspected, the app cannot say
                whether this browser can play it.
              </Say>
            )}
            {home && !home.inspection.available && (
              <Say kind="info">
                This copy of Local Media has no file inspector beside it, so it cannot tell in advance which files this
                browser can play.
              </Say>
            )}
            {found ? (
              <Results found={found} poster={showPoster} onPlay={play} onShow={openShow} onClear={clear} />
            ) : empty ? (
              <div className="blank">
                <Mark />
                <h2>No video files were found in your folder yet.</h2>
                {isOwner ? (
                  <p className="dim">Copy a video into the folder and press "Look for new files".</p>
                ) : (
                  <p className="dim">Ask the owner of this PC to add some.</p>
                )}
                {isOwner && (
                  <button className="primary" onClick={rescan}>
                    Look for new files
                  </button>
                )}
              </div>
            ) : (
              movies &&
              shows && (
                <Shelves
                  movies={movies}
                  shows={shows}
                  tab={tab}
                  onTab={pickTab}
                  order={order}
                  onOrder={(o) => {
                    setOrder(o)
                    keep('localStorage', 'order', o)
                    toStart()
                  }}
                  asList={asList}
                  onView={(l) => {
                    // The other view opens at the letter that was in view.
                    const at = library.current && library.current.getBoundingClientRect().top < 0 ? document.querySelector('.key.lit')?.id : ''
                    if (at) window.requestAnimationFrame(() => document.getElementById(at)?.scrollIntoView())
                    setAsList(l)
                    keep('localStorage', 'view', l ? 'list' : 'covers')
                  }}
                  onPlay={play}
                  onShow={openShow}
                />
              )
            )}
          </section>
        </div>

        <footer className="foot">
          {!wide && (
            <div className="foot-tools">
              {connectButton}
              {lookButton}
              {signOutButton}
            </div>
          )}
          {!wide && said}
          <p>
            Local Media {state.version}
            {isOwner && (
              <>
                {' '}
                <a className="textlink" href="/api/support-bundle" download>
                  Export support bundle
                </a>
              </>
            )}
          </p>
          <p>Files this device cannot play as they are get repackaged while you watch, with their sound converted if need be.</p>
          <p>
            Posters and descriptions come from TMDB: this product uses the TMDB API but is not endorsed or certified by
            TMDB.
          </p>
        </footer>
      </main>
    </div>
  )
}

// Resume is one thing to go on with: the picture, what it is, and where it
// was stopped.
function Resume({ it, at, poster, onPlay }: { it: Item; at: string; poster: { id: string; has: boolean }; onPlay: Open }) {
  const rest = it.durationMs - it.positionMs
  return (
    <button className="go" data-at={at} onClick={(e) => onPlay(it.id, e)}>
      <Poster {...poster} title={it.kind === 'episode' ? it.showTitle || it.title : it.title} year={it.year} />
      <span className="go-words">
        <span className="title">
          <Name it={it} />
        </span>{' '}
        {it.kind === 'episode' && !untitled(it) && <span className="facts called">{it.title}</span>}{' '}
        {it.positionMs > 0 ? (
          <span className="facts">
            <span className="strong">Stopped at {formatTime(it.positionMs)}</span>
            {rest > 60000 && <span className="rest"><span className="dot"> · </span>{lengthInWords(rest)} left</span>}
          </span>
        ) : (
          <span className="facts">{lengthInWords(it.durationMs)}</span>
        )}
        {it.playable === 'no' && <Needs />}
        <Track it={it} />
      </span>
      <span className="play" aria-hidden="true">
        <PlaySign />
      </span>
    </button>
  )
}

const Needs = () => (
  <span className="needs">
    <Sign of="warn" /> {NEEDS}
  </span>
)

function ItemState({ it }: { it: Item }) {
  if (it.playable === 'no') return <Needs />
  if (it.played)
    return (
      <span className="seen">
        <Sign of="check" /> Watched
      </span>
    )
  return it.positionMs > 0 ? <span className="strong">Stopped at {formatTime(it.positionMs)}</span> : null
}

function Shelves({
  movies,
  shows,
  tab,
  onTab,
  order,
  onOrder,
  asList,
  onView,
  onPlay,
  onShow,
}: {
  movies: Item[]
  shows: Show[]
  tab: 'films' | 'shows'
  onTab: (t: 'films' | 'shows') => void
  order: Order
  onOrder: (o: Order) => void
  asList: boolean
  onView: (list: boolean) => void
  onPlay: Open
  onShow: Open
}) {
  const films = tab === 'films'
  const by: Order = !films && order === 'length' ? 'title' : order // a show has no length
  const list = useMemo(() => sorted<Item | Show>(films ? movies : shows, by), [films, movies, shows, by])
  // A ruler over a handful of films would measure nothing.
  const groups = useMemo(() => (list.length >= 12 ? groupsOf(list, by) : []), [list, by])
  const ruled = groups.length > 2
  return (
    <>
      <h2 className="visually-hidden">Your library</h2>
      <div className="toolbar">
        <div className="switch" role="group" aria-label="Films or shows">
          <button aria-pressed={films} onClick={() => onTab('films')}>
            Films <span className="count">({movies.length})</span>
          </button>
          <button aria-pressed={!films} onClick={() => onTab('shows')}>
            Shows <span className="count">({shows.length})</span>
          </button>
        </div>
        <label className="sort">
          <span>Sort by</span>
          <select value={by} onChange={(e) => onOrder(e.target.value as Order)}>
            <option value="title">Title</option>
            <option value="year">Year</option>
            {films && <option value="length">Length</option>}
          </select>
        </label>
        <button className="quiet view" onClick={() => onView(!asList)} aria-label={asList ? 'Show as covers' : 'Show as a list'}>
          <Sign of={asList ? 'covers' : 'list'} />
          <span>{asList ? 'Covers' : 'List'}</span>
        </button>
        {ruled && <Scale groups={groups} label={`Go to a ${by === 'title' ? 'letter' : by}`} />}
      </div>
      {list.length === 0 ? (
        <p className="dim">{films ? 'No films found.' : 'No shows found.'}</p>
      ) : (
        <Wall list={list} groups={ruled ? groups : none} asList={asList} onPlay={onPlay} onShow={onShow} />
      )}
    </>
  )
}
const none: Group[] = []
const isShow = (x: Item | Show): x is Show => 'episodes' in x

// Wall is the library itself, as covers or as a list. A film is one button
// either way. Where a letter (or a decade) begins, the line above the film
// carries it.
const Wall = memo(function Wall({ list, groups, asList, onPlay, onShow }: { list: (Item | Show)[]; groups: Group[]; asList: boolean; onPlay: Open; onShow: Open }) {
  const starts = new Map(groups.map((g, i) => [g.from, i]))
  return (
    <ul className={(asList ? 'lines' : list.length && isShow(list[0]) ? 'wall of-shows' : 'wall') + (groups.length ? ' ruled' : '')}>
      {list.map((x, n) => {
        const g = starts.get(n)
        return (
          <li key={x.id}>
            {groups.length > 0 && (
              <span className="key" id={g === undefined ? undefined : 'at-' + g} aria-hidden="true">
                {g === undefined ? '' : groups[g].key}
              </span>
            )}
            {asList ? <Line x={x} onOpen={isShow(x) ? onShow : onPlay} /> : <Card x={x} onOpen={isShow(x) ? onShow : onPlay} />}
          </li>
        )
      })}
    </ul>
  )
})

function Card({ x, onOpen }: { x: Item | Show; onOpen: Open }) {
  return (
    <button className="card" data-at={'f:' + x.id} title={x.title} onClick={(e) => onOpen(x.id, e)}>
      <Poster id={x.id} has={x.poster} title={x.title} year={x.year} />
      {!isShow(x) && <Track it={x} />}
      <span className="title">{x.title}</span>{' '}
      {isShow(x) ? (
        <>
          <span className="facts">
            {x.year ? <span className="year">{x.year} </span> : null}
            <span>
              {episodesInWords(x.episodes)}
              {x.watched > 0 ? ` · ${x.watched} watched` : ''}
            </span>
          </span>
          <Tally of={tallyOf(x)} />
        </>
      ) : (
        <>
          <span className="facts">{[x.year, lengthInWords(x.durationMs)].filter(Boolean).join(' · ')}</span>{' '}
          <span className="facts">
            <ItemState it={x} />
          </span>
        </>
      )}
    </button>
  )
}

// Line is one film or show in a list whose facts stand in columns. An
// episode among search results shows its show's poster.
function Line({ x, onOpen, poster, query }: { x: Item | Show; onOpen: Open; poster?: { id: string; has: boolean }; query?: string }) {
  const p = poster || { id: x.id, has: x.poster }
  const episode = !isShow(x) && x.kind === 'episode'
  let more: ReactNode = x.overview
  if (episode && !untitled(x)) more = <Hit text={x.title} query={query} />
  return (
    <button className={isShow(x) ? 'line of-show' : 'line'} data-at={'f:' + x.id} onClick={(e) => onOpen(x.id, e)}>
      <Poster {...p} title={episode ? x.showTitle || x.title : x.title} year={x.year} />
      <span className="line-main">
        <span className="title">{isShow(x) ? <Hit text={x.title} query={query} /> : <Name it={x} query={query} />}</span>{' '}
        {more && <span className={episode ? 'called' : 'overview'}>{more}</span>}
      </span>{' '}
      <span className="line-year">{x.year || ''}</span>{' '}
      {isShow(x) ? (
        <span className="line-eps">
          <span>
            {episodesInWords(x.episodes)}
            {x.watched > 0 ? ` · ${x.watched} watched` : ''}
          </span>
          <Tally of={tallyOf(x)} />
        </span>
      ) : (
        <>
          <span className="line-len">{lengthInWords(x.durationMs)}</span>{' '}
          <span className="line-state">
            <ItemState it={x} />
            <Track it={x} />
          </span>{' '}
          <span className="line-type">{containerLabel(x.container)}</span>
        </>
      )}
    </button>
  )
}

function Results({ found, poster, onPlay, onShow, onClear }: { found: Found; poster: (it: Item) => { id: string; has: boolean }; onPlay: Open; onShow: Open; onClear: () => void }) {
  const n = found.items.length + found.shows.length
  if (n === 0)
    return (
      <div className="blank">
        <h2>{`Nothing found for "${found.query}"`}</h2>
        <p className="dim">Check the spelling, or try just one word of the title.</p>
        <button onClick={onClear}>Clear search</button>
      </div>
    )
  const episodes = found.items.filter((i) => i.kind === 'episode')
  const films = found.items.filter((i) => i.kind !== 'episode')
  const part = (name: string, list: ReactNode[]) =>
    list.length > 0 && (
      <section>
        <h3>
          {name} <span className="count">{list.length}</span>
        </h3>
        <ul className="lines">{list}</ul>
      </section>
    )
  return (
    <div className="results">
      <div className="toolbar">
        <h2>
          Search results <span className="count">{n}</span>
        </h2>
      </div>
      {part('Shows', found.shows.map((s) => (
        <li key={s.id}>
          <Line x={s} onOpen={onShow} query={found.query} />
        </li>
      )))}
      {part('Films', films.map((it) => (
        <li key={it.id}>
          <Line x={it} onOpen={onPlay} query={found.query} />
        </li>
      )))}
      {part('Episodes', episodes.map((it) => (
        <li key={it.id}>
          <Line x={it} onOpen={onPlay} poster={poster(it)} query={found.query} />
        </li>
      )))}
    </div>
  )
}
