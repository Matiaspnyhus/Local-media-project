import { useEffect, useRef, useState } from 'react'
import { api, type ApiError, type Item, type Season, type Show } from './api'
import { Cover, tight } from './covers'
import { leavePlace, meet, useArrive } from './memory'
import { NEEDS, count, episodeNumber, facts, formatLength, formatTime, hasOwnTitle, seams, timeLeft } from './words'

// (Who opened an episode and left it at once has not started it.)
const started = (it: Item) => !it.played && it.positionMs >= 1000

// nextEpisode is the one to go on with. How far somebody has come is told by
// the episode furthest into the show that they have seen anything of: if it
// was stopped halfway it is that one, and if not the one after it. From the
// end of the show it goes back to whatever was passed over, and a show that
// nobody has begun, or that is watched from end to end, starts with its
// first episode. Specials are no step on the way, and are not counted.
function nextEpisode(seasons: Season[]): Item | undefined {
  const numbered = seasons.filter((s) => s.number > 0)
  const all = (numbered.length ? numbered : seasons).flatMap((s) => s.episodes)
  let last = -1
  all.forEach((e, i) => {
    if (e.played || started(e)) last = i
  })
  if (last >= 0 && started(all[last])) return all[last]
  return all[last + 1] || all.find((e) => !e.played) || all[0]
}

export function ShowPage({
  id,
  onBack,
  onPlay,
  onSignedOut,
}: {
  id: string
  onBack: () => void
  onPlay: (id: string) => void
  onSignedOut: () => void
}) {
  const [data, setData] = useState<{ show: Show; seasons: Season[] } | null>(null)
  const [error, setError] = useState('')
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    api
      .show(id)
      .then((d) => {
        d.seasons.forEach((s) => meet(s.episodes))
        setData(d)
      })
      .catch((e: ApiError) => (e.status === 401 ? onSignedOut() : setError(e.message)))
  }, [id, onSignedOut])
  useArrive(!!data, heading, data?.show.title || '')
  const next = data ? nextEpisode(data.seasons) : undefined
  // Someone has begun this show and is not through with it, so that its
  // list says where they are.
  const underway = !!data && !!next && !next.played && data.seasons.some((s) => s.episodes.some((e) => e.played || started(e)))
  const sh = data?.show
  const cover = sh && <Cover id={sh.id} title={sh.title} year={sh.year} has={sh.poster} show />
  const play = (it: Item, from: string) => {
    leavePlace(from)
    onPlay(it.id)
  }

  return (
    <main className="show">
      <button className="back" onClick={onBack}>← Back</button>
      {error && <p className="say bad" role="alert">{error}</p>}
      {!data && !error && <p className="loading" role="status">Loading…</p>}
      {data && sh && (
        <div className="show-page">
          <header className="show-head">
            <div className="show-cover">
              {/* The cover's own colours, very faint, on the wall around it. */}
              <span className="wash">{cover}</span>
              {cover}
            </div>
            <div className="show-words">
              <h1 ref={heading} tabIndex={-1} className={sh.title.length > 40 ? 'long' : undefined} style={tight(sh.title)}>
                {seams(sh.title)}
              </h1>
              <p className="dim facts">
                {facts(sh.year, data.seasons.length > 1 && `${data.seasons.length} seasons`, count(sh.episodes, 'episode', 'episodes'), sh.watched > 0 && `${sh.watched} watched`)}
              </p>
              {next && <PlayNext it={next} season={data.seasons.find((s) => s.episodes.includes(next))!.title} onPlay={() => play(next, 'play-next')} />}
              {sh.overview && <p className="about">{sh.overview}</p>}
            </div>
          </header>
          <div className="seasons">
            {data.seasons.map((se) => (
              <section key={se.number} aria-labelledby={`season-${se.number}`}>
                <h2 id={`season-${se.number}`}>
                  {se.title}
                  <SeasonSoFar episodes={se.episodes} />
                </h2>
                <ol className="episodes" role="list">
                  {se.episodes.map((it) => (
                    <li key={it.id}>
                      <Episode it={it} next={underway && it === next} onPlay={() => play(it, `episode:${it.id}`)} />
                    </li>
                  ))}
                </ol>
              </section>
            ))}
          </div>
        </div>
      )}
    </main>
  )
}

// PlayNext is the page's main button: one press goes on with the show. Its
// data-key names the button and not the episode, so that whoever comes back
// from the player finds the keyboard on it, by then with the episode after.
function PlayNext({ it, season, onPlay }: { it: Item; season: string; onPlay: () => void }) {
  const own = hasOwnTitle(it)
  const time = started(it) ? facts(`Stopped at ${formatTime(it.positionMs)}`, timeLeft(it)) : it.durationMs > 0 && formatLength(it.durationMs)
  return (
    <div className="next-up">
      <button className="primary play-next" data-key="play-next" onClick={onPlay}>
        <span className="play-mark" aria-hidden="true" />
        {/* Too long for one line, it breaks before the season, and only if
            that is not enough before the episode. */}
        <span className="pieces">
          <span>{started(it) ? 'Carry on with' : 'Play'}</span>{' '}
          <span>
            <span>{season} ·</span> <span>{episodeNumber(it)}</span>
          </span>
        </span>
      </button>
      {(own || time) && (
        <p>
          {own && <span className="next-title">{seams(it.title)}</span>}
          {time && <span className="dim facts">{time}</span>}
        </p>
      )}
      <Progress it={it} />
      {it.playable === 'no' && <span className="needs">{NEEDS}</span>}
    </div>
  )
}

function Progress({ it }: { it: Item }) {
  if (!started(it) || !(it.durationMs > 0)) return null
  return (
    <span className="progress" aria-hidden="true">
      <span style={{ width: Math.min(100, (it.positionMs / it.durationMs) * 100) + '%' }} />
    </span>
  )
}

function SeasonSoFar({ episodes }: { episodes: Item[] }) {
  const seen = episodes.filter((e) => e.played).length
  if (!seen) return null
  return (
    <span className="so-far">
      <span className="visually-hidden">, </span>
      {seen === episodes.length ? 'all watched' : `${seen} of ${episodes.length} watched`}
    </span>
  )
}

function Episode({ it, next, onPlay }: { it: Item; next: boolean; onPlay: () => void }) {
  const own = hasOwnTitle(it)
  return (
    <button className={'episode' + (it.played ? ' seen' : '') + (next ? ' next' : '')} data-key={`episode:${it.id}`} onClick={onPlay}>
      <span className="episode-number" aria-hidden={!own || undefined}>
        {it.episode}
        {it.episodeEnd ? `–${it.episodeEnd}` : ''}
        {own && <span className="visually-hidden">. </span>}
      </span>
      <span className="episode-words">
        <span className="title" style={tight(it.title)}>{own ? seams(it.title) : episodeNumber(it)}</span>
        {it.playable === 'no' && <span className="needs">{NEEDS}</span>}
        <Progress it={it} />
      </span>
      <span className="episode-state">
        {it.played ? '✓ Watched' : started(it) ? `Stopped at ${formatTime(it.positionMs)}` : next ? 'Watch this next' : ''}
      </span>
      <span className="episode-length">{it.durationMs > 0 ? formatLength(it.durationMs) : ''}</span>
    </button>
  )
}
