// A small Markdown reader for the details pane's preview. It turns text read
// from a server into plain data that the pane draws with ordinary elements:
// no HTML from the file ever reaches the page (.claude/docs/SECURITY.md).
// Headings, paragraphs, lists, quotes, code, rules and tables; inline code,
// bold, italic, links and images. Links are shown, not followed, and images
// are named, not loaded.

export type Inline =
  | { t: 'text' | 'code' | 'strong' | 'em'; text: string }
  /** A link or an image: its words and where it points, shown but not opened. */
  | { t: 'link' | 'image'; text: string; href: string }

export type Block =
  | { type: 'heading'; level: number; inline: Inline[] }
  | { type: 'paragraph'; inline: Inline[] }
  | { type: 'list'; ordered: boolean; items: Inline[][] }
  | { type: 'quote'; inline: Inline[] }
  | { type: 'code'; text: string }
  | { type: 'rule' }
  | { type: 'table'; rows: Inline[][][] }

/** Files the pane draws as Markdown. */
export const isMarkdown = (name: string): boolean => /\.(md|markdown|mdx)$/i.test(name)

const FENCE = /^\s{0,3}(`{3,}|~{3,})/
const HEADING = /^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$/
const RULE = /^\s{0,3}([-*_])(\s*\1){2,}\s*$/
const BULLET = /^\s*[-*+]\s+(.*)$/
const NUMBERED = /^\s*\d{1,9}[.)]\s+(.*)$/
const QUOTE = /^\s{0,3}>\s?(.*)$/
const TABLE_ROW = /^\s*\|.*\|\s*$/
const TABLE_RULE = /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/

/** Reads text as Markdown blocks. */
export function parseMarkdown(src: string): Block[] {
  // HTML comments are notes for whoever edits the file: GitHub hides them too.
  const lines = src
    .replace(/\r\n?/g, '\n')
    .replace(/<!--[\s\S]*?(-->|$)/g, '')
    .split('\n')
  const out: Block[] = []
  let i = 0
  const startsBlock = (l: string) =>
    FENCE.test(l) ||
    HEADING.test(l) ||
    RULE.test(l) ||
    BULLET.test(l) ||
    NUMBERED.test(l) ||
    QUOTE.test(l) ||
    TABLE_ROW.test(l)
  while (i < lines.length) {
    const line = lines[i] ?? ''
    if (line.trim() === '') {
      i++
      continue
    }
    const fence = FENCE.exec(line)
    if (fence) {
      const close = fence[1] ?? '```'
      const body: string[] = []
      i++
      while (i < lines.length && !(lines[i] ?? '').trimStart().startsWith(close))
        body.push(lines[i++] ?? '')
      i++
      out.push({ type: 'code', text: body.join('\n') })
      continue
    }
    const heading = HEADING.exec(line)
    if (heading) {
      out.push({
        type: 'heading',
        level: heading[1]?.length ?? 1,
        inline: parseInline(heading[2] ?? ''),
      })
      i++
      continue
    }
    if (RULE.test(line)) {
      out.push({ type: 'rule' })
      i++
      continue
    }
    if (TABLE_ROW.test(line) && TABLE_RULE.test(lines[i + 1] ?? '')) {
      const rows: Inline[][][] = [cells(line)]
      i += 2
      while (i < lines.length && TABLE_ROW.test(lines[i] ?? '')) rows.push(cells(lines[i++] ?? ''))
      out.push({ type: 'table', rows })
      continue
    }
    const bullet = BULLET.test(line)
    if (bullet || NUMBERED.test(line)) {
      const re = bullet ? BULLET : NUMBERED
      const items: Inline[][] = []
      while (i < lines.length) {
        const m = re.exec(lines[i] ?? '')
        if (m) items.push(parseInline(m[1] ?? ''))
        else if (/^\s{2,}\S/.test(lines[i] ?? '') && items.length > 0) {
          // A wrapped line of the item above.
          const last = items[items.length - 1] ?? []
          last.push({ t: 'text', text: ' ' }, ...parseInline((lines[i] ?? '').trim()))
        } else break
        i++
      }
      out.push({ type: 'list', ordered: !bullet, items })
      continue
    }
    if (QUOTE.test(line)) {
      const body: string[] = []
      while (i < lines.length) {
        const m = QUOTE.exec(lines[i] ?? '')
        if (!m) break
        body.push(m[1] ?? '')
        i++
      }
      out.push({ type: 'quote', inline: parseInline(body.join(' ')) })
      continue
    }
    const body: string[] = [line.trim()]
    i++
    while (i < lines.length && (lines[i] ?? '').trim() !== '' && !startsBlock(lines[i] ?? ''))
      body.push((lines[i++] ?? '').trim())
    out.push({ type: 'paragraph', inline: parseInline(body.join(' ')) })
  }
  return out
}

function cells(row: string): Inline[][] {
  return row
    .trim()
    .replace(/^\|/, '')
    .replace(/\|$/, '')
    .split('|')
    .map((c) => parseInline(c.trim()))
}

/** Reads the inline marks of one line of text. */
export function parseInline(src: string): Inline[] {
  const out: Inline[] = []
  let text = ''
  const flush = () => {
    if (text) out.push({ t: 'text', text })
    text = ''
  }
  let i = 0
  while (i < src.length) {
    const rest = src.slice(i)
    let m: RegExpExecArray | null
    if ((m = /^`([^`]+)`/.exec(rest))) {
      flush()
      out.push({ t: 'code', text: m[1] ?? '' })
    } else if ((m = /^!\[([^\]]*)\]\(([^)\s]*)[^)]*\)/.exec(rest))) {
      flush()
      out.push({ t: 'image', text: m[1] ?? '', href: m[2] ?? '' })
    } else if ((m = /^\[([^\]]+)\]\(([^)\s]*)[^)]*\)/.exec(rest))) {
      flush()
      out.push({ t: 'link', text: m[1] ?? '', href: m[2] ?? '' })
    } else if ((m = /^(\*\*|__)(?=\S)(.+?)(?<=\S)\1/.exec(rest))) {
      flush()
      out.push({ t: 'strong', text: m[2] ?? '' })
    } else if ((m = /^([*_])(?=\S)(.+?)(?<=\S)\1(?![*_\w])/.exec(rest)) && !/\w$/.test(text)) {
      flush()
      out.push({ t: 'em', text: m[2] ?? '' })
    } else if ((m = /^\\([\\`*_{}[\]()#+\-.!|])/.exec(rest))) {
      text += m[1]
    } else {
      text += src[i]
      i++
      continue
    }
    i += m[0].length
  }
  flush()
  return out
}
