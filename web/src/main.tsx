import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import { markTv } from './remote'
import './styles.css'

markTv()
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
