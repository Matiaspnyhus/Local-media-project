import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { api, type Home, type Item, type Show, type State } from './api'
import { Art } from './art'
import { containerLabel, count, episodeName, episodeNumber, firstLetter, formatTime, inWords, NEEDS, partWatched } from './format'
import { Mark, PlayIcon, Room, RefreshIcon, SearchIcon, TickIcon, WarnIcon } from './icons'
import { Tools, type Place } from './Shell'
import { useReturn } from './places'

export interface Shelves {
  home: Home | null
  movies: Item[] | null
  shows: Show[] | null
}

// How many films the home page shows before pointing to the Films page, so
// that the end of the page is within reach in a library of a thousand.
const HOME_FILMS = 24
// From this many films on, the Films page gets a row of letters to jump to.
const LETTERS_FROM = 40

export function Library({
  state,
  place,
  visit,
  shelves,
  error,
  query,
  onQuery,
  onOpen,
  onShow,
  onGo,
  onConnect,
  onScan,
  onSignOut,
}: {
  state: State
  place: Place
  visit: string
  shelves: Shelves
  error: string
  query: string
  onQuery: (q: string) => void
  onOpen: (id: string) => void
  onShow: (id: string) => void
  onGo: (p: Place) => void
  onConnect: () => void
  onScan: () => void
  onSignOut: () => void
}) {
  const { home, movies, shows } = shelves
  const [found, setFound] = useState<{ items: Item[]; shows: Show[] } | null>(null)
  const searchBox = useRef<HTMLInputElement | null>(null)
  const isOwner = state.user?.role === 'owner'
  const searching = query.trim() !== ''

  useEffect(() => {
    const q = query.trim()
    if (!q) return setFound(null)
    const t = window.setTimeout(() => {
      api.search(q).then(setFound).catch(() => undefined)
    }, 200)
    return () => window.clearTimeout(t)
  }, [query])

  useReturn(visit, !!home && !!movies && !!shows && (!searching || !!found))

  const empty = movies && shows && movies.length === 0 && shows.length === 0
  const clear = () => {
    onQuery('')
    searchBox.current?.focus()
  }
  // An episode wears its show's picture.
  const pictureOf = useMemo(() => {
    const by: Record<string, Show> = {}
    for (const s of shows || []) by[s.id] = s
    return (it: Item) =>
      it.kind === 'episode' && it.showId
        ? { id: it.showId, has: !!by[it.showId]?.poster, title: it.showTitle || it.title, year: by[it.showId]?.year }
        : { id: it.id, has: it.poster, title: it.title, year: it.year }
  }, [shows])

  return (
    <main className="library">
      {!empty && (
        <div className="find" role="search">
          <span className="find-mark">
            <Mark />
          </span>
          <label htmlFor="search" className="visually-hidden">
            Search
          </label>
          <SearchIcon />
          <input
            id="search"
            ref={searchBox}
            type="text"
            placeholder="Search films and shows"
            value={query}
            onChange={(e) => onQuery(e.target.value)}
            autoComplete="off"
            autoCapitalize="none"
            autoCorrect="off"
            enterKeyHint="search"
          />
        </div>
      )}

      {error && (
        <p className="say bad" role="alert">
          <WarnIcon />
          <span>{error}</span>
        </p>
      )}
      {home && home.inspection.available && home.inspection.pending > 0 && (
        <p className="say" role="status">
          Inspecting your files: {home.inspection.pending} to go. Until a file has been inspected, the app cannot say
          whether this browser can play it.
        </p>
      )}
      {home && !home.inspection.available && (
        <p className="say">
          This copy of Local Media has no file inspector beside it, so it cannot tell in advance which files this
          browser can play.
        </p>
      )}

      {empty ? (
        <Empty isOwner={isOwner} onScan={onScan} />
      ) : found && searching ? (
        <Found found={found} query={query} pictureOf={pictureOf} onOpen={onOpen} onShow={onShow} onClear={clear} />
      ) : (
        <>
          {place === 'home' && (
            <>
              <h1 className="visually-hidden">Home</h1>
              {home && <Lately home={home} pictureOf={pictureOf} onOpen={onOpen} />}
              {movies && movies.length > 0 && (
                <section aria-labelledby="h-films">
                  <h2 id="h-films">Films</h2>
                  <FilmWall films={movies.slice(0, HOME_FILMS)} onOpen={onOpen} />
                  {movies.length > HOME_FILMS && (
                    <p>
                      <button onClick={() => onGo('films')}>See all {movies.length} films</button>
                    </p>
                  )}
                </section>
              )}
              {shows && shows.length > 0 && (
                <section aria-labelledby="h-shows">
                  <h2 id="h-shows">Shows</h2>
                  <ShowWall shows={shows} onShow={onShow} />
                </section>
              )}
            </>
          )}
          {place === 'films' && movies && (
            <>
              <h1>Films</h1>
              {movies.length >= LETTERS_FROM && <Letters films={movies} />}
              {movies.length === 0 ? <p className="dim">No films found.</p> : <FilmWall films={movies} onOpen={onOpen} read />}
            </>
          )}
          {place === 'shows' && shows && (
            <>
              <h1>Shows</h1>
              {shows.length === 0 ? <p className="dim">No shows found.</p> : <ShowWall shows={shows} onShow={onShow} read />}
            </>
          )}
        </>
      )}

      <footer className="foot">
        {(place === 'home' || empty) && !searching && (
          <section aria-label="This device and the PC">
            <Tools isOwner={isOwner} onConnect={onConnect} onScan={onScan} onSignOut={onSignOut} />
          </section>
        )}
        <p>
          Local Media {state.version}. Files this device cannot play as they are get repackaged while you watch, with
          their sound converted if need be.
        </p>
        <p>
          Posters and descriptions come from TMDB: this product uses the TMDB API but is not endorsed or certified by
          TMDB.
        </p>
      </footer>
    </main>
  )
}

function Empty({ isOwner, onScan }: { isOwner: boolean; onScan: () => void }) {
  return (
    <div className="empty">
      <h1>No video files were found in your folder yet.</h1>
      {isOwner ? (
        <>
          <p className="dim">Copy a video into the folder and press "Look for new files".</p>
          <button className="primary" onClick={onScan}>
            <RefreshIcon />
            Look for new files
          </button>
        </>
      ) : (
        <p className="dim">Ask the person whose PC this is to copy some films into it.</p>
      )}
      <Room />
    </div>
  )
}

type PictureOf = (it: Item) => { id: string; has: boolean; title: string; year?: number }

// Lately is the top of the home page. The film that was watched last is the
// one big thing on it: one press and it goes on. The rest stand beside it.
function Lately({ home, pictureOf, onOpen }: { home: Home; pictureOf: PictureOf; onOpen: (id: string) => void }) {
  const [last, ...others] = home.continue
  return (
    <>
      {last && (
        <section aria-labelledby="h-continue">
          <h2 id="h-continue">Continue watching</h2>
          <div className={others.length ? 'lately' : 'lately alone'}>
            <Spotlight item={last} pictureOf={pictureOf} onOpen={onOpen} />
            {others.length > 0 && <Lines items={others} shelf="c" pictureOf={pictureOf} onOpen={onOpen} />}
          </div>
        </section>
      )}
      {home.nextUp.length > 0 && (
        <section aria-labelledby="h-next">
          <h2 id="h-next">Next up</h2>
          <Lines items={home.nextUp} shelf="n" pictureOf={pictureOf} onOpen={onOpen} across />
        </section>
      )}
    </>
  )
}

function Progress({ item }: { item: Item }) {
  if (!partWatched(item) || item.durationMs <= 0) return null
  return (
    <span className="progress" aria-hidden="true">
      <span style={{ width: Math.min(100, (item.positionMs / item.durationMs) * 100) + '%' }} />
    </span>
  )
}

// Name is a title as it stands in a list. The words stay in one piece ("The
// Tide Office · Season 1 · Episode 4"), and the style sheet puts the second
// half on a line of its own.
function Name({ item }: { item: Item }) {
  if (item.kind !== 'episode') return <span className="title">{item.title}</span>
  return (
    <span className="title">
      {item.showTitle}
      <span className="dot"> · </span>
      <span className="which">
        Season {item.season} · {episodeNumber(item)}
      </span>
    </span>
  )
}

function Needs({ item }: { item: Item }) {
  if (item.playable !== 'no') return null
  return (
    <span className="needs">
      <WarnIcon />
      {NEEDS}
    </span>
  )
}

function Spotlight({ item, pictureOf, onOpen }: { item: Item; pictureOf: PictureOf; onOpen: (id: string) => void }) {
  const left = item.durationMs - item.positionMs
  return (
    <button className="spotlight" data-key={'c:' + item.id} onClick={() => onOpen(item.id)}>
      <Art {...pictureOf(item)} />
      <span className="spotlight-words">
        <Name item={item} />
        {item.kind === 'episode' && episodeName(item) && <span className="meta">{episodeName(item)}</span>}
        {item.overview && <span className="spotlight-about">{item.overview}</span>}
        <span className="spotlight-where">
          <Progress item={item} />
          <span className="meta">
            Stopped at {formatTime(item.positionMs)}
            {item.durationMs > 0 && left > 0 && <span className="left"> · {inWords(left)} left</span>}
          </span>
          <Needs item={item} />
        </span>
        <span className="go">
          <PlayIcon />
          Carry on
        </span>
      </span>
    </button>
  )
}

// Lines are the small cards: a picture, a name, and where it was stopped.
function Lines({ items, shelf, pictureOf, onOpen, across }: { items: Item[]; shelf: string; pictureOf: PictureOf; onOpen: (id: string) => void; across?: boolean }) {
  return (
    <ul className={across ? 'lines across' : 'lines'}>
      {items.map((it) => (
        <li key={it.id}>
          <button className="line" data-key={shelf + ':' + it.id} onClick={() => onOpen(it.id)}>
            <Art {...pictureOf(it)} small />
            <span className="line-words">
              <Name item={it} />
              <span className="meta">
                {it.kind === 'episode' && episodeName(it) ? <span className="ep-name">{episodeName(it)}</span> : null}
                <Facts item={it} />
              </span>
              <Needs item={it} />
              <Progress item={it} />
            </span>
          </button>
        </li>
      ))}
    </ul>
  )
}

function Facts({ item }: { item: Item }) {
  const facts: string[] = []
  if (partWatched(item)) facts.push(`Stopped at ${formatTime(item.positionMs)}`)
  else {
    if (item.kind !== 'episode' && item.year) facts.push(String(item.year))
    facts.push(item.durationMs > 0 ? inWords(item.durationMs) : containerLabel(item.container))
  }
  return <span>{facts.join(' · ')}</span>
}

// Tile is a film or show on a wall: the picture is the thing, the words sit
// under it. A TV or a mouse resting on it brings up the description as a
// note over the foot of the picture; the Films and Shows pages of a phone
// have the room to print it beside the picture instead.
function Tile({
  k,
  picture,
  onOpen,
  overview,
  watched,
  bar,
  letter,
  children,
}: {
  k: string
  picture: { id: string; has: boolean; title: string; year?: number }
  onOpen: () => void
  overview?: string
  watched?: boolean
  bar?: React.ReactNode
  letter?: string
  children: React.ReactNode
}) {
  const about = useId()
  return (
    <li>
      <button className="tile" data-key={k} data-letter={letter} aria-describedby={overview ? about : undefined} onClick={onOpen}>
        <span className="tile-picture">
          <Art {...picture} />
          {overview && (
            <span className="tile-note" aria-hidden="true">
              <span>{overview}</span>
            </span>
          )}
          {watched && (
            <span className="seen">
              <TickIcon />
            </span>
          )}
          {bar}
        </span>
        <span className="tile-words">
          {children}
          {overview && (
            <span className="tile-about" id={about} aria-hidden="true">
              {overview}
            </span>
          )}
        </span>
      </button>
    </li>
  )
}

function FilmWall({ films, onOpen, read }: { films: Item[]; onOpen: (id: string) => void; read?: boolean }) {
  let before = ''
  return (
    <ul className={read ? 'wall read' : 'wall'}>
      {films.map((it) => {
        const l = firstLetter(it.title)
        const first = l !== before
        before = l
        return (
          <Tile
            key={it.id}
            k={'f:' + it.id}
            picture={{ id: it.id, has: it.poster, title: it.title, year: it.year }}
            onOpen={() => onOpen(it.id)}
            overview={it.overview}
            watched={it.played}
            bar={<Progress item={it} />}
            letter={first ? l : undefined}
          >
            <span className="title" title={it.title}>
              {it.title}
            </span>
            <span className="meta">
              {it.year ? <>{it.year} · </> : null}
              {it.durationMs > 0 ? inWords(it.durationMs) : containerLabel(it.container)}
              {it.played ? ' · Watched' : ''}
            </span>
            {partWatched(it) && <span className="meta at">Stopped at {formatTime(it.positionMs)}</span>}
            <Needs item={it} />
          </Tile>
        )
      })}
    </ul>
  )
}

function ShowWall({ shows, onShow, read }: { shows: Show[]; onShow: (id: string) => void; read?: boolean }) {
  return (
    <ul className={read ? 'wall read' : 'wall'}>
      {shows.map((sh) => (
        <Tile
          key={sh.id}
          k={'s:' + sh.id}
          picture={{ id: sh.id, has: sh.poster, title: sh.title, year: sh.year }}
          onOpen={() => onShow(sh.id)}
          overview={sh.overview}
          watched={sh.episodes > 0 && sh.watched >= sh.episodes}
        >
          <span className="title" title={sh.title}>
            {sh.title}
          </span>
          <span className="meta">
            {count(sh.episodes, 'episode', 'episodes')}
            {sh.watched > 0 ? ` · ${sh.watched} watched` : ''}
          </span>
        </Tile>
      ))}
    </ul>
  )
}

// Letters jump to a place in a long alphabet. They are one stop of the
// keyboard; the arrow keys go along them.
function Letters({ films }: { films: Item[] }) {
  const all = useMemo(() => Array.from(new Set(films.map((f) => firstLetter(f.title)))), [films])
  const jump = (l: string) => {
    const el = document.querySelector<HTMLElement>(`.wall [data-letter="${l}"]`)
    if (!el) return
    el.focus({ preventScroll: true })
    el.scrollIntoView({ block: 'start' })
  }
  return (
    <div className="letters" role="group" aria-label="Jump to a letter">
      {all.map((l, i) => (
        <button key={l} tabIndex={i ? -1 : undefined} onClick={() => jump(l)}>
          {l}
        </button>
      ))}
    </div>
  )
}

function Found({
  found,
  query,
  pictureOf,
  onOpen,
  onShow,
  onClear,
}: {
  found: { items: Item[]; shows: Show[] }
  query: string
  pictureOf: PictureOf
  onOpen: (id: string) => void
  onShow: (id: string) => void
  onClear: () => void
}) {
  const films = found.items.filter((i) => i.kind !== 'episode')
  const episodes = found.items.filter((i) => i.kind === 'episode')
  const n = found.items.length + found.shows.length
  if (n === 0)
    return (
      <section className="nothing" aria-label="Search results">
        <h1>Nothing found for "{query.trim()}"</h1>
        <p className="dim">Check the spelling, or try just the first letters of one word in the title.</p>
        <button onClick={onClear}>Clear search</button>
      </section>
    )
  return (
    <section aria-label="Search results">
      <h1>
        Search results <span className="many">{n}</span>
      </h1>
      {films.length > 0 && (
        <>
          <h2>Films</h2>
          <FilmWall films={films} onOpen={onOpen} read />
        </>
      )}
      {found.shows.length > 0 && (
        <>
          <h2>Shows</h2>
          <ShowWall shows={found.shows} onShow={onShow} read />
        </>
      )}
      {episodes.length > 0 && (
        <>
          <h2>Episodes</h2>
          <Lines items={episodes} shelf="e" pictureOf={pictureOf} onOpen={onOpen} across />
        </>
      )}
    </section>
  )
}

