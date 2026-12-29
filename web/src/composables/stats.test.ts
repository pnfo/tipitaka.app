import { describe, expect, it } from 'vitest'
import { Tally, typedOn, visitFlags, weekOf } from './stats'

const r = (name: string, path: string, q?: string) => ({ name, path, params: q === undefined ? {} : { q } as Record<string, string> })

describe('usage counts (stats.ts)', () => {
  it('groups days into weeks starting on Monday, as the server does', () => {
    expect(weekOf('2026-10-19')).toBe('2026-10-19') // Monday
    expect(weekOf('2026-10-25')).toBe('2026-10-19') // Sunday
    expect(weekOf('2026-11-01')).toBe('2026-10-26')
  })
  it('flags the first visit of the day, week and month', () => {
    expect(visitFlags('', '2026-10-22', true)).toEqual({ new: true, day: true, week: true, month: true })
    expect(visitFlags('2026-10-22', '2026-10-22', false)).toEqual({ new: false, day: false, week: false, month: false })
    expect(visitFlags('2026-10-20', '2026-10-22', false)).toEqual({ new: false, day: true, week: false, month: false })
    expect(visitFlags('2026-10-18', '2026-10-22', false)).toEqual({ new: false, day: true, week: true, month: false })
    expect(visitFlags('2026-09-30', '2026-10-01', false)).toEqual({ new: false, day: true, week: false, month: true })
  })
  it('counts pages, and only the last query of a search typed letter by letter', () => {
    const t = new Tally()
    t.route(r('home', '/latn'))
    t.route(r('read', '/latn/dn-1-1'), r('home', '/latn'))
    t.route(r('read', '/latn/dn-1-2'), r('read', '/latn/dn-1-1'))
    t.route(r('read', '/latn/dn-1-2'), r('read', '/latn/dn-1-2')) // hash only
    t.route(r('search', '/latn/search/dha', 'dha'), r('read', '/latn/dn-1-2'))
    t.route(r('search', '/latn/search/dhamma', 'dhamma'), r('search', '/latn/search/dha'))
    t.result('search', 'dha', 'none') // (an answer that came late)
    t.result('search', 'dhamma', 'ok')
    t.route(r('search', '/latn/search/dhammo', 'dhammo'), r('search', '/latn/search/dhamma'), Date.now() + 10_000) // a new search
    t.route(r('dict', '/latn/dict/sati', 'sati'), r('search', '/latn/search/dhammo'))
    expect(t.take()).toEqual({ pages: { home: 1, read: 2, search: 1, dict: 1 }, terms: [['search', 'dhamma', 'ok'], ['search', 'dhammo', ''], ['dict', 'sati', '']] })
    expect(t.take()).toBeNull()
  })
  it('takes a word typed in an Indic script for one search', () => {
    const t = new Tally()
    let now = 1000, last = r('home', '/thai')
    // วิเวก, ปฏิปทา as they are typed
    for (const q of ['vi', 'vie', 'vive', 'viveka']) { const to = r('dict', `/thai/dict/${q}`, q); t.route(to, last, now += 600); last = to }
    for (const q of ['paṭa', 'paṭi', 'paṭipa', 'paṭipada', 'paṭipadā']) { const to = r('dict', `/thai/dict/${q}`, q); t.route(to, last, now += 600); last = to }
    t.result('dict', 'viveka', 'ok')
    expect(t.take()?.terms).toEqual([['dict', 'viveka', 'ok'], ['dict', 'paṭipadā', '']])
    expect(typedOn('paṭa', 'paṭi', 60_000)).toBe(false) // later: another word
    expect(typedOn('sati', 'dukkha', 100)).toBe(false)
  })
  it('counts the texts opened and what is done with them', () => {
    const t = new Tally()
    const read = (key: string) => ({ name: 'read', path: `/latn/${key}`, params: { key } })
    t.route(read('dn-1-1'))
    t.route(read('dn-1-2'), read('dn-1-1'))
    t.route(read('dn-1-1'), read('dn-1-2'))
    t.act('gloss')
    t.act('gloss')
    expect(t.take()).toEqual({ pages: { read: 3 }, texts: { 'dn-1-1': 2, 'dn-1-2': 1 }, acts: { gloss: 2 } })
    expect(t.take()).toBeNull()
  })
  it('counts the requests to the server and the words tapped in texts', () => {
    const t = new Tally()
    t.op('meta', {})
    t.op('text', { key: 'dn-1-1' })
    t.op('text', { key: 'dn-1-2' })
    t.op('lookup', { w: 'dhammo' })
    expect(t.take()).toEqual({ ops: { text: 2, lookup: 1 }, words: ['dhammo'] })
  })
})
