import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import './styles.css'

// A TV is looked at from across the room, and browsers on TVs are not to be
// trusted about having a mouse, so the page asks for the larger sizes by name.
if (/Tizen|Web0S|webOS|SMART-TV|SmartTV|BRAVIA|GoogleTV|Android TV|AFT[A-Z]/.test(navigator.userAgent)) document.documentElement.classList.add('tv')

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
