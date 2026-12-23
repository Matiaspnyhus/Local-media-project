import { useCallback, useEffect, useLayoutEffect, useState } from 'react'
import { api, type ApiError, type State } from './api'
import { measureCaps } from './caps'
import { Gate, Login, Setup } from './Gate'
import { Library } from './Library'
import { Say } from './parts'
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
        setState(s)
        setError('')
      })
      .catch((e: ApiError) => setError(e.message))
  }, [])

  useEffect(refresh, [refresh])
  useEffect(() => {
    // The library puts itself back where it was; the browser's own attempt,
    // made before the lists have arrived, would only fight with it.
    if ('scrollRestoration' in window.history) window.history.scrollRestoration = 'manual'
    const onPop = () => setScreen(screenFromLocation())
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])
  useLayoutEffect(() => {
    // (In braces: newer browsers answer scrollTo with a promise, which React
    // would take for a function to call later.)
    window.scrollTo(0, 0)
  }, [screen])

  const go = (s: Screen) => {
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

  if (error)
    return (
      <Gate>
        <div className="gate-form">
          <h1>Cannot reach your PC</h1>
          <p>Is it switched on and awake, and is this device on the same Wi-Fi?</p>
          <Say kind="bad" role="alert">{error}</Say>
          <button className="primary wide" onClick={refresh}>Try again</button>
        </div>
      </Gate>
    )
  if (!state) return <Loading />
  if (!state.setupDone) return <Setup onDone={refresh} />
  if (!state.user) return <Login onDone={refresh} />
  if (!capsSent) return <Loading />
  const play = (id: string) => go({ name: 'watch', id })
  if (screen.name === 'watch') return <Watch id={screen.id} onBack={back} onSignedOut={refresh} />
  if (screen.name === 'show') return <ShowPage id={screen.id} onBack={back} onPlay={play} onSignedOut={refresh} />
  return <Library state={state} onPlay={play} onShow={(id) => go({ name: 'show', id })} onSignedOut={refresh} />
}

const Loading = () => (
  <main className="loading">
    <p className="dim" role="status">Loading…</p>
  </main>
)
