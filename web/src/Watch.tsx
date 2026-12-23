import { useCallback, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type SyntheticEvent } from 'react'
import { api, type ApiError, type Item, type PlayInfo } from './api'
import { builtInChunks } from './caps'
import { Choice } from './Choice'
import { Cover, tight } from './covers'
import { kept, meet, useArrive } from './memory'
import { OpenElsewhere } from './OpenElsewhere'
import { containerLabel, count, facts, formatLength, fullName, seams, whole } from './words'

const mediaErrors: Record<number, string> = {
  1: 'MEDIA_ERR_ABORTED',
  2: 'MEDIA_ERR_NETWORK',
  3: 'MEDIA_ERR_DECODE',
  4: 'MEDIA_ERR_SRC_NOT_SUPPORTED',
}

const NO_PICTURE =
  'This browser can play this file\'s sound but not its picture. A video player such as VLC should be able to show it: press "Open in another player" below.'

// playedSeconds is how much of the film has really been played since it was
// handed to the player.
function playedSeconds(v: HTMLVideoElement): number {
  let total = 0
  for (let i = 0; i < v.played.length; i++) total += v.played.end(i) - v.played.start(i)
  return total
}

// useItem is what the library knows about a film: its year, its story and
// its cover. A page opened straight at a film's address has not seen the
// library, and asks for it.
function useItem(id: string): Item | null {
  const [item, setItem] = useState<Item | null>(kept.items.get(id) || null)
  useEffect(() => {
    if (item) return
    api
      .movies()
      .then((r) => {
        meet(r.items)
        setItem(kept.items.get(id) || null)
      })
      .catch(() => undefined)
  }, [id, item])
  return item
}

export function Watch({ id, onBack, onSignedOut }: { id: string; onBack: () => void; onSignedOut: () => void }) {
  const [info, setInfo] = useState<PlayInfo | null>(null)
  const [error, setError] = useState('')
  const [problem, setProblem] = useState('')
  const [tryAnyway, setTryAnyway] = useState(false)
  const [subKey, setSubKey] = useState('') // which subtitles are on; '' for none
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const lastSent = useRef(0)
  const placeKnown = useRef(0) // the place in the film that the PC has, in ms, as far as this page knows
  const reported = useRef<Record<string, boolean>>({})
  const carryOn = useRef<number | null>(null) // where to pick up after switching sound, in seconds
  const first = useRef(true)
  const chunkPlayer = useRef(false)
  const pictureJudged = useRef(false) // a film that arrives as chunks has been checked for a picture
  const asked = useRef(0) // how many times the film has been asked for

  // Each request for the film is numbered and only the newest one's answer
  // is used. When the sound is changed twice in a row the answers can come
  // back in either order, and the first would otherwise use up the place to
  // carry on from. The PC opens the film for every answer, so one that is
  // not used is closed again.
  const load = useCallback(
    (audio?: number) => {
      const n = ++asked.current
      api
        .play(id, audio)
        .then((p) => {
          if (n !== asked.current) {
            if (p.hls) api.hlsStop(p.hls)
            return
          }
          placeKnown.current = p.positionMs
          if (carryOn.current !== null) p.positionMs = Math.floor(carryOn.current * 1000)
          carryOn.current = null
          if (first.current) setSubKey(p.subtitles.find((s) => s.selected)?.key || '')
          first.current = false
          setInfo(p)
        })
        .catch((e: ApiError) => {
          if (n !== asked.current) return
          if (e.status === 401) onSignedOut()
          else setError(e.message)
        })
    },
    [id, onSignedOut],
  )
  useEffect(() => {
    first.current = true
    load()
    // An answer that arrives after the player has been left is not used.
    return () => {
      asked.current++
    }
  }, [load])

  const report = useCallback(
    (kind: string, detail: string) => {
      if (reported.current[kind]) return
      reported.current[kind] = true
      api.clientEvent(kind, id, detail)
    },
    [id],
  )

  const save = useCallback(
    (force: boolean) => {
      const v = videoRef.current
      if (!v || !isFinite(v.duration) || v.duration <= 0) return
      // A film that has not moved on here says nothing new: it may have been
      // watched on from this place on another device in the meantime.
      const at = Math.floor(v.currentTime * 1000)
      if (Math.abs(at - placeKnown.current) < 500) return
      const now = Date.now()
      if (!force && now - lastSent.current < 10000) return
      lastSent.current = now
      api.progress(id, at, Math.floor(v.duration * 1000)).then(
        () => (placeKnown.current = at),
        () => undefined,
      )
    },
    [id],
  )

  // The place is kept once more when the film is left. That has to be a layout
  // effect: by the time the others are cleared up, the player is gone from the
  // page, and nobody can say any more where it was.
  useLayoutEffect(() => {
    const onHide = () => save(true)
    window.addEventListener('pagehide', onHide)
    document.addEventListener('visibilitychange', onHide)
    return () => {
      onHide()
      window.removeEventListener('pagehide', onHide)
      document.removeEventListener('visibilitychange', onHide)
    }
  }, [save])

  const showPlayer = !!info && (info.plan.playable !== 'no' || tryAnyway)

  // Subtitles: the chosen track is switched on and every other off. A
  // track that is off is not even downloaded. None is switched on before
  // the film is playing, because a browser will not start a film while
  // subtitles that were already on when it began loading are still on
  // their way, and subtitles stored inside a film take as long to arrive
  // as the PC takes to read the film through. So each time the film is
  // handed to the player they are all switched off, and the chosen one is
  // switched on once the film plays.
  const started = useRef(false) // the film has played since it was last handed to the player
  const subWanted = useRef('') // the same as subKey, for code that runs between two drawings of the page
  const applySubs = useCallback(() => {
    const tracks = videoRef.current ? videoRef.current.querySelectorAll('track') : []
    for (let i = 0; i < tracks.length; i++) {
      const want = started.current && tracks[i].getAttribute('data-key') === subWanted.current ? 'showing' : 'disabled'
      if (tracks[i].track.mode !== want) tracks[i].track.mode = want
    }
  }, [])
  const subsOff = useCallback(() => {
    started.current = false
    applySubs()
  }, [applySubs])
  // Only the first time the film plays after being handed over: later (the
  // film plays again after every jump) whatever is showing is left alone,
  // which may be subtitles the viewer switched on in the browser's own menu.
  const onPlaying = () => {
    if (started.current) return
    started.current = true
    applySubs()
  }

  // Hand the address to the player. The original file, and a list of
  // chunks where the browser plays those by itself (Safari, every iPhone),
  // go straight in. Elsewhere the chunks are played by hls.js, which is
  // only downloaded when it is needed.
  useEffect(() => {
    const v = videoRef.current
    if (!info || !showPlayer || !v) return
    const token = info.hls
    const stop = () => token && api.hlsStop(token)
    // Leaving the page for good stops the conversion at once. But a browser
    // may only put the page aside, to bring it back exactly as it was when
    // the viewer returns to it (Back after a visit to another page; Safari
    // on an iPhone does this readily). The film must then still be open on
    // the PC, or the player that comes back holds addresses that no longer
    // work. If the page never comes back, the PC stops converting by itself
    // after a little over a minute without requests.
    const onHide = (e: PageTransitionEvent) => {
      if (!e.persisted) stop()
    }
    window.addEventListener('pagehide', onHide)
    chunkPlayer.current = false
    pictureJudged.current = false
    subsOff()
    if (!token || builtInChunks()) {
      v.src = info.url
      return () => {
        window.removeEventListener('pagehide', onHide)
        stop()
        v.removeAttribute('src')
        v.load()
      }
    }
    chunkPlayer.current = true
    let gone = false
    let player: { destroy: () => void } | null = null
    import('hls.js/light')
      .then(({ default: Hls }) => {
        if (gone) return
        const hls = new Hls({
          // Resume, unless that would land in the last few seconds.
          startPosition: info.positionMs > 0 && info.positionMs < info.durationMs - 5000 ? info.positionMs / 1000 : -1,
          maxBufferLength: 30,
          maxMaxBufferLength: 60,
        })
        player = hls
        let recovered = false
        hls.on(Hls.Events.ERROR, (_e, data) => {
          if (!data.fatal) return
          if (data.type === Hls.ErrorTypes.MEDIA_ERROR && !recovered) {
            recovered = true
            subsOff() // recovering hands the film to the player afresh
            hls.recoverMediaError()
            return
          }
          setProblem('This film stopped while it was being repackaged for this browser. Go back and try again; if it keeps happening, export a support bundle (under Settings).')
          report('convert-error', `${info.container} ${info.plan.method} ${data.type} ${data.details}`)
        })
        hls.loadSource(info.url)
        hls.attachMedia(v)
      })
      .catch(() => setProblem('The part of the app that plays repackaged video could not be loaded. Reload the page and try again.'))
    return () => {
      gone = true
      window.removeEventListener('pagehide', onHide)
      if (player) player.destroy()
      stop()
    }
  }, [info, showPlayer, report, subsOff])

  // A choice of subtitles takes effect at once if the film is playing. If
  // it is not yet, the choice is kept and takes effect when it is.
  useEffect(() => {
    subWanted.current = subKey
    applySubs()
  }, [info, showPlayer, subKey, applySubs])

  const remember = (audioIndex: number, sub: string) => {
    if (!info) return
    const a = info.audio[audioIndex]
    const s = info.subtitles.find((x) => x.key === sub)
    api.choice(id, { audioLang: a?.language || '', subLang: s?.language || '', subsOn: !!s, audioIndex: a ? audioIndex : -1, subKey: s ? s.key : '' })
  }
  const pickAudio = (index: number) => {
    const v = videoRef.current
    // Carry on from where the film is. While it is still starting again
    // after an earlier change its clock reads nothing, and the place to
    // keep is the one it was about to start from.
    if (v && v.currentTime > 0) carryOn.current = v.currentTime
    else if (carryOn.current === null && info) carryOn.current = info.positionMs / 1000
    remember(index, subKey)
    load(index)
  }
  const pickSub = (key: string) => {
    setSubKey(key)
    remember(info ? info.plan.audioTrack : -1, key)
  }

  const noPicture = () => {
    setProblem(NO_PICTURE)
    report('no-picture', `${info?.container} videoWidth=0`)
  }

  const onLoaded = () => {
    const v = videoRef.current
    if (!v || !info) return
    // hls.js was told where to start; everything else is told here.
    if (!chunkPlayer.current && info.positionMs > 0 && info.positionMs / 1000 < v.duration - 5) v.currentTime = info.positionMs / 1000
    applySubs() // a track the browser switched on by itself goes off again, like the rest
    // An ordinary file knows the size of its picture by now, so no size
    // means no picture. A film that arrives as chunks may not know it yet:
    // Safari's own chunk player learns it a moment later. That case is
    // judged in onTime, once the film has really been playing.
    if (!info.hls && v.videoWidth === 0) noPicture()
  }

  // The size of the picture has become known, so there is a picture after
  // all.
  const onResize = () => {
    const v = videoRef.current
    if (v && v.videoWidth > 0) setProblem((p) => (p === NO_PICTURE ? '' : p))
  }

  const onTime = () => {
    save(false)
    const v = videoRef.current as (HTMLVideoElement & { webkitAudioDecodedByteCount?: number }) | null
    // Chrome can tell us that no sound has been decoded: the usual sign of
    // Dolby or DTS sound, which Chrome cannot play. Only when the server
    // could not tell us: a file it has inspected is handled before playing.
    if (v && info?.plan.hasAudio === null && v.currentTime > 3 && v.webkitAudioDecodedByteCount === 0 && !v.muted) {
      setProblem(
        'If you hear no sound: this file has not been inspected yet, so the app could not tell that its sound (probably Dolby or DTS) needs converting for this browser. Go back and try again in a minute.',
      )
      report('no-sound', `${info?.container} webkitAudioDecodedByteCount=0`)
    }
    // A film that arrives as chunks is judged here, and like an ordinary
    // file only once: after three seconds of playing every browser knows
    // the size of the picture, if there is one.
    if (v && info?.hls && !pictureJudged.current && playedSeconds(v) > 3) {
      pictureJudged.current = true
      if (v.videoWidth === 0) noPicture()
    }
  }

  const onError = () => {
    const v = videoRef.current
    if (chunkPlayer.current) return // hls.js reports its own errors, with more detail
    const code = v?.error?.code || 0
    setProblem(
      'This browser could not play this file. If the app said it could, that is a mistake worth reporting: go back and export a support bundle (under Settings).',
    )
    report('play-error', `${info?.container} ${info?.plan.method} ${mediaErrors[code] || 'code ' + code} ${v?.error?.message || ''}`.trim())
  }

  const item = useItem(id)
  const heading = useRef<HTMLHeadingElement>(null)
  useArrive(!!info || !!error, heading, info?.title || '')

  // The button goes away with the page it is on, so the keyboard is taken
  // to the title of the film first, and does not fall back to nowhere.
  const anyway = () => {
    heading.current?.focus()
    setTryAnyway(true)
  }

  // "Open in another player" is offered under the player and where a film
  // is said not to play here. The file for VLC starts the film where it is
  // on this page, or where it was last stopped if it is not playing here.
  // (The PC's own player and a copied link cannot be told a place: they
  // start from the beginning.) Once another player has the film, it stops
  // here.
  const elsewhere = (instead: boolean) => (
    <OpenElsewhere
      key={id}
      id={id}
      main={instead}
      beside={instead && <button onClick={anyway}>Try anyway</button>}
      position={() => {
        const v = videoRef.current
        return v && v.currentTime > 0 ? v.currentTime : (info?.positionMs || 0) / 1000
      }}
      onLeave={() => videoRef.current?.pause()}
      onSignedOut={onSignedOut}
    />
  )
  const film = item?.kind !== 'episode'
  // The library knows the name already, so it is there from the start and
  // the picture stays where it is when the PC answers.
  const title = info?.title || (item ? fullName(item) : '')
  const known = info || item

  // How tall the picture is for its width, as soon as that is known. The
  // box it is shown in has the shape of a wide screen from the first
  // moment, so that nothing on the page moves when the film arrives; only
  // a picture that is taller than that makes it grow (see .screen).
  const [tall, setTall] = useState<string>()
  const measure = (e: SyntheticEvent<HTMLVideoElement>) => {
    const v = e.currentTarget
    setTall(v.videoWidth > 0 ? `${(v.videoHeight / v.videoWidth) * 100}%` : undefined)
  }

  return (
    <main className={title.length > 60 ? 'watch long' : 'watch'}>
      <div className="watch-bar">
        <button className="back" onClick={onBack}>← Back</button>
        <div className="watch-title">
          <h1 ref={heading} tabIndex={-1} style={tight(title)}>
            {seams(title)}
          </h1>
          {known && <p className="dim facts">{facts(known.durationMs > 0 && formatLength(known.durationMs), `${containerLabel(known.container)} file`)}</p>}
        </div>
      </div>
      {error && <p className="say bad" role="alert">{error}</p>}
      {!info && !error && (
        <div className="screen">
          <p className="opening" role="status">Opening the film…</p>
        </div>
      )}
      {problem && <p className="say warn" role="alert" data-testid="play-problem">{problem}</p>}
      {info && info.plan.playable === 'no' && !tryAnyway && (
        <div className="unplayable" data-testid="play-problem">
          <div className="unplayable-cover">
            {item && <Cover id={film ? id : item.showId || id} title={item.showTitle || item.title} year={item.year} has={!film || item.poster} show={!film} />}
          </div>
          <div className="unplayable-words">
            {/* What is the matter, what to do about it, and then why. Only
                the first is read out as an alert. The buttons sit outside
                it: what they say when used is theirs to announce, and must
                not make a screen reader read the whole card again. */}
            <div role="alert">
              <h2>This film does not play on this device</h2>
              <p>A video player such as VLC, which is free, should be able to play it.</p>
            </div>
            <div className="controls">{elsewhere(true)}</div>
            <div className="why">
              <h3>Why it does not play here</h3>
              <p>{whole(info.explain)}</p>
              <ul>
                {info.plan.reasons.map((r) => (
                  <li key={r}>{whole(r)}</li>
                ))}
              </ul>
              {!info.plan.pcCannot && <p>Another browser or device may be able to play it.</p>}
            </div>
          </div>
        </div>
      )}
      {info && showPlayer && (
        <>
          <div className="screen" style={{ '--tall': tall } as CSSProperties}>
            <video
              ref={videoRef}
              controls
              autoPlay
              playsInline
              preload="metadata"
              aria-label={info.title}
              data-method={info.plan.method}
              data-rung={info.plan.method === 'convert' ? info.plan.video.rung : undefined}
              onLoadedMetadata={onLoaded}
              onPlaying={onPlaying}
              onResize={onResize}
              onTimeUpdate={onTime}
              onPause={() => save(true)}
              onEnded={() => save(true)}
              onError={onError}
              onLoadedMetadataCapture={measure}
              onResizeCapture={measure}
            >
              {info.subtitles.map((s) => (
                <track key={s.key} data-key={s.key} kind="subtitles" src={s.url} srcLang={s.language || 'und'} label={s.label} />
              ))}
            </video>
          </div>
          <div className="controls">
            {info.audio.length > 1 && (
              <Choice
                name="Sound"
                testid="pick-sound"
                value={String(info.plan.audioTrack)}
                from={info.audio.map((a) => [String(a.index), a.label])}
                onPick={(index) => pickAudio(Number(index))}
              />
            )}
            {info.subtitles.length > 0 && (
              <Choice
                name="Subtitles"
                testid="pick-subtitles"
                value={subKey}
                from={[['', 'Off'], ...info.subtitles.map((s): [string, string] => [s.key, s.label])]}
                onPick={pickSub}
              />
            )}
            {elsewhere(false)}
          </div>
          <div className="programme">
            {(info.pictureSubtitles > 0 || item?.overview) && (
              <div className="about-film">
                {info.pictureSubtitles > 0 && (
                  <p className="dim">
                    This film also has subtitles that are stored as pictures, as on discs ({count(info.pictureSubtitles, 'track', 'tracks')}).
                    Local Media cannot show that kind. A video player such as VLC can.
                  </p>
                )}
                {item?.overview && <p className="about">{item.overview}</p>}
              </div>
            )}
            <details className="how" data-testid="how-playing">
              <summary>{info.plan.method === 'direct' ? 'How is this playing?' : 'Why is this converting?'}</summary>
              <div className="how-body">
                <p data-testid="how-text">{whole(info.explain)}</p>
                {info.plan.reasons.length > 0 && (
                  <>
                    <h2>Why the original file is not simply sent to this browser</h2>
                    <ul>
                      {info.plan.reasons.map((r) => (
                        <li key={r}>{whole(r)}</li>
                      ))}
                    </ul>
                  </>
                )}
                {info.plan.lost.length > 0 && (
                  <>
                    <h2>What is different from the original</h2>
                    <ul data-testid="how-lost">
                      {info.plan.lost.map((r) => (
                        <li key={r}>{whole(r)}</li>
                      ))}
                    </ul>
                  </>
                )}
              </div>
            </details>
          </div>
        </>
      )}
    </main>
  )
}
