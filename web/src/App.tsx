import { useCallback, useEffect, useState } from 'react'
import { api, type ApiError, type State } from './api'
import { measureCaps } from './caps'
import { Library } from './Library'
import { Loading } from './Look'
import { forget } from './memory'
import { ShowPage } from './ShowPage'
import { Watch } from './Watch'
import { CannotReach, Login, Setup } from './Welcome'

type Screen = { name: 'library' } | { name: 'watch'; id: string } | { name: 'show'; id: string }

function screenFromLocation(): Screen {
  const m = window.location.pathname.match(/^\/(watch|show)\/([0-9a-f]{32})$/)
  return m ? { name: m[1] as 'watch' | 'show', id: m[2] } : { name: 'library' }
}

// Each screen puts the page where it belongs by itself (the library goes
// back to where it was left), so the browser is asked not to.
try {
  window.history.scrollRestoration = 'manual'
} catch {
  /* an old browser: it scrolls by itself */
}

export function App() {
  const [state, setState] = useState<State | null>(null)
  const [error, setError] = useState('')
  const [screen, setScreen] = useState<Screen>(screenFromLocation)

  const refresh = useCallback(() => {
    api
      .state()
      .then((s) => {
        if (!s.user) forget()
        setState(s)
        setError('')
      })
      .catch((e: ApiError) => setError(e.message))
  }, [])

  useEffect(refresh, [refresh])
  useEffect(() => {
    const onPop = () => setScreen(screenFromLocation())
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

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

  if (error) return <CannotReach message={error} onRetry={refresh} />
  if (!state) return <Loading />
  if (!state.setupDone) return <Setup onDone={refresh} />
  if (!state.user) return <Login onDone={refresh} />
  if (!capsSent) return <Loading />
  const play = (id: string) => go({ name: 'watch', id })
  if (screen.name === 'watch') return <Watch key={screen.id} id={screen.id} onBack={back} onSignedOut={refresh} />
  if (screen.name === 'show') return <ShowPage key={screen.id} id={screen.id} onBack={back} onPlay={play} onSignedOut={refresh} />
  return <Library state={state} onPlay={play} onShow={(id) => go({ name: 'show', id })} onSignedOut={refresh} />
}
