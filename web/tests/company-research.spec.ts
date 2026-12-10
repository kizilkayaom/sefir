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
    listingRequests: [] as { companyID: string, limit: number, offset: number }[],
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
      state.listingRequests.push({ companyID: findings[1], limit, offset })
      const items = state.savedFindings.filter((finding) => finding.company_id === findings[1])
      return reply({ items: items.slice(offset, offset + limit), offset, next_offset: offset + limit, has_more: offset + limit < items.length })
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
