import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import './styles.css'

// A television is looked at from across the room, so everything is larger on
// one. What a television says about its mouse and its size is not reliable;
// its name is.
if (/Tizen|Web0S|SMART-TV|SmartTV|BRAVIA|AFT[A-Z]|GoogleTV|Android TV|HbbTV/i.test(navigator.userAgent)) document.documentElement.classList.add('tv')

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
