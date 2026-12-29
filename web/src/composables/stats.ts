/**
 * Anonymous usage counts of the website (server/stats.go, shown at /stats). A visit counts from the visitor's first
 * tap, click, wheel or key (crawlers that run the app, all "new" visitors with empty storage, never do): then one
 * beacon says whether the visitor is new and whether this is their first visit of the day / week / month (the server
 * sums these into unique visitors, no visitor id is needed), with the script and interface language. When the page
 * is hidden a second one has the pages opened, the searches made (only the last query of a search typed letter by
 * letter, and whether it found anything), the texts opened, what was done with them (commentary read, bookmarks ...),
 * the app's requests to the server and the words tapped in texts.
 * No cookies or ids; not in the apps, not for test automation (e2e sets window.__tipitakaStatsTest to test it).
 */
import type { Router } from 'vue-router'
import { useApi, type Params } from '@/data/api'
import { readJson, writeJson } from '@/stores/storage'
import { isPersonsBrowser } from './country'

const LAST_VISIT = 'tipitaka.app-last-visit' // the UTC day of the last counted visit
const SEARCHES = new Set(['search', 'titles', 'dict'])
const INTERACTIONS = ['pointerdown', 'keydown', 'wheel', 'touchstart'] // not scroll: the app scrolls by itself

/** the parts of a route used here */
interface Loc { name?: string | symbol | null; path: string; params?: Record<string, unknown> }

export interface Visit { new: boolean; day: boolean; week: boolean; month: boolean; script: string; lang: string }

/** the Monday of the (UTC) week of a YYYY-MM-DD day, as the server groups weeks */
export function weekOf(day: string): string {
  const d = new Date(`${day}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() - ((d.getUTCDay() + 6) % 7))
  return d.toISOString().slice(0, 10)
}

/** the visit's flags from the day of the last visit ('' none) */
export function visitFlags(last: string, today: string, isNew: boolean): Pick<Visit, 'new' | 'day' | 'week' | 'month'> {
  return { new: isNew, day: last !== today, week: !last || weekOf(last) !== weekOf(today), month: last.slice(0, 7) !== today.slice(0, 7) }
}

/** what a search found: as typed, only something close (relaxed: other diacritics, the words of a phrase apart, texts
 *  for a title, the headword of an inflected form), or nothing; '' not known (left before the answer) */
export type Outcome = 'ok' | 'relaxed' | 'none' | ''
/** what is done with a text: an underlined word's explanation or a paragraph's commentary read in the panel, a text
 *  opened alongside, the setting of a sutta, paragraph menu; a suggestion of a search taken (server/stats.go beaconActs) */
export type Act = 'gloss' | 'commentary' | 'alongside' | 'setting' | 'bookmark' | 'link' | 'copy' | 'suggest'

const TYPING_MS = 5000
/** a word being typed in an Indic script reads differently in Roman before its last vowel sign is there: ปฏ paṭa, ปฏิ
 *  paṭi; วิเ vie, วิเว vive */
const stem = (q: string) => q.replace(/[aeoṃ]+$/, '')
/** whether a query is the one before it typed on (or taken back); ms: the time between them */
export function typedOn(before: string, q: string, ms: number): boolean {
  if (q.startsWith(before) || before.startsWith(q)) return true
  const a = stem(before), b = stem(q)
  return ms < TYPING_MS && !!a && !!b && (q.startsWith(a) || before.startsWith(b))
}

/** counts of one page load, sent when the page is hidden */
export class Tally {
  pages: Record<string, number> = {}
  terms: [string, string, Outcome][] = []
  texts: Record<string, number> = {}
  acts: Record<string, number> = {}
  ops: Record<string, number> = {}
  words: string[] = []
  private typing: [string, string, Outcome] | null = null // the search being typed
  private typedAt = 0

  route(to: Loc, from?: Loc, now = Date.now()) {
    const name = String(to.name ?? '')
    if (!name || (from && from.path === to.path)) return // only the hash or query changed
    const q = SEARCHES.has(name) ? String(to.params?.q ?? '').trim() : ''
    if (q) {
      const t = this.typing
      if (!(t && t[0] === name && typedOn(t[1], q, now - this.typedAt))) this.done() // else still typing
      this.typing = [name, q, '']
      this.typedAt = now
    } else this.done()
    const key = name === 'read' ? String(to.params?.key ?? '') : ''
    if (key && (this.texts[key] || Object.keys(this.texts).length < 100)) this.texts[key] = (this.texts[key] ?? 0) + 1
    if (!from || from.name !== to.name || !SEARCHES.has(name)) this.pages[name] = (this.pages[name] ?? 0) + 1
  }

  /** a request to the server (repeats are answered by the app's cache and not seen here) */
  op(op: string, params: Params) {
    if (op === 'meta') return
    this.ops[op] = (this.ops[op] ?? 0) + 1
    if (op === 'lookup' && typeof params.w === 'string' && this.words.length < 50) this.words.push(params.w) // a word tapped in a text
  }

  /** what a search found (the views, when the answer is there) */
  result(kind: string, q: string, outcome: Outcome) {
    const t = [...this.terms, ...(this.typing ? [this.typing] : [])].reverse().find(x => x[0] === kind && x[1] === q.trim())
    if (t) t[2] = outcome
  }

  act(name: Act) { this.acts[name] = (this.acts[name] ?? 0) + 1 }

  private done() {
    if (this.typing) this.terms.push(this.typing)
    this.typing = null
  }

  /** the counts so far (null: nothing new), cleared */
  take(): Partial<Pick<Tally, 'pages' | 'terms' | 'texts' | 'acts' | 'ops' | 'words'>> | null {
    this.done()
    const out = { ...(Object.keys(this.pages).length && { pages: this.pages }), ...(this.terms.length && { terms: this.terms }),
      ...(Object.keys(this.texts).length && { texts: this.texts }), ...(Object.keys(this.acts).length && { acts: this.acts }),
      ...(Object.keys(this.ops).length && { ops: this.ops }), ...(this.words.length && { words: this.words }) }
    this.pages = {}
    this.terms = []
    this.texts = {}
    this.acts = {}
    this.ops = {}
    this.words = []
    return Object.keys(out).length ? out : null
  }
}

function send(body: unknown) {
  try { navigator.sendBeacon?.(`${import.meta.env.BASE_URL}api/beacon`, JSON.stringify(body)) } catch { /* no beacon */ }
}

let active: Tally | null = null // null: nothing is counted (the apps, crawlers, tests)
export const countResult = (kind: string, q: string, outcome: Outcome) => active?.result(kind, q, outcome)
export const countAct = (name: Act) => active?.act(name)

/** the website only (App.vue): counts this visit, the router's pages and the app's requests */
export function startStats(router: Router, isNew: boolean, settings: { script: string; uiLang: string }) {
  if (typeof window === 'undefined') return
  const test = !!(window as { __tipitakaStatsTest?: boolean }).__tipitakaStatsTest // e2e: act as a person's browser
  if (navigator.webdriver && !test) return
  let storage: Storage | null = null
  try { storage = window.localStorage } catch { /* blocked */ }
  if (!isPersonsBrowser(test ? '' : navigator.userAgent, storage)) return

  const tally = active = new Tally()
  const api = useApi(), source = api.source
  api.source = { call: (op, params, signal) => { tally.op(op, params); return source.call(op, params, signal) } }
  tally.route(router.currentRoute.value) // the first page, when the router was ready before this (else it has no name yet)
  router.afterEach((to, from) => tally.route(to, from.matched.length ? from : undefined))

  let counted = false
  const today = new Date().toISOString().slice(0, 10)
  const flags = visitFlags(readJson(LAST_VISIT, ''), today, isNew)
  const interacted = () => {
    if (counted) return
    counted = true
    for (const e of INTERACTIONS) window.removeEventListener(e, interacted, true)
    send({ visit: { ...flags, script: settings.script, lang: settings.uiLang } })
    writeJson(LAST_VISIT, today)
  }
  for (const e of INTERACTIONS) window.addEventListener(e, interacted, { capture: true, passive: true })
  const flush = () => { const t = tally.take(); if (t && counted) send(t) } // no interaction: not counted at all
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'hidden') flush() })
  window.addEventListener('pagehide', flush)
}
