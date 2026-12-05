import { describe, expect, it } from 'vitest'
import { abhidhanaMeaning, androidSegments, etymologyOnly, fixHa, fixZawgyi, headSpellings, isPaliHead, paliHead, joinOcrLines, splitsOf, volumeMy } from './myanmar'

describe('my-android', () => {
  const known = (w: string) => ['vaḍḍhati', 'vaḍḍhana', 'ruhati'].includes(w)
  it('restores ဍ္ဎ that became ှ, only when that makes a Pāḷi word', () => {
    expect(fixHa('ကမလေ ရုဟတိ ဝှတီတိ-ရောဟိဏီ ဝှန', known)).toEqual({ text: 'ကမလေ ရုဟတိ ဝဍ္ဎတီတိ-ရောဟိဏီ ဝဍ္ဎန', fixed: 2 })
    expect(fixHa('ဝှက် မှန်', known).fixed).toBe(0) // Burmese words
  })
  it('converts the Zawgyi kinzi', () => {
    expect(fixZawgyi('(အဂ္ဂ+အကုၤရ) အဂုၤလိ-က').text).toBe('(အဂ္ဂ+အင်္ကုရ) အင်္ဂုလိ-က')
    expect(fixZawgyi('အဂ ႍ').text).toBe('အင်္ဂံ')
    expect(fixZawgyi('သချုႋင်း').text).toBe('သင်္ချိုင်း') // cemetery: the i after the medial, before the u
    expect(fixZawgyi('စကြ ႍမ').text).toBe('စင်္ကြံမ')
  })
  it('puts the source segments on lines of their own, named', () => {
    expect(androidSegments('ထီ ။ က♦မြ+ (ဣ) နွားမ။♦စိန်')).toBe(
      'ထီ ။ က <span class="lnum">(တိပိဋက ပါဠိ-မြန်မာ အဘိဓာန်)</span><br>(ဣ) နွားမ။ <span class="lnum">(ဦးဟုတ်စိန်)</span>')
  })
})

describe('breakups (PCED Pali Word Grammar)', () => {
  it('keep the splits of the word', () => {
    expect(splitsOf('rohiṇī', 'ruha+ṇī+inī. na- ṇa-pru. tamale ruhati vaḍḍhatīti rohiṇī.')).toEqual(['ruha+ṇī+inī'])
    expect(splitsOf('cūḷakammavibhaṅga', 'cūḷa+kammavibhaṅga')).toEqual(['cūḷa+kammavibhaṅga'])
    expect(splitsOf('rohiṇī', 'kamma+vipākassa+ca')).toEqual([])
  })
})

describe('my-23-vol (winmetta Abhidhān)', () => {
  it('cites the volumes as the Abhidhān does', () => {
    expect(volumeMy('01')).toBe('၁')
    expect(volumeMy('4a')).toBe('၄က')
    expect(volumeMy('14')).toBe('၁၄')
    expect(volumeMy('14c')).toBe('၁၄ဂ')
    expect(volumeMy('25')).toBe('၂၅')
  })
  it('joins the printed lines of OCR text', () => {
    expect(joinOcrLines('နှိပ်စက်-\nညှဉ်းဆဲ-တတ်ကုန်၏။ အထက်ပုဒ်ကြည့်။')).toBe('နှိပ်စက်-ညှဉ်းဆဲ-တတ်ကုန်၏။ အထက်ပုဒ်ကြည့်။')
    expect(joinOcrLines('ဗန္ဓု။\nအန္တကော')).toBe('ဗန္ဓု။ အန္တကော')
    expect(joinOcrLines('မာရ်\nနတ်\n(၂) က\n\nခ')).toBe('မာရ်နတ် (၂) က\n\nခ')
  })
  it('keeps Pāḷi headwords only', () => {
    expect(isPaliHead('အဗ္ဘတ္ထင်္ဂတ')).toBe(true)
    expect(isPaliHead('စာပျက်နေ၍ မမြင်ရပါ။')).toBe(false)
    expect(isPaliHead('၃။ အရှင်မဟာမောဂ္ဂလာန်၊')).toBe(false)
    expect(paliHead('ကိံ ကာရဏ')).toBe('ကိံကာရဏ')
  })
  it('reads the spellings of a headword', () => {
    expect(headSpellings('ဧလ၊ ဧဠ')).toEqual(['ဧလ', 'ဧဠ'])
    expect(headSpellings('သမစ္ဆ=သမစ္ဆက')).toEqual(['သမစ္ဆ', 'သမစ္ဆက'])
    expect(headSpellings('သမန္တာ-သမန္တေန')).toEqual(['သမန္တာ', 'သမန္တေန'])
    expect(headSpellings('သမပေက္ခန-ဏ')).toEqual(['သမပေက္ခန'])
    expect(headSpellings('ကာမဂုဏူပ(သဉှိတ)')).toEqual(['ကာမဂုဏူပ', 'ကာမဂုဏူပသဉှိတ'])
    expect(headSpellings('ပါပဗလ721')).toEqual(['ပါပဗလ'])
    expect(headSpellings('၃။ အရှင်မဟာမောဂ္ဂလာန်၊')).toEqual([])
  })
  it('takes the repeated definition off the etymology (vols 22-23)', () => {
    expect(etymologyOnly('[သိက္ခ + အ + ဤ] (၁) ကျင့်-ပြီ။ (၂) သင်ယူ- လေ့ကျင့်-ပြီ။', '(၁) ကျင့်-ပြီ။\n\n(၂) သင်ယူ-လေ့ကျင့်-ပြီ။')).toBe('[သိက္ခ + အ + ဤ]')
    expect(etymologyOnly('သိက္ခ + အ', '(၁) ကျင့်')).toBe('သိက္ခ + အ')
    expect(abhidhanaMeaning({ headword: 'သိက္ခိ', pos: null, etymology: '[သိက္ခ + အ] နိရုတ္တိ။ (၁) ကျင့်။', definition_text: '(၁) ကျင့်။', volume_code: '23', printed_page: 5, quality: 'proofed' }))
      .toBe('သိက္ခိ [သိက္ခ + အ] နိရုတ္တိ။ (၁) ကျင့်။ <span class="lnum">(တိပိ၊၂၃၊၅)</span>')
  })
  it('writes an entry with its place in the books, OCR marked', () => {
    expect(abhidhanaMeaning({ headword: 'အကမ္မ', pos: 'န', etymology: 'န+ကမ္မ', definition_text: 'မပြုလုပ်ခြင်း။\n\n(က) <x>', volume_code: '01', printed_page: 24, quality: 'proofed' }))
      .toBe('အကမ္မ (န) [န+ကမ္မ] မပြုလုပ်ခြင်း။<br>(က) &lt;x&gt; <span class="lnum">(တိပိ၊၁၊၂၄)</span>')
    expect(abhidhanaMeaning({ headword: 'ပမတ္တဗန္ဓု', pos: 'ပု', etymology: 'ပမတ္တ + ဗန္ဓု။', definition_text: 'ဓါန်။၄၂-၃။] (၁) မာရ်\nနတ်။', volume_code: '14b', printed_page: 3, quality: 'ocr' }))
      .toBe('<span class="ocr-mark">OCR</span>ပမတ္တဗန္ဓု (ပု) [ပမတ္တ + ဗန္ဓု။ ဓါန်။၄၂-၃။] (၁) မာရ်နတ်။ <span class="lnum">(တိပိ၊၁၄ခ၊၃)</span>')
  })
})
