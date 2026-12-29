<!--
  Full text search results in the v2 layout: the matched word forms (combinations for several terms) with their
  frequency and number of texts; for the selected form the texts (suttas / chapters) with the number of hits,
  each expandable to its hits in context. Options and the selected form are in the url query.
-->
<template>
  <div>
    <div class="mb-3 flex flex-wrap items-center gap-2 text-sm" data-testid="fts-options">
      <button class="chip" :class="{ on: opt('exact') }" :title="t('Match only the word as typed, not the words that begin with it')" data-testid="opt-exact"
        @click="setOpt('exact', !opt('exact'))">{{ t('Exact word') }}</button>
      <!-- several words: a phrase, or the words near each other -->
      <template v-if="terms.length > 1">
        <div class="flex rounded-full border border-line p-0.5" role="radiogroup" :aria-label="t('How the words are found')">
          <button class="seg" :class="{ on: phrase }" role="radio" :aria-checked="phrase" data-testid="opt-phrase" @click="setOpt('mode', '')">{{ t('Exact phrase') }}</button>
          <button class="seg" :class="{ on: !phrase }" role="radio" :aria-checked="!phrase" data-testid="opt-near" @click="setOpt('mode', 'near')">{{ t('Near each other') }}</button>
        </div>
        <template v-if="!phrase">
          <label class="flex items-center gap-1 text-xs text-muted">{{ t('within') }}
            <select :value="distance" class="rounded border border-line bg-surface px-1 py-0.5 text-fg" data-testid="opt-distance" @change="setOpt('distance', ($event.target as HTMLSelectElement).value)">
              <option v-for="d in [2, 3, 5, 10, 20, 50]" :key="d" :value="d">{{ d }}</option>
            </select> {{ t('words') }}
          </label>
          <button class="chip" :class="{ on: opt('order') }" data-testid="opt-order" @click="setOpt('order', !opt('order'))">{{ t('In this order') }}</button>
        </template>
      </template>
    </div>
    <details class="mb-3 text-xs text-muted">
      <summary class="cursor-pointer">{{ t('How to search') }}</summary>
      <ul class="mt-1 list-disc space-y-0.5 pl-5">
        <li>{{ t('A word finds all its endings: dhamma → dhammo, dhammassa, dhammānaṃ… (turn on "Exact word" to match only the word).') }}</li>
        <li>{{ t('* stands for any letters anywhere: *ssa finds words ending in ssa, *dhamm* words containing dhamm. ? is one letter.') }}</li>
        <li>{{ t('Without diacritics a word matches with or without them: dhamma also finds dhammā.') }}</li>
        <li>{{ t('Several words are found as an exact phrase, or with "Near each other" within a number of words (in any order, or in this order).') }}</li>
        <li>{{ t('Type in any script.') }}</li>
      </ul>
    </details>

    <div v-if="error" class="card text-center text-muted" data-testid="fts-error">{{ error }}</div>
    <div v-else-if="loading && !res" class="space-y-2"><div v-for="i in 5" :key="i" class="h-12 animate-pulse rounded-xl bg-surface2" /></div>
    <div v-else-if="res && !res.combos.length" class="py-6" data-testid="fts-empty">
      <p class="mb-3 text-center text-muted">{{ t('No results') }}</p>
      <Suggestions class="justify-center" :words="res.suggest" to="search" />
      <p v-if="res.inexact" class="mt-3 text-center text-sm"><button class="text-link underline" data-testid="fts-inexact" @click="setOpt('exact', false)">{{ t('Without "Exact word": {0} matches', res.inexact) }}</button></p>
    </div>
    <!-- (dimmed while the next search runs) -->
    <div v-else-if="res" class="transition-opacity" :class="{ 'opacity-50': loading }" :aria-busy="loading">
      <!-- nothing was found as typed: how these were found -->
      <div v-if="res.relaxed?.length" class="card mb-3 space-y-2 text-sm" data-testid="fts-relaxed">
        <p v-for="r in res.relaxed" :key="r">{{ RELAXED[r] }}</p>
        <Suggestions :words="res.suggest" to="search" />
      </div>
      <div class="mb-2 text-sm text-muted" data-testid="fts-summary">
        <!-- (one word: the most frequent forms are listed, their numbers are complete) -->
        {{ t('{0} word forms', res.truncated && terms.length === 1 ? `${res.combos.length}+` : res.combos.length) }} · {{ t('{0} matches in {1} texts', res.total, groupsTotal) }}
        <span v-if="res.truncated && terms.length > 1"> · {{ t('the query is broad, results are limited') }}</span>
        <!-- (a word joined to ti, the quotation mark, is another word: anattāti) -->
        <template v-if="res.inexact"> · <button class="text-link underline" data-testid="fts-inexact" @click="setOpt('exact', false)">{{ t('Without "Exact word": {0} matches', res.inexact) }}</button></template>
      </div>
      <!-- narrow screens: the word forms and the texts are two tabs; choosing a form shows its texts -->
      <div v-if="tabs" class="mb-3 flex rounded-full border border-line p-0.5" role="tablist" data-testid="fts-tabs">
        <button class="seg flex-1" :class="{ on: pane === 'forms' }" role="tab" :aria-selected="pane === 'forms'" data-testid="fts-tab-forms" @click="pane = 'forms'">
          {{ t('Word forms') }} <span class="tabular-nums">{{ res.combos.length }}</span></button>
        <button class="seg flex-1" :class="{ on: pane === 'texts' }" role="tab" :aria-selected="pane === 'texts'" data-testid="fts-tab-texts" @click="pane = 'texts'">
          {{ t('Texts') }} <span class="tabular-nums">{{ groupsTotal }}</span></button>
      </div>
      <div class="md:flex md:items-start md:gap-4">
        <!-- word forms (whole: they wrap) -->
        <div v-show="!tabs || pane === 'forms'" class="mb-3 md:sticky md:top-[7.5rem] md:mb-0 md:max-h-[calc(100vh-9rem)] md:w-72 md:shrink-0 md:overflow-y-auto"
          data-testid="fts-combos">
          <div class="space-y-0.5">
            <button v-if="res.combos.length > 1" class="combo" :class="{ on: combo < 0 }" data-testid="combo-all" @click="pick('all')">
              <span class="flex-1 text-left">{{ t('All forms') }}</span><span class="tabular-nums text-muted">{{ allFreq }}</span>
            </button>
            <button v-for="c in res.combos" :key="c.id" class="combo pali" :class="{ on: combo === c.id }" data-testid="combo" @click="pick(String(c.id))">
              <span class="min-w-0 flex-1 break-words text-left">{{ c.words.map(conv).join(' … ') }}</span>
              <span class="tabular-nums text-muted" :title="t('occurrences')">{{ c.freq }}</span>
              <span class="w-10 text-right text-xs tabular-nums text-muted" :title="t('texts')">{{ c.books }}</span>
            </button>
          </div>
        </div>

        <!-- texts with hits -->
        <div v-show="!tabs || pane === 'texts'" class="min-w-0 flex-1">
          <!-- (tabs: the form shown, back to the forms) -->
          <button v-if="tabs" class="combo pali mb-2 w-full" data-testid="fts-back-forms" @click="pane = 'forms'">
            <IconBack class="h-4 w-4 shrink-0 text-muted" />
            <span class="min-w-0 flex-1 break-words text-left">{{ combo < 0 ? t('All forms') : res.combos.find(c => c.id === combo)?.words.map(conv).join(' … ') }}</span>
          </button>
          <div class="mb-2 flex items-center gap-2 text-xs text-muted">
            <span class="flex-1">{{ t('Texts') }}</span>
            <button class="chip" :class="{ on: opt('sortFreq') }" data-testid="opt-sortFreq" @click="setOpt('sortFreq', !opt('sortFreq'))">{{ t('Sort by number of hits') }}</button>
          </div>
          <ul class="divide-y divide-line rounded-xl border border-line bg-surface" data-testid="fts-groups">
            <li v-for="g in res.groups" :key="g.key" :class="`coll-${g.coll}`" data-testid="fts-group">
              <div class="flex items-center gap-2 px-3 py-2">
                <button class="flex h-6 w-6 shrink-0 items-center justify-center rounded text-muted hover:text-fg" :aria-expanded="!!open[g.key]" :aria-label="t('Show the hits')"
                  data-testid="group-expand" @click="toggle(g)">
                  <IconChevron class="h-4 w-4 transition-transform" :class="{ 'rotate-90': open[g.key] }" />
                </button>
                <span class="coll-dot" />
                <RouterLink :to="readLink(g.key, g.para)" class="min-w-0 flex-1 hover:text-primary">
                  <span class="pali block truncate font-medium">{{ conv(g.title) }}</span>
                  <span class="pali block truncate text-[0.8125rem] text-muted">{{ conv(g.path) }}</span>
                </RouterLink>
                <span class="chip py-0.5 text-xs tabular-nums">{{ g.count }}</span>
              </div>
              <div v-if="open[g.key]" class="border-t border-line bg-bg px-3 py-2" data-testid="group-hits">
                <RouterLink v-for="(h, i) in open[g.key].hits" :key="i" :to="readLink(h.key, h.para, h)" class="block rounded-lg px-2 py-1.5 hover:bg-surface2">
                  <div class="reading pali" style="font-size: 0.98rem; line-height: 1.5" v-html="snippet(h)" />
                </RouterLink>
                <button v-if="open[g.key].hits.length < g.count" class="mt-1 text-xs text-link underline" @click="moreHits(g)">{{ t('More') }}</button>
              </div>
            </li>
          </ul>
          <div v-if="groupsTotal > res.groups.length && !res.groupsTruncated" class="mt-3 text-center">
            <button class="btn" data-testid="groups-more" @click="moreGroups">{{ t('Show more texts') }} ({{ groupsTotal - res.groups.length }})</button>
          </div>
          <p v-if="res.groupsTruncated" class="mt-2 text-xs text-muted">{{ t('Only the first {0} texts are listed. Use the filters to narrow the search.', res.groups.length) }}</p>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import IconChevron from '~icons/lucide/chevron-right'
import IconBack from '~icons/lucide/arrow-left'
import { useWindowSize } from '@vueuse/core'
import { ApiError, useApi } from '@/data/api'
import type { FtsGroup, FtsHit, FtsResult } from '@/data/types'
import { useScript } from '@/composables/script'
import { useCollectionFilter } from '@/composables/filters'
import { tokenize, indexedText } from '@shared/tokenize'
import { escapeHtml } from '@shared/markup'
import { t } from '@/i18n'
import Suggestions from './Suggestions.vue'
import { countResult } from '@/composables/stats'

/** kind: the search these results are for (titles: no title was found, Search.vue) */
const props = withDefaults(defineProps<{ q: string; kind?: 'search' | 'titles' }>(), { kind: 'search' })
const route = useRoute(), router = useRouter()
const api = useApi()
const { script, conv } = useScript()


const RELAXED = computed(() => ({
  first: t('Only the first {0} words were searched.', 8),
  marks: t('Nothing was found with these diacritics. These match without them.'),
  near: t('This phrase is not in the texts. These have its words near each other.'),
}))
const opt = (k: string) => route.query[k] === '1'
const distance = computed(() => +(route.query.distance ?? 10) || 10)
const { keys: filter } = useCollectionFilter()
// several words: an exact phrase (default, as in v2) or near each other (?mode=near)
const phrase = computed(() => route.query.mode !== 'near')
// v2 showed the first (most frequent) form; ?combo=all shows every form
const combo = computed(() => (route.query.combo === 'all' ? -1 : typeof route.query.combo === 'string' && route.query.combo !== '' ? +route.query.combo : 0))
const terms = computed(() => props.q.split(/\s+/).filter(Boolean))

// narrow screens (below md): word forms | texts tabs, when there is more than one form; the texts once a form was chosen
const { width } = useWindowSize()
const tabs = computed(() => width.value < 900 && (res.value?.combos.length ?? 0) > 1)
const pane = ref<'forms' | 'texts'>(route.query.combo !== undefined ? 'texts' : 'forms')
watch(() => props.q, () => { pane.value = 'forms' })
function pick(c: string) {
  setOpt('combo', c)
  if (tabs.value) { pane.value = 'texts'; window.scrollTo({ top: 0 }) }
}

function setOpt(k: string, v: boolean | string) {
  const query = { ...route.query }
  if (v === false || v === '') delete query[k]
  else query[k] = v === true ? '1' : v
  if (k !== 'combo' && k !== 'sortFreq') delete query.combo
  router.replace({ query })
}

const res = ref<FtsResult | null>(null)
const error = ref('')
const loading = ref(false)
const GROUPS = 200 // texts listed at first, and with each "Show more texts"
const groupsTotal = computed(() => res.value?.groupsTotal ?? res.value?.groups.length ?? 0)
const open = reactive<Record<string, { hits: FtsHit[]; page: number }>>({})
const params = computed(() => {
  const many = terms.value.length > 1
  return { q: props.q, exact: opt('exact'), phrase: many && phrase.value, order: many && !phrase.value && opt('order'), distance: distance.value,
    filter: filter.value, combo: combo.value, sortFreq: opt('sortFreq'), relax: true }
})

let gen = 0
let abort: AbortController | null = null // the search that runs (none on old WebViews)
const stop = () => { abort?.abort(); abort = null }
onUnmounted(() => { gen++; stop() })
watch(params, async p => {
  for (const k of Object.keys(open)) delete open[k]
  const my = ++gen
  stop()
  if (!p.q) { res.value = null; loading.value = false; return }
  if (typeof AbortController !== 'undefined') abort = new AbortController()
  loading.value = true
  error.value = ''
  try {
    const r = await api.fts({ ...p, pageSize: 0, groups: GROUPS }, abort?.signal)
    if (my !== gen) return
    res.value = r
    countResult(props.kind, p.q, !r.combos.length ? 'none' : r.relaxed?.length || props.kind === 'titles' ? 'relaxed' : 'ok')
    if (r.groups.length === 1) toggle(r.groups[0])
  } catch (e) {
    if (my !== gen) return
    res.value = null
    error.value = e instanceof ApiError && e.code === 'too_broad' ? t('The search is too broad. Please use longer words.')
      : e instanceof ApiError && e.code === 'bad_request' ? t('Please enter a word to search.') : t('Search failed.')
  } finally { if (my === gen) loading.value = false }
}, { immediate: true, deep: true })

const allFreq = computed(() => res.value?.combos.reduce((s, c) => s + c.freq, 0) ?? 0)

async function moreGroups() {
  const my = gen, shown = res.value
  if (!shown) return
  const r = await api.fts({ ...params.value, pageSize: 0, groups: shown.groups.length + GROUPS })
  if (my === gen) res.value = r
}
async function loadHits(g: FtsGroup, page: number) {
  const r = await api.fts({ ...params.value, group: g.key, page, pageSize: 20 })
  return r.hits
}
async function toggle(g: FtsGroup) {
  if (open[g.key]) { delete open[g.key]; return }
  open[g.key] = { hits: [], page: 0 }
  open[g.key].hits = await loadHits(g, 0)
}
async function moreHits(g: FtsGroup) {
  const o = open[g.key]
  o.page++
  o.hits = o.hits.concat(await loadHits(g, o.page))
}

/** words to highlight in the reader: the hit's words, or the selected form's */
function hlOf(h?: FtsHit): string {
  if (h) {
    const toks = tokenize(h.text)
    return h.offs.map(o => toks[o]?.w).filter(Boolean).join(' ')
  }
  const cs = combo.value < 0 ? res.value?.combos.slice(0, 20) ?? [] : res.value?.combos.filter(c => c.id === combo.value) ?? []
  return [...new Set(cs.flatMap(c => c.words))].join(' ')
}
const readLink = (key: string, para: number, h?: FtsHit) => ({ name: 'read', params: { script: script.value, key }, hash: `#p${para}`, query: { hl: hlOf(h) } })

/** a window of the paragraph around the hit, matched tokens highlighted */
function snippet(h: FtsHit): string {
  const flat = indexedText(h.text)
  const toks = tokenize(h.text)
  if (!toks.length) return escapeHtml(conv(flat.slice(0, 200)))
  const set = new Set(h.offs)
  const first = Math.min(...h.offs), last = Math.max(...h.offs)
  const startTok = Math.max(0, first - 12), endTok = Math.min(toks.length - 1, last + 12)
  let out = startTok > 0 ? '… ' : ''
  let pos = toks[startTok].start
  for (let i = startTok; i <= endTok; i++) {
    const tk = toks[i]
    out += escapeHtml(conv(flat.slice(pos, tk.start)))
    const w = escapeHtml(conv(flat.slice(tk.start, tk.end)))
    out += set.has(i) ? `<mark>${w}</mark>` : w
    pos = tk.end
  }
  out += escapeHtml(conv(flat.slice(pos, endTok + 1 < toks.length ? toks[endTok + 1].start : flat.length)))
  return out + (endTok < toks.length - 1 ? ' …' : '')
}
</script>

<style scoped>
.combo { display: flex; width: 100%; align-items: center; gap: .5rem; border-radius: .5rem; border: 1px solid transparent; padding: .3rem .6rem; font-size: .95rem; text-align: left; }
.combo:hover { background: var(--c-surface2); }
.combo.on { border-color: var(--c-primary); background: var(--c-primary-soft); color: var(--c-primary); }
.combo.on .text-muted { color: inherit; }
.seg { border-radius: 9999px; padding: .15rem .75rem; font-size: .875rem; color: var(--c-muted); }
.seg.on { background: var(--c-primary-soft); color: var(--c-primary); }
</style>
