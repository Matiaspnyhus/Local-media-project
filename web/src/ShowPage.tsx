import { useEffect, useRef, useState } from 'react'
import { api, type ApiError, type Item, type Season, type Show } from './api'
import { Art } from './art'
import { count, episodeName, episodeNumber, formatTime, inWords, containerLabel, NEEDS, partWatched } from './format'
import { PlayIcon, TickIcon, WarnIcon } from './icons'
import { useReturn } from './places'

// upNext is the episode to go on with: one that was stopped halfway,
// otherwise the first unwatched one after the last that was watched.
function upNext(all: Item[]): Item | undefined {
  const half = all.filter(partWatched)
  if (half.length) return half[half.length - 1]
  let last = -1
  all.forEach((e, i) => e.played && (last = i))
  return all.slice(last + 1).find((e) => !e.played) || all.find((e) => !e.played) || all[0]
}

export function ShowPage({
  id,
  visit,
  onBack,
  onPlay,
  onSignedOut,
}: {
  id: string
  visit: string
  onBack: () => void
  onPlay: (id: string) => void
  onSignedOut: () => void
}) {
  const [data, setData] = useState<{ show: Show; seasons: Season[] } | null>(null)
  const [error, setError] = useState('')
  const heading = useRef<HTMLHeadingElement | null>(null)
  useEffect(() => {
    api
      .show(id)
      .then(setData)
      .catch((e: ApiError) => (e.status === 401 ? onSignedOut() : setError(e.message)))
  }, [id, onSignedOut])
  useReturn(visit, !!data, heading)

  const all = data ? data.seasons.flatMap((s) => s.episodes) : []
  const next = upNext(all)
  const several = (data?.seasons.length || 0) > 1
  const verb = !next ? '' : partWatched(next) ? 'Carry on with' : next.played ? 'Watch again from' : all.some((e) => e.played) ? 'Go on with' : 'Start with'
  const toSeason = (n: number) => {
    const h = document.getElementById('season-' + n)
    h?.scrollIntoView({ block: 'start' })
    h?.focus({ preventScroll: true })
  }

  return (
    <main className="showpage">
      <button className="back" onClick={onBack}>
        ← Back
      </button>
      {error && (
        <p className="say bad" role="alert">
          <WarnIcon />
          <span>{error}</span>
        </p>
      )}
      {data && (
        <>
          <header className="show-head">
            <Art id={data.show.id} has={data.show.poster} title={data.show.title} year={data.show.year} />
            <div className="show-words">
              <h1 tabIndex={-1} ref={heading}>
                {data.show.title}
              </h1>
              <p className="dim">
                {data.show.year ? `${data.show.year} · ` : ''}
                {several ? `${count(data.seasons.length, 'season', 'seasons')} · ` : ''}
                {count(all.length, 'episode', 'episodes')}
                {data.show.watched > 0 ? ` · ${data.show.watched} watched` : ''}
              </p>
              {next && (
                <button className="primary big" data-key={'go:' + next.id} onClick={() => onPlay(next.id)}>
                  <PlayIcon />
                  <span>
                    {verb} {several ? `Season ${next.season}, ` : ''}
                    {episodeNumber(next)}
                  </span>
                </button>
              )}
              {data.show.overview && <p className="show-about">{data.show.overview}</p>}
            </div>
          </header>
          {data.seasons.length > 2 && (
            <div className="jump" role="group" aria-label="Go to a season">
              {data.seasons.map((s) => (
                <button key={s.number} onClick={() => toSeason(s.number)}>
                  {s.title}
                </button>
              ))}
            </div>
          )}
          {data.seasons.map((se) => {
            const seen = se.episodes.filter((e) => e.played).length
            return (
              <section key={se.number} aria-labelledby={'season-' + se.number}>
                <h2 id={'season-' + se.number} tabIndex={-1}>
                  {se.title}
                  {seen > 0 && (
                    <span className="many">
                      {' '}
                      {seen} of {se.episodes.length} watched
                    </span>
                  )}
                </h2>
                <ol className="episodes">
                  {se.episodes.map((e) => (
                    <li key={e.id}>
                      <Episode item={e} next={e === next && !e.played} onPlay={onPlay} />
                    </li>
                  ))}
                </ol>
              </section>
            )
          })}
        </>
      )}
    </main>
  )
}

function Episode({ item: e, next, onPlay }: { item: Item; next: boolean; onPlay: (id: string) => void }) {
  const name = episodeName(e)
  return (
    <button className={'episode' + (next ? ' next' : '') + (e.played ? ' played' : '')} data-key={'e:' + e.id} onClick={() => onPlay(e.id)}>
      {name && (
        <span className="episode-no">
          {e.episodeEnd ? `${e.episode}–${e.episodeEnd}` : e.episode}
          <span className="visually-hidden">. </span>
        </span>
      )}
      <span className="episode-words">
        <span className="title">{name || episodeNumber(e)}</span>
        {e.playable === 'no' && (
          <span className="needs">
            <WarnIcon />
            {NEEDS}
          </span>
        )}
        {partWatched(e) && e.durationMs > 0 && (
          <span className="progress" aria-hidden="true">
            <span style={{ width: Math.min(100, (e.positionMs / e.durationMs) * 100) + '%' }} />
          </span>
        )}
      </span>
      <span className="episode-state">
        {e.played ? (
          <span className="tick">
            <TickIcon />
            Watched
          </span>
        ) : partWatched(e) ? (
          <span className="up">Stopped at {formatTime(e.positionMs)}</span>
        ) : next ? (
          <span className="up">Next</span>
        ) : null}
        <span className="length">{e.durationMs > 0 ? inWords(e.durationMs) : containerLabel(e.container)}</span>
      </span>
    </button>
  )
}
