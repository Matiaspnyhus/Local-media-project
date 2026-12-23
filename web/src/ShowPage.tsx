import { useEffect, useState } from 'react'
import { api, type ApiError, type Item, type Season, type Show } from './api'
import { episodeNumber, episodeTitle, formatLength, formatTime } from './format'
import { Art, Light, Message, Progress, Sign, useScreen } from './Look'

// nextOf is the episode to go on with: one that was stopped part of the
// way, or else the first unwatched one after the last that was watched.
// Specials are never next.
function nextOf(seasons: Season[]): Item | undefined {
  const all = seasons.filter((s) => s.number > 0).flatMap((s) => s.episodes)
  const lastWatched = all.reduce((at, e, i) => (e.played ? i : at), -1)
  return all.find((e) => !e.played && e.positionMs > 0) || all.slice(lastWatched + 1).find((e) => !e.played) || all.find((e) => !e.played)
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
  const heading = useScreen(data?.show.title || '')
  useEffect(() => {
    api
      .show(id)
      .then(setData)
      .catch((e: ApiError) => (e.status === 401 ? onSignedOut() : setError(e.message)))
  }, [id, onSignedOut])
  const show = data?.show
  const next = data ? nextOf(data.seasons) : undefined
  const picture = show && { id: show.id, title: show.title, year: show.year, has: show.poster }
  return (
    <main className="show">
      {picture && <Light of={picture} />}
      <div className="back">
        <button className="quiet" onClick={onBack}>← Back</button>
      </div>
      {error && <Message kind="error" role="alert">{error}</Message>}
      <header className="show-head">
        {picture && <Art of={picture} size="large" />}
        <div>
          <h1 ref={heading} tabIndex={-1}>{show?.title}</h1>
          {data && show && (
            <>
              <p className="facts">
                {show.year ? <span>{show.year}</span> : null}
                <span>
                  {data.seasons.length} {data.seasons.length === 1 ? 'season' : 'seasons'}
                </span>
                <span>
                  {show.episodes} {show.episodes === 1 ? 'episode' : 'episodes'}
                </span>
                {show.watched > 0 && <span>{show.watched} watched</span>}
              </p>
              {show.overview && <p className="plot">{show.overview}</p>}
              {next && (
                <button className="primary" onClick={() => onPlay(next.id)}>
                  <Sign name="play" /> {next.positionMs > 0 ? 'Continue' : 'Play'} Season {next.season} · {episodeNumber(next)}
                </button>
              )}
            </>
          )}
        </div>
      </header>
      {data?.seasons.map((se) => {
        const watched = se.episodes.filter((e) => e.played).length
        return (
          <section className="credit season" key={se.number} aria-labelledby={'season-' + se.number}>
            <div className="season-head">
              <h2 id={'season-' + se.number}>{se.title}</h2>
              <p className="dim">
                {watched === se.episodes.length ? 'All watched' : watched > 0 ? `${watched} of ${se.episodes.length} watched` : `${se.episodes.length} ${se.episodes.length === 1 ? 'episode' : 'episodes'}`}
              </p>
            </div>
            <ul className="episodes">
              {se.episodes.map((it) => (
                <li key={it.id}>
                  <Episode it={it} next={it === next} onPlay={onPlay} />
                </li>
              ))}
            </ul>
          </section>
        )
      })}
    </main>
  )
}

function Episode({ it, next, onPlay }: { it: Item; next: boolean; onPlay: (id: string) => void }) {
  const title = episodeTitle(it)
  return (
    <button className={'episode' + (next ? ' next' : '') + (it.played ? ' seen' : '')} onClick={() => onPlay(it.id)}>
      <span className="episode-number">{next ? <Sign name="play" /> : it.played ? <Sign name="tick" /> : null}</span>
      <span className="episode-name">
        {title ? (
          <>
            {it.episodeEnd ? `${it.episode}–${it.episodeEnd}` : it.episode}. {title}
          </>
        ) : (
          episodeNumber(it)
        )}
      </span>
      <span className="facts">
        {it.playable === 'no' && (
          <span className="needs">
            <Sign name="attention" /> Does not play on this device
          </span>
        )}
        {it.played ? <span>Watched</span> : it.positionMs > 0 ? <span className="stopped">Stopped at {formatTime(it.positionMs)}</span> : next ? <span className="stopped">Next</span> : null}
        {it.durationMs > 0 && <span className="episode-length">{formatLength(it.durationMs)}</span>}
      </span>
      <Progress it={it} />
    </button>
  )
}
