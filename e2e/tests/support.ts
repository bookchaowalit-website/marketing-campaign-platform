import { execFileSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { fileURLToPath } from 'node:url'
import { test as base, expect, type Page } from '@playwright/test'

export { expect }

/** Fails a test on any console error, uncaught error or 5xx answer that it did not announce. */
export const test = base.extend<{ allowError: (pattern: RegExp) => void }>({
  allowError: [
    async ({ page }, use) => {
      const allowed: RegExp[] = []
      const problems: string[] = []
      page.on('console', (message) => {
        if (message.type() === 'error') problems.push(`console: ${message.text()} (${message.location().url})`)
      })
      page.on('pageerror', (error) => problems.push(`uncaught: ${error.message}`))
      page.on('response', (response) => {
        if (response.status() >= 500) problems.push(`${response.status()} ${response.url()}`)
      })
      await use((pattern) => allowed.push(pattern))
      expect(problems.filter((problem) => !allowed.some((pattern) => pattern.test(problem)))).toEqual([])
    },
    { auto: true },
  ],
})

export interface Account {
  name: string
  email: string
  password: string
}

/** A made-up person at an address that can never receive mail (RFC 2606). */
export function account(name: string): Account {
  const id = randomBytes(5).toString('hex')
  return { name: `${name} ${id}`, email: `${name.toLowerCase()}-${id}@example.test`, password: randomBytes(12).toString('hex') }
}

// The API allows 10 sign-in calls a minute for one address. The tests keep to the limit.
let calls: number[] = []
export async function waitForSignInLimit() {
  calls = calls.filter((time) => Date.now() - time < 61_000)
  if (calls.length >= 9) await new Promise((resolve) => setTimeout(resolve, 61_000 - (Date.now() - calls[0])))
  calls.push(Date.now())
}

export async function signUp(page: Page, person: Account) {
  await waitForSignInLimit()
  await page.goto('/signup')
  await page.getByLabel('Full Name').fill(person.name)
  await page.getByLabel('Email').fill(person.email)
  await page.getByLabel('Password').fill(person.password)
  await page.getByRole('button', { name: 'Sign Up' }).click()
  await expect(page.getByRole('heading', { name: 'Dashboard Overview' })).toBeVisible()
}

export async function submitSignIn(page: Page, email: string, password: string) {
  await waitForSignInLimit()
  await page.goto('/login')
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill(password)
  await page.getByRole('button', { name: 'Sign In' }).click()
}

export async function signIn(page: Page, person: Account) {
  await submitSignIn(page, person.email, person.password)
  await expect(page.getByRole('heading', { name: 'Dashboard Overview' })).toBeVisible()
}

export type Session = Record<string, string>

export const session = (page: Page): Promise<Session> => page.evaluate(() => ({ ...localStorage }) as Record<string, string>)

/** Calls the API from the open page, signed in as the page is. Returns the status and the answer. */
export const callApi = (page: Page, method: string, path: string, body?: object) => page.evaluate(async ([method, path, body]) => {
  const headers = new Headers({ 'Content-Type': 'application/json' })
  headers.set('Authorization', ['Bearer', localStorage.getItem('token')].join(' '))
  const response = await fetch(path as string, { method: method as string, headers, body: body ? JSON.stringify(body) : undefined })
  return { status: response.status, data: await response.json().catch(() => null) }
}, [method, path, body] as const)

/** Continue a session of an earlier test, without another sign-in call. */
export async function resume(page: Page, saved: Session) {
  await page.goto('/login')
  await page.evaluate((values) => Object.entries(values).forEach(([key, value]) => localStorage.setItem(key, value)), saved)
}

/** The operator step of RUNBOOK.md, with the script an operator uses. */
export function makeAdmin(email: string) {
  const script = fileURLToPath(new URL('../../docker/scripts/make-admin.sh', import.meta.url))
  execFileSync('bash', [script, email], { stdio: ['ignore', 'pipe', 'inherit'] })
}

/** Open a page and wait until its data is there: nothing loading, and no answer for half a second. */
export async function openPage(page: Page, path: string) {
  let last = Date.now()
  const note = () => { last = Date.now() }
  page.on('request', note)
  page.on('response', note)
  await page.goto(path)
  await expect(page.getByRole('main')).toBeVisible()
  await expect(page.locator('[role=progressbar]:not([aria-valuenow])')).toHaveCount(0) // one with a value is a meter
  await expect(page.locator('.MuiSkeleton-root')).toHaveCount(0)
  await expect.poll(() => Date.now() - last, { intervals: [100] }).toBeGreaterThan(500)
  page.off('request', note)
  page.off('response', note)
}

/** The page itself must not scroll sideways; a wide table may scroll inside its card. */
export async function expectNoSidewaysScroll(page: Page) {
  const { content, screen, widest } = await page.evaluate(() => {
    const screen = document.documentElement.clientWidth
    const widest = [...document.querySelectorAll('body *')]
      .filter((element) => element.getBoundingClientRect().right > screen + 0.05)
      .slice(0, 8)
      .map((element) => `${element.tagName} "${element.textContent?.trim().slice(0, 40)}" to ${element.getBoundingClientRect().right.toFixed(2)}`)
    return { content: document.documentElement.scrollWidth, screen, widest }
  })
  expect(content, `wider than the screen: ${widest.join('; ')}`).toBeLessThanOrEqual(screen)
}

export async function capture(page: Page, name: string) {
  await expectNoSidewaysScroll(page)
  const folder = fileURLToPath(new URL(`../screenshots/${test.info().project.name}/`, import.meta.url))
  await page.screenshot({ path: `${folder}${name}.png`, fullPage: true, animations: 'disabled' })
}
