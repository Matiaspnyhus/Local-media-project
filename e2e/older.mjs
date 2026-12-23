// Makes this browser show a page the way a much older one would: Chromium 87,
// which is what televisions of 2021 and 2022 have, and the oldest browser the
// page is made for. What it does not know is taken out of the style sheet
// before the browser sees it, by the same rules by which an old browser
// passes over it: an unknown property or value costs one line, an unknown
// selector the whole rule. And what programs may not count on there is taken
// away from the page's own program.
//
// It is no replacement for the real thing: faults of the old browser are not
// imitated, only what is missing.

// Everything here came with a later version than 87 (given in brackets).
const properties = /^(aspect-ratio|text-decoration-thickness|forced-color-adjust|accent-color|scrollbar-gutter|scrollbar-width|scrollbar-color|contain-intrinsic-(block-|inline-)?(size|width|height)|translate|rotate|scale|container(-type|-name)?|text-wrap(-mode|-style)?|text-box.*|view-transition-name|animation-(timeline|range|composition)|overflow-clip-margin|hyphenate-character|font-palette|field-sizing|interpolate-size|anchor-name|position-.*|inset-area|math-.*|mask(-(image|size|position|repeat|composite|mode|clip|origin))?|object-view-box|print-color-adjust)$/ // (88, 89, 89, 93, 94, 121, 121, 83 but not with auto, 104, 105, 114, 133, 111, 115, 90, 106, 101, 123 …)
const values = /\b\d*\.?\d+[dsl]v(h|w|min|max|i|b)\b|\b(color-mix|oklch|oklab|lch|lab|hwb|light-dark|color|round|mod|rem|abs|sign|sin|cos|tan|pow|sqrt|hypot|anchor|linear|image-set)\(|\bsubgrid\b/ // (108, 111, 101, 123 …)
const only = { overflow: /\bclip\b/, 'overflow-x': /\bclip\b/, 'overflow-y': /\bclip\b/, 'align-items': /^(start|end|self-start|self-end)$/, 'align-self': /^(start|end|self-start|self-end)$/, 'justify-content': /^(start|end)$/, width: /^stretch$/, height: /^stretch$/, 'word-break': /^auto-phrase$/ } // (90, 93, 138, 119)
const selectors = /:(is|where|has|nth-child\([^)]*\bof\b|user-(in)?valid|modal|popover-open|open|state|autofill|picture-in-picture|dir|target-text)\b|::(details-content|picker|marker-|highlight|view-transition)|:not\([^()]*(,|[ >+~])[^()]*\)|&/ // (88, 105, 111, 119 …)
const media = /prefers-(contrast|reduced-data|reduced-transparency)|forced-colors|dynamic-range|scripting|update\b|overflow-(block|inline)|(width|height)\s*[<>]/ // (96, 118, 89, 98, 120, 113, 104)

// One pass over the text: what stands before each { or ; or }, at any depth,
// with strings and brackets kept in one piece.
export function olderCss(css) {
  let at = 0
  const text = css.replace(/\/\*[^]*?\*\//g, '')
  const next = () => {
    const from = at
    let round = 0
    for (; at < text.length; at++) {
      const c = text[at]
      if (c === '\\') at++
      else if (c === '"' || c === "'") for (at++; text[at] !== c; at++) text[at] === '\\' && at++
      else if (c === '(') round++
      else if (c === ')') round--
      else if (!round && (c === '{' || c === '}' || c === ';')) break
    }
    const raw = text.slice(from, at)
    return [raw.trim(), text[at++], raw]
  }
  const passed = []
  const block = (inRule) => {
    let out = ''
    for (;;) {
      const [words, end, raw] = next()
      if (end === '{') {
        const name = (/^@([\w-]+)/.exec(words) || [])[1]
        const inside = block(!name || name === 'font-face' || name === 'page')
        const unknown = name
          ? /^(layer|container|property|scope|starting-style|view-transition|position-try|font-palette-values)$/.test(name) || (name === 'media' && media.test(words)) || (name === 'supports' && !supports(words))
          : !/^(from|to|[\d.]+%)/.test(words) && selectors.test(words)
        if (unknown) passed.push(words)
        else out += `${words}{${inside}}`
        continue
      }
      if (words && inRule) {
        const [, property, value] = /^([\w-]+)\s*:\s*([^]*)$/.exec(words) || []
        const own = property?.startsWith('--')
        const nothing = own && raw.endsWith(':') // it wants a space there, --name: ;
        if (!property || nothing || (!own && (properties.test(property) || values.test(value) || only[property]?.test(value)))) passed.push(words)
        else out += raw + ';'
      } else if (words) out += words + ';'
      if (end !== ';') return out
    }
  }
  const css87 = block(false)
  return { css: css87, passed: [...new Set(passed)] }
}
// Which conditions of @supports hold in Chromium 87.
function supports(words) {
  const holds = (c) => (/^\s*selector\(/.test(c) ? !selectors.test(c) : !(properties.test((/\(\s*([\w-]+)\s*:/.exec(c) || [])[1]) || values.test(c)))
  const [, not, c] = /^@supports\s*(not\s+)?([^]*)$/.exec(words)
  return not ? !holds(c) : holds(c)
}

// Runs in the page before its program does.
export function olderProgram() {
  const without = (from, ...names) => names.forEach((n) => delete from[n])
  without(Array.prototype, 'at', 'findLast', 'findLastIndex', 'toSorted', 'toReversed', 'toSpliced', 'with')
  without(String.prototype, 'at', 'isWellFormed', 'toWellFormed')
  without(Object, 'hasOwn', 'groupBy')
  without(Map, 'groupBy')
  without(Promise, 'withResolvers', 'try')
  without(Array, 'fromAsync')
  without(AbortSignal, 'timeout', 'any', 'abort')
  without(Set.prototype, 'union', 'intersection', 'difference', 'isSubsetOf', 'isSupersetOf', 'isDisjointFrom', 'symmetricDifference')
  without(HTMLElement.prototype, 'inert', 'popover', 'showPopover', 'hidePopover', 'togglePopover')
  without(Element.prototype, 'checkVisibility', 'setHTMLUnsafe', 'ariaNotify')
  without(Document.prototype, 'startViewTransition', 'caretPositionFromPoint')
  without(Crypto.prototype, 'randomUUID')
  without(window, 'structuredClone', 'scheduler', 'navigation', 'onscrollend', 'CloseWatcher', 'reportError', 'Highlight', 'EditContext', 'ManagedMediaSource')
  without(Navigator.prototype, 'userAgentData', 'virtualKeyboard')
}
