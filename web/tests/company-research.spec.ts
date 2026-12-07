import { expect, test } from '@playwright/test'
import type { Page } from '@playwright/test'

import type { AISettings, Company, CompanyResearchResult } from '../src/types/api'

async function mockResearchAPI(page: Page) {
  const source = 'https://company.example/about'
  const state = {
    companies: Array.from({ length: 26 }, (_, index): Company => ({
      company_id: `${String(index + 1).padStart(8, '0')}-1111-4111-8111-111111111111`,
      name: `Company ${index + 1}`,
      website_url: source,
      contact_email: null,
      sector: 'Saved sector',
      summary: 'Saved company summary.',
      created_at: '2026-12-07T09:00:00Z',
      updated_at: '2026-12-07T09:00:00Z',
    })),
    settings: {
      default_provider: 'openai',
      providers: [
        { id: 'cohere', name: 'Cohere', model: 'cohere-test-model' },
        { id: 'anthropic', name: 'Anthropic', model: 'anthropic-test-model' },
        { id: 'openai', name: 'OpenAI', model: 'openai-test-model' },
        { id: 'openrouter', name: 'OpenRouter', model: 'vendor/router-test-model' },
      ],
    } as AISettings,
    providerCalls: 0,
    providerError: '',
    providerWait: null as Promise<void> | null,
    researchResult: {
      website_url: source,
      retrieved_at: '2026-12-07T09:30:00Z',
      findings: [
        { field: 'sector', value: 'Developer tools', source_url: source, evidence: 'We work in developer tools.' },
        { field: 'product', value: 'Testing toolkit', source_url: source, evidence: 'Our product is a testing toolkit.' },
        { field: 'summary', value: 'Builds developer tools in İstanbul.', source_url: source, evidence: 'Our team builds developer tools in İstanbul.' },
        { field: 'contact_email', value: 'hello@company.example', source_url: source, evidence: 'Contact hello@company.example.' },
      ],
    } as unknown,
    researchError: '',
    researchStatus: 502,
    researchWait: null as Promise<void> | null,
    requests: [] as { companyID: string, payload: unknown, csrf: string | undefined }[],
    finished: [] as string[],
    writes: [] as string[],
  }
  await page.route('**/api/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const reply = (body: unknown, status = 200) => route.fulfill({ status, json: body })
    if (url.pathname === '/api/session') return reply({ authenticated: true, owner: 'Owner', csrf_token: 'csrf-test' })
    if (url.pathname === '/api/settings/ai') {
      state.providerCalls++
      if (state.providerWait) await state.providerWait
      if (state.providerError) return reply({ error: state.providerError }, 503)
      return reply(state.settings)
    }
    if (url.pathname === '/api/companies' && request.method() === 'GET') {
      const offset = Number(url.searchParams.get('offset'))
      const limit = Number(url.searchParams.get('limit'))
      return reply({ items: state.companies.slice(offset, offset + limit), offset, next_offset: offset + limit, has_more: offset + limit < state.companies.length })
    }
    const research = /^\/api\/companies\/([^/]+)\/research$/.exec(url.pathname)
    if (research && request.method() === 'POST') {
      const result = structuredClone(state.researchResult)
      const error = state.researchError
      const status = state.researchStatus
      state.requests.push({ companyID: research[1], payload: request.postDataJSON(), csrf: request.headers()['x-csrf-token'] })
      if (state.researchWait) await state.researchWait
      await reply(error ? { error } : result, error ? status : 200)
      state.finished.push(research[1])
      return
    }
    if (url.pathname === '/api/contacts' || /\/contacts$/.test(url.pathname)) {
      return reply({ items: [], has_more: false, offset: 0, next_offset: 0 })
    }
    if (request.method() !== 'GET') state.writes.push(`${request.method()} ${url.pathname}`)
    return reply({ error: 'Unexpected test request' }, 404)
  })
  return state
}

function companyCard(page: Page, name: string) {
  return page.getByRole('listitem').filter({ has: page.getByRole('heading', { name, exact: true }) })
}

async function openResearch(page: Page, name = 'Company 1') {
  await companyCard(page, name).getByRole('button', { name: 'Research website', exact: true }).click()
  return page.getByRole('region', { name: `Research ${name}`, exact: true })
}

test('research displays all findings with evidence and sources without saving', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const original = structuredClone(state.companies)
  await page.goto('/#companies')
  await expect(companyCard(page, 'Company 1')).toBeVisible()
  expect(state.providerCalls).toBe(0)
  const panel = await openResearch(page)
  await expect(panel.getByLabel('AI provider')).toHaveValue('openai')
  await expect(panel.getByRole('heading', { name: 'Research Company 1', exact: true })).toBeFocused()
  await expect(panel.getByText('Research sends the company name, website URL, and extracted website text to OpenAI.')).toBeVisible()
  await expect(panel.getByText('Model: openai-test-model')).toBeVisible()
  expect(state.requests).toEqual([])
  await panel.getByRole('button', { name: 'Research website', exact: true }).click()
  const findings = panel.getByRole('list', { name: 'Research findings' })
  await expect(findings.getByRole('listitem')).toHaveCount(4)
  const expected = state.researchResult as CompanyResearchResult
  for (const [index, finding] of expected.findings.entries()) {
    const item = findings.getByRole('listitem').nth(index)
    await expect(item.getByText(finding.value, { exact: true })).toBeVisible()
    await expect(item.locator('blockquote')).toHaveText(finding.evidence)
    await expect(item.getByRole('link')).toHaveAttribute('href', finding.source_url)
    await expect(item.getByRole('link')).toHaveAttribute('target', '_blank')
    await expect(item.getByRole('link')).toHaveAttribute('rel', 'noopener noreferrer')
  }
  await expect(panel.locator('time')).toHaveAttribute('datetime', expected.retrieved_at)
  await expect(panel.getByRole('button', { name: 'Research again' })).toBeEnabled()
  expect(state.requests).toEqual([{ companyID: state.companies[0].company_id, payload: { provider: 'openai' }, csrf: 'csrf-test' }])
  expect(state.companies).toEqual(original)
  expect(state.writes).toEqual([])
})

test('research prevents duplicate requests and locks conflicting company controls', async ({ page }) => {
  const state = await mockResearchAPI(page)
  let release!: () => void
  state.researchWait = new Promise<void>((resolve) => { release = resolve })
  try {
    await page.goto('/#companies')
    const panel = await openResearch(page)
    await panel.getByLabel('AI provider').selectOption('openrouter')
    await expect(panel.getByText('Model: vendor/router-test-model')).toBeVisible()
    await expect(panel.getByText('OpenRouter forwards this information to the provider serving your selected model.')).toBeVisible()
    await panel.getByRole('form').evaluate((form: HTMLFormElement) => {
      form.requestSubmit()
      form.requestSubmit()
    })
    await expect.poll(() => state.requests.length).toBe(1)
    await expect(panel.getByRole('status')).toHaveText('Researching the company website. This may take a minute.')
    await expect(panel.getByLabel('AI provider')).toBeDisabled()
    await expect(panel.getByRole('button', { name: 'Researching…' })).toBeDisabled()
    await expect(panel.getByRole('button', { name: 'Cancel research' })).toBeEnabled()
    for (const name of ['Add company', 'Next', 'Refresh', 'Edit Company 1', 'Delete Company 1', 'Edit Company 2']) {
      await expect(page.getByRole('button', { name, exact: true })).toBeDisabled()
    }
    await expect(companyCard(page, 'Company 2').getByRole('button', { name: 'Research website' })).toBeDisabled()
  } finally {
    release()
  }
  const panel = page.getByRole('region', { name: 'Research Company 1', exact: true })
  await expect(panel.getByRole('list', { name: 'Research findings' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Add company', exact: true })).toBeDisabled()
  expect(state.requests[0].payload).toEqual({ provider: 'openrouter' })
  await panel.getByRole('button', { name: 'Close research' }).click()
  await expect(panel).toHaveCount(0)
  for (const name of ['Add company', 'Next', 'Refresh', 'Edit Company 1', 'Delete Company 1']) {
    await expect(page.getByRole('button', { name, exact: true })).toBeEnabled()
  }
  expect(state.writes).toEqual([])
})

test('provider loading and errors block research and allow retry', async ({ page }) => {
  const state = await mockResearchAPI(page)
  let release!: () => void
  state.providerWait = new Promise<void>((resolve) => { release = resolve })
  state.providerError = 'Provider settings could not be loaded.'
  await page.goto('/#companies')
  const panel = await openResearch(page)
  try {
    await expect(panel.getByRole('status')).toHaveText('Loading AI providers…')
    await expect(panel.getByRole('button', { name: 'Research website', exact: true })).toBeDisabled()
  } finally {
    release()
  }
  await expect(panel.getByRole('alert')).toHaveText(state.providerError)
  await expect(panel.getByRole('button', { name: 'Research website', exact: true })).toBeDisabled()
  state.providerWait = null
  state.providerError = ''
  await panel.getByRole('button', { name: 'Retry AI providers' }).click()
  await expect(panel.getByLabel('AI provider')).toHaveValue('openai')
  await expect(panel.getByRole('alert')).toHaveCount(0)
  await expect(panel.getByRole('button', { name: 'Research website', exact: true })).toBeEnabled()
  expect(state.providerCalls).toBe(2)
  expect(state.requests).toEqual([])
})

test('research handles missing providers and missing company websites', async ({ page }) => {
  const state = await mockResearchAPI(page)
  state.settings = { default_provider: null, providers: [] }
  state.companies[1].website_url = null
  state.companies[2].website_url = '   '
  await page.goto('/#companies')
  for (const name of ['Company 2', 'Company 3']) {
    const card = companyCard(page, name)
    await expect(card.getByRole('button', { name: 'Research website', exact: true })).toBeDisabled()
    await expect(card.getByText('Add a website to research this company.')).toBeVisible()
  }
  const panel = await openResearch(page)
  await expect(panel.getByRole('status')).toHaveText('AI research is not configured on this installation.')
  await expect(panel.getByRole('button', { name: 'Research website', exact: true })).toBeDisabled()
  await expect(panel.getByLabel('AI provider')).toHaveCount(0)
  await panel.getByRole('button', { name: 'Close research' }).click()
  expect(state.requests).toEqual([])
})

test('an explicit provider can be chosen when the installation has no default', async ({ page }) => {
  const state = await mockResearchAPI(page)
  state.settings.default_provider = null
  await page.goto('/#companies')
  const panel = await openResearch(page)
  await expect(panel.getByLabel('AI provider')).toHaveValue('')
  await expect(panel.getByRole('button', { name: 'Research website', exact: true })).toBeDisabled()
  await panel.getByLabel('AI provider').selectOption('anthropic')
  await panel.getByRole('button', { name: 'Research website', exact: true }).click()
  await expect(panel.getByRole('list', { name: 'Research findings' })).toBeVisible()
  expect(state.requests[0].payload).toEqual({ provider: 'anthropic' })
})

test('research errors allow retry and a successful empty response has its own state', async ({ page }) => {
  const state = await mockResearchAPI(page)
  await page.goto('/#companies')
  const panel = await openResearch(page)
  for (const [status, message] of [
    [422, 'The selected AI provider is not configured.'],
    [429, 'An AI operation is already running.'],
    [504, 'Company research timed out.'],
    [502, 'Company research failed.'],
  ] as const) {
    state.researchError = message
    state.researchStatus = status
    await panel.getByRole('button', { name: 'Research website', exact: true }).click()
    await expect(panel.getByRole('alert')).toHaveText(message)
    await expect(panel.getByRole('button', { name: 'Research website', exact: true })).toBeEnabled()
    await expect(panel.getByText('No supported company information found.')).toHaveCount(0)
    await expect(panel.getByRole('list', { name: 'Research findings' })).toHaveCount(0)
  }
  state.researchError = ''
  state.researchResult = { ...(state.researchResult as CompanyResearchResult), findings: [] }
  await panel.getByRole('button', { name: 'Research website', exact: true }).click()
  await expect(panel.getByRole('status')).toHaveText('No supported company information found.')
  await expect(panel.getByRole('alert')).toHaveCount(0)
  await expect(panel.getByRole('button', { name: 'Research again' })).toBeEnabled()
  expect(state.requests).toHaveLength(5)
  expect(state.writes).toEqual([])
})

test('malformed results and unsafe or mismatched source links are rejected', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const valid = state.researchResult as CompanyResearchResult
  await page.goto('/#companies')
  const panel = await openResearch(page)
  for (const result of [
    {},
    { ...valid, findings: null },
    { ...valid, findings: {} },
    { ...valid, findings: [null] },
    { ...valid, findings: Array.from({ length: 21 }, () => valid.findings[0]) },
    { ...valid, retrieved_at: 'not a date' },
    { ...valid, retrieved_at: 123 },
    { ...valid, website_url: 'javascript:alert(1)' },
    { ...valid, website_url: 'data:text/html,unsafe' },
    { ...valid, website_url: 'https://user:secret@company.example' },
    { ...valid, website_url: '/relative' },
    { ...valid, findings: [{ ...valid.findings[0], field: 'unsupported' }] },
    { ...valid, findings: [{ ...valid.findings[0], value: 42 }] },
    { ...valid, findings: [{ ...valid.findings[0], value: '   ' }] },
    { ...valid, findings: [{ ...valid.findings[0], evidence: '' }] },
    { ...valid, findings: [{ ...valid.findings[0], source_url: 'javascript:alert(1)' }] },
    { ...valid, findings: [{ ...valid.findings[0], source_url: 'https://different.example' }] },
  ]) {
    state.researchResult = result
    await panel.getByRole('button', { name: 'Research website', exact: true }).click()
    await expect(panel.getByRole('alert')).toHaveText('The server returned invalid company research. Please try again.')
    await expect(panel.getByRole('button', { name: 'Research website', exact: true })).toBeEnabled()
    await expect(panel.getByRole('list', { name: 'Research findings' })).toHaveCount(0)
    await expect(panel.getByRole('link')).toHaveCount(0)
  }
  expect(state.writes).toEqual([])
})

for (const action of ['close', 'navigate'] as const) {
  test(`${action} cancels research and a late response cannot replace another company`, async ({ page }) => {
    const state = await mockResearchAPI(page)
    let release!: () => void
    state.researchWait = new Promise<void>((resolve) => { release = resolve })
    const oldResult = state.researchResult as CompanyResearchResult
    await page.goto('/#companies')
    const firstPanel = await openResearch(page)
    try {
      await firstPanel.getByRole('button', { name: 'Research website', exact: true }).click()
      await expect.poll(() => state.requests.length).toBe(1)
      const aborted = page.waitForEvent('requestfailed', (request) => request.url().endsWith(`/${state.companies[0].company_id}/research`))
      if (action === 'close') {
        await firstPanel.getByRole('button', { name: 'Cancel research' }).click()
      } else {
        await page.getByRole('link', { name: 'Contacts', exact: true }).click()
        await expect(page.getByRole('heading', { name: 'Contacts', exact: true })).toBeVisible()
      }
      await aborted
      await expect(firstPanel).toHaveCount(0)
      state.researchWait = null
      state.researchResult = { ...oldResult, findings: [{ ...oldResult.findings[0], value: 'Current company sector' }] }
      if (action === 'navigate') await page.getByRole('link', { name: 'Companies', exact: true }).click()
      const secondPanel = await openResearch(page, 'Company 2')
      await secondPanel.getByRole('button', { name: 'Research website', exact: true }).click()
      await expect(secondPanel.getByText('Current company sector', { exact: true })).toBeVisible()
    } finally {
      release()
    }
    await expect.poll(() => state.finished.length).toBe(2)
    const panel = page.getByRole('region', { name: 'Research Company 2', exact: true })
    await expect(panel.getByRole('listitem')).toHaveCount(1)
    await expect(panel.getByText('Current company sector', { exact: true })).toBeVisible()
    await expect(panel.getByText('Testing toolkit', { exact: true })).toHaveCount(0)
    expect(state.requests.map((request) => request.companyID)).toEqual(state.companies.slice(0, 2).map((company) => company.company_id))
    expect(state.writes).toEqual([])
  })
}

test('research evidence stays plain text and the panel fits a narrow screen in dark mode', async ({ page }, testInfo) => {
  const state = await mockResearchAPI(page)
  const markup = '<img src=x onerror="alert(1)"> Fictional company text.'
  const source = `https://company.example/${'a'.repeat(180)}`
  state.researchResult = {
    website_url: source,
    retrieved_at: '2026-12-07T09:30:00Z',
    findings: [{ field: 'summary', value: `Fictional summary ${'b'.repeat(180)}`, evidence: markup, source_url: source }],
  }
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/#companies')
  await page.getByRole('button', { name: 'Theme: system. Switch to light mode' }).click()
  await page.getByRole('button', { name: 'Theme: light. Switch to dark mode' }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(page.locator('html')).toHaveClass(/dark/)
  const panel = await openResearch(page)
  await panel.getByRole('button', { name: 'Research website', exact: true }).click()
  await expect(panel.locator('blockquote')).toHaveText(markup)
  await expect(panel.locator('img, script, iframe')).toHaveCount(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await panel.screenshot({ path: testInfo.outputPath('company-research-mobile-dark.png') })
  expect(state.writes).toEqual([])
})
