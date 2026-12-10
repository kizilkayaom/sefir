import { expect, test } from '@playwright/test'
import type { Page } from '@playwright/test'

import type { AISettings, Company, CompanyResearchResult, SavedCompanyResearchFinding } from '../src/types/api'

type ResearchSaveInput = Pick<CompanyResearchResult, 'retrieved_at' | 'findings'>

function savedResearch(companyID: string, input: ResearchSaveInput, firstID = 1): SavedCompanyResearchFinding[] {
  return input.findings.map((finding, index) => ({
    ...finding,
    finding_id: `10000000-1111-4111-8111-${String(firstID + index).padStart(12, '0')}`,
    company_id: companyID,
    retrieved_at: input.retrieved_at,
    created_at: '2026-12-07T09:35:00Z',
  }))
}

function makeSavedFindings(companyID: string, count: number, firstID = 1): SavedCompanyResearchFinding[] {
  return savedResearch(companyID, {
    retrieved_at: '2026-12-07T09:30:00Z',
    findings: Array.from({ length: count }, (_, index) => ({
      field: 'summary',
      value: 'Finding ' + (firstID + index),
      source_url: 'https://company.example/about',
      evidence: 'Supporting evidence for finding ' + (firstID + index) + '.',
    })),
  }, firstID)
}

async function mockResearchAPI(page: Page) {
  const source = 'https://company.example/about'
  let nextFindingID = 1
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
    savedFindings: [] as SavedCompanyResearchFinding[],
    saveRequests: [] as { companyID: string, payload: ResearchSaveInput, csrf: string | undefined }[],
    saveError: '',
    saveStatus: 503,
    saveWait: null as Promise<void> | null,
    saveResponse: undefined as unknown,
    saveFinished: [] as string[],
    companyListRequests: [] as { limit: number, offset: number }[],
    listingRequests: [] as { companyID: string, limit: number, offset: number }[],
    listingError: '',
    listingStatus: 503,
    listingWait: null as Promise<void> | null,
    listingFinished: [] as string[],
    deletionRequests: [] as { companyID: string, findingID: string, csrf: string | undefined, body: string | null }[],
    deleteError: '',
    deleteStatus: 503,
    deleteWait: null as Promise<void> | null,
    deleteResponse: undefined as unknown,
    deleteFinished: [] as string[],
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
      state.companyListRequests.push({ limit, offset })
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
    const findings = /^\/api\/companies\/([^/]+)\/research\/findings$/.exec(url.pathname)
    if (findings && request.method() === 'POST') {
      const payload = request.postDataJSON() as ResearchSaveInput
      const items = savedResearch(findings[1], payload, nextFindingID)
      nextFindingID += items.length
      const error = state.saveError
      const status = state.saveStatus
      const overridden = state.saveResponse !== undefined
      const result = overridden ? structuredClone(state.saveResponse) : { items }
      state.saveRequests.push({ companyID: findings[1], payload, csrf: request.headers()['x-csrf-token'] })
      if (state.saveWait) await state.saveWait
      if (!error && !overridden) state.savedFindings.push(...items)
      await reply(error ? { error } : result, error ? status : 200)
      state.saveFinished.push(findings[1])
      return
    }
    if (findings && request.method() === 'GET') {
      const offset = Number(url.searchParams.get('offset'))
      const limit = Number(url.searchParams.get('limit'))
      const error = state.listingError
      const status = state.listingStatus
      const items = state.savedFindings.filter((finding) => finding.company_id === findings[1])
      const result = structuredClone({ items: items.slice(offset, offset + limit), offset, next_offset: offset + limit, has_more: offset + limit < items.length })
      state.listingRequests.push({ companyID: findings[1], limit, offset })
      if (state.listingWait) await state.listingWait
      await reply(error ? { error } : result, error ? status : 200)
      state.listingFinished.push(findings[1])
      return
    }
    const deletion = /^\/api\/companies\/([^/]+)\/research\/findings\/([^/]+)$/.exec(url.pathname)
    if (deletion && request.method() === 'DELETE') {
      const error = state.deleteError
      const status = state.deleteStatus
      const overridden = state.deleteResponse !== undefined
      const result = overridden ? structuredClone(state.deleteResponse) : { status: 'deleted' }
      state.deletionRequests.push({
        companyID: deletion[1], findingID: deletion[2], csrf: request.headers()['x-csrf-token'], body: request.postData(),
      })
      if (state.deleteWait) await state.deleteWait
      if (!error && !overridden) {
        state.savedFindings = state.savedFindings.filter((finding) =>
          finding.company_id !== deletion[1] || finding.finding_id !== deletion[2],
        )
      }
      await reply(error ? { error } : result, error ? status : 200)
      state.deleteFinished.push(deletion[1])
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

async function openSavedResearch(page: Page, name = 'Company 1') {
  const card = companyCard(page, name)
  await card.getByRole('button', { name: 'Show saved research', exact: true }).click()
  return card.getByRole('region', { name: 'Saved research', exact: true })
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
  expect(state.saveRequests).toEqual([])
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

test('saving sends only selected findings unchanged and leaves the others available', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const result = state.researchResult as CompanyResearchResult
  result.retrieved_at = '2026-12-07T09:30:00.123456Z'
  result.findings[0].value = '  Geliştirici araçları 🚀  '
  result.findings[0].evidence = '  We build developer tools.\nOur team is in İstanbul.  '
  result.findings[2].value = '  Builds tools in İstanbul.\nSupports distributed teams.  '
  const original = structuredClone(state.companies)
  await page.goto('/#companies')
  const panel = await openResearch(page)
  await panel.getByRole('button', { name: 'Research website', exact: true }).click()
  const rows = panel.getByRole('list', { name: 'Research findings' }).getByRole('listitem')
  const save = panel.getByRole('button', { name: 'Save selected findings', exact: true })
  await expect(rows).toHaveCount(4)
  for (const row of await rows.all()) {
    await expect(row.getByRole('checkbox')).not.toBeChecked()
    await expect(row.getByRole('checkbox')).toBeEnabled()
  }
  await expect(save).toBeDisabled()
  await expect(panel.getByText('0 selected', { exact: true })).toBeVisible()
  expect(state.saveRequests).toEqual([])
  await rows.nth(2).getByRole('checkbox').check()
  await rows.nth(0).getByRole('checkbox').check()
  await rows.nth(1).getByRole('checkbox').check()
  await rows.nth(1).getByRole('checkbox').uncheck()
  await expect(panel.getByText('2 selected', { exact: true })).toBeVisible()
  await save.click()
  await expect(panel.getByRole('status')).toHaveText('Selected findings saved.')
  expect(state.saveRequests).toEqual([{
    companyID: state.companies[0].company_id,
    payload: { retrieved_at: result.retrieved_at, findings: [result.findings[0], result.findings[2]] },
    csrf: 'csrf-test',
  }])
  for (const index of [0, 2]) {
    await expect(rows.nth(index).getByRole('checkbox')).toBeDisabled()
    await expect(rows.nth(index).getByRole('checkbox')).not.toBeChecked()
    await expect(rows.nth(index).getByText('Saved', { exact: true })).toBeVisible()
  }
  for (const index of [1, 3]) {
    await expect(rows.nth(index).getByRole('checkbox')).toBeEnabled()
    await expect(rows.nth(index).getByRole('checkbox')).not.toBeChecked()
    await expect(rows.nth(index).getByText('Select finding', { exact: true })).toBeVisible()
  }
  await expect(save).toBeDisabled()
  await expect(panel.getByText('0 selected', { exact: true })).toBeVisible()
  await rows.nth(3).getByRole('checkbox').check()
  await rows.nth(1).getByRole('checkbox').check()
  await expect(panel.getByRole('status')).toHaveCount(0)
  await save.click()
  await expect(panel.getByRole('status')).toHaveText('Selected findings saved.')
  expect(state.saveRequests).toHaveLength(2)
  expect(state.saveRequests[1]).toEqual({
    companyID: state.companies[0].company_id,
    payload: { retrieved_at: result.retrieved_at, findings: [result.findings[1], result.findings[3]] },
    csrf: 'csrf-test',
  })
  for (const row of await rows.all()) {
    await expect(row.getByRole('checkbox')).toBeDisabled()
    await expect(row.getByRole('checkbox')).not.toBeChecked()
    await expect(row.getByText('Saved', { exact: true })).toBeVisible()
  }
  await expect(save).toBeDisabled()
  await expect(panel.getByLabel('AI provider')).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Research again' })).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Close research' })).toBeEnabled()
  expect(state.requests).toHaveLength(1)
  expect(state.companies).toEqual(original)
  expect(state.writes).toEqual([])
})

test('saving accepts the same retrieval time returned in another time zone', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const result = state.researchResult as CompanyResearchResult
  result.retrieved_at = '2026-12-07T09:30:00.123456Z'
  const items = savedResearch(state.companies[0].company_id, { ...result, findings: [result.findings[0]] })
  items[0].retrieved_at = '2026-12-07T12:30:00.123456+03:00'
  state.saveResponse = { items }
  await page.goto('/#companies')
  const panel = await openResearch(page)
  await panel.getByRole('button', { name: 'Research website', exact: true }).click()
  const checkbox = panel.getByRole('checkbox').first()
  await checkbox.check()
  await panel.getByRole('button', { name: 'Save selected findings' }).click()
  await expect(panel.getByRole('status')).toHaveText('Selected findings saved.')
  await expect(panel.getByRole('alert')).toHaveCount(0)
  await expect(checkbox).toBeDisabled()
  expect(state.saveRequests[0].payload.retrieved_at).toBe(result.retrieved_at)
  expect(state.writes).toEqual([])
})

test('saving prevents duplicate requests and locks the research controls until it finishes', async ({ page }) => {
  const state = await mockResearchAPI(page)
  let release!: () => void
  state.saveWait = new Promise<void>((resolve) => { release = resolve })
  await page.goto('/#companies')
  const panel = await openResearch(page)
  await panel.getByRole('button', { name: 'Research website', exact: true }).click()
  await panel.getByRole('checkbox').nth(0).check()
  await panel.getByRole('checkbox').nth(2).check()
  try {
    await panel.getByRole('button', { name: 'Save selected findings' }).evaluate((button: HTMLButtonElement) => {
      button.click()
      button.click()
    })
    await expect.poll(() => state.saveRequests.length).toBe(1)
    await expect(panel.getByRole('status')).toHaveText('Saving selected findings…')
    await expect(panel.getByRole('button', { name: 'Saving…', exact: true })).toBeDisabled()
    await expect(panel.getByRole('button', { name: 'Research again' })).toBeDisabled()
    await expect(panel.getByRole('button', { name: 'Close research' })).toBeDisabled()
    await expect(panel.getByLabel('AI provider')).toBeDisabled()
    for (const checkbox of await panel.getByRole('checkbox').all()) await expect(checkbox).toBeDisabled()
    await expect(panel.getByText('2 selected', { exact: true })).toBeVisible()
    await expect(panel.getByRole('checkbox').nth(0)).toBeChecked()
    await expect(panel.getByRole('checkbox').nth(2)).toBeChecked()
    await expect(companyCard(page, 'Company 1').getByRole('button', { name: 'Show saved research' })).toBeDisabled()
    expect(state.requests).toHaveLength(1)
  } finally {
    release()
  }
  await expect(panel.getByRole('status')).toHaveText('Selected findings saved.')
  await expect(panel.getByRole('button', { name: 'Close research' })).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Research again' })).toBeEnabled()
  await expect(panel.getByLabel('AI provider')).toBeEnabled()
  await expect(panel.getByRole('checkbox').nth(1)).toBeEnabled()
  await expect(panel.getByRole('checkbox').nth(3)).toBeEnabled()
  expect(state.saveRequests).toHaveLength(1)
  expect(state.saveRequests[0].csrf).toBe('csrf-test')
  expect(state.writes).toEqual([])
})

test('a failed save keeps the findings and selection and retries the same request', async ({ page }) => {
  const state = await mockResearchAPI(page)
  state.saveError = 'Database operation failed. Please try again.'
  const result = state.researchResult as CompanyResearchResult
  await page.goto('/#companies')
  const panel = await openResearch(page)
  await panel.getByRole('button', { name: 'Research website', exact: true }).click()
  const rows = panel.getByRole('list', { name: 'Research findings' }).getByRole('listitem')
  await rows.nth(0).getByRole('checkbox').check()
  await rows.nth(3).getByRole('checkbox').check()
  await panel.getByRole('button', { name: 'Save selected findings' }).click()
  await expect(panel.getByRole('alert')).toHaveText(state.saveError)
  await expect(panel.getByRole('status')).toHaveCount(0)
  await expect(panel.getByText('Saved', { exact: true })).toHaveCount(0)
  await expect(rows).toHaveCount(4)
  for (const [index, finding] of result.findings.entries()) {
    await expect(rows.nth(index).getByText(finding.value, { exact: true })).toBeVisible()
    await expect(rows.nth(index).locator('blockquote')).toHaveText(finding.evidence)
    await expect(rows.nth(index).getByRole('checkbox')).toBeEnabled()
    await expect(rows.nth(index).getByRole('checkbox')).toBeChecked({ checked: index === 0 || index === 3 })
  }
  await expect(panel.getByText('2 selected', { exact: true })).toBeVisible()
  await expect(panel.getByRole('button', { name: 'Save selected findings' })).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Close research' })).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Research again' })).toBeEnabled()
  await expect(panel.getByLabel('AI provider')).toBeEnabled()
  const expected = {
    companyID: state.companies[0].company_id,
    payload: { retrieved_at: result.retrieved_at, findings: [result.findings[0], result.findings[3]] },
    csrf: 'csrf-test',
  }
  expect(state.saveRequests).toEqual([expected])
  state.saveError = ''
  await panel.getByRole('button', { name: 'Save selected findings' }).click()
  await expect(panel.getByRole('status')).toHaveText('Selected findings saved.')
  await expect(panel.getByRole('alert')).toHaveCount(0)
  await expect(panel.getByText('Saved', { exact: true })).toHaveCount(2)
  await expect(rows.nth(0).getByRole('checkbox')).toBeDisabled()
  await expect(rows.nth(3).getByRole('checkbox')).toBeDisabled()
  expect(state.saveRequests).toEqual([expected, expected])
  expect(state.requests).toHaveLength(1)
  expect(state.writes).toEqual([])
})

test('invalid save responses leave every selected finding available for retry', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const result = state.researchResult as CompanyResearchResult
  const payload = { retrieved_at: result.retrieved_at, findings: [result.findings[0], result.findings[2]] }
  const items = savedResearch(state.companies[0].company_id, payload)
  const responses: { name: string, response: unknown, error?: string }[] = [
    { name: 'null response', response: null, error: 'The server returned an invalid response.' },
    { name: 'missing items', response: {} },
    { name: 'null items', response: { items: null } },
    { name: 'object instead of items', response: { items: {} } },
    { name: 'no saved items', response: { items: [] } },
    { name: 'missing selected item', response: { items: [items[0]] } },
    { name: 'extra item', response: { items: [...items, items[0]] } },
    { name: 'null item', response: { items: [null, items[1]] } },
    { name: 'string instead of item', response: { items: ['saved', items[1]] } },
    { name: 'reordered items', response: { items: [...items].reverse() } },
  ]
  for (const [field, value] of [
    ['company_id', state.companies[1].company_id],
    ['company_id', 123],
    ['field', 'product'],
    ['value', 'A different sector'],
    ['source_url', 'https://different.example/about'],
    ['evidence', 'Unrelated evidence'],
    ['finding_id', 'not-a-uuid'],
    ['finding_id', 123],
    ['retrieved_at', '2026-12-06T09:30:00Z'],
    ['retrieved_at', 'not a date'],
    ['retrieved_at', 123],
    ['created_at', 'not a date'],
    ['created_at', 123],
  ] as const) {
    responses.push({ name: 'invalid ' + field + ': ' + value, response: { items: [items[0], { ...items[1], [field]: value }] } })
  }
  for (const field of Object.keys(items[0])) {
    const incomplete: Record<string, unknown> = { ...items[0] }
    delete incomplete[field]
    responses.push({ name: 'missing ' + field, response: { items: [incomplete, items[1]] } })
  }
  await page.goto('/#companies')
  const panel = await openResearch(page)
  await panel.getByRole('button', { name: 'Research website', exact: true }).click()
  await panel.getByRole('checkbox').nth(0).check()
  await panel.getByRole('checkbox').nth(2).check()
  for (const { name, response, error = 'The server returned invalid saved research. Please try again.' } of responses) {
    await test.step(name, async () => {
      state.saveResponse = response
      await panel.getByRole('button', { name: 'Save selected findings' }).click()
      await expect(panel.getByRole('alert')).toHaveText(error)
      await expect(panel.getByRole('status')).toHaveCount(0)
      await expect(panel.getByRole('list', { name: 'Research findings' }).getByRole('listitem')).toHaveCount(4)
      await expect(panel.getByText('Saved', { exact: true })).toHaveCount(0)
      await expect(panel.getByText('2 selected', { exact: true })).toBeVisible()
      for (const [index, checkbox] of (await panel.getByRole('checkbox').all()).entries()) {
        await expect(checkbox).toBeEnabled()
        await expect(checkbox).toBeChecked({ checked: index === 0 || index === 2 })
      }
      await expect(panel.getByRole('button', { name: 'Save selected findings' })).toBeEnabled()
    })
  }
  state.saveResponse = undefined
  await panel.getByRole('button', { name: 'Save selected findings' }).click()
  await expect(panel.getByRole('status')).toHaveText('Selected findings saved.')
  await expect(panel.getByRole('alert')).toHaveCount(0)
  await expect(panel.getByText('Saved', { exact: true })).toHaveCount(2)
  expect(state.saveRequests).toEqual(Array.from({ length: responses.length + 1 }, () => ({
    companyID: state.companies[0].company_id,
    payload,
    csrf: 'csrf-test',
  })))
  expect(state.requests).toHaveLength(1)
  expect(state.writes).toEqual([])
})

test('research again resets save state and saved findings remain available after closing', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const result = state.researchResult as CompanyResearchResult
  await page.goto('/#companies')
  const panel = await openResearch(page)
  await panel.getByRole('button', { name: 'Research website', exact: true }).click()
  await panel.getByRole('checkbox').first().check()
  await panel.getByRole('button', { name: 'Save selected findings' }).click()
  await expect(panel.getByRole('status')).toHaveText('Selected findings saved.')
  await expect(panel.getByRole('checkbox').first()).toBeDisabled()
  let release!: () => void
  state.researchWait = new Promise<void>((resolve) => { release = resolve })
  try {
    await panel.getByRole('button', { name: 'Research again' }).click()
    await expect.poll(() => state.requests.length).toBe(2)
    await expect(panel.getByRole('status')).toHaveText('Researching the company website. This may take a minute.')
    await expect(panel.getByRole('list', { name: 'Research findings' })).toHaveCount(0)
    await expect(panel.getByText('Selected findings saved.', { exact: true })).toHaveCount(0)
    await expect(panel.getByText('Saved', { exact: true })).toHaveCount(0)
  } finally {
    release()
  }
  state.researchWait = null
  await expect(panel.getByRole('checkbox')).toHaveCount(4)
  for (const checkbox of await panel.getByRole('checkbox').all()) {
    await expect(checkbox).toBeEnabled()
    await expect(checkbox).not.toBeChecked()
  }
  await expect(panel.getByText('0 selected', { exact: true })).toBeVisible()
  await expect(panel.getByRole('button', { name: 'Save selected findings' })).toBeDisabled()
  state.saveError = 'Could not save these findings.'
  await panel.getByRole('checkbox').nth(1).check()
  await panel.getByRole('button', { name: 'Save selected findings' }).click()
  await expect(panel.getByRole('alert')).toHaveText(state.saveError)
  await expect(panel.getByRole('checkbox').nth(1)).toBeChecked()
  await panel.getByRole('button', { name: 'Research again' }).click()
  await expect.poll(() => state.requests.length).toBe(3)
  await expect(panel.getByRole('checkbox')).toHaveCount(4)
  for (const checkbox of await panel.getByRole('checkbox').all()) {
    await expect(checkbox).toBeEnabled()
    await expect(checkbox).not.toBeChecked()
  }
  await expect(panel.getByRole('alert')).toHaveCount(0)
  await expect(panel.getByRole('status')).toHaveCount(0)
  await expect(panel.getByText('Saved', { exact: true })).toHaveCount(0)
  await expect(panel.getByText('0 selected', { exact: true })).toBeVisible()
  await expect(panel.getByRole('button', { name: 'Save selected findings' })).toBeDisabled()
  await panel.getByRole('button', { name: 'Close research' }).click()
  await expect(panel).toHaveCount(0)
  const card = companyCard(page, 'Company 1')
  await card.getByRole('button', { name: 'Show saved research' }).click()
  const saved = card.getByRole('region', { name: 'Saved research', exact: true })
  const row = saved.getByRole('list', { name: 'Saved research findings' }).getByRole('listitem')
  await expect(row).toHaveCount(1)
  await expect(row.getByText(result.findings[0].value, { exact: true })).toBeVisible()
  await expect(row.locator('blockquote')).toHaveText(result.findings[0].evidence)
  await expect(row.getByRole('link')).toHaveAttribute('href', result.findings[0].source_url)
  await expect(row.locator('time').nth(0)).toHaveAttribute('datetime', result.retrieved_at)
  await expect(row.locator('time').nth(1)).toHaveAttribute('datetime', state.savedFindings[0].created_at)
  await card.getByRole('button', { name: 'Hide saved research' }).click()
  await expect(saved).toHaveCount(0)
  await card.getByRole('button', { name: 'Show saved research' }).click()
  await expect(row).toHaveCount(1)
  await expect(row.getByText(result.findings[0].value, { exact: true })).toBeVisible()
  expect(state.listingRequests).toEqual(Array.from({ length: 2 }, () => ({
    companyID: state.companies[0].company_id, limit: 25, offset: 0,
  })))
  expect(state.saveRequests).toHaveLength(2)
  expect(state.writes).toEqual([])
})

for (const outcome of ['success', 'failure', 'invalid response'] as const) {
  test('navigation aborts saving and a late ' + outcome + ' cannot affect another company', async ({ page }) => {
    const state = await mockResearchAPI(page)
    if (outcome === 'failure') state.saveError = 'Old company save failed.'
    if (outcome === 'invalid response') state.saveResponse = { items: [] }
    let releaseFirst!: () => void
    let releaseSecond!: () => void
    state.saveWait = new Promise<void>((resolve) => { releaseFirst = resolve })
    const secondWait = new Promise<void>((resolve) => { releaseSecond = resolve })
    await page.goto('/#companies')
    const firstPanel = await openResearch(page)
    await firstPanel.getByRole('button', { name: 'Research website', exact: true }).click()
    await firstPanel.getByRole('checkbox').first().check()
    try {
      await firstPanel.getByRole('button', { name: 'Save selected findings' }).click()
      await expect.poll(() => state.saveRequests.length).toBe(1)
      const aborted = page.waitForEvent('requestfailed', (request) =>
        request.method() === 'POST' && request.url().endsWith('/' + state.companies[0].company_id + '/research/findings'),
      )
      await page.getByRole('link', { name: 'Contacts', exact: true }).click()
      await expect(page.getByRole('heading', { name: 'Contacts', exact: true })).toBeVisible()
      expect((await aborted).failure()).not.toBeNull()
      await expect(firstPanel).toHaveCount(0)
      state.saveError = ''
      state.saveResponse = undefined
      state.saveWait = secondWait
      const original = state.researchResult as CompanyResearchResult
      state.researchResult = { ...original, findings: [{ ...original.findings[0], value: 'Current company sector' }] }
      await page.getByRole('link', { name: 'Companies', exact: true }).click()
      const panel = await openResearch(page, 'Company 2')
      await panel.getByRole('button', { name: 'Research website', exact: true }).click()
      await expect(panel.getByText('Current company sector', { exact: true })).toBeVisible()
      await expect(panel.getByRole('checkbox')).not.toBeChecked()
      await expect(panel.getByRole('checkbox')).toBeEnabled()
      await panel.getByRole('checkbox').check()
      await panel.getByRole('button', { name: 'Save selected findings' }).click()
      await expect.poll(() => state.saveRequests.length).toBe(2)
      releaseFirst()
      await expect.poll(() => state.saveFinished).toEqual([state.companies[0].company_id])
      await expect(panel.getByRole('listitem')).toHaveCount(1)
      await expect(panel.getByText('Current company sector', { exact: true })).toBeVisible()
      await expect(panel.getByText(original.findings[0].value, { exact: true })).toHaveCount(0)
      await expect(panel.getByRole('status')).toHaveText('Saving selected findings…')
      await expect(panel.getByRole('alert')).toHaveCount(0)
      await expect(panel.getByText('Saved', { exact: true })).toHaveCount(0)
      await expect(panel.getByText('1 selected', { exact: true })).toBeVisible()
      await expect(panel.getByRole('checkbox')).toBeChecked()
      await expect(panel.getByRole('checkbox')).toBeDisabled()
      await expect(panel.getByRole('button', { name: 'Saving…', exact: true })).toBeDisabled()
      await expect(panel.getByRole('button', { name: 'Close research' })).toBeDisabled()
    } finally {
      releaseFirst()
      releaseSecond()
    }
    const panel = page.getByRole('region', { name: 'Research Company 2', exact: true })
    await expect(panel.getByRole('status')).toHaveText('Selected findings saved.')
    await expect(panel.getByRole('alert')).toHaveCount(0)
    await expect(panel.getByRole('checkbox')).toBeDisabled()
    await expect(panel.getByRole('checkbox')).not.toBeChecked()
    await expect(panel.getByRole('button', { name: 'Close research' })).toBeEnabled()
    expect(state.saveRequests.map((request) => request.companyID)).toEqual(state.companies.slice(0, 2).map((company) => company.company_id))
    expect(state.saveRequests.map((request) => request.csrf)).toEqual(['csrf-test', 'csrf-test'])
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

test('saved research loads only when opened and shows the selected company findings', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const [firstCompany, secondCompany] = state.companies
  firstCompany.website_url = null
  state.settings = { default_provider: null, providers: [] }
  const firstItems = savedResearch(firstCompany.company_id, state.researchResult as CompanyResearchResult)
  const secondItems = makeSavedFindings(secondCompany.company_id, 1, 100)
  state.savedFindings = [...firstItems, ...secondItems]
  await page.goto('/#companies')
  const firstCard = companyCard(page, firstCompany.name)
  const secondCard = companyCard(page, secondCompany.name)
  await expect(firstCard).toBeVisible()
  await expect(page.getByRole('region', { name: 'Saved research', exact: true })).toHaveCount(0)
  expect(state.listingRequests).toEqual([])
  const panel = await openSavedResearch(page)
  const rows = panel.getByRole('list', { name: 'Saved research findings' }).getByRole('listitem')
  await expect(rows).toHaveCount(4)
  await expect(rows.getByRole('heading', { level: 4 })).toHaveText(['Sector', 'Product', 'Summary', 'Contact email'])
  await expect(firstCard.getByRole('button', { name: 'Hide saved research' })).toHaveAttribute('aria-expanded', 'true')
  for (const [index, finding] of firstItems.entries()) {
    const row = rows.nth(index)
    await expect(row.getByText(finding.value, { exact: true })).toBeVisible()
    await expect(row.locator('blockquote')).toHaveText(finding.evidence)
    await expect(row.getByRole('link')).toHaveAttribute('href', finding.source_url)
    await expect(row.locator('time').nth(0)).toHaveAttribute('datetime', finding.retrieved_at)
    await expect(row.locator('time').nth(1)).toHaveAttribute('datetime', finding.created_at)
  }
  const secondPanel = await openSavedResearch(page, secondCompany.name)
  await expect(panel).toHaveCount(0)
  await expect(firstCard.getByRole('button', { name: 'Show saved research' })).toHaveAttribute('aria-expanded', 'false')
  await expect(secondCard.getByRole('button', { name: 'Hide saved research' })).toHaveAttribute('aria-expanded', 'true')
  await expect(secondPanel.getByRole('listitem')).toHaveCount(1)
  await expect(secondPanel.getByText(secondItems[0].value, { exact: true })).toBeVisible()
  await expect(secondPanel.getByText(firstItems[0].value, { exact: true })).toHaveCount(0)
  await secondCard.getByRole('button', { name: 'Hide saved research' }).click()
  await expect(secondPanel).toHaveCount(0)
  expect(state.listingRequests).toEqual([firstCompany, secondCompany].map((company) => ({
    companyID: company.company_id, limit: 25, offset: 0,
  })))
  expect(state.providerCalls).toBe(0)
  expect(state.requests).toEqual([])
  expect(state.deletionRequests).toEqual([])
  expect(state.writes).toEqual([])
})

test('saved research paginates and refreshes independently of the company list', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const company = state.companies[25]
  state.savedFindings = makeSavedFindings(company.company_id, 26)
  await page.goto('/#companies')
  await page.getByRole('button', { name: 'Next', exact: true }).click()
  const panel = await openSavedResearch(page, company.name)
  const rows = panel.getByRole('list', { name: 'Saved research findings' }).getByRole('listitem')
  await expect(rows).toHaveCount(25)
  await expect(rows.first().getByText('Finding 1', { exact: true })).toBeVisible()
  await expect(rows.last().getByText('Finding 25', { exact: true })).toBeVisible()
  await expect(panel.getByText('Page 1', { exact: true })).toBeVisible()
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeDisabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeEnabled()
  await panel.getByRole('button', { name: 'Next', exact: true }).click()
  await expect(rows).toHaveCount(1)
  await expect(rows.getByText('Finding 26', { exact: true })).toBeVisible()
  await expect(panel.getByText('Page 2', { exact: true })).toBeVisible()
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  state.savedFindings[25].value = 'Updated finding 26'
  await panel.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(rows.getByText('Updated finding 26', { exact: true })).toBeVisible()
  await expect(panel.getByText('Page 2', { exact: true })).toBeVisible()
  state.savedFindings = state.savedFindings.slice(0, 25)
  await panel.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(panel.getByRole('status')).toHaveText('No saved research on this page.')
  await expect(panel.getByText('No saved research yet.', { exact: true })).toHaveCount(0)
  await expect(rows).toHaveCount(0)
  await expect(panel.getByText('Page 2', { exact: true })).toBeVisible()
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  await panel.getByRole('button', { name: 'Previous', exact: true }).click()
  await expect(rows).toHaveCount(25)
  await expect(panel.getByText('Page 1', { exact: true })).toBeVisible()
  await expect(panel.getByRole('status')).toHaveCount(0)
  expect(state.listingRequests).toEqual([0, 25, 25, 25, 0].map((offset) => ({
    companyID: company.company_id, limit: 25, offset,
  })))
  expect(state.companyListRequests).toEqual([{ limit: 25, offset: 0 }, { limit: 25, offset: 25 }])
  await expect(companyCard(page, 'Company 26')).toBeVisible()
  await expect(companyCard(page, 'Company 1')).toHaveCount(0)
  expect(state.writes).toEqual([])
})

test('saved research distinguishes loading and errors from empty results and retries listing', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const company = state.companies[0]
  state.savedFindings = makeSavedFindings(company.company_id, 1)
  state.listingError = 'Database operation failed. Please try again.'
  let release!: () => void
  state.listingWait = new Promise<void>((resolve) => { release = resolve })
  await page.goto('/#companies')
  const panel = await openSavedResearch(page)
  const rows = panel.getByRole('list', { name: 'Saved research findings' }).getByRole('listitem')
  try {
    await expect.poll(() => state.listingRequests.length).toBe(1)
    await expect(panel.getByRole('status')).toHaveText('Loading saved research…')
    await expect(panel.getByRole('alert')).toHaveCount(0)
    await expect(rows).toHaveCount(0)
    for (const name of ['Previous', 'Next', 'Refresh']) {
      await expect(panel.getByRole('button', { name, exact: true })).toBeDisabled()
    }
    for (const message of ['No saved research yet.', 'No saved research on this page.']) {
      await expect(panel.getByText(message, { exact: true })).toHaveCount(0)
    }
  } finally {
    release()
  }
  await expect(panel.getByRole('alert')).toContainText(state.listingError)
  await expect(panel.getByRole('status')).toHaveCount(0)
  await expect(rows).toHaveCount(0)
  await expect(panel.getByRole('button', { name: 'Retry', exact: true })).toBeEnabled()
  state.listingWait = null
  state.listingError = ''
  await panel.getByRole('button', { name: 'Retry', exact: true }).click()
  await expect(rows).toHaveCount(1)
  await expect(rows.getByText('Finding 1', { exact: true })).toBeVisible()
  await expect(panel.getByRole('alert')).toHaveCount(0)
  await expect(panel.getByRole('status')).toHaveCount(0)
  await expect(panel.getByRole('button', { name: 'Retry', exact: true })).toHaveCount(0)
  state.savedFindings = []
  await panel.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(panel.getByRole('status')).toHaveText('No saved research yet.')
  await expect(rows).toHaveCount(0)
  await expect(panel.getByText('No saved research on this page.', { exact: true })).toHaveCount(0)
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeDisabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  await expect(panel.getByRole('button', { name: 'Refresh', exact: true })).toBeEnabled()
  expect(state.listingRequests).toEqual(Array.from({ length: 3 }, () => ({ companyID: company.company_id, limit: 25, offset: 0 })))
  expect(state.companyListRequests).toEqual([{ limit: 25, offset: 0 }])
  expect(state.writes).toEqual([])
})

test('saved research renders markup as text and only safe sources as links', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const safeSources = ['https://company.example/about', 'http://company.example/products']
  const unsafeSources = [
    'javascript:alert(1)', 'data:text/html,<script>alert(1)</script>',
    'https://user:password@company.example', '//company.example', '/relative', 'https://',
    'https://company.example/a b', 'https://company.example/\u0000x',
  ]
  const sources = [...safeSources, ...unsafeSources]
  state.savedFindings = makeSavedFindings(state.companies[0].company_id, sources.length)
  for (const [index, source] of sources.entries()) state.savedFindings[index].source_url = source
  const markup = '<img src=x onerror="alert(1)"> Fictional résumé text in İstanbul.'
  state.savedFindings[0].value = '<script>alert(1)</script> Geliştirici araçları 🚀'
  state.savedFindings[0].evidence = markup
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/#companies')
  const panel = await openSavedResearch(page)
  const rows = panel.getByRole('list', { name: 'Saved research findings' }).getByRole('listitem')
  await expect(rows).toHaveCount(sources.length)
  await expect(rows.first().getByText(state.savedFindings[0].value, { exact: true })).toBeVisible()
  await expect(rows.first().locator('blockquote')).toHaveText(markup)
  await expect(panel.locator('img, script, iframe')).toHaveCount(0)
  for (const [index, source] of sources.entries()) {
    const row = rows.nth(index)
    if (index < safeSources.length) {
      await expect(row.getByRole('link')).toHaveAttribute('href', source)
      await expect(row.getByRole('link')).toHaveAttribute('target', '_blank')
      await expect(row.getByRole('link')).toHaveAttribute('rel', 'noopener noreferrer')
    } else {
      await expect(row.getByRole('link')).toHaveCount(0)
      await expect(row.getByText('Source: ' + source, { exact: true })).toBeVisible()
    }
  }
  await expect(panel.getByRole('link')).toHaveCount(safeSources.length)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  expect(state.deletionRequests).toEqual([])
  expect(state.writes).toEqual([])
})

test('removal requires confirmation and refreshes only the selected company findings', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const [firstCompany, secondCompany] = state.companies
  const items = makeSavedFindings(firstCompany.company_id, 2)
  state.savedFindings = [...items, ...makeSavedFindings(secondCompany.company_id, 1, 100)]
  await page.goto('/#companies')
  const panel = await openSavedResearch(page)
  const rows = panel.getByRole('list', { name: 'Saved research findings' }).getByRole('listitem')
  const remove = panel.getByRole('button', { name: 'Remove finding: Summary: Finding 1', exact: true })
  await expect(rows).toHaveCount(2)
  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toBe('Remove saved research finding "Finding 1"? This cannot be undone.')
    await dialog.dismiss()
  })
  await remove.click()
  await expect(remove).toBeEnabled()
  await expect(rows).toHaveCount(2)
  expect(state.deletionRequests).toEqual([])
  expect(state.listingRequests).toHaveLength(1)
  page.on('dialog', async (dialog) => { await dialog.accept() })
  await remove.click()
  await expect(panel.getByText('Research finding removed.', { exact: true })).toBeVisible()
  await expect(rows).toHaveCount(1)
  await expect(rows.getByText('Finding 2', { exact: true })).toBeVisible()
  await expect(remove).toHaveCount(0)
  await expect(panel.getByRole('alert')).toHaveCount(0)
  expect(state.deletionRequests).toEqual([{
    companyID: firstCompany.company_id, findingID: items[0].finding_id, csrf: 'csrf-test', body: null,
  }])
  await rows.getByRole('button', { name: 'Remove finding: Summary: Finding 2', exact: true }).click()
  await expect(panel.getByText('Research finding removed.', { exact: true })).toBeVisible()
  await expect(panel.getByText('No saved research yet.', { exact: true })).toBeVisible()
  await expect(rows).toHaveCount(0)
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeDisabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  await expect(panel.getByRole('button', { name: 'Refresh', exact: true })).toBeEnabled()
  expect(state.deletionRequests).toEqual(items.map((item) => ({
    companyID: firstCompany.company_id, findingID: item.finding_id, csrf: 'csrf-test', body: null,
  })))
  expect(state.listingRequests).toEqual(Array.from({ length: 3 }, () => ({
    companyID: firstCompany.company_id, limit: 25, offset: 0,
  })))
  const secondPanel = await openSavedResearch(page, secondCompany.name)
  await expect(secondPanel.getByRole('listitem')).toHaveCount(1)
  await expect(secondPanel.getByText('Finding 100', { exact: true })).toBeVisible()
  expect(state.companyListRequests).toEqual([{ limit: 25, offset: 0 }])
  expect(state.saveRequests).toEqual([])
  expect(state.writes).toEqual([])
})

test('removing the only finding on a later page returns to the previous page', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const company = state.companies[0]
  state.savedFindings = makeSavedFindings(company.company_id, 26)
  const lastItem = state.savedFindings[25]
  await page.goto('/#companies')
  const panel = await openSavedResearch(page)
  await panel.getByRole('button', { name: 'Next', exact: true }).click()
  await expect(panel.getByRole('listitem')).toHaveCount(1)
  await expect(panel.getByText('Page 2', { exact: true })).toBeVisible()
  page.once('dialog', async (dialog) => { await dialog.accept() })
  await panel.getByRole('button', { name: 'Remove finding: Summary: Finding 26', exact: true }).click()
  await expect(panel.getByText('Page 1', { exact: true })).toBeVisible()
  await expect(panel.getByRole('listitem')).toHaveCount(25)
  await expect(panel.getByText('Research finding removed.', { exact: true })).toBeVisible()
  await expect(panel.getByText('Finding 26', { exact: true })).toHaveCount(0)
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeDisabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  expect(state.listingRequests).toEqual([0, 25, 0].map((offset) => ({ companyID: company.company_id, limit: 25, offset })))
  expect(state.deletionRequests).toEqual([{
    companyID: company.company_id, findingID: lastItem.finding_id, csrf: 'csrf-test', body: null,
  }])
  expect(state.companyListRequests).toEqual([{ limit: 25, offset: 0 }])
  expect(state.writes).toEqual([])
})

test('pending removal prevents duplicate requests and locks removal and page controls', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const company = state.companies[0]
  state.savedFindings = makeSavedFindings(company.company_id, 51)
  const target = state.savedFindings[25]
  let release!: () => void
  state.deleteWait = new Promise<void>((resolve) => { release = resolve })
  await page.goto('/#companies')
  const panel = await openSavedResearch(page)
  await panel.getByRole('button', { name: 'Next', exact: true }).click()
  await expect(panel.getByRole('listitem')).toHaveCount(25)
  for (const name of ['Previous', 'Next', 'Refresh']) {
    await expect(panel.getByRole('button', { name, exact: true })).toBeEnabled()
  }
  let confirmations = 0
  page.on('dialog', async (dialog) => {
    confirmations++
    await dialog.accept()
  })
  try {
    await panel.getByRole('button', { name: 'Remove finding: Summary: Finding 26', exact: true }).evaluate((button: HTMLButtonElement) => {
      button.click()
      button.click()
    })
    await expect.poll(() => state.deletionRequests.length).toBe(1)
    await expect(panel.getByRole('status')).toHaveText('Removing research finding…')
    await expect(panel.getByRole('button', { name: 'Removing finding: Summary: Finding 26', exact: true })).toBeDisabled()
    await expect(panel.getByRole('button', { name: 'Removing finding: Summary: Finding 26', exact: true })).toHaveText('Removing…')
    for (const button of await panel.getByRole('listitem').getByRole('button').all()) await expect(button).toBeDisabled()
    for (const name of ['Previous', 'Next', 'Refresh']) {
      await expect(panel.getByRole('button', { name, exact: true })).toBeDisabled()
    }
    await expect(panel.getByText('Finding 26', { exact: true })).toBeVisible()
    expect(state.listingRequests).toHaveLength(2)
    expect(confirmations).toBe(1)
  } finally {
    release()
  }
  await expect(panel.getByText('Research finding removed.', { exact: true })).toBeVisible()
  await expect(panel.getByText('Finding 26', { exact: true })).toHaveCount(0)
  await expect(panel.getByRole('listitem')).toHaveCount(25)
  for (const button of await panel.getByRole('listitem').getByRole('button').all()) await expect(button).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Refresh', exact: true })).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  expect(state.deletionRequests).toEqual([{
    companyID: company.company_id, findingID: target.finding_id, csrf: 'csrf-test', body: null,
  }])
  expect(state.listingRequests).toEqual([0, 25, 25].map((offset) => ({ companyID: company.company_id, limit: 25, offset })))
  expect(state.writes).toEqual([])
})

test('removal errors and malformed success responses preserve rows and allow retry', async ({ page }) => {
  const state = await mockResearchAPI(page)
  const company = state.companies[0]
  state.savedFindings = makeSavedFindings(company.company_id, 1)
  const finding = state.savedFindings[0]
  await page.goto('/#companies')
  const panel = await openSavedResearch(page)
  const rows = panel.getByRole('listitem')
  const remove = panel.getByRole('button', { name: 'Remove finding: Summary: Finding 1', exact: true })
  await expect(rows).toHaveCount(1)
  page.on('dialog', async (dialog) => { await dialog.accept() })
  const failures: { name: string, status?: number, error?: string, response?: unknown }[] = [
    { name: 'server error', status: 503, error: 'Database operation failed. Please try again.' },
    { name: 'missing finding', status: 404, error: 'Record not found' },
    { name: 'null response', response: null },
    { name: 'missing status', response: {} },
    { name: 'incorrect status', response: { status: 'pending' } },
    { name: 'null status', response: { status: null } },
    { name: 'boolean status', response: { status: true } },
    { name: 'array status', response: { status: ['deleted'] } },
    { name: 'string response', response: 'deleted' },
    { name: 'array response', response: [{ status: 'deleted' }] },
  ]
  for (const failure of failures) {
    await test.step(failure.name, async () => {
      state.deleteError = failure.error ?? ''
      state.deleteStatus = failure.status ?? 503
      state.deleteResponse = failure.response
      await remove.click()
      const message = failure.error || (failure.response === null
        ? 'The server returned an invalid response.'
        : 'The server returned an invalid deletion response. Please try again.')
      await expect(panel.getByRole('alert')).toHaveText(message)
      await expect(rows).toHaveCount(1)
      await expect(rows.getByText(finding.value, { exact: true })).toBeVisible()
      await expect(rows.locator('blockquote')).toHaveText(finding.evidence)
      await expect(remove).toBeEnabled()
      await expect(panel.getByRole('status')).toHaveCount(0)
      await expect(panel.getByRole('button', { name: 'Refresh', exact: true })).toBeEnabled()
      expect(state.listingRequests).toHaveLength(1)
    })
  }
  state.deleteError = ''
  state.deleteResponse = undefined
  await remove.click()
  await expect(panel.getByText('No saved research yet.', { exact: true })).toBeVisible()
  await expect(panel.getByText('Research finding removed.', { exact: true })).toBeVisible()
  await expect(rows).toHaveCount(0)
  await expect(panel.getByRole('alert')).toHaveCount(0)
  expect(state.deletionRequests).toEqual(Array.from({ length: failures.length + 1 }, () => ({
    companyID: company.company_id, findingID: finding.finding_id, csrf: 'csrf-test', body: null,
  })))
  expect(state.listingRequests).toEqual(Array.from({ length: 2 }, () => ({ companyID: company.company_id, limit: 25, offset: 0 })))
  expect(state.writes).toEqual([])
})

test('changing pages and refreshing clear removal messages and errors', async ({ page }) => {
  const state = await mockResearchAPI(page)
  state.savedFindings = makeSavedFindings(state.companies[0].company_id, 27)
  await page.goto('/#companies')
  const panel = await openSavedResearch(page)
  const rows = panel.getByRole('listitem')
  await expect(rows).toHaveCount(25)
  page.on('dialog', async (dialog) => { await dialog.accept() })
  await rows.first().getByRole('button').click()
  await expect(panel.getByText('Research finding removed.', { exact: true })).toBeVisible()
  await expect(panel.getByText('Finding 1', { exact: true })).toHaveCount(0)
  await panel.getByRole('button', { name: 'Next', exact: true }).click()
  await expect(rows).toHaveCount(1)
  await expect(panel.getByRole('status')).toHaveCount(0)
  state.deleteError = 'Unable to remove this finding.'
  await rows.getByRole('button').click()
  await expect(panel.getByRole('alert')).toHaveText(state.deleteError)
  await panel.getByRole('button', { name: 'Previous', exact: true }).click()
  await expect(rows).toHaveCount(25)
  await expect(panel.getByRole('alert')).toHaveCount(0)
  await rows.first().getByRole('button').click()
  await expect(panel.getByRole('alert')).toHaveText(state.deleteError)
  await panel.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(rows).toHaveCount(25)
  await expect(panel.getByRole('alert')).toHaveCount(0)
  await expect(rows.first().getByText('Finding 2', { exact: true })).toBeVisible()
  state.deleteError = ''
  await rows.first().getByRole('button').click()
  await expect(panel.getByText('Research finding removed.', { exact: true })).toBeVisible()
  await expect(panel.getByText('Finding 2', { exact: true })).toHaveCount(0)
  await panel.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(rows).toHaveCount(25)
  await expect(panel.getByRole('status')).toHaveCount(0)
  await expect(panel.getByRole('alert')).toHaveCount(0)
  expect(state.deletionRequests).toHaveLength(4)
  expect(state.writes).toEqual([])
})

for (const { operation, action, outcome } of [
  { operation: 'listing', action: 'close', outcome: 'success' },
  { operation: 'listing', action: 'switch company', outcome: 'failure' },
  { operation: 'listing', action: 'navigate', outcome: 'success' },
  { operation: 'removal', action: 'close', outcome: 'success' },
  { operation: 'removal', action: 'switch company', outcome: 'failure' },
  { operation: 'removal', action: 'navigate', outcome: 'invalid response' },
] as const) {
  test(action + ' aborts saved research ' + operation + ' and ignores a late ' + outcome, async ({ page }) => {
    const state = await mockResearchAPI(page)
    const [firstCompany, secondCompany] = state.companies
    state.savedFindings = [
      ...makeSavedFindings(firstCompany.company_id, 1),
      ...makeSavedFindings(secondCompany.company_id, 1, 100),
    ]
    const firstFindingID = state.savedFindings[0].finding_id
    let release!: () => void
    const wait = new Promise<void>((resolve) => { release = resolve })
    if (operation === 'listing') {
      state.listingWait = wait
      if (outcome === 'failure') state.listingError = 'Old listing failed.'
    } else {
      state.deleteWait = wait
      if (outcome === 'failure') state.deleteError = 'Old removal failed.'
      if (outcome === 'invalid response') state.deleteResponse = { status: 'pending' }
    }
    await page.goto('/#companies')
    const firstPanel = await openSavedResearch(page)
    try {
      if (operation === 'listing') {
        await expect.poll(() => state.listingRequests.length).toBe(1)
        await expect(firstPanel.getByRole('status')).toHaveText('Loading saved research…')
      } else {
        page.once('dialog', async (dialog) => { await dialog.accept() })
        await firstPanel.getByRole('button', { name: 'Remove finding: Summary: Finding 1', exact: true }).click()
        await expect.poll(() => state.deletionRequests.length).toBe(1)
        await expect(firstPanel.getByRole('status')).toHaveText('Removing research finding…')
      }
      const path = '/api/companies/' + firstCompany.company_id + '/research/findings' +
        (operation === 'removal' ? '/' + firstFindingID : '')
      const aborted = page.waitForEvent('requestfailed', (request) =>
        request.method() === (operation === 'listing' ? 'GET' : 'DELETE') && new URL(request.url()).pathname === path,
      )
      state.listingWait = null
      state.listingError = ''
      state.deleteWait = null
      state.deleteError = ''
      state.deleteResponse = undefined
      if (action === 'close') {
        await companyCard(page, firstCompany.name).getByRole('button', { name: 'Hide saved research' }).click()
        await expect(firstPanel).toHaveCount(0)
      } else if (action === 'navigate') {
        await page.getByRole('link', { name: 'Contacts', exact: true }).click()
        await expect(page.getByRole('heading', { name: 'Contacts', exact: true })).toBeVisible()
        await expect(firstPanel).toHaveCount(0)
        await page.getByRole('link', { name: 'Companies', exact: true }).click()
      }
      const secondPanel = await openSavedResearch(page, secondCompany.name)
      expect((await aborted).failure()).not.toBeNull()
      await expect(firstPanel).toHaveCount(0)
      await expect(secondPanel.getByRole('listitem')).toHaveCount(1)
      await expect(secondPanel.getByText('Finding 100', { exact: true })).toBeVisible()
      expect(operation === 'listing' ? state.listingFinished : state.deleteFinished).toEqual(
        operation === 'listing' ? [secondCompany.company_id] : [],
      )
    } finally {
      release()
    }
    if (operation === 'listing') {
      await expect.poll(() => state.listingFinished).toEqual([secondCompany.company_id, firstCompany.company_id])
      expect(state.deletionRequests).toEqual([])
    } else {
      await expect.poll(() => state.deleteFinished).toEqual([firstCompany.company_id])
      expect(state.deletionRequests).toEqual([{
        companyID: firstCompany.company_id, findingID: firstFindingID, csrf: 'csrf-test', body: null,
      }])
    }
    const panel = companyCard(page, secondCompany.name).getByRole('region', { name: 'Saved research', exact: true })
    await expect(page.getByRole('region', { name: 'Saved research', exact: true })).toHaveCount(1)
    await expect(panel.getByRole('listitem')).toHaveCount(1)
    await expect(panel.getByText('Finding 100', { exact: true })).toBeVisible()
    await expect(panel.getByText('Finding 1', { exact: true })).toHaveCount(0)
    await expect(panel.getByRole('alert')).toHaveCount(0)
    await expect(panel.getByRole('status')).toHaveCount(0)
    await expect(panel.getByRole('button', { name: 'Remove finding: Summary: Finding 100', exact: true })).toBeEnabled()
    await expect(panel.getByRole('button', { name: 'Refresh', exact: true })).toBeEnabled()
    expect(state.listingRequests).toEqual([firstCompany, secondCompany].map((company) => ({
      companyID: company.company_id, limit: 25, offset: 0,
    })))
    expect(state.writes).toEqual([])
  })
}
