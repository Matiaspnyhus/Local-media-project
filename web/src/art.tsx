import { useState } from 'react'

// Art is the picture of a film or show. One that has no picture, or whose
// picture does not arrive, gets a cover of its own: a piece of furnishing
// cloth with a sewn-on label. The cloth is picked from the title, so a film
// always wears the same one.
export function Art({ id, has, title, year, small }: { id: string; has: boolean; title: string; year?: number; small?: boolean }) {
  const [failed, setFailed] = useState(false)
  return (
    <span className={small ? 'art small' : 'art'} aria-hidden="true">
      {has && !failed ? (
        <img src={`/api/items/${id}/poster`} alt="" loading="lazy" onError={() => setFailed(true)} />
      ) : (
        <Cloth title={title} year={year} small={small} />
      )}
    </span>
  )
}

function Cloth({ title, year, small }: { title: string; year?: number; small?: boolean }) {
  let h = 7
  for (let i = 0; i < title.length; i++) h = (h * 31 + title.charCodeAt(i)) >>> 0
  const longest = title.split(/\s+/).reduce((n, w) => Math.max(n, w.length), 0)
  return (
    <span className={`cloth dye${h % 6} weave${(h >>> 5) % 5}`}>
      <span className={!small && (title.length > 34 || longest > 11) ? 'label long' : 'label'}>
        <span className="label-title">{small ? title.replace(/^(the|an|a)\s+/i, '').charAt(0).toUpperCase() : title}</span>
        {!small && !!year && <span className="label-year">{year}</span>}
      </span>
    </span>
  )
}
