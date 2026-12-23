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
  const [error, setError] = useState('')
  const [screen, setScreen] = useState<Screen>(screenFromLocation)

  const refresh = useCallback(() => {
    api
      .state()
      .then((s) => {
        if (!s.user) forget() // nothing of one person's shelf is shown to the next
        setState(s)
        setError('')
      })
      .catch((e: ApiError) => setError(e.message))
  }, [])

  useEffect(refresh, [refresh])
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

  if (error)
    return (
      <Entrance>
        <Name />
        <h1>Cannot reach your films</h1>
        <p className="say bad" role="alert">{error}</p>
        <p className="dim">Is the PC switched on and awake, and is this device on the same Wi-Fi?</p>
        <button className="primary full" onClick={refresh}>Try again</button>
      </Entrance>
    )
  if (!state) return <Loading />
  if (!state.setupDone) return <Setup onDone={refresh} />
  if (!state.user) return <Login onDone={refresh} />
  if (!capsSent) return <Loading />
  const play = (id: string) => go({ name: 'watch', id })
  if (screen.name === 'watch') return <Watch id={screen.id} onBack={back} onSignedOut={refresh} />
  if (screen.name === 'show') return <ShowPage key={screen.id} id={screen.id} onBack={back} onPlay={play} onSignedOut={refresh} />
  return <Library state={state} onPlay={play} onShow={(id) => go({ name: 'show', id })} onSignedOut={refresh} />
}

function Loading() {
  return (
    <main>
      <p className="loading" role="status">Loading…</p>
    </main>
  )
}
