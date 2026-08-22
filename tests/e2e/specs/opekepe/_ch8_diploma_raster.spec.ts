import { test, expect } from '@playwright/test'
import { writeFileSync, mkdirSync } from 'node:fs'
import path from 'node:path'
import { execSync } from 'node:child_process'
import { loginAs } from '../support/keycloak'

const OUT = '/home/papadooo/Documents/chapter8-screenshots'
const AFM = '900000392'

test('rasterize Evangelia diploma from Προβολή blob', async ({ browser }) => {
  test.setTimeout(60_000)
  const ctx = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    baseURL: 'http://localhost:8175',
  })
  const op = await ctx.newPage()
  await loginAs(op, 'opekepe')
  await op.goto('/admin/registration-requests')
  await expect(op.getByText(AFM)).toBeVisible({ timeout: 20_000 })
  const row = op.locator('tr', { hasText: AFM })
  await row.getByRole('button', { name: 'Προβολή' }).click()
  await expect(op.getByRole('heading', { name: /Πτυχίο νέου γεωργού/ })).toBeVisible({ timeout: 10_000 })
  const obj = op.locator("object[type='application/pdf']")
  await expect(obj).toBeVisible({ timeout: 10_000 })
  const b64 = await op.evaluate(async () => {
    const el = document.querySelector("object[type='application/pdf']") as HTMLObjectElement | null
    if (!el?.data) throw new Error('no blob')
    const r = await fetch(el.data)
    const buf = await r.arrayBuffer()
    const bytes = new Uint8Array(buf)
    let s = ''
    for (let i = 0; i < bytes.length; i++) s += String.fromCharCode(bytes[i])
    return btoa(s)
  })
  mkdirSync(OUT, { recursive: true })
  const pdfPath = path.join(OUT, 'diploma-900000392.pdf')
  writeFileSync(pdfPath, Buffer.from(b64, 'base64'))
  execSync(`pdftoppm -png -f 1 -l 1 -r 150 ${pdfPath} /tmp/eva-dip`)
  execSync(`cp /tmp/eva-dip-1.png ${path.join(OUT, '02-young-05-diploma-page.png')}`)
  await ctx.close()
})
