/**
 * Critical Pāli Dictionary (a - kāreti; cpd.uni-koeln.de): our own copy of 2019, server-data/dicts/en-critical.db
 * (meaning: <sup>2</sup><b>a-</b>, <i>prefix ...</i>). The line breaks of the print (<br/> inside sentences, words
 * hyphenated at the end of a line) are joined; the line numbers of references (font-size: 85%) become lnum.
 */
import fs from 'node:fs'
import path from 'node:path'
import { fold } from '../../shared/normalize'
import { niggahita, normalizeMeaning } from './markup'
import { readV2 } from './v2'
import type { DictRow, ImportCtx, ImportResult } from './types'

export function cpdHtml(html: string): string {
  return niggahita(normalizeMeaning(html))
    .replace(/^\s*<sup>\d+<\/sup>\s*/, '') // the homonym number
    .replace(/<span style="font-variant: small-caps;">/g, '<span class="sc">')
    .replace(/<span ?style="margin-top[^"]*">/g, '<br><span>').replace(/<span ?style="[^"]*">/g, '<span>').replace(/<[ib]\/>/g, '')
    // print line breaks: kept before a new section (—) or sense (1.), joined elsewhere
    .replace(/<br\s*\/?>(?=\s*(?:<[ib]>)?\s*(?:—|\d+\.|[a-z]\)))/g, '<br>')
    .replace(/(\p{L})-<br\s*\/>/gu, '$1-')
    .replace(/\s*<br\s*\/>\s*/g, ' ')
    .replace(/^[\s,]+/, '').trim()
}

/** the headwords of an entry: "√ap:" a root, √am<sup>1</sup>, "ādesanā ādesana" two spellings, "oram attha" a phrase */
export function cpdWords(raw: string, fixes = new Map<string, string>()): string[] {
  const word = niggahita(raw).replace(/<sup>.*?<\/sup>|[√:?]/g, '').toLowerCase().trim()
  const parts = word.split(/\s+/)
  const words = parts.every(p => fold(p) === fold(parts[0])) ? parts : [word]
  return [...new Set(words.flatMap(w => (fixes.get(w) ?? w).split('|')))].filter(Boolean)
}

export function importCpd(ctx: ImportCtx): ImportResult {
  // misread headwords and other spellings an entry gives: data/dict-fixes/en-critical-words.tsv (raw \t word|word)
  const f = path.join(ctx.dataDir, 'dict-fixes', 'en-critical-words.tsv')
  const fixes = new Map(!fs.existsSync(f) ? [] : fs.readFileSync(f, 'utf8').split('\n').slice(1).filter(Boolean).map(l => l.split('\t') as [string, string]))
  const rows = readV2(ctx.dictDir, 'en-critical').flatMap((r): DictRow[] => {
    const [word, ...aliases] = cpdWords(r.word, fixes)
    const meaning = cpdHtml(r.meaning)
    return word && meaning ? [{ word, aliases, hom: Number(/^\s*<sup>(\d+)<\/sup>/.exec(r.meaning)?.[1] ?? 0), meaning }] : []
  })
  return { rows }
}
