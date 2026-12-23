import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import './styles.css'

// A television is looked at from across the room, in the evening: larger
// letters, and the dark colours. What such browsers say about themselves
// in other ways is not to be relied on, but their name is.
if (/\b(Tizen|Web0S|webOS|SMART-TV|SmartTV|BRAVIA|AFT[A-Z]|Android TV|GoogleTV|HbbTV)/i.test(navigator.userAgent))
  document.documentElement.classList.add('tv')

// The colours of the evening are for a device that asks for a dark page.
const dark = window.matchMedia('(prefers-color-scheme: dark)')
const follow = () => document.documentElement.classList.toggle('evening', dark.matches)
follow()
dark.addEventListener('change', follow)

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
