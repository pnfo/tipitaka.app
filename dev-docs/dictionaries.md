# Dictionaries

`npm run build:dict` writes `db/dict.db` from the dictionaries of `DICTS` (`build/dict.ts`). Each dictionary is read by an
importer (`build/dicts/*.ts`, default `v2.ts`: the v2 file `server-data/dicts/<code>.db`). Newer editions come from the
sources pinned in `data/dicts.lock`, which are downloaded into `.cache/dicts` by `npm run upstream -- --dicts`, and from
the `data/dicts/sinhala` submodule. The daily sync workflow moves the pins (`--dicts-latest`, `git submodule update
--remote`) and opens a PR when a source changed. The build reports are in `.cache/dicts/reports/<code>.tsv`.

## Sources and licences

| code | edition | importer | licence |
|---|---|---|---|
| en-dppn | Malalasekera, *Dictionary of Pāli Proper Names*, revised by Ānandajoti Bhikkhu (2025), `DPPN.json` of ancient-buddhist-texts.net | `dppn.ts` | CC BY-SA 4.0 |
| en-pts | Rhys Davids & Stede, *PTS Pali-English Dictionary*, edition of Ānandajoti Bhikkhu (2025), `PTSPED.json`, with the bold of the v2 copy (DPR / DSAL) | `pts.ts` | © PTS, CC BY-NC 3.0 |
| en-critical | *A Critical Pāli Dictionary* (a – kāreti), our copy of cpd.uni-koeln.de (2019), `server-data/dicts/en-critical.db`; headwords corrected in `data/dict-fixes/en-critical-words.tsv` | `cpd.ts` | not stated; free to search |
| en-nyanatiloka | Nyanatiloka, *Buddhist Dictionary*, as collected by DPD (1,406 entries; v2 had 893) | `nyanatiloka.ts` | © BPS, not stated |
| en-ncped | *New Concise Pali-English Dictionary* (SuttaCentral `sc-data`); replaces en-buddhadatta (settings are migrated) | `ncped.ts` | not stated |
| si-buddhadatta, si-sumangala | github.com/pnfo/pali-sinhala-dictionary (submodule) | `sinhala.ts` | — |
| th-bhumibol | v2 (from a pdf), repaired with en-pts | `thai-pts.ts` | — |
| my-23-vol | *Tipiṭaka Pāḷi-Myanmar Abhidhān*, all 25 volumes: winmetta/pali-myanmar-dictionaries release asset `tipitaka-abhidhana.db.zst` (`abhidhana` in the lock) | `myanmar.ts` | typed text: none stated (winmetta's own "public domain" decision); OCR entries CC BY-SA 4.0 (bthar-mx) |
| vi-pced, ko-pced | PCED by Alobha (`.mdx`, read by `mdx.ts`): Bửu Chơn / Tịnh Sự / Giác Nguyên Pali-Vietnamese, Korean PTS translation | `pced.ts` | not stated: **opt-in** |
| others | v2 files | `v2.ts` | — |

**Opt-in** dictionaries (`optIn` in `DICTS`, `dict.opt_in`) are not part of "all dictionaries", which is the default
setting (`settings.dicts = []`). The user has to choose them in the dictionary filter. PCED stays opt-in until its
author confirms the rights.

The PDF at `ancient-buddhist-texts.net/Reference/PTS/Pali-English-Dictionary.pdf` is the 2009 dharma.org.ru extraction
of the same DSAL text as the v2 copy, so it is not used.

## Pali-Myanmar and the breakups (`build/dicts/myanmar.ts`)
* **AB (my-23-vol), since 2026-12:** the Abhidhān has 25 volumes in 29 books (about 221,000 headwords, finished
  2023); the PCED text the v2 copy came from has only vols 1-19 (157k entries). It now comes from
  [winmetta/pali-myanmar-dictionaries](https://github.com/winmetta/pali-myanmar-dictionaries), pinned by release tag
  and sha256 in `data/dicts.lock` (`abhidhana`; a lock source can be `repo` + `release` + `asset`, and `.zst` files
  are decompressed next to the download). `--dicts-latest` moves the pin to the latest release, so the sync workflow
  picks up its corrections. Each entry has a `quality`:
  * `proofed` (180k, "typed" rather than proofread: the same typing as PCED for vols 1-19, plus vols 22, 23 and parts
    of 4/3 and 14/2) and `incomplete` (176 typed entries with a broken character);
  * `ocr` (39k: vols 14/3, 20, 21, 24, 25 and the rest of 4/3 and 14/2), tesseract OCR of the printed books by
    [bthar-mx/tipitaka-abhidhana](https://github.com/bthar-mx/tipitaka-abhidhana), **not proofread**. These start
    with `<span class="ocr-mark">OCR</span>`, which explains itself on tap (DictView). Their printed line breaks are
    joined (a hyphen at a line end is kept: it is also the dictionary's own separator).

  An entry is `headword (pos) [etymology] definition (တိပိ၊<volume>၊<page>)`, the volume as the Abhidhān cites it
  (၄က, ၁၄ခ). Vols 22-23 repeat the definition at the end of their etymology field, which is taken off. A headword with
  several spellings (ဧလ၊ဧဠ, သမစ္ဆ=သမစ္ဆက, ကာမဂုဏူပ(သဉှိတ)) gets the others as variant headwords. Headwords that are
  no Pāḷi (numbered lists of disciples, "text damaged" notes, a few with characters of an old font's private use area)
  are left out and listed in `.cache/dicts/reports/my-23-vol-skipped.tsv` (97). U+E104 of that font is ဍ္ဎ.
* **HS (my-u-hoke-sein):** the Unicode text of PCED's `pali-myanmar-uni.mdx` (via v2); winmetta's copy of it has about
  100 more headwords and was not taken.
* **AA (my-android):** joins segments of several sources (`text♦tag+text♦tag`: မြ the Abhidhān in an older wording,
  စိန် Hoke Sein, ချုပ်, ဝိ Visuddhārum). The app shows each segment on a line of its own with its source named. A
  lossy Zawgyi conversion of the app's data turned the stack ဍ္ဎ into ှ (ဝှတီတိ for ဝဍ္ဎတီတိ). A word with ှ gets
  ဍ္ဎ back when that makes it a DPD word form, which restores 191 words. Burmese words (with asat) are left alone.
* **Zawgyi leftovers:** in all three, `fixZawgyi` converts the leftovers of the Zawgyi font's kinzi (ၤ written after
  its consonant; ႋ ႌ ႍ kinzi with -i -ī -ṃ) to Unicode, with the signs in storage order: အကုၤရ → အင်္ကုရ,
  သချုႋင်း → သင်္ချိုင်း. That fixes 94 entries of HS and about 200 of AA (winmetta's AB has none left).
* **PCED's Hoke Sein is not used:** checked 2026-10-17, it adds nothing. Its "60,701 records" are about 51,000 entries
  stored twice (under a plain key and a diacritic key). Its 6,568 extra headwords are empty, and 215 of the other
  230 are our entries under broken spellings. That leaves 15 phrases.
* **Breakups:** these are the splits of the etymology brackets of the Abhidhān, from PCED's Pali Word Grammar
  (`pced-my` in `data/dicts.lock`): 150k words, with their gender. The v2 breakups had been scraped from the same
  brackets. Their `origin` held the whole bracket, with Burmese notes converted as if they were Pāḷi (the garbage
  under "Breakup"). They are only the fallback now.

## Meaning markup (`build/dicts/markup.ts`)
Meanings are html in a small vocabulary that `web/src/composables/dict.ts` `cleanMeaning` allows (DOMPurify; links
have no href):

* `<a data-dict="word" data-hom="2">`: a cross reference. DictView looks the word up; on the dictionary page it
  navigates, and in the panel it has a back button. The exact matches of the referring dictionary are highlighted.
* `<a data-ref="<key>#<paragraph>">`: a text reference, which opens the reader there.
* `<abbr data-a="SN">`: an abbreviation, explained by the dictionary's list (`dict_abbrev`, `Dict.abbrevs`) in a
  popover.
* `<span class="ed-add">`, `ed-mod`, `ed-orig`: Ānandajoti's additions, modernised wording and original spellings.
* Classes `sc` (small caps), `lnum` (line numbers, page notes), `gram` (grammar labels) and `dict-head` (the rest of
  a headword line).

`entry.hom` is the homonym number. Variant headwords are rows with `alias_of` (an empty meaning), so that a lookup
of the variant shows the entry once.

## Text references (`refs.ts`, `text-index.ts`)
References are marked when the abbreviation is part of a reference: `SN.v.112` (DPPN) and `S V 112` (PTS). They are
linked when the page exists in `db/text.db`. The PTS page markers `|P5.0112|` of the paragraphs follow the PTS
volumes for the books in `BOOK_FILES`: Vinaya, the four nikāyas, Jātaka (commentary), most commentaries, Miln,
Nett, Vibh, Kv and Pp. Books cited by verse or chapter (Dhp, Snp, Thag, Bv, Mhv, …) are not linked. DPPN's
"Ja 90" is linked through the Jātaka names of its headwords ("Akataññujātaka (Ja 90)") to the story of the same
name in the commentary, nearest its number when names repeat (two Tittirajātakas). The fixture build links only
into the fixture texts.

**Targets.** A page reference opens the paragraph where the page begins. When a section on that page is named like
the headword or a bold name of the reference's sentence, the link opens that section instead. Names may differ by up
to two letters for 6+ letters (DPPN's Bhadragaka is the Bhadraka sutta). The reason: the sutta a DPPN reference cites
usually begins partway down its first page, after the end of the previous one.

**Not linked.** DPPN cites MN-a in the Aluvihāra edition and AN-a, Ap-a, Bv-a, Cp-a, Thag-a (and SN-a) in the SHB
edition. Their pages are not the PTS pages of the texts, so these references show the abbreviation only.

**Measured by `npm run ref-check`** (an AI check of a random sample; Opus reads the context and the cited page,
see `db/ref-check.md`). Before these fixes, the cited thing was on the opened page for:
* PTS: 96% of links;
* BB: 94%;
* DPPN: 76%. The losses were mostly the other editions above. Some references are wrong in DPPN itself: SN.iv.228
  for the Uruvelakappa sermon is SN.v.228.

## PTS: bold restored, abbreviation slips (`pts.ts`)
Ānandajoti's edition writes out the abbreviations, modernises the references, uses Unicode Greek and fixes the OCR
errors, but it has much less bold than the print. Each entry is paired with its entry in the v2 copy (headword,
homonym, then the folded headword: 16,015 of 16,346). Their words are aligned (`diff.ts`, Myers), and a word that is
bold in the v2 copy becomes bold, giving 22,061 bold runs.

Fixes and checks:
* "past participle 57" is written back as "pp. 57" (pages, 24 cases).
* The Greek font slips of the edition are corrected: ϛ→ς, ϧ→θ, ϕ→φ, ϖ→ω, ϙ→ρ, ϻ→μ, and Gothic ϸ→þ.
* The report lists the remaining doubts:
  * `expansion?`: an abbreviation that may have been written out wrongly, e.g. "derc" → "derived".
  * `unmatched-bold`: bold words that were not placed.
  * `new-only` / `old-only`: entries that only one edition has.

## Pali-Thai repair (`thai-pts.ts`)
1. **Mechanical fixes:**
   * The private-use glyphs of the pdf fonts (U+F700–F71A → ฐ ญ ํ …).
   * นํ้า → น้ำ, and ํา → ำ in Thai words.
   * Doubled tone marks.
   * `‚…‛` → “…”.
   * A lone pinthu + nikhahit → °.
2. **Pinthu followed by a vowel** (always wrong):
   * In Thai words (which have tone marks), the pinthu is dropped.
   * In Pāli words, the repair is made only when exactly one candidate gives a word of the English PTS entry or a
     DPD word form. The candidates are a missing consonant (ปติฏฺาสิ), a vowel written before its consonant
     (เสฏฺิฐี), or a stray pinthu.
3. **Greek of the etymologies:** the Greek is garbled ("Gr. Xqeoc") or lost. It is taken from the English homonym
   with the most cognates in common, aligning the Latin-script words of both entries.
4. **Manual fixes:** `data/dict-fixes/th-bhumibol.tsv` (word, from, to) is applied last.

61 places are still left (report `gap`). Missing tone marks (เปลียน for เปลี่ยน) cannot be found this way.

## AI revision of the Pali-Thai PTS (`scripts/dict-ai.ts`, `build/dicts/thai-ai*.ts`)
The repaired BB text is revised against the English PTS 2025 by Claude on the plan usage (`claude -p`, the shared
runner `scripts/lib/claude.ts`; every call cached in `.cache/dict-ai`, runs resumable):

* **System prompt:** `data/dict-ai/th-pts-style.md`. It holds the task rules (keep BB's correct wording, correct,
  add what is missing in `<span class="ai-add">`, translate missing homonyms, put misfiled BB entries in "others"),
  the markup, Thai-script Pāḷi, and BB's grammar, etymology and reference conventions. These were mined from the
  paired entries.
* **A job is a headword:** all English homonyms with all BB entries of it, or a BB entry the English lacks.
  * Small jobs are batched (up to about 3,500 characters).
  * English entries over 12k characters go in parts cut before compounds.
  * `src` hashes the sources: when one changes, the stored result is stale and the build falls back to the repaired
    BB.
* **`npm run dict:ai -- pilot`:** a stratified sample of 60, Sonnet against Opus, judged blind by Opus →
  `db/dict-ai/pilot-r<N>.md`.
  * The gate: Sonnet's mean is at least Opus's mean minus 0.25, and its major-error rate is no more than Opus's
    plus 3 points.
  * If Sonnet fails, the prompt is revised and Sonnet runs again (rounds 1–2, against Opus's round-0 output).
  * If it still fails, Opus does the run.
* **`npm run dict:ai -- run --model <m>`:** writes `data/dict-ai/th-bhumibol.jsonl` (committed).
  * Results that fail the checks (`thai-ai-check.ts`: BB text kept, English references present, Thai-script Pāḷi
    known, no garbling) are asked again of Opus.
  * Report: `db/dict-ai/run-report.md`.
* **`npm run dict:ai -- spot`:** an Opus review of a random sample of the stored results → `db/dict-ai/spot.md`.
* **In the app:** passages translated by AI carry a small "AI" mark that explains them on tap. BB's references
  (ชา.1/9) are tap-to-explain and link into the reader (`THAI_BOOKS` in `refs.ts`).

### Pilot (2026-10-16, 60 headwords, Opus judging blind; scores 1–5, major = entries with at least one major error)
| round | prompt change | Sonnet | Opus (round 0) |
|---|---|---|---|
| 0 | first prompt | 4.06, 68% major | 4.56, 35% major |
| 1 | working method: copy BB verbatim where it is right, `ai-add` every addition, Pāḷi letter table, reference rules | 4.28, 53% | 4.53, 40% |
| 2 | check every BB gloss's meaning and spelling against the English, smaller batches | 4.32, 57% | 4.49, 40% |

**Where Sonnet stands after round 2:**
* It matches Opus on short, garbled and BB-only entries.
* Fidelity to BB is higher than Opus's (4.65 against 3.97).
* It stays behind on long and truncated entries, on accuracy and on Pāḷi spelling: it keeps more of BB's wrong glosses and
  misspellings.

The gate failed in every round, so the run uses **Opus** with the round-2 prompt. Opus's main fault in the pilot was
needless rewording of BB, which the round-1/2 rules address.

**Scale:** at pilot rates, the whole dictionary is about 2,300 Opus calls, about 20M input and 13M output tokens.

### The run (2026-10-16 to 10-24)
* **Coverage:** all 16,629 headwords were done with Opus (round-2 prompt) in five session windows, giving 17,495 BB
  entries, 1,209 of them new headwords.
* **Checks:** `npm run dict:ai -- check` (no calls) flags 534. The flagged entries:
  * 412 keep less than 60% of BB's text;
  * 119 have Latin-letter words, mostly titles and botanical names;
  * 3 miss English references.
  See `db/dict-ai/check-report.md`.
* **Opus spot check, 100 random headwords:** mean 4.76, 11 with a major error (formatting 4, reference 3, style 3).
* **Opus spot check, 40 entries keeping < 60% of BB (`spot --kept`):** mean 4.72, 7 with a major error. The rewrites
  were mostly justified.
* **Fix run (`dict:ai -- fix`, 2026-10-24):**
  * **Input:** the 424 headwords the checks or the spot checks flagged. The Latin-word flags are left out: they are
    etymologies, scholars and titles.
  * **Process:** Opus revised its earlier revision, given the findings. A blind A/B review (`th-judge-ab`) kept the
    better of the two.
  * **Result:** 382 replaced, 42 kept; review score 4.52 → 4.88 (`db/dict-ai/fix-report.md`).
  * **"[0]" findings:** the review prompt now says that [n] and (a) are its own labels. The "[0]" formatting findings
    of the first spot check came from them.
* **Low "kept" ratio:** many BB entries run on into the next headword (an extraction fault). The revision rightly
  drops that text, which lowers the ratio. The build leaves out an "others" entry whose text its own headword already
  has (211).
* **Reference abbreviations:** the build normalises the variants of BB's book abbreviations (`normalizeThaiRefs`):
  ทาฐา./ทา.ว./ทา.วิ. → ทา.วํ., ปญฺจ.ที./ปญ.ที./ปัญ.ที. → ปญฺ.ที., ธา.มา. → ธา.ม.
* **Headword slips:**
  * BB (v2) headwords with junk ("jayati.", "anussuta<sup>1 </sup>", "ja paka", "kaḷimbaka หรือ ...") are mapped in
    `data/dict-fixes/th-bhumibol-words.tsv` (raw → headword, `-` = a stray piece, left out).
  * The English PTS 2025 headwords lose a trailing `:.;)`, stray carons and breves, and a bracketed ending
    (`cleanHead`). A bold page number that the source took for a headword ("499") is joined to the entry before.
  * After a rename: `dict:ai -- run --model opus` (the stale headwords), then `dict:ai -- jobs --prune`.
* **Gemini comparison (`dict:ai -- compare`, GEMINI_API_KEY, 2026-10-24):**
  * **Setup:** gemini-4-argon translated 30 pilot headwords with the same prompt. Both Opus and Gemini judged the
    pairs blind against the stored Opus results.
  * **Opus as judge:** Opus 4.66 vs Gemini 4.45; Opus better 15 times, Gemini 9.
  * **Gemini as judge:** Opus 4.88 vs Gemini 4.67; Opus better 16 times, Gemini 6.
  * **Main difference:** Gemini more often kept a wrong BB rendering (28 mistranslation findings to Opus's 7).
  * **Cost:** about $1.10 in all, ~$0.02 per headword to translate. Opus stays.
* **Broken Thai characters (fixed 2026-10-24):**
  * **° with an ending:** BB's "°ํ / °ี / °ู" (°ṃ, °ī, °ū) are a Thai mark with no letter to sit on, so the result
    shows a box. They are written out from the headword: วิหารํ กปฺเปติ, นวมี. Optional letters in brackets are written
    as two forms: โอสฺสชติ, โอสฺสชฺชติ.
  * **"�" characters:** a few came from `scripts/lib/claude.ts`, which decoded the CLI's output per chunk (a chunk can
    end inside a Thai character). It now uses setEncoding('utf8').
  * **Check:** `checkThai` reports both ("Thai mark without a letter", "broken character").
* **Other Thai dictionaries (v2 data):** `build/dict.ts` applies `data/dict-fixes/<code>.tsv` (word, from, to) and
  `<code>-words.tsv` (raw headword → headword, `-` = left out) to a dictionary without its own importer.
  * **th-etipitaka:** 21 text fixes and 21 headwords. The text fixes are mostly a space before a mark ("โสตุ ํ" →
    โสตุํ); a mark named on its own is written on a dotted circle (◌ํ). The headwords had Thai letters in them
    ("kākaบāda" → kākapāda).
  * **th-thaiware:** 19 headwords plus one left out.
  * **th-dhamma-cheti-2:** 3 fixes (a lost ย).
  * **Result:** no Thai dictionary has a mark without a letter or a "�".
