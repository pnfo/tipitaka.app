import { expect, test } from '@playwright/test'
import { wordPoint } from './helpers'

test.describe('dictionary', () => {
  test('tapping a word looks it up (DPD + dictionaries)', async ({ page }) => {
    await page.goto('/latn/dn-1-1')
    await expect(page.getByTestId('reader').locator('.para.bodytext').first()).toBeVisible()
    const at = await wordPoint(page, 'Evaṃ')
    await page.mouse.click(at.x, at.y)
    const panel = page.getByTestId('study-panel')
    await expect(panel).toBeVisible()
    await expect(panel.getByTestId('dict-word')).toHaveText(/evaṃ/i)
    await expect(panel.getByTestId('dpd-head').first()).toBeVisible()
    await panel.getByTestId('panel-close').click()
    await expect(panel).toBeHidden()
  })

  test('dictionary page for a typed word', async ({ page }) => {
    await page.goto('/latn/dict/dhamma')
    await expect(page.getByTestId('dict-word')).toHaveText('dhamma')
    await expect(page.getByTestId('dpd-head').first()).toContainText('dhamma')
    await page.getByTestId('dpd-head').first().locator('button').click()
    await expect(page.getByTestId('dpd-head').first()).toContainText('√dhar')
  })

  test('rich entries: abbreviations, editorial marks, cross and text references (DPPN)', async ({ page }) => {
    await page.goto('/latn/dict/ambaṭṭha')
    const entry = page.locator('[data-testid=dict-entry][data-dict-code=en-dppn]').first()
    await expect(entry).toBeVisible()
    // abbreviation and editorial mark popovers (tap, not only hover)
    await entry.locator('abbr[data-a=DN]').first().click()
    await expect(page.getByTestId('dict-tip')).toContainText('Dīgha')
    await page.keyboard.press('Escape')
    await entry.locator('.ed-mod').first().click()
    await expect(page.getByTestId('dict-tip')).toContainText('Modernised')
    await page.keyboard.press('Escape')
    // a cross reference looks the name up; back returns
    await entry.locator('a[data-dict="pokkharasādi"]').first().click()
    await expect(page.getByTestId('dict-word')).toHaveText('pokkharasādi')
    await expect(page.locator('.dict-focus[data-dict-code=en-dppn]')).toBeVisible()
    await page.goBack()
    await expect(page.getByTestId('dict-word')).toHaveText('ambaṭṭha')
    // a text reference opens the paragraph (the page number, not the abbreviation)
    const ref = page.locator('[data-testid=dict-entry][data-dict-code=en-dppn] a[data-ref="dn-1-3#369"]').first()
    const box = (await ref.boundingBox())!
    await ref.click({ position: { x: box.width - 3, y: box.height / 2 } })
    await expect(page).toHaveURL(/\/latn\/dn-1-3#p369$/)
    await expect(page.getByTestId('reader')).toBeVisible()
  })

  test('PTS: the bold of the print and Unicode Greek', async ({ page }) => {
    await page.goto('/latn/dict/visati')
    const entry = page.locator('[data-testid=dict-entry][data-dict-code=en-pts]').first()
    await expect(entry.locator('b').first()).toHaveText('viś')
    await expect(entry).toContainText('οἰκέω')
  })

  test('optional dictionaries are not part of "all"', async ({ page }) => {
    await page.goto('/latn/dict/dhamma')
    await page.getByTestId('dict-filter').click()
    await expect(page.getByTestId('dict-en-pts')).toBeChecked()
    await expect(page.getByTestId('dict-vi-pced')).not.toBeChecked()
  })

  test('tapping a word without DPD chosen shows no DPD', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('tipitaka.app-settings-3', JSON.stringify({ dicts: ['en-pts', 'en-ncped'] })))
    await page.goto('/latn/dn-1-1')
    await expect(page.getByTestId('reader').locator('.para.bodytext').first()).toBeVisible()
    const at = await wordPoint(page, 'Evaṃ')
    await page.mouse.click(at.x, at.y)
    const panel = page.getByTestId('study-panel')
    await expect(panel.getByTestId('dict-word')).toHaveText(/evaṃ/i)
    await expect(panel.getByTestId('dict-entry').first()).toBeVisible()
    await expect(panel.getByTestId('dpd-head')).toHaveCount(0)
  })

  test('the abbreviation of a dictionary explains it', async ({ page }) => {
    await page.goto('/latn/dict/ambaṭṭha')
    await page.locator('[data-testid=dict-entry][data-dict-code=en-dppn] [data-testid=dict-chip]').first().click()
    await expect(page.getByTestId('dict-tip')).toContainText('Proper Names')
    await expect(page.getByTestId('dict-tip')).toContainText('Malalasekera')
  })

  test('Thai references (BB notation) explain the book and open the text', async ({ page }) => {
    await page.goto('/latn/dict/sannipatita')
    const entry = page.locator('[data-testid=dict-entry][data-dict-code=th-bhumibol]').first()
    await entry.locator('abbr[data-a="ที."]').first().click()
    await expect(page.getByTestId('dict-tip')).toContainText('ทีฆนิกาย')
    await page.keyboard.press('Escape')
    const ref = entry.locator('a[data-ref="dn-1-1-1#6"]')
    const box = (await ref.boundingBox())!
    await ref.click({ position: { x: box.width - 3, y: box.height / 2 } })
    await expect(page).toHaveURL(/\/latn\/dn-1-1-1#p6$/)
  })

  test('the dictionaries in the interface language come first', async ({ page }) => {
    await page.goto('/latn/dict/sannipatita')
    await expect(page.getByTestId('dict-section-rest')).toBeVisible()
    await expect(page.getByTestId('dict-section-own')).toHaveCount(0) // English
    await page.addInitScript(() => localStorage.setItem('tipitaka.app-settings-3', JSON.stringify({ script: 'latn', uiLang: 'th' })))
    await page.reload()
    const own = page.getByTestId('dict-section-own')
    await expect(own.locator('[data-dict-code=th-bhumibol]').first()).toBeVisible()
    await expect(own.locator('[data-dict-code^=en-]')).toHaveCount(0)
    const ids = await page.locator('[data-testid^=dict-section-], [data-testid=dict-dpd-section]').evaluateAll(els => els.map(e => (e as HTMLElement).dataset.testid))
    expect(ids[0]).toBe('dict-section-own')
    expect(ids).toHaveLength(new Set(ids).size)
  })

  test('a very long entry is folded', async ({ page }) => {
    await page.goto('/latn/dict/dhamma')
    const more = page.getByTestId('dict-unfold')
    await expect(more.first()).toBeVisible()
    const n = await more.count()
    await more.first().click()
    await expect(more).toHaveCount(n - 1)
  })

  test('a text opened right after typing keeps its paragraph', async ({ page }) => {
    await page.goto('/latn/dict/ambaṭṭha')
    const ref = page.locator('[data-testid=dict-entry][data-dict-code=en-dppn] a[data-ref="dn-1-3#369"]').first()
    await expect(ref).toBeVisible()
    // typed, and the link followed before the search as you type begins
    await page.locator('main input').first().fill('ambaṭṭhassa')
    await ref.evaluate(el => (el as HTMLElement).click())
    await expect(page.getByTestId('reader')).toBeVisible()
    await page.waitForTimeout(700)
    expect(page.url()).toMatch(/\/latn\/dn-1-3#p369$/)
  })

  test('unknown words', async ({ page }) => {
    await page.goto('/latn/dict/xqzzv')
    await expect(page.getByTestId('dict-empty')).toBeVisible()
    await page.getByTestId('dict-to-search').click()
    await expect(page).toHaveURL(/\/latn\/search\/xqzzv/)
  })

  test('a typed inflected form has its analysis, a misspelled word suggestions', async ({ page }) => {
    await page.goto('/latn/dict/dhammassa')
    await expect(page.getByTestId('dict-view')).toContainText('dhamma')
    await expect(page.getByTestId('dict-view')).toContainText('DPD')
    await page.goto('/latn/dict/dhmma')
    await page.getByTestId('suggestion').filter({ hasText: /^dhamma$/ }).click()
    await expect(page.getByTestId('dict-word')).toHaveText('dhamma')
    await expect(page.getByTestId('dict-entry').first()).toBeVisible()
  })
})
