import { expect, test } from '@playwright/test'
import { paraOptions } from './helpers'

test.describe('tabs and columns (v2 tab views)', () => {
  test('commentary alongside: columns with linked scrolling, switching to tabs, closing', async ({ page, isMobile }) => {
    test.skip(isMobile, 'columns need a wide screen')
    await page.goto('/latn/dn-1-1')
    await paraOptions(page, page.getByTestId('reader').locator('.para.heading').first())
    await page.getByTestId('menu-alongside').first().click()
    const cols = page.getByTestId('columns').getByTestId('column')
    await expect(cols).toHaveCount(2)
    await expect(cols.nth(1)).toContainText('Brahmajālasuttavaṇṇanā')
    // the columns have their own headers: no tab strip, the list of open texts is in the last column's header
    await expect(page.getByTestId('tab')).toHaveCount(0)
    await expect(cols.nth(1).getByTestId('tabs-list')).toBeVisible()
    await expect(cols.nth(0).getByTestId('tabs-list')).toHaveCount(0)
    await cols.nth(1).getByTestId('tabs-list').click()
    await expect(page.getByTestId('tabs-list-item')).toHaveCount(2)
    await expect(page.getByTestId('tabs-list-item').nth(1)).toContainText('Brahmajālasuttavaṇṇanā') // names, not keys
    await page.getByTestId('view-tabbed').click()
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('columns')).toHaveCount(0)
    await expect(page.getByTestId('reader')).toBeVisible()
    await expect(page.getByTestId('tab')).toHaveCount(2)
    await page.getByTestId('tab').nth(1).click()
    await expect(page).toHaveURL(/atta-dn-1-1/)
    await page.getByTestId('tab-close').nth(1).click()
    await expect(page.getByTestId('tab')).toHaveCount(1)
    await expect(page).toHaveURL(/\/latn\/dn-1-1/)
  })

  test('in the tabs view links open new tabs, the same text is not opened twice', async ({ page }) => {
    await page.goto('/latn/settings')
    await page.getByTestId('tabview-tabbed').click()
    await page.goto('/latn/dn-1-1')
    await page.goto('/latn/dn-1-2')
    await expect(page.getByTestId('tab')).toHaveCount(2)
    await page.goto('/latn/dn-1-1')
    await expect(page.getByTestId('tab')).toHaveCount(2)
    await expect(page.getByTestId('tab').first()).toHaveAttribute('aria-selected', 'true')
    // the list of open texts: switch and close the others
    await page.getByTestId('tabs-list').click()
    await expect(page.getByTestId('tabs-list-item')).toHaveCount(2)
    await page.getByTestId('tabs-list-item').nth(1).click()
    await expect(page).toHaveURL(/dn-1-2/)
    await page.getByTestId('tabs-list').click()
    await page.getByTestId('close-other-tabs').click()
    await expect(page.getByTestId('tab')).toHaveCount(1)
    await page.goto('/latn/dn-1-1')
    await expect(page.getByTestId('tab')).toHaveCount(2)
    // tabs survive a reload
    await page.reload()
    await expect(page.getByTestId('tab')).toHaveCount(2)
    // single view keeps one text
    await page.goto('/latn/settings')
    await page.getByTestId('tabview-single').click()
    await page.goto('/latn/dn-1-2')
    await expect(page.getByTestId('tab-bar')).toHaveCount(0)
  })

  test('long titles: a tab ends in … and does not run into the next one; a tree title is one line, whole, the tree scrolls sideways', async ({ page, isMobile }) => {
    await page.goto('/latn/settings')
    await page.getByTestId('tabview-tabbed').click()
    await page.goto('/latn/dn-1-1')
    await page.goto('/latn/dn-1-2')
    await expect(page.getByTestId('tab')).toHaveCount(2)
    // every title becomes long (the titles of the test texts are short): wide letter spacing, and spaces to break at
    await page.addStyleTag({ content: '[data-testid="tab"] .pali, [data-testid="tree"] a { letter-spacing: 1.5em; word-spacing: 2em }' })
    const tabs = await page.getByTestId('tab').evaluateAll(els => els.map(el => {
      const box = el.getBoundingClientRect(), close = el.querySelector('[data-testid="tab-close"]')!.getBoundingClientRect()
      const title = el.querySelector('.pali')!
      return { left: box.left, right: box.right, closeRight: close.right, cut: title.scrollWidth > title.clientWidth }
    }))
    for (const [i, tb] of tabs.entries()) {
      expect(tb.cut, 'the title is cut').toBe(true)
      expect(tb.closeRight, 'the close button is inside its tab').toBeLessThanOrEqual(tb.right + 0.5)
      if (i > 0) expect(tb.left, 'a tab starts where the one before ends').toBeGreaterThanOrEqual(tabs[i - 1].right - 0.5)
    }
    if (isMobile) await page.getByTestId('tree-toggle').click()
    const tree = page.getByTestId('tree')
    const rows = await tree.locator('a').evaluateAll(els => els.map(el => {
      const cs = getComputedStyle(el)
      return { lines: (el.getBoundingClientRect().height - parseFloat(cs.paddingTop) - parseFloat(cs.paddingBottom)) / parseFloat(cs.lineHeight),
        whole: el.scrollWidth <= el.clientWidth, text: el.textContent!.trim() }
    }))
    expect(rows.length).toBeGreaterThan(3)
    for (const r of rows) {
      expect(r.lines, `${r.text} is one line`).toBeLessThan(1.5)
      expect(r.whole, `${r.text} is not cut`).toBe(true)
    }
    // the long titles are reached by scrolling the tree sideways; the page itself does not get wider
    const [sw, cw] = await tree.evaluate(el => [el.scrollWidth, el.clientWidth])
    expect(sw).toBeGreaterThan(cw)
    await tree.evaluate(el => { el.scrollLeft = el.scrollWidth })
    expect(await tree.evaluate(el => el.scrollLeft)).toBeGreaterThan(0)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
  })
})
