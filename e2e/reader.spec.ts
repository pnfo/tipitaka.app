import { expect, test, type Page } from '@playwright/test'
import { openMenu, paraOptions } from './helpers'

/** the script picker of the menu */
async function pickScript(page: Page, code: string) {
  await (await openMenu(page)).getByTestId('script-picker').click()
  await page.getByTestId(`script-${code}`).click()
}

test.describe('reader', () => {
  test('opens a sutta at its start with breadcrumb and tree', async ({ page, isMobile }) => {
    await page.goto('/latn/dn-1-1')
    const reader = page.getByTestId('reader')
    await expect(reader.locator('.para.heading').first()).toHaveText('1. Brahmajālasuttaṃ')
    await expect(page).toHaveTitle(/Brahmajālasuttaṃ – Sīlakkhandhavaggapāḷi \| Tipiṭaka\.app/)
    await expect(page.getByTestId('load-prev')).toBeVisible() // the book starts before the sutta
    if (isMobile) await page.getByTestId('tree-toggle').click()
    await expect(page.getByTestId('tree').locator('[aria-current="page"]')).toContainText('Brahmajālasuttaṃ')
  })

  test('shows grey lines while the text of a tab is on its way', async ({ page }) => {
    await page.goto('/latn/dn-1-1')
    const reader = page.getByTestId('reader')
    await expect(reader.locator('.para.heading').first()).toHaveText('1. Brahmajālasuttaṃ')
    await expect(page.getByTestId('text-loading')).toHaveCount(0)
    // a slow connection: the next text takes a while
    let release = () => {}
    const held = new Promise<void>(r => { release = r })
    await page.route('**/api/text?*', async route => { await held; await route.continue() })
    await page.evaluate(() => { history.pushState({}, '', '/latn/dn-1-2'); dispatchEvent(new PopStateEvent('popstate')) })
    await expect(page.getByTestId('text-loading')).toBeVisible()
    await expect(reader.locator('.para')).toHaveCount(0)
    release()
    await expect(reader.locator('.para.heading').first()).toHaveText('2. Sāmaññaphalasuttaṃ')
    await expect(page.getByTestId('text-loading')).toHaveCount(0)
  })

  test('loads more text when scrolling and the previous text on request', async ({ page }) => {
    await page.goto('/latn/dn-1-1')
    const paras = page.getByTestId('reader').locator('.para')
    await expect(paras.first()).toBeVisible()
    const n = await paras.count()
    for (let i = 0; i < 8 && (await paras.count()) === n; i++) {
      await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
      await page.waitForTimeout(250)
    }
    expect(await paras.count()).toBeGreaterThan(n)
    await page.evaluate(() => window.scrollTo(0, 0))
    await page.getByTestId('load-prev').click()
    await expect(page.getByTestId('reader').locator('.para.nikaya')).toHaveText('Dīghanikāyo')
  })

  test('changes the script in the url and the text', async ({ page }) => {
    await page.goto('/latn/dn-1-1')
    await pickScript(page, 'sinh')
    await expect(page).toHaveURL(/\/sinh\/dn-1-1/)
    await expect(page.getByTestId('reader').locator('.para.heading').first()).toHaveText(/^1\. බ්\u200d?රහ්මජාලසුත්තං$/)
    await expect(page.locator('html')).toHaveAttribute('lang', 'pi-Sinh')
  })

  test('scrolls to a paragraph target and highlights search words', async ({ page }) => {
    await page.goto('/latn/dn-1-1?hl=bhikkhave#p30')
    await expect(page.locator('#p30')).toHaveClass(/target/)
    await expect(page.locator('#p30')).toBeInViewport()
    await expect(page.getByTestId('reader').locator('mark').first()).toHaveText(/bhikkhave/i)
  })

  test('shows variant readings in a popover', async ({ page }) => {
    await page.goto('/latn/dn-1-1')
    const ptr = page.getByTestId('reader').locator('.note-ptr').first()
    await ptr.click()
    await expect(page.getByRole('dialog')).toContainText('anubaddhā')
  })

  test('variant readings use the font of the script (the popover is outside the reader)', async ({ page }) => {
    await page.goto('/sinh/dn-1-1')
    await page.getByTestId('reader').locator('.note-ptr').first().click()
    const note = page.getByRole('dialog').locator('.reading')
    await expect(note).toBeVisible()
    expect(await note.evaluate(el => getComputedStyle(el).fontFamily)).toContain('pali-sinh')
  })

  test('groups list their children', async ({ page }) => {
    await page.goto('/latn/dn')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Dīghanikāya')
    await page.getByRole('link', { name: 'Sīlakkhandhavaggapāḷi' }).first().click()
    await expect(page).toHaveURL(/\/latn\/dn-1$/)
  })

  test('paragraph and heading options: link, copy, bookmark', async ({ page, context, browserName }) => {
    if (browserName === 'chromium') await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    await page.goto('/latn/dn-1-1')
    const reader = page.getByTestId('reader')
    // every paragraph, verse and heading has the options button
    await expect(reader.locator('.para')).toHaveCount(await reader.getByTestId('para-options').count())
    await paraOptions(page, reader.locator('.para.heading').first())
    const menu = page.getByTestId('para-menu')
    await menu.getByTestId('menu-link').click()
    await expect(page.getByTestId('toast')).toBeVisible()
    if (browserName === 'chromium') expect(await page.evaluate(() => navigator.clipboard.readText())).toMatch(/\/latn\/dn-1-1#p\d+$/)
    await paraOptions(page, reader.locator('.para.bodytext').nth(1)) // plain paragraphs too
    await page.getByTestId('para-menu').getByTestId('menu-bookmark').click()
    await page.goto('/latn/bookmarks')
    await expect(page.getByTestId('bookmarks').locator('li')).toHaveCount(1)
  })

  test('the options button stays while the pointer moves from the text to it', async ({ page, isMobile }) => {
    test.skip(isMobile, 'hover: desktop only')
    await page.goto('/latn/dn-1-1')
    const para = page.getByTestId('reader').locator('.para.bodytext').nth(1)
    const dots = para.locator('xpath=..').getByTestId('para-options')
    const p = (await para.boundingBox())!
    await page.mouse.move(p.x + 80, p.y + p.height / 2)
    await expect(dots).toBeVisible()
    const d = (await dots.boundingBox())!
    await page.mouse.move(d.x + d.width / 2, d.y + d.height / 2, { steps: 12 }) // through the margin
    await expect(dots).toBeVisible()
    await page.mouse.down()
    await page.mouse.up()
    await expect(page.getByTestId('para-menu')).toBeVisible()
  })

  test('numbered and unnumbered paragraphs start their text at the same place, the number at the left edge', async ({ page }) => {
    await page.goto('/latn/dn-1-1')
    const reader = page.getByTestId('reader')
    await expect(reader.locator('.para.bodytext.has-num').first()).toBeVisible()
    const x = await page.evaluate(() => {
      const textStart = (p: Element) => {
        const walker = document.createTreeWalker(p, NodeFilter.SHOW_TEXT, { acceptNode: n => n.parentElement?.closest('.num') ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT })
        const n = walker.nextNode()!
        const r = document.createRange(); r.setStart(n, 0); r.setEnd(n, 1)
        return r.getBoundingClientRect().left
      }
      const numbered = document.querySelector('[data-testid=reader] .para.bodytext.has-num')!
      const plain = document.querySelector('[data-testid=reader] .para.bodytext:not(.has-num)')!
      return { numbered: textStart(numbered), plain: textStart(plain), num: numbered.querySelector('.num')!.getBoundingClientRect().left, edge: numbered.getBoundingClientRect().left }
    })
    expect(Math.abs(x.numbered - x.plain)).toBeLessThan(2)
    expect(Math.abs(x.num - x.edge)).toBeLessThan(2)
  })

  test('unknown keys show an error', async ({ page }) => {
    await page.goto('/latn/nope-1')
    await expect(page.getByText('This page does not exist.')).toBeVisible()
  })

  test('bare keys redirect to the saved script', async ({ page }) => {
    await page.goto('/latn/dn-1-1')
    await pickScript(page, 'thai')
    await page.goto('/mn-1-1-1')
    await expect(page).toHaveURL(/\/thai\/mn-1-1-1/)
  })
})
