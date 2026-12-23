import { useEffect, useRef, useState } from 'react'
import { api, type ApiError, type Item, type Season, type Show } from './api'
import { containerLabel, episodeNumber, episodesInWords, formatTime, lengthInWords, NEEDS, PlaySign, Poster, Say, Sign, Tally, Track, untitled } from './parts'

// nextOf finds the episode to go on with: one that was stopped part-way,
// or else the first unwatched one after the last that was watched.
function nextOf(all: Item[]): Item | undefined {
  const begun = all.find((e) => !e.played && e.positionMs > 0)
  if (begun) return begun
  let last = -1
  all.forEach((e, i) => e.played && (last = i))
  return all.slice(last + 1).find((e) => !e.played) || all.find((e) => !e.played)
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
  const heading = useRef<HTMLHeadingElement | null>(null)
  useEffect(() => {
    api
      .show(id)
      .then(setData)
      .catch((e: ApiError) => (e.status === 401 ? onSignedOut() : setError(e.message)))
  }, [id, onSignedOut])
  useEffect(() => {
    if (!data) return
    document.title = `${data.show.title} · Local Media`
    if (document.activeElement === document.body) heading.current?.focus({ preventScroll: true })
  }, [data])

  const all = data ? data.seasons.reduce<Item[]>((list, s) => list.concat(s.episodes), []) : []
  const next = nextOf(all)
  const seen = all.filter((e) => e.played).length
  const sh = data?.show
  return (
    <main className="desk show">
      <div className="subject">
        <button className="back" onClick={onBack}>← Back</button>
        {sh && (
          <div className="subject-in">
            <Poster id={sh.id} has={sh.poster} title={sh.title} year={sh.year} />
            <div className="subject-words">
              <h1 ref={heading} tabIndex={-1}>
                {sh.title}
              </h1>
              <p className="facts">
                {sh.year ? `${sh.year} · ` : ''}
                {data.seasons.length > 1 ? `${data.seasons.length} seasons · ` : ''}
                {episodesInWords(all.length)}
                {seen > 0 ? ` · ${seen} watched` : ''}
              </p>
              <Tally of={all.map((e) => e.played)} />
              {next && (
                <button className="primary" onClick={() => onPlay(next.id)}>
                  <PlaySign />
                  <span>
                    <span className="verb">{next.positionMs > 0 ? 'Continue' : 'Play'} </span>
                    {data.seasons.length > 1 ? `Season ${next.season} · ` : ''}
                    {episodeNumber(next)}
                  </span>
                </button>
              )}
            </div>
            {sh.overview && <p className="about">{sh.overview}</p>}
          </div>
        )}
      </div>
      <div className="library">
        {error && <Say kind="bad" role="alert">{error}</Say>}
        {data?.seasons.map((se) => {
          const watched = se.episodes.filter((e) => e.played).length
          const plain = se.episodes.every(untitled)
          return (
            <section key={se.number} aria-labelledby={'season-' + se.number}>
              <div className="toolbar">
                <h2 id={'season-' + se.number}>{se.title}</h2>
                <span className="facts">
                  {watched === se.episodes.length ? 'All watched' : `${watched} of ${se.episodes.length} watched`}
                </span>
              </div>
              <ul className={plain ? 'episodes plain' : 'episodes'}>
                {se.episodes.map((it) => (
                  <li key={it.id}>
                    <Episode it={it} next={it === next} plain={plain} onPlay={onPlay} />
                  </li>
                ))}
              </ul>
            </section>
          )
        })}
      </div>
    </main>
  )
}

function Episode({ it, next, plain, onPlay }: { it: Item; next: boolean; plain: boolean; onPlay: (id: string) => void }) {
  const number = it.episodeEnd ? `${it.episode}–${it.episodeEnd}` : it.episode
  return (
    <button className={'episode' + (next ? ' next' : '') + (it.played ? ' played' : '')} onClick={() => onPlay(it.id)}>
      {!plain && <span className="ep-no">{number}</span>}{' '}
      <span className="title">{untitled(it) ? episodeNumber(it) : it.title}</span>{' '}
      <span className="ep-state">
        {it.playable === 'no' ? (
          <span className="needs">
            <Sign of="warn" /> {NEEDS}
          </span>
        ) : it.played ? (
          <span className="seen">
            <Sign of="check" /> Watched
          </span>
        ) : it.positionMs > 0 ? (
          <span className="strong">Stopped at {formatTime(it.positionMs)}</span>
        ) : next ? (
          <span className="tag">Next up</span>
        ) : null}
        <Track it={it} />
      </span>{' '}
      <span className="ep-len">{lengthInWords(it.durationMs)}</span> <span className="line-type">{containerLabel(it.container)}</span>
    </button>
  )
}
