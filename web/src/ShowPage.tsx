import { useEffect, useRef, useState } from 'react'
import { api, type ApiError, type Item, type Season, type Show } from './api'
import { Cover } from './covers'
import { leavePlace, meet, useArrive } from './memory'
import { NEEDS, count, episodeNumber, facts, formatLength, formatTime, hasOwnTitle } from './words'

// nextEpisode is where to carry on: an episode that was stopped halfway,
// or else the first unwatched one after the last that was watched. A show
// nobody has started has none.
function nextEpisode(seasons: Season[]): string {
  const all = seasons.flatMap((s) => s.episodes)
  const halfway = all.find((e) => !e.played && e.positionMs > 0)
  if (halfway) return halfway.id
  let last = -1
  all.forEach((e, i) => {
    if (e.played) last = i
  })
  return (last >= 0 && all.slice(last + 1).find((e) => !e.played)?.id) || ''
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
  const next = data ? nextEpisode(data.seasons) : ''
  const sh = data?.show

  return (
    <main className="show">
      <button className="back" onClick={onBack}>← Back</button>
      {error && <p className="say bad" role="alert">{error}</p>}
      {!data && !error && <p className="loading" role="status">Loading…</p>}
      {data && sh && (
        <div className="show-page">
          <header className="show-head">
            <div className="show-cover">
              <Cover id={sh.id} title={sh.title} year={sh.year} has={sh.poster} eager />
            </div>
            <div className="show-words">
              <h1 ref={heading} tabIndex={-1}>
                {sh.title}
              </h1>
              <p className="dim">
                {facts(sh.year, data.seasons.length > 1 && `${data.seasons.length} seasons`, count(sh.episodes, 'episode', 'episodes'), sh.watched > 0 && `${sh.watched} watched`)}
              </p>
            </div>
            {sh.overview && <p className="about">{sh.overview}</p>}
          </header>
          <div className="seasons">
            {data.seasons.map((se) => (
              <section key={se.number} aria-labelledby={`season-${se.number}`}>
                <h2 id={`season-${se.number}`}>
                  {se.title}
                  <SeasonSoFar episodes={se.episodes} />
                </h2>
                <ol className="episodes">
                  {se.episodes.map((it) => (
                    <li key={it.id}>
                      <Episode
                        it={it}
                        next={it.id === next}
                        onPlay={() => {
                          leavePlace(`episode:${it.id}`)
                          onPlay(it.id)
                        }}
                      />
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

function SeasonSoFar({ episodes }: { episodes: Item[] }) {
  const seen = episodes.filter((e) => e.played).length
  if (!seen) return null
  return <span className="so-far">{seen === episodes.length ? 'all watched' : `${seen} of ${episodes.length} watched`}</span>
}

function Episode({ it, next, onPlay }: { it: Item; next: boolean; onPlay: () => void }) {
  const own = hasOwnTitle(it)
  const started = it.positionMs > 0 && !it.played
  return (
    <button className={'episode' + (it.played ? ' seen' : '') + (next ? ' next' : '')} data-key={`episode:${it.id}`} onClick={onPlay}>
      <span className="episode-number" aria-hidden={!own || undefined}>
        {it.episode}
        {it.episodeEnd ? `–${it.episodeEnd}` : ''}
        {own && <span className="visually-hidden">. </span>}
      </span>
      <span className="episode-words">
        <span className="title">{own ? it.title : episodeNumber(it)}</span>
        {it.playable === 'no' && <span className="needs">{NEEDS}</span>}
        {started && it.durationMs > 0 && (
          <span className="progress" aria-hidden="true">
            <span style={{ width: Math.min(100, (it.positionMs / it.durationMs) * 100) + '%' }} />
          </span>
        )}
      </span>
      <span className="episode-state">
        {it.played ? '✓ Watched' : started ? `Stopped at ${formatTime(it.positionMs)}` : next ? 'Watch this next' : ''}
      </span>
      <span className="episode-length">{it.durationMs > 0 ? formatLength(it.durationMs) : ''}</span>
    </button>
  )
}
