import { useCallback, useEffect, useInsertionEffect, useState } from 'react'
import { api, type ApiError, type State } from './api'
import { Entrance, Name } from './brand'
import { measureCaps } from './caps'
import { Login, Setup } from './Entrance'
import { Library } from './Library'
import { forget, moving } from './memory'
import { ShowPage } from './ShowPage'
import { Watch } from './Watch'

type Screen = { name: 'library' } | { name: 'watch'; id: string } | { name: 'show'; id: string }

function screenFromLocation(): Screen {
  const m = window.location.pathname.match(/^\/(watch|show)\/([0-9a-f]{32})$/)
  return m ? { name: m[1] as 'watch' | 'show', id: m[2] } : { name: 'library' }
}

export function App() {
  const [state, setState] = useState<State | null>(null)
  const [error, setError] = useState<ApiError | null>(null)
  const [tries, setTries] = useState({ now: false, n: 0 })
  const [screen, setScreen] = useState<Screen>(screenFromLocation)

  const refresh = useCallback(
    () =>
      api
        .state()
        .then((s) => {
          if (!s.user) forget() // nothing of one person's shelf is shown to the next
          setState(s)
          setError(null)
        })
        .catch(setError),
    [],
  )
  useEffect(() => {
    refresh()
  }, [refresh])
  // After signing in or out, the keyboard goes to the heading of what comes.
  const arrive = useCallback(() => {
    moving()
    refresh()
  }, [refresh])
  // Trying again takes a moment that can be seen, even if it is clear at
  // once that nobody answers.
  const again = () => {
    if (tries.now) return
    setTries({ now: true, n: tries.n })
    moving()
    window.setTimeout(() => refresh().then(() => setTries({ now: false, n: tries.n + 1 })), 600)
  }
  useEffect(() => {
    // The page finds the way back to its place on a screen by itself (see
    // useArrive): the browser would try before the lists are there.
    if ('scrollRestoration' in window.history) window.history.scrollRestoration = 'manual'
    const onPop = () => {
      moving()
      setScreen(screenFromLocation())
    }
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  const go = (s: Screen) => {
    moving()
    window.history.pushState(null, '', s.name === 'library' ? '/' : `/${s.name}/${s.id}`)
    setScreen(s)
  }
  const back = () => (window.history.length > 1 ? window.history.back() : go({ name: 'library' }))

  // Tell the server what this browser can play, once per visit, so it can
  // mark the files that will not play here.
  const signedIn = !!state?.user
  const [capsSent, setCapsSent] = useState(false)
  useEffect(() => {
    if (!signedIn) return setCapsSent(false)
    measureCaps()
      .then((caps) => api.capabilities(caps))
      .catch(() => undefined)
      .then(() => setCapsSent(true))
  }, [signedIn])

  // The light goes down in the room while a film is open. (Before anything
  // of the new screen is measured: every colour on the page changes with it,
  // and with a thousand films on it that is not to be gone through twice.)
  const watching = signedIn && !error && screen.name === 'watch'
  useInsertionEffect(() => {
    document.documentElement.classList.toggle('cinema', watching)
  }, [watching])
  // And in the phone's own bars above and below the page.
  useEffect(() => {
    if (!watching) return
    const tags = Array.from(document.querySelectorAll<HTMLMetaElement>('meta[name=theme-color]'))
    const were = tags.map((tag) => tag.content)
    const wall = getComputedStyle(document.documentElement).getPropertyValue('--wall').trim()
    tags.forEach((tag) => (tag.content = wall))
    return () => tags.forEach((tag, i) => (tag.content = were[i]))
  }, [watching])

  // The message is put there anew after each try, so that it is also heard
  // each time. If the PC did answer, but with trouble of its own, nobody has
  // to look at the Wi-Fi.
  if (error)
    return (
      <Entrance>
        <Name />
        <h1>{error.status === 0 ? 'Cannot reach your films' : 'Something went wrong on the PC'}</h1>
        <div role="alert">
          <p className="say bad" key={tries.n}>
            {error.status === 0
              ? 'Is the PC switched on and awake, is Local Media running on it, and is this device on the same Wi-Fi?'
              : error.message}
          </p>
        </div>
        <button className="primary full" onClick={again} aria-disabled={tries.now || undefined}>
          {tries.now ? 'Trying…' : 'Try again'}
        </button>
      </Entrance>
    )
  if (!state) return <Loading />
  if (!state.setupDone) return <Setup onDone={arrive} />
  if (!state.user) return <Login onDone={arrive} />
  if (!capsSent) return <Loading />
  const play = (id: string) => go({ name: 'watch', id })
  if (screen.name === 'watch') return <Watch key={screen.id} id={screen.id} onBack={back} onSignedOut={arrive} />
  if (screen.name === 'show') return <ShowPage key={screen.id} id={screen.id} onBack={back} onPlay={play} onSignedOut={arrive} />
  return <Library state={state} onPlay={play} onShow={(id) => go({ name: 'show', id })} onSignedOut={arrive} />
}

function Loading() {
  return (
    <main>
      <p className="loading" role="status">Loading…</p>
    </main>
  )
}
