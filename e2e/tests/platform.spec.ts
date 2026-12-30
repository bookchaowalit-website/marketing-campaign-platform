// The way of a new customer through the running platform: web, Go API, Python API and PostgreSQL.
import {
  account, callApi, capture, expect, expectNoSidewaysScroll, makeAdmin, openPage, resume, session, signIn, signUp, submitSignIn, test, type Session,
} from './support'

test.describe.configure({ mode: 'serial' })

const first = account('Anan')
const second = account('Benja')
const campaign = `Rainy season ${first.name}`
const reader = account('Reader')
let firstSession: Session
let campaignId: string

test('sign up opens an empty workspace without invented figures', async ({ page }) => {
  await page.goto('/signup')
  await capture(page, 'signup')
  await signUp(page, first)
  await page.reload()
  await openPage(page, '/')
  const main = page.getByRole('main')
  await expect(main.getByText(`Welcome back, ${first.name}`)).toBeVisible()
  await expect(main.getByText('No revenue recorded yet')).toBeVisible()
  const card = (label: string) => main.locator('.MuiCard-root', { has: page.getByText(label, { exact: true }) })
  await expect(card('Total Revenue').getByRole('heading')).toHaveText('–')
  await expect(card('Total Spend').getByRole('heading')).toHaveText(/^\D*0(\.00)?$/)
  await expect(card('ROI').getByRole('heading')).toHaveText('–')
  await expect(card('Conversion Rate').getByRole('heading')).toHaveText('0.00%')
  await expect(main.getByText('0 active campaigns')).toHaveCount(4)
  await expect(main.getByText('No campaign data yet')).toBeVisible()
  await expect(main.getByText('No clicks yet')).toBeVisible()
  await expect(main.getByText('No campaigns yet')).toBeVisible()
  await capture(page, 'dashboard-empty')

  // These figures come from the Python API.
  await openPage(page, '/analytics')
  for (const label of ['Impressions', 'Clicks', 'Conversions']) {
    await expect(card(label).getByRole('heading').first()).toHaveText('0')
  }
  await capture(page, 'analytics-empty')
})

test('a wrong password is refused and says so', async ({ page, allowError }) => {
  allowError(/status of 401 .*\/auth\/login/)
  await submitSignIn(page, first.email, `${first.password}x`)
  await expect(page.getByText('Invalid credentials')).toBeVisible()
  await expect(page.getByLabel('Email')).toHaveValue(first.email)
  await expect(page).toHaveURL(/\/login$/)
  expect(await session(page)).not.toHaveProperty('token')
  await capture(page, 'login-refused')
  await page.goto('/campaigns')
  await expect(page).toHaveURL(/\/login$/)
})

test('sign in and add a subscriber', async ({ page }) => {
  makeAdmin(first.email) // email marketing is for admins; the first one is appointed by the operator
  await signIn(page, first)
  firstSession = await session(page)
  await openPage(page, '/marketing')
  await page.getByRole('button', { name: 'Add Subscriber' }).last().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name', { exact: true }).fill(reader.name)
  await dialog.getByLabel('Email').fill(reader.email)
  await dialog.getByLabel('First Name').fill('Reader')
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(dialog).toBeHidden()
  await openPage(page, '/marketing')
  const row = page.getByRole('region', { name: 'Recent Subscribers' }).getByRole('row', { name: reader.email })
  await expect(row).toBeVisible()
  await expect(row).toContainText('Reader')
  await capture(page, 'marketing')
})

test('create a campaign and see it after a reload', async ({ page }) => {
  await resume(page, firstSession)
  await openPage(page, '/campaigns')
  await expect(page.getByText('No campaigns found')).toBeVisible()
  await page.getByRole('button', { name: 'Create Campaign' }).first().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Campaign Name').fill(campaign)
  await dialog.getByLabel('Budget').fill('1500')
  const answer = page.waitForResponse((response) => response.url().endsWith('/v1/campaigns') && response.request().method() === 'POST')
  await dialog.getByRole('button', { name: 'Create' }).click()
  campaignId = (await (await answer).json()).id
  expect(campaignId).toBeTruthy()
  await expect(page.getByRole('row', { name: campaign })).toBeVisible()

  await page.reload()
  const row = page.getByRole('row', { name: campaign })
  await expect(row).toContainText('1,500')
  await capture(page, 'campaigns')

  // On the dashboard the campaign appears, and nothing else becomes a number.
  await openPage(page, '/')
  await expect(page.getByRole('row', { name: campaign })).toBeVisible()
  await expect(page.getByText('No revenue recorded yet')).toBeVisible()
  await capture(page, 'dashboard')
})

test('a mail campaign goes out only after an approval, and an edit takes the approval back', async ({ page, allowError }) => {
  allowError(/status of 4\d\d .*\/send\)/) // the refusals below
  await resume(page, firstSession)
  await openPage(page, '/email-campaigns')
  const list = `Readers ${first.name}`
  expect((await callApi(page, 'POST', '/api/go/v1/email/lists', { name: list })).status).toBeLessThan(300)

  const mail = `Newsletter ${first.name}`
  await openPage(page, '/email-campaigns')
  await page.getByRole('button', { name: 'New Campaign' }).first().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Campaign Name').fill(mail)
  await dialog.getByLabel('Subject Line').fill('What is new')
  await dialog.getByLabel('Select Lists').click()
  await page.getByRole('option', { name: list }).click()
  await page.keyboard.press('Escape')
  await dialog.getByLabel('Content (HTML)').fill('<p>Hello</p>')
  const answer = page.waitForResponse((response) => response.url().endsWith('/v1/email/campaigns') && response.request().method() === 'POST')
  await dialog.getByRole('button', { name: 'Create Campaign' }).click()
  const mailId = (await (await answer).json()).id
  expect(mailId).toBeTruthy()

  // The answer for "not approved", and not any 4xx: no mail provider is configured, which answers 400.
  const refusesToSend = async () => {
    const headers = { Authorization: `Bearer ${(await session(page)).token}` }
    const answer = await page.request.post(`/api/go/v1/email/campaigns/${mailId}/send`, { headers })
    expect(answer.status()).toBe(409)
    expect((await answer.json()).error).toContain('must be approved')
  }
  const row = page.getByRole('row', { name: mail })
  await expect(row).toContainText('Draft')
  await refusesToSend()

  await row.getByRole('button', { name: `Submit ${mail}` }).click()
  await expect(row).toContainText('Awaiting approval')
  await refusesToSend()
  await capture(page, 'email-awaiting-approval')

  await row.getByRole('button', { name: `Approve ${mail}` }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Approve' }).click()
  await expect(row).toContainText(`Approved by ${first.name}`)
  await page.reload()
  await expect(row).toContainText(`Approved by ${first.name}`)

  await row.getByRole('button', { name: `Edit ${mail}` }).click()
  await page.getByRole('dialog').getByLabel('Subject Line').fill('Something else')
  await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
  await expect(row).toContainText('Draft')
  await refusesToSend()
})

test('an incomplete link to confirm an address says so, and sign-in leads to a new password', async ({ page }) => {
  await page.goto('/verify-email')
  await expect(page.getByText('This link is not complete')).toBeVisible()
  await capture(page, 'verify-email-incomplete')
  await page.goto('/login')
  await page.getByRole('link', { name: 'Forgot your password?' }).click()
  await expect(page).toHaveURL(/\/forgot-password$/)
})

test('a made-up unsubscribe link says so and changes nothing', async ({ page, allowError }) => {
  allowError(/status of 40[04] .*unsubscribe/)
  await page.goto('/unsubscribe?token=not-a-link')
  await expect(page.getByText('This unsubscribe link is not valid.')).toBeVisible()
  await capture(page, 'unsubscribe-invalid')
})

test('a made-up link of an SMS says so', async ({ page, allowError }) => {
  allowError(/status of 40[04] .*sms\/stop/)
  await page.goto('/stop/not-a-link')
  await expect(page.getByText('This unsubscribe link is not valid.')).toBeVisible()
  await expect(page.getByText('Open the link in the message again')).toBeVisible()
  await capture(page, 'stop-invalid')
})

test('the button to confirm an address shows a refusal', async ({ page, allowError }) => {
  allowError(/status of 400 .*verify-email/)
  // Answered here, as the API does: a real call would use up the sign-in limit of the other tests.
  await page.route('**/auth/verify-email', (route) => route.fulfill({ status: 400, json: { error: 'Invalid or expired verification token' } }))
  await page.goto('/verify-email?token=not-a-link')
  await capture(page, 'verify-email-button')
  await page.getByRole('button', { name: 'Confirm this address' }).click()
  await expect(page.getByText('Invalid or expired verification token')).toBeVisible()
})

const pages = [
  'unified-campaigns', 'email-campaigns', 'ab-testing', 'ppc', 'sms', 'video', 'seo', 'competitors', 'affiliates',
  'budget', 'calendar', 'approvals', 'analytics', 'integrations', 'settings',
]
for (const path of pages) {
  test(`page /${path} opens without errors`, async ({ page, allowError }) => {
    // The normal answer for someone who is not an affiliate; the page then offers to register.
    if (path === 'affiliates') allowError(/status of 404 .*\/v1\/affiliates\/me\)/)
    await resume(page, firstSession)
    await openPage(page, `/${path}`)
    await expect(page).toHaveURL(new RegExp(`/${path}$`))
    await expect(page.getByRole('main').getByRole('heading').first()).toBeVisible()
    await expect(page.getByRole('main')).not.toContainText(/could not be loaded/i)
    await capture(page, path)
  })
}

test('another organization cannot see the campaign or the subscriber', async ({ page }) => {
  await signUp(page, second)
  await openPage(page, '/')
  await expect(page.getByText('No campaigns yet')).toBeVisible()
  await openPage(page, '/campaigns')
  await expect(page.getByText('No campaigns found')).toBeVisible()
  await expect(page.getByText(campaign)).toHaveCount(0)
  await expectNoSidewaysScroll(page)

  // Asked for by its id, with a real admin session of the other organization.
  makeAdmin(second.email)
  await signIn(page, second)
  const headers = { Authorization: `Bearer ${(await session(page)).token}` }
  const campaignUrl = `/api/go/v1/campaigns/${campaignId}`
  expect((await page.request.get(campaignUrl, { headers })).status()).toBe(404)
  expect((await page.request.post(`${campaignUrl}/activate`, { headers })).ok()).toBe(false)
  await openPage(page, '/marketing')
  await expect(page.getByText(reader.email)).toHaveCount(0)

  // The owner still has it, unchanged.
  const owner = { Authorization: `Bearer ${firstSession.token}` }
  const own = await page.request.get(campaignUrl, { headers: owner })
  expect(own.status()).toBe(200)
  expect((await own.json()).status).toBe('draft')
})

test('sign out ends the session', async ({ page, isMobile }) => {
  await resume(page, firstSession)
  await openPage(page, '/')
  if (isMobile) await page.getByRole('button', { name: 'Open navigation menu' }).click()
  await page.getByRole('button', { name: /log ?out|sign ?out/i }).click()
  await expect(page.getByRole('button', { name: 'Sign In' })).toBeVisible()
  expect(await session(page)).not.toHaveProperty('token')
  await capture(page, 'login')
  const headers = { Authorization: `Bearer ${firstSession.token}` }
  expect((await page.request.get('/api/go/v1/campaigns', { headers })).status()).toBe(401)
  await page.goto('/campaigns')
  await expect(page).toHaveURL(/\/login$/)
})
