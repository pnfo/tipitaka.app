/**
 * The Pali-Myanmar dictionaries.
 *  - my-23-vol, the Tipiṭaka Pāḷi-Myanmar Abhidhān (all 25 volumes): winmetta/pali-myanmar-dictionaries
 *    (`abhidhana` in data/dicts.lock, a release asset). Its entries are of two kinds (entries.quality): the typed text
 *    (proofed, incomplete: vols 1-19, 22, 23, parts of 4/3 and 14/2) and OCR of the printed books by bthar-mx, not
 *    proofread (the rest). OCR entries carry a mark (<span class="ocr-mark">) and their printed line breaks are joined.
 *    Every entry ends with its place in the books, တိပိ၊<volume>၊<page>.
 *  - my-android (v2, the Pali Myanmar Dictionary Android app): an entry is segments of several source dictionaries,
 *    "text♦tag+text♦tag" (မြ the Tipiṭaka Abhidhān, စိန် U Hoke Sein, ချုပ်, ဝိ Visuddhārum). The segments are put on
 *    lines of their own with the source named. Its text went through a lossy Zawgyi conversion that turned the Pāḷi
 *    stack ဍ္ဎ (ḍḍh) into the medial ha ှ (ဝှတီတိ for ဝဍ္ဎတီတိ): a word with ှ becomes ဍ္ဎ when that makes it a DPD
 *    word form and it was not one (Burmese words, with asat ်, are left alone).
 *  - the breakups: the Pali Word Grammar of PCED (.cache/dicts/pced-my/pali-myanmar-uni.mdx), the clean source of
 *    the etymology brackets the v2 breakups were taken from: word, gender / word class, the splits (a+b) in Roman.
 */
import fs from 'node:fs'
import path from 'node:path'
import { convert } from '@pnfo/pali-converter'
import { readMdx } from './mdx'
import Database from 'better-sqlite3'
import { readV2 } from './v2'
import { readDictLock, unpackedFile } from '../dict-sources'
import type { DictRow, ImportCtx, ImportResult } from './types'

const SOURCES: Record<string, string> = { 'မြ': 'တိပိဋက ပါဠိ-မြန်မာ အဘိဓာန်', 'စိန်': 'ဦးဟုတ်စိန်', 'ဝိ': 'ဝိသုဒ္ဓါရုံ', 'ဝိသုဒ္ဓါရုံ': 'ဝိသုဒ္ဓါရုံ' }

/** a Myanmar-script word that may be Pāḷi -> is it a word form (also before the quotation ti / iti) */
function knownMy(word: string, knownRoman: (w: string) => boolean): boolean {
  const r = convert(word, 'latn', 'mymr').toLowerCase()
  return knownRoman(r) || knownRoman(r.replace(/īti$/, 'i')) || knownRoman(r.replace(/ti$/, '')) || knownRoman(r.replace(/(?<=[aiu])ti$/, ''))
}

/** ှ that stands for ဍ္ဎ */
export function fixHa(text: string, knownRoman: (w: string) => boolean): { text: string; fixed: number } {
  let fixed = 0
  const out = text.replace(/[က-႟]*ှ[က-႟]*/g, w => {
    if (w.includes('်') || knownMy(w, knownRoman)) return w
    const c = w.replace(/ှ/g, 'ဍ္ဎ')
    if (!knownMy(c, knownRoman)) return w
    fixed++
    return c
  })
  return { text: out, fixed }
}

/** the kinzi of the Zawgyi font left in the Unicode text: ၤ after its consonant (and vowels), ႋ ႌ ႍ kinzi with -i -ī -ṃ
 * (အကုၤရ -> အင်္ကုရ aṅkura, အဂုၤလိ -> အင်္ဂုလိ) */
export function fixZawgyi(text: string): { text: string; fixed: number } {
  let fixed = 0
  const out = text.replace(/([\u1000-\u1021\u103F])((?:[\u102B-\u103E] ?)*?) ?([\u1064\u108B-\u108D])/g, (_, c: string, marks: string, k: string) => {
    fixed++
    const signs = [...marks.replace(/ /g, '') + (({ '\u108B': 'ိ', '\u108C': 'ီ', '\u108D': 'ံ' } as Record<string, string>)[k] ?? '')]
    return `င်္${c}${signs.sort((x, y) => MARK_ORDER.indexOf(x) - MARK_ORDER.indexOf(y)).join('')}`
  })
  return { text: out, fixed }
}
/** the storage order of the signs after a consonant: medials, e, upper vowels, lower vowels, ai, ṃ, dot, asat, visarga */
const MARK_ORDER = '\u103B\u103C\u103D\u103E\u1031\u102D\u102E\u1032\u102F\u1030\u102B\u102C\u1036\u1037\u103A\u1038'

/** a Myanmar dictionary of v2 with the Zawgyi leftovers converted */
export function myanmarImporter(code: string) {
  return (ctx: ImportCtx): ImportResult => {
    let fixed = 0
    const rows = readV2(ctx.dictDir, code).map((r): DictRow => { const z = fixZawgyi(r.meaning); fixed += z.fixed; return { word: r.word, meaning: z.text } })
    if (fixed) ctx.log(`${code}: ${fixed} Zawgyi kinzi converted`)
    return { rows }
  }
}

/** "text♦tag+text♦tag" -> the segments, each on its own line with its source */
export function androidSegments(meaning: string): string {
  const segs = [...meaning.matchAll(/([\s\S]*?)♦([^+♦]+?)(?:\+|$)/g)].map(m => [m[1].trim(), m[2].trim()] as const).filter(([t]) => t)
  if (!segs.length) return meaning
  return segs.map(([t, tag]) => `${t} <span class="lnum">(${SOURCES[tag] ?? tag})</span>`).join('<br>')
}

export function importAndroid(ctx: ImportCtx, knownRoman: (w: string) => boolean): ImportResult {
  let fixed = 0
  const rows = readV2(ctx.dictDir, 'my-android').map((r): DictRow => {
    const z = fixZawgyi(r.meaning)
    const f = fixHa(z.text, knownRoman)
    fixed += f.fixed + z.fixed
    return { word: r.word, meaning: androidSegments(f.text) }
  })
  ctx.log(`my-android: ${rows.length} entries, ${fixed} words with ဍ္ဎ or a Zawgyi kinzi restored`)
  return { rows }
}

export interface GrammarBreakup { word: string; type: string; parts: string[] }

/** the splits of an etymology bracket that are this word's: same first letter, or same last letter and length */
export function splitsOf(word: string, bracket: string): string[] {
  const out: string[] = []
  for (const m of bracket.matchAll(/[a-zāīūṃṅñṭḍṇḷ√]+(?:\+[a-zāīūṃṅñṭḍṇḷ]+)+/g)) {
    const s = m[0].replace(/√/g, '')
    const flat = s.replace(/\+/g, '')
    let sim = 0
    if (s[0] === word[0]) sim++
    if (s.at(-1) === word.at(-1) || s.at(-1) === 'a') sim++
    if (flat.length >= word.length - 1 && flat.length < 2 * word.length) sim++
    if (sim >= 2 && !out.includes(s)) out.push(s)
  }
  return out
}

/** PCED's Pali Word Grammar: "rohiṇī(thī)<br> ရောဟိဏီ(ထီ)<br> «ruha+ṇī+inī. …]" */
export function readGrammarBreakups(cacheDir: string): GrammarBreakup[] | null {
  const f = path.join(cacheDir, 'pced-my', 'pali-myanmar-uni.mdx')
  if (!fs.existsSync(f)) return null
  const out = new Map<string, GrammarBreakup>() // the file repeats records
  for (const [, html] of readMdx(f).records) {
    if (!html.includes('Pali Word Grammar')) continue
    // "word(type)<br>  မြန်မာ(type)<br>  [roman bracket]" ("«" opens the bracket when it has notes)
    const head = /:\s*([^(<\s]+)(?:\(([^)]*)\))?<br>/.exec(html)
    const bracket = /<br>\s*[[«]([^\]]*\+[^\]]*)\]/.exec(html)
    if (!head || !bracket) continue
    const word = head[1].normalize('NFC').toLowerCase()
    const parts = splitsOf(word, bracket[1].normalize('NFC').toLowerCase())
    const key = `${word}|${parts.join(',')}`
    if (parts.length && !out.has(key)) out.set(key, { word, type: (head[2] ?? '').trim(), parts })
  }
  return [...out.values()]
}

/** the Abhidhān's volume codes (01, 4a, 14b) -> its own way of citing them (၁, ၄က, ၁၄ခ) */
export function volumeMy(code: string): string {
  const m = /^0*(\d+)([abc]?)$/.exec(code)
  if (!m) return code
  const digits = m[1].replace(/\d/g, d => String.fromCharCode(0x1040 + +d))
  // part 1 of 14 is cited as ၁၄ (the volume as first published), parts of 4 as ၄က ၄ခ ၄ဂ
  const part = m[2] === 'a' && m[1] === '14' ? '' : ({ a: 'က', b: 'ခ', c: 'ဂ' } as Record<string, string>)[m[2]] ?? ''
  return digits + part
}

const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

/** OCR text: a printed line break is no space unless it ends a sentence or a bracket, a blank line is a new line */
export function joinOcrLines(text: string): string {
  return text.trim().split(/\n\s*\n/).map(p => p.replace(/[ \t]*\n[ \t]*/g, (_, i: number, all: string) =>
    /[။၊)\]]/.test(all[i - 1] ?? '') || all[i + 1] === '(' ? ' ' : '')).join('\n\n')
}

/** a headword of Pāḷi (not a note like စာပျက်နေ၍ မမြင်ရပါ။ or a numbered list item ၃။ အရှင်မဟာမောဂ္ဂလာန်၊): no Burmese
 * asat (the kinzi aside) or punctuation. A compound may have a stray space (ကိံ ကာရဏ): see paliHead */
export const isPaliHead = (w: string) => !/[်၊။၌၍၎]/.test(w.replace(/င်္/g, ''))
export const paliHead = (w: string) => w.normalize('NFC').replace(/\s+/g, '')

/** the spellings of a headword: ဧလ၊ဧဠ, သမစ္ဆ=သမစ္ဆက, သမန္တာ-သမန္တေန, ကာမဂုဏူပ(သဉှိတ) (with and without the
 * bracket); stray digits and broken characters dropped. [] when it is no Pāḷi */
export function headSpellings(head: string): string[] {
  const h = paliHead(head).replace(/[0-9\uFFFD]/g, '')
  if (/^[၀-၉]/.test(h)) return [] // a numbered list item
  const out: string[] = []
  for (const part of h.split(/[၊။,=]/)) {
    // a - between two words joins spellings; before an ending (သမပေက္ခန-ဏ) the first is kept
    const dashed = part.split('-').filter(Boolean)
    const words = dashed.length > 1 && dashed.every(d => d.length >= 3) ? dashed : dashed.slice(0, 1)
    for (const w of words) out.push(w.replace(/\([^)]*\)/g, ''), w.replace(/[()]/g, ''))
  }
  return [...new Set(out)].filter(w => /^[က-႟]+$/.test(w) && isPaliHead(w))
}

export interface AbhidhanaEntry {
  headword: string; pos: string | null; etymology: string | null; definition_text: string | null
  volume_code: string; printed_page: number | null; quality: string
}

/** the etymology without the definition it repeats at its end (vols 22-23: "[a + b] notes. (၁) def…"), spacing aside */
export function etymologyOnly(ety: string, def: string): string {
  const flat = (x: string) => x.replace(/\s+/g, '')
  const d = flat(def)
  if (!d || !flat(ety).endsWith(d)) return ety
  let keep = flat(ety).length - d.length // non-space characters of ety to keep
  let i = 0
  for (; i < ety.length && keep > 0; i++) if (!/\s/.test(ety[i])) keep--
  return ety.slice(0, i).trim()
}

/** the html of an entry: headword (pos) [etymology] definition (တိပိ၊volume၊page) */
export function abhidhanaMeaning(e: AbhidhanaEntry): string {
  const ocr = e.quality === 'ocr'
  let def = (e.definition_text ?? '').trim()
  let ety = etymologyOnly((e.etymology ?? '').trim(), def)
  if (ocr) { def = joinOcrLines(def); ety = joinOcrLines(ety) }
  // the bracket may be in the etymology already, or go on into the text (OCR: its ] there)
  const bracketed = /^\[/.test(ety)
  const open = !bracketed && /^[^[]*\]/.test(def)
  const parts = [esc(e.headword)]
  if (e.pos?.trim()) parts.push(`(${esc(e.pos.trim())})`)
  if (ety) parts.push(bracketed ? esc(ety) : open ? `[${esc(ety)}` : `[${esc(ety)}]`)
  if (def) parts.push(esc(def).replace(/\n\s*\n/g, '<br>').replace(/\n/g, ' '))
  const ref = `တိပိ၊${volumeMy(e.volume_code)}${e.printed_page != null ? `၊${String(e.printed_page).replace(/\d/g, d => String.fromCharCode(0x1040 + +d))}` : ''}`
  return `${ocr ? '<span class="ocr-mark">OCR</span>' : ''}${parts.join(' ')} <span class="lnum">(${ref})</span>`
}

/** a character of an old font's private use area left in the typed text of vols 22-23: U+E104 is the stack ဍ္ဎ
 * (သိရိဝ\uE104 Sirivaḍḍha, ဝ\uE104ယတီတိ vaḍḍhayatīti). The other few (E102 E105 E139...) are not known and stay */
export const fixPua = (s: string | null) => s && s.replace(/\uE104/g, 'ဍ္ဎ')

/** my-23-vol from the winmetta release (data/dicts.lock `abhidhana`) */
export function importAbhidhana(ctx: ImportCtx): ImportResult {
  const src = readDictLock(path.join(ctx.dataDir, 'dicts.lock')).abhidhana
  const f = src && unpackedFile(ctx.cacheDir, 'abhidhana', src)
  if (!f || !fs.existsSync(f)) throw new Error(`${f ?? 'abhidhana (data/dicts.lock)'} missing: run npm run upstream -- --dicts-only`)
  const db = new Database(f, { readonly: true })
  const rows: DictRow[] = []
  const counts: Record<string, number> = {}
  const skipped: string[] = []
  let zawgyi = 0
  const q = db.prepare(`SELECT headword, pos, etymology, definition_text, volume_code, printed_page, quality FROM entries
    WHERE source_id = 'tipitaka-abhidhana' ORDER BY id`)
  for (const r of q.iterate() as Iterable<AbhidhanaEntry>) {
    const e = { ...r, headword: fixPua(r.headword)!, etymology: fixPua(r.etymology), definition_text: fixPua(r.definition_text) }
    // spellings listed in one headword (ဧလ၊ဧဠ): the first is the entry's, the others show it too
    const heads = headSpellings(e.headword)
    if (!heads.length) { skipped.push(`${e.volume_code}\t${e.printed_page}\t${e.quality}\t${e.headword}`); continue }
    const z = fixZawgyi(abhidhanaMeaning({ ...e, headword: e.headword.normalize('NFC').trim() }))
    zawgyi += z.fixed
    counts[e.quality] = (counts[e.quality] ?? 0) + 1
    const [word, ...aliases] = [...new Set(heads.map(h => convert(h, 'latn', 'mymr').toLowerCase()))]
    rows.push(aliases.length ? { word, meaning: z.text, aliases } : { word, meaning: z.text })
  }
  db.close()
  ctx.log(`my-23-vol (${src.repo} ${src.release}): ${rows.length} entries (${Object.entries(counts).map(([k, n]) => `${n} ${k}`).join(', ')}), ` +
    `${skipped.length} without a Pāḷi headword skipped, ${zawgyi} Zawgyi kinzi converted`)
  ctx.report('my-23-vol-skipped', skipped)
  return { rows }
}
