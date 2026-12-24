import { describe, expect, it } from 'vitest'

import { isMarkdown, parseInline, parseMarkdown } from './markdown'

describe('parseMarkdown', () => {
  it('reads a changelog as headings and lists', () => {
    const md =
      '# Changelog\n\n## [1.2.3] - 2025-10-23\n### Fixed\n- Re-fetch the list\n- Keep `page`\n'
    expect(parseMarkdown(md)).toEqual([
      { type: 'heading', level: 1, inline: [{ t: 'text', text: 'Changelog' }] },
      { type: 'heading', level: 2, inline: [{ t: 'text', text: '[1.2.3] - 2025-10-23' }] },
      { type: 'heading', level: 3, inline: [{ t: 'text', text: 'Fixed' }] },
      {
        type: 'list',
        ordered: false,
        items: [
          [{ t: 'text', text: 'Re-fetch the list' }],
          [
            { t: 'text', text: 'Keep ' },
            { t: 'code', text: 'page' },
          ],
        ],
      },
    ])
  })

  it('keeps a fenced block as it is written', () => {
    expect(parseMarkdown('```sh\nrm -rf <dir>\n# not a heading\n```')).toEqual([
      { type: 'code', text: 'rm -rf <dir>\n# not a heading' },
    ])
  })

  it('joins the lines of a paragraph, and reads numbered lists, quotes and rules', () => {
    expect(parseMarkdown('one\ntwo\n\n1. a\n2. b\n\n> said\n\n---')).toEqual([
      { type: 'paragraph', inline: [{ t: 'text', text: 'one two' }] },
      {
        type: 'list',
        ordered: true,
        items: [[{ t: 'text', text: 'a' }], [{ t: 'text', text: 'b' }]],
      },
      { type: 'quote', inline: [{ t: 'text', text: 'said' }] },
      { type: 'rule' },
    ])
  })

  it('reads a table', () => {
    const [table] = parseMarkdown('| Key | Value |\n|---|:--:|\n| a | `b` |')
    expect(table).toEqual({
      type: 'table',
      rows: [
        [[{ t: 'text', text: 'Key' }], [{ t: 'text', text: 'Value' }]],
        [[{ t: 'text', text: 'a' }], [{ t: 'code', text: 'b' }]],
      ],
    })
  })

  it('hides HTML comments, as GitHub does', () => {
    expect(parseMarkdown('<!-- BEGIN:rules -->\n# Title\n<!-- a\nb -->\ntext')).toEqual([
      { type: 'heading', level: 1, inline: [{ t: 'text', text: 'Title' }] },
      { type: 'paragraph', inline: [{ t: 'text', text: 'text' }] },
    ])
  })

  // Whatever the file holds stays text: the pane draws no markup from it.
  it('leaves HTML in the file as text', () => {
    expect(parseMarkdown('<script>alert(1)</script>')).toEqual([
      { type: 'paragraph', inline: [{ t: 'text', text: '<script>alert(1)</script>' }] },
    ])
  })
})

describe('parseInline', () => {
  it('reads bold, italic, code, links and images', () => {
    expect(
      parseInline('**big** and *small*, `x`, [site](https://a.test "t") ![logo](l.png)'),
    ).toEqual([
      { t: 'strong', text: 'big' },
      { t: 'text', text: ' and ' },
      { t: 'em', text: 'small' },
      { t: 'text', text: ', ' },
      { t: 'code', text: 'x' },
      { t: 'text', text: ', ' },
      { t: 'link', text: 'site', href: 'https://a.test' },
      { t: 'text', text: ' ' },
      { t: 'image', text: 'logo', href: 'l.png' },
    ])
  })

  it('leaves snake_case and lone stars alone', () => {
    expect(parseInline('my_var_name * 2')).toEqual([{ t: 'text', text: 'my_var_name * 2' }])
  })

  it('reads an escaped mark as the character', () => {
    expect(parseInline('\\*not em\\*')).toEqual([{ t: 'text', text: '*not em*' }])
  })
})

describe('isMarkdown', () => {
  it('knows the extensions', () => {
    expect(isMarkdown('README.md')).toBe(true)
    expect(isMarkdown('notes.MARKDOWN')).toBe(true)
    expect(isMarkdown('md.txt')).toBe(false)
  })
})
