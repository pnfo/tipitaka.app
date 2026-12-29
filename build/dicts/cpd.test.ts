import { describe, expect, it } from 'vitest'
import { cpdHtml, cpdWords, importCpd } from './cpd'
import type { ImportCtx } from './types'

describe('Critical Pāli Dictionary', () => {
  it('headwords: roots, two spellings, phrases, corrections', () => {
    expect(cpdWords('√ap:')).toEqual(['ap'])
    expect(cpdWords('√am<sup>1</sup>')).toEqual(['am'])
    expect(cpdWords('ādesanā ādesana')).toEqual(['ādesanā', 'ādesana'])
    expect(cpdWords('oram attha')).toEqual(['oram attha'])
    expect(cpdWords('āna', new Map([['āna', 'āna|ānapaccaya']]))).toEqual(['āna', 'ānapaccaya'])
  })
  it('joins the lines of the print', () => {
    expect(cpdHtml('<sup>2</sup><b>a-</b>, <i>any<br/>word</i> a-puc-<br/>chasi, Ja I 503,<span style="font-size: 85%;">19*</span>;<br/>— <i>next</i>'))
      .toBe('<b>a-</b>, <i>any word</i> a-puc-chasi, Ja I 503,<span class="lnum">19*</span>;<br>— <i>next</i>')
  })
  it('every entry of the repo copy has a clean headword', () => {
    const { rows } = importCpd({ dictDir: 'server-data/dicts', dataDir: 'data' } as ImportCtx)
    expect(rows.length).toBe(29669)
    const words = rows.flatMap(r => [r.word, ...(r.aliases ?? [])])
    expect(words.filter(w => !/^[\p{Ll}\p{M}\s'’-]+$/u.test(w))).toEqual([])
    expect(rows.filter(r => /<br\/>|style=/.test(r.meaning))).toEqual([])
    for (const w of ['alubbhita', 'akkhadassa', 'ākāsaviññāṇa', 'upekkhanā', 'ādesana']) expect(words).toContain(w)
  })
})
