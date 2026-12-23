// Choice is a list to pick one thing from, with the list's name above it.
//
// It is the browser's own list, which every keyboard, remote control,
// finger and screen reader knows how to use. But a browser writes what is
// picked on a single line and cuts it off where the line ends. So the page
// writes that itself, on as many lines as it takes, and the list lies over
// it: there to be used, but not seen.
import { whole } from './words'

export function Choice({
  name,
  value,
  from,
  onPick,
  testid,
}: {
  name: string
  value: string
  from: [value: string, words: string][]
  onPick: (value: string) => void
  testid: string
}) {
  const picked = from.find(([v]) => v === value) || from[0]
  return (
    <label className="field">
      {name}
      <span className="choice">
        <select data-testid={testid} value={value} onChange={(e) => onPick(e.target.value)}>
          {from.map(([v, words]) => (
            <option key={v} value={v}>
              {words}
            </option>
          ))}
        </select>
        <span className="picked-words" aria-hidden="true">
          <span>{whole(picked[1])}</span>
        </span>
      </span>
    </label>
  )
}
