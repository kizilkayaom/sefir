import { expect, test } from '@playwright/test'
import type { Page } from '@playwright/test'

import type { Company, CompanyInput, Contact } from '../src/types/api'

async function mockCompaniesAPI(page: Page) {
  const state = {
    companies: Array.from({ length: 26 }, (_, index): Company => ({
      company_id: `${String(index + 1).padStart(8, '0')}-1111-4111-8111-111111111111`,
      name: `Company ${index + 1}`,
      website_url: 'https://example.com/products',
      contact_email: 'contact@example.com',
      sector: 'Software tools',
      summary: 'Builds résumé tools.\n  Supports small teams.',
      created_at: '2026-12-02T09:00:00Z',
      updated_at: '2026-12-02T09:00:00Z',
    })),
    lists: [] as number[],
    companyContacts: [] as Contact[],
    contactRequests: [] as { companyID: string, limit: number, offset: number }[],
    finishedContactRequests: [] as string[],
    contactError: '',
    contactWait: null as Promise<void> | null,
    saves: [] as { method: string, id: string | null, input: CompanyInput, csrf: string | undefined }[],
    saveError: '',
    saveWait: null as Promise<void> | null,
    deletes: [] as { id: string, csrf: string | undefined }[],
    deleteError: '',
    deleteWait: null as Promise<void> | null,
  }
  await page.route('**/api/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const reply = (body: unknown, status = 200) => route.fulfill({ status, json: body })
    if (url.pathname === '/api/session') {
      return reply({ authenticated: true, owner: 'Owner', csrf_token: 'csrf-test' })
    }
    if (url.pathname === '/api/contacts') {
      return reply({ items: [], offset: 0, next_offset: 25, has_more: false })
    }
    if (url.pathname === '/api/companies' && request.method() === 'GET') {
      const offset = Number(url.searchParams.get('offset'))
      const limit = Number(url.searchParams.get('limit'))
      state.lists.push(offset)
      return reply({
        items: state.companies.slice(offset, offset + limit), offset,
        next_offset: offset + limit, has_more: offset + limit < state.companies.length,
      })
    }
    const contactsMatch = /^\/api\/companies\/([^/]+)\/contacts$/.exec(url.pathname)
    if (contactsMatch && request.method() === 'GET') {
      const companyID = contactsMatch[1]
      const limit = Number(url.searchParams.get('limit'))
      const offset = Number(url.searchParams.get('offset'))
      state.contactRequests.push({ companyID, limit, offset })
      if (state.contactWait) await state.contactWait
      if (state.contactError) return reply({ error: state.contactError }, 503)
      const contacts = state.companyContacts.filter((contact) => contact.company_id === companyID)
      const items = contacts.slice(offset, offset + limit)
      await reply({ items, offset, next_offset: offset + items.length, has_more: offset + limit < contacts.length })
      state.finishedContactRequests.push(companyID)
      return
    }
    const update = /^\/api\/companies\/([^/]+)$/.exec(url.pathname)
    if (update && request.method() === 'DELETE') {
      const id = update[1]
      state.deletes.push({ id, csrf: request.headers()['x-csrf-token'] })
      if (state.deleteWait) await state.deleteWait
      if (state.deleteError) return reply({ error: state.deleteError }, 503)
      state.companies = state.companies.filter((company) => company.company_id !== id)
      return reply({ status: 'deleted' })
    }
    if ((url.pathname === '/api/companies' && request.method() === 'POST') || (update && request.method() === 'PUT')) {
      const input = request.postDataJSON() as CompanyInput
      const id = update?.[1] ?? null
      state.saves.push({ method: request.method(), id, input, csrf: request.headers()['x-csrf-token'] })
      if (state.saveWait) await state.saveWait
      if (state.saveError) return reply({ error: state.saveError }, 422)
      const saved: Company = {
        company_id: id ?? '99999999-1111-4111-8111-111111111111',
        name: input.name.trim(),
        website_url: input.website_url.trim() || null,
        contact_email: input.contact_email.trim() || null,
        sector: input.sector.trim() || null,
        summary: input.summary.trim() || null,
        created_at: '2026-12-02T09:00:00Z',
        updated_at: '2026-12-02T10:00:00Z',
      }
      if (id) state.companies = state.companies.map((company) => company.company_id === id ? saved : company)
      else state.companies.unshift(saved)
      return reply(saved, id ? 200 : 201)
    }
    return reply({ error: 'Unexpected test request' }, 404)
  })
  return state
}

test('company creation prevents duplicate saves and returns to the first page', async ({ page }) => {
  const state = await mockCompaniesAPI(page)
  await page.goto('/#companies')
  await expect(page.getByRole('link', { name: 'Companies', exact: true })).toHaveAttribute('aria-current', 'page')
  await page.getByRole('button', { name: 'Next', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Company 26', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Add company', exact: true }).click()
  const form = page.getByRole('form', { name: 'Add company', exact: true })
  await expect(form.getByRole('button', { name: 'Save company' })).toBeDisabled()
  await form.getByLabel('Name', { exact: true }).fill(' New Example ')
  await form.getByLabel('Website URL').fill('https://example.com/new')
  await form.getByLabel('Contact email').fill('new@example.com')
  await form.getByLabel('Sector').fill('Research tools')
  await form.getByLabel('Summary').fill('First line.\n  Second line.')
  let release!: () => void
  state.saveWait = new Promise<void>((resolve) => { release = resolve })
  try {
    await form.evaluate((element: HTMLFormElement) => {
      element.requestSubmit()
      element.requestSubmit()
    })
    await expect.poll(() => state.saves.length).toBe(1)
    await expect(form.getByLabel('Name', { exact: true })).toBeDisabled()
    await expect(form.getByRole('button', { name: 'Saving…' })).toBeDisabled()
    await expect(form.getByRole('button', { name: 'Cancel', exact: true })).toBeDisabled()
    for (const name of ['Add company', 'Previous', 'Next', 'Refresh', 'Edit Company 26', 'Delete Company 26']) {
      await expect(page.getByRole('button', { name, exact: true })).toBeDisabled()
    }
  } finally {
    release()
  }
  await expect(form).toHaveCount(0)
  await expect(page.getByRole('status')).toHaveText('New Example added.')
  await expect(page.getByRole('heading', { name: 'New Example', exact: true })).toBeVisible()
  expect(state.lists.at(-1)).toBe(0)
  expect(state.saves).toEqual([{
    method: 'POST', id: null, csrf: 'csrf-test',
    input: {
      name: ' New Example ', website_url: 'https://example.com/new', contact_email: 'new@example.com',
      sector: 'Research tools', summary: 'First line.\n  Second line.',
    },
  }])
})

test('company edits clear optional fields and refresh the current page', async ({ page }) => {
  const state = await mockCompaniesAPI(page)
  await page.goto('/#companies')
  await page.getByRole('button', { name: 'Next', exact: true }).click()
  await page.getByRole('button', { name: 'Edit Company 26', exact: true }).click()
  const form = page.getByRole('form', { name: 'Edit company', exact: true })
  await expect(form.getByLabel('Name', { exact: true })).toHaveValue('Company 26')
  await expect(form.getByLabel('Website URL')).toHaveValue('https://example.com/products')
  await expect(form.getByLabel('Summary')).toHaveValue('Builds résumé tools.\n  Supports small teams.')
  await expect(form.getByRole('button', { name: 'Save company' })).toBeDisabled()
  await form.getByLabel('Name', { exact: true }).fill('Renamed company')
  for (const label of ['Website URL', 'Contact email', 'Sector', 'Summary']) {
    await form.getByRole('textbox', { name: label, exact: true }).fill('')
  }
  await form.getByRole('button', { name: 'Save company' }).click()
  await expect(form).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Renamed company', exact: true })).toBeVisible()
  await expect(page.getByRole('status')).toHaveText('Renamed company updated.')
  expect(state.lists.at(-1)).toBe(25)
  expect(state.saves).toEqual([{
    method: 'PUT', id: state.companies[25].company_id, csrf: 'csrf-test',
    input: { name: 'Renamed company', website_url: '', contact_email: '', sector: '', summary: '' },
  }])
  await page.getByRole('button', { name: 'Edit Renamed company', exact: true }).click()
  for (const label of ['Website URL', 'Contact email', 'Sector', 'Summary']) {
    await expect(form.getByRole('textbox', { name: label, exact: true })).toHaveValue('')
  }
  await form.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(form).toHaveCount(0)
  expect(state.saves).toHaveLength(1)
})

test('failed company saves preserve form values and allow retry', async ({ page }) => {
  const state = await mockCompaniesAPI(page)
  state.saveError = 'Website URL must be an absolute HTTP or HTTPS URL with a hostname and no embedded credentials'
  await page.goto('/#companies')
  await page.getByRole('button', { name: 'Add company', exact: true }).click()
  const form = page.getByRole('form', { name: 'Add company', exact: true })
  await form.getByLabel('Name', { exact: true }).fill('Retry company')
  await form.getByLabel('Website URL').fill('ftp://example.com')
  await form.getByLabel('Summary').fill('Keep these notes.')
  await form.getByRole('button', { name: 'Save company' }).click()
  await expect(form.getByRole('alert')).toHaveText(state.saveError)
  await expect(form.getByLabel('Name', { exact: true })).toHaveValue('Retry company')
  await expect(form.getByLabel('Website URL')).toHaveValue('ftp://example.com')
  await expect(form.getByLabel('Summary')).toHaveValue('Keep these notes.')
  await expect(form.getByRole('button', { name: 'Save company' })).toBeEnabled()
  await form.getByLabel('Website URL').fill('https://example.com')
  state.saveError = ''
  await form.getByRole('button', { name: 'Save company' }).click()
  await expect(form).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Retry company', exact: true })).toBeVisible()
  expect(state.saves).toHaveLength(2)
  expect(state.saves[1].input).toEqual({
    name: 'Retry company', website_url: 'https://example.com', contact_email: '', sector: '', summary: 'Keep these notes.',
  })
})

test('company forms confirm before discarding changes or navigating away', async ({ page }) => {
  const state = await mockCompaniesAPI(page)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/#companies')
  await page.getByRole('button', { name: 'Edit Company 1', exact: true }).click()
  const form = page.getByRole('form', { name: 'Edit company', exact: true })
  await form.getByLabel('Summary').fill('Unsaved notes.')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toBe('Discard your unsaved company changes?')
    await dialog.dismiss()
  })
  await form.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(form.getByLabel('Summary')).toHaveValue('Unsaved notes.')
  page.once('dialog', async (dialog) => { await dialog.dismiss() })
  await page.getByRole('link', { name: 'Contacts', exact: true }).click()
  await expect(page).toHaveURL(/#companies$/)
  await expect(form).toBeVisible()
  page.once('dialog', async (dialog) => { await dialog.accept() })
  await form.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(form).toHaveCount(0)
  await page.getByRole('button', { name: 'Edit Company 1', exact: true }).click()
  await expect(form.getByLabel('Summary')).toHaveValue('Builds résumé tools.\n  Supports small teams.')
  await form.getByLabel('Summary').fill('More unsaved notes.')
  page.once('dialog', async (dialog) => { await dialog.accept() })
  await page.getByRole('link', { name: 'Contacts', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Contacts', exact: true })).toBeVisible()
  expect(state.saves).toHaveLength(0)
})

test('company deletion requires confirmation and disables controls until complete', async ({ page }) => {
  const state = await mockCompaniesAPI(page)
  const company = state.companies[0]
  await page.goto('/#companies')
  const remove = page.getByRole('button', { name: 'Delete Company 1', exact: true })
  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toBe('Delete company "Company 1"? This cannot be undone.')
    await dialog.dismiss()
  })
  await remove.click()
  await expect(remove).toBeEnabled()
  await expect(page.getByRole('heading', { name: 'Company 1', exact: true })).toBeVisible()
  expect(state.deletes).toHaveLength(0)
  expect(state.lists).toEqual([0])
  let release!: () => void
  state.deleteWait = new Promise<void>((resolve) => { release = resolve })
  try {
    page.once('dialog', async (dialog) => { await dialog.accept() })
    await remove.click()
    await expect.poll(() => state.deletes.length).toBe(1)
    for (const name of ['Add company', 'Previous', 'Next', 'Refresh', 'Edit Company 1', 'Edit Company 2', 'Delete Company 2', 'Deleting…']) {
      await expect(page.getByRole('button', { name, exact: true })).toBeDisabled()
    }
    await expect(page.getByRole('heading', { name: 'Company 1', exact: true })).toBeVisible()
  } finally {
    release()
  }
  await expect(page.getByRole('heading', { name: 'Company 1', exact: true })).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Company 26', exact: true })).toBeVisible()
  await expect(page.getByRole('status')).toHaveText('Company 1 deleted.')
  await expect(page.getByRole('button', { name: 'Add company', exact: true })).toBeEnabled()
  expect(state.lists).toEqual([0, 0])
  expect(state.deletes).toEqual([{ id: company.company_id, csrf: 'csrf-test' }])
})

test('deleting the last company on a later page returns to the previous page', async ({ page }) => {
  const state = await mockCompaniesAPI(page)
  await page.goto('/#companies')
  await page.getByRole('button', { name: 'Next', exact: true }).click()
  page.once('dialog', async (dialog) => { await dialog.accept() })
  await page.getByRole('button', { name: 'Delete Company 26', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Company 1', exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Company 26', exact: true })).toHaveCount(0)
  await expect(page.getByRole('status')).toHaveText('Company 26 deleted.')
  await expect(page.getByRole('button', { name: 'Previous', exact: true })).toBeDisabled()
  await expect(page.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  expect(state.lists).toEqual([0, 25, 0])
  expect(state.deletes).toHaveLength(1)
})

test('failed company deletion preserves the list and allows retry into the empty state', async ({ page }) => {
  const state = await mockCompaniesAPI(page)
  state.companies = state.companies.slice(0, 1)
  const company = state.companies[0]
  state.deleteError = 'Database operation failed. Please try again.'
  await page.goto('/#companies')
  page.once('dialog', async (dialog) => { await dialog.accept() })
  await page.getByRole('button', { name: 'Delete Company 1', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveText(state.deleteError)
  await expect(page.getByRole('heading', { name: 'Company 1', exact: true })).toBeVisible()
  expect(state.lists).toEqual([0])
  for (const name of ['Add company', 'Refresh', 'Edit Company 1', 'Delete Company 1']) {
    await expect(page.getByRole('button', { name, exact: true })).toBeEnabled()
  }
  await page.getByRole('button', { name: 'Edit Company 1', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Delete Company 1', exact: true })).toBeDisabled()
  await page.getByRole('button', { name: 'Cancel', exact: true }).click()
  state.deleteError = ''
  page.once('dialog', async (dialog) => { await dialog.accept() })
  await page.getByRole('button', { name: 'Delete Company 1', exact: true }).click()
  await expect(page.getByText('No companies yet.', { exact: true })).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(page.getByRole('status')).toHaveText('Company 1 deleted.')
  expect(state.lists).toEqual([0, 0])
  expect(state.deletes).toEqual([
    { id: company.company_id, csrf: 'csrf-test' },
    { id: company.company_id, csrf: 'csrf-test' },
  ])
})

test('company contacts load only when opened and switching companies replaces the panel', async ({ page }) => {
  const state = await mockCompaniesAPI(page)
  const [firstCompany, secondCompany] = state.companies
  state.companyContacts = [
    {
      id: 'aaaaaaaa-1111-4111-8111-111111111111', name: 'Alex Example', email: 'alex@example.com',
      organization: null, company_id: firstCompany.company_id, role: 'Engineer', context: null,
      status: 'confirmed', created_at: '2026-12-04T09:00:00Z',
    },
    {
      id: 'bbbbbbbb-1111-4111-8111-111111111111', name: null, email: 'nameless@example.com',
      organization: null, company_id: firstCompany.company_id, role: null, context: null,
      status: 'proposed', created_at: '2026-12-04T09:00:00Z',
    },
    {
      id: 'cccccccc-1111-4111-8111-111111111111', name: null, email: null,
      organization: null, company_id: firstCompany.company_id, role: null, context: null,
      status: 'proposed', created_at: '2026-12-04T09:00:00Z',
    },
    {
      id: 'dddddddd-1111-4111-8111-111111111111', name: 'Blair Example', email: 'blair@example.com',
      organization: null, company_id: secondCompany.company_id, role: 'Recruiter', context: null,
      status: 'confirmed', created_at: '2026-12-04T09:00:00Z',
    },
  ]
  await page.goto('/#companies')
  const firstCard = page.getByRole('listitem').filter({
    has: page.getByRole('heading', { name: firstCompany.name, exact: true }),
  })
  const secondCard = page.getByRole('listitem').filter({
    has: page.getByRole('heading', { name: secondCompany.name, exact: true }),
  })
  const panel = page.getByRole('region', { name: 'Linked contacts' })
  await expect(firstCard).toBeVisible()
  await expect(secondCard).toBeVisible()
  await expect(panel).toHaveCount(0)
  expect(state.contactRequests).toEqual([])
  await firstCard.getByRole('button', { name: 'Show contacts', exact: true }).click()
  await expect(firstCard.getByRole('button', { name: 'Hide contacts', exact: true })).toHaveAttribute('aria-expanded', 'true')
  await expect(firstCard.getByRole('region', { name: 'Linked contacts' })).toBeVisible()
  await expect(panel.getByRole('heading', { level: 4 })).toHaveText(['Alex Example', 'nameless@example.com', 'Unnamed contact'])
  const namedContact = panel.getByRole('listitem').filter({
    has: page.getByRole('heading', { name: 'Alex Example', exact: true }),
  })
  for (const text of ['alex@example.com', 'Engineer', 'Confirmed']) {
    await expect(namedContact.getByText(text, { exact: true })).toBeVisible()
  }
  await expect(panel.getByText('Proposed', { exact: true })).toHaveCount(2)
  expect(state.contactRequests).toEqual([{ companyID: firstCompany.company_id, limit: 25, offset: 0 }])
  await secondCard.getByRole('button', { name: 'Show contacts', exact: true }).click()
  await expect(firstCard.getByRole('button', { name: 'Show contacts', exact: true })).toHaveAttribute('aria-expanded', 'false')
  await expect(firstCard.getByRole('region', { name: 'Linked contacts' })).toHaveCount(0)
  await expect(secondCard.getByRole('button', { name: 'Hide contacts', exact: true })).toHaveAttribute('aria-expanded', 'true')
  await expect(panel).toHaveCount(1)
  await expect(secondCard.getByRole('region', { name: 'Linked contacts' })).toBeVisible()
  await expect(panel.getByRole('heading', { level: 4 })).toHaveText(['Blair Example'])
  for (const text of ['blair@example.com', 'Recruiter', 'Confirmed']) {
    await expect(panel.getByText(text, { exact: true })).toBeVisible()
  }
  expect(state.contactRequests).toEqual([
    { companyID: firstCompany.company_id, limit: 25, offset: 0 },
    { companyID: secondCompany.company_id, limit: 25, offset: 0 },
  ])
  await secondCard.getByRole('button', { name: 'Hide contacts', exact: true }).click()
  await expect(panel).toHaveCount(0)
  await expect(secondCard.getByRole('button', { name: 'Show contacts', exact: true })).toHaveAttribute('aria-expanded', 'false')
  expect(state.contactRequests).toHaveLength(2)
  expect(state.lists).toEqual([0])
})

test('company contacts paginate and refresh without changing the company list page', async ({ page }) => {
  const state = await mockCompaniesAPI(page)
  const company = state.companies[0]
  state.companyContacts = Array.from({ length: 26 }, (_, index): Contact => ({
    id: `${String(index + 1).padStart(8, '0')}-2222-4222-8222-222222222222`,
    name: `Contact ${index + 1}`, email: `contact-${index + 1}@example.com`,
    organization: null, company_id: company.company_id, role: null, context: null,
    status: 'confirmed', created_at: '2026-12-04T09:00:00Z',
  }))
  const firstPageNames = Array.from({ length: 25 }, (_, index) => `Contact ${index + 1}`)
  await page.goto('/#companies')
  const card = page.getByRole('listitem').filter({
    has: page.getByRole('heading', { name: company.name, exact: true }),
  })
  const panel = page.getByRole('region', { name: 'Linked contacts' })
  await card.getByRole('button', { name: 'Show contacts', exact: true }).click()
  await expect(panel.getByRole('heading', { level: 4 })).toHaveText(firstPageNames)
  await expect(panel.getByText('Page 1', { exact: true })).toBeVisible()
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeDisabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeEnabled()
  await panel.getByRole('button', { name: 'Next', exact: true }).click()
  await expect(panel.getByRole('heading', { level: 4 })).toHaveText(['Contact 26'])
  await expect(panel.getByText('Page 2', { exact: true })).toBeVisible()
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  state.companyContacts[25].name = 'Updated contact 26'
  await panel.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(panel.getByRole('heading', { level: 4 })).toHaveText(['Updated contact 26'])
  await expect(panel.getByText('Page 2', { exact: true })).toBeVisible()
  state.companyContacts = state.companyContacts.slice(0, 25)
  await panel.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(panel.getByText('No contacts on this page.', { exact: true })).toBeVisible()
  await expect(panel.getByText('No linked contacts yet.', { exact: true })).toHaveCount(0)
  await expect(panel.getByRole('heading', { level: 4 })).toHaveCount(0)
  await expect(panel.getByText('Page 2', { exact: true })).toBeVisible()
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  await panel.getByRole('button', { name: 'Previous', exact: true }).click()
  await expect(panel.getByRole('heading', { level: 4 })).toHaveText(firstPageNames)
  await expect(panel.getByText('Page 1', { exact: true })).toBeVisible()
  await expect(panel.getByText('No contacts on this page.', { exact: true })).toHaveCount(0)
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeDisabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  expect(state.contactRequests).toEqual([0, 25, 25, 25, 0].map((offset) => ({ companyID: company.company_id, limit: 25, offset })))
  expect(state.lists).toEqual([0])
  await expect(page.getByRole('heading', { name: 'Company 1', exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Company 26', exact: true })).toHaveCount(0)
})

test('company contacts distinguish loading and errors from empty results and allow retry', async ({ page }) => {
  const state = await mockCompaniesAPI(page)
  const company = state.companies[0]
  state.companyContacts = [{
    id: 'aaaaaaaa-1111-4111-8111-111111111111', name: 'Alex Example', email: 'alex@example.com',
    organization: null, company_id: company.company_id, role: 'Engineer', context: null,
    status: 'confirmed', created_at: '2026-12-04T09:00:00Z',
  }]
  state.contactError = 'Database operation failed. Please try again.'
  let release!: () => void
  state.contactWait = new Promise<void>((resolve) => { release = resolve })
  const card = page.getByRole('listitem').filter({
    has: page.getByRole('heading', { name: company.name, exact: true }),
  })
  const panel = page.getByRole('region', { name: 'Linked contacts' })
  try {
    await page.goto('/#companies')
    await card.getByRole('button', { name: 'Show contacts', exact: true }).click()
    await expect.poll(() => state.contactRequests.length).toBe(1)
    await expect(panel.getByRole('status')).toHaveText('Loading contacts…')
    await expect(panel.getByRole('alert')).toHaveCount(0)
    await expect(panel.getByRole('heading', { level: 4 })).toHaveCount(0)
    for (const name of ['Previous', 'Next', 'Refresh']) {
      await expect(panel.getByRole('button', { name, exact: true })).toBeDisabled()
    }
    for (const message of ['No linked contacts yet.', 'No contacts on this page.']) {
      await expect(panel.getByText(message, { exact: true })).toHaveCount(0)
    }
  } finally {
    state.contactWait = null
    release()
  }
  await expect(panel.getByRole('alert')).toContainText(state.contactError)
  await expect(panel.getByRole('button', { name: 'Retry', exact: true })).toBeEnabled()
  await expect(panel.getByRole('status')).toHaveCount(0)
  await expect(panel.getByRole('heading', { level: 4 })).toHaveCount(0)
  for (const message of ['No linked contacts yet.', 'No contacts on this page.']) {
    await expect(panel.getByText(message, { exact: true })).toHaveCount(0)
  }
  state.contactError = ''
  await panel.getByRole('button', { name: 'Retry', exact: true }).click()
  await expect(panel.getByRole('heading', { level: 4 })).toHaveText(['Alex Example'])
  await expect(panel.getByRole('alert')).toHaveCount(0)
  await expect(panel.getByRole('status')).toHaveCount(0)
  await expect(panel.getByRole('button', { name: 'Retry', exact: true })).toHaveCount(0)
  state.companyContacts = []
  await panel.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(panel.getByRole('status')).toHaveText('No linked contacts yet.')
  await expect(panel.getByText('No contacts on this page.', { exact: true })).toHaveCount(0)
  await expect(panel.getByRole('heading', { level: 4 })).toHaveCount(0)
  await expect(panel.getByRole('alert')).toHaveCount(0)
  await expect(panel.getByRole('button', { name: 'Previous', exact: true })).toBeDisabled()
  await expect(panel.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  await expect(panel.getByRole('button', { name: 'Refresh', exact: true })).toBeEnabled()
  expect(state.contactRequests).toEqual(Array.from({ length: 3 }, () => ({ companyID: company.company_id, limit: 25, offset: 0 })))
  expect(state.lists).toEqual([0])
})

test('late company contact responses cannot replace the selected company', async ({ page }) => {
  const state = await mockCompaniesAPI(page)
  const [firstCompany, secondCompany] = state.companies
  state.companyContacts = [
    {
      id: 'aaaaaaaa-1111-4111-8111-111111111111', name: 'Delayed contact', email: 'delayed@example.com',
      organization: null, company_id: firstCompany.company_id, role: 'Engineer', context: null,
      status: 'confirmed', created_at: '2026-12-04T09:00:00Z',
    },
    {
      id: 'bbbbbbbb-1111-4111-8111-111111111111', name: 'Current contact', email: 'current@example.com',
      organization: null, company_id: secondCompany.company_id, role: 'Recruiter', context: null,
      status: 'confirmed', created_at: '2026-12-04T09:00:00Z',
    },
  ]
  let release!: () => void
  state.contactWait = new Promise<void>((resolve) => { release = resolve })
  const firstCard = page.getByRole('listitem').filter({
    has: page.getByRole('heading', { name: firstCompany.name, exact: true }),
  })
  const secondCard = page.getByRole('listitem').filter({
    has: page.getByRole('heading', { name: secondCompany.name, exact: true }),
  })
  const panel = page.getByRole('region', { name: 'Linked contacts' })
  try {
    await page.goto('/#companies')
    await firstCard.getByRole('button', { name: 'Show contacts', exact: true }).click()
    await expect.poll(() => state.contactRequests).toEqual([
      { companyID: firstCompany.company_id, limit: 25, offset: 0 },
    ])
    await expect(panel.getByRole('status')).toHaveText('Loading contacts…')
    expect(state.finishedContactRequests).toEqual([])
    state.contactWait = null
    await secondCard.getByRole('button', { name: 'Show contacts', exact: true }).click()
    await expect(secondCard.getByRole('region', { name: 'Linked contacts' })).toBeVisible()
    await expect(panel.getByRole('heading', { level: 4 })).toHaveText(['Current contact'])
    await expect.poll(() => state.finishedContactRequests).toEqual([secondCompany.company_id])
  } finally {
    state.contactWait = null
    release()
  }
  await expect.poll(() => state.finishedContactRequests).toEqual([secondCompany.company_id, firstCompany.company_id])
  await expect(panel).toHaveCount(1)
  await expect(secondCard.getByRole('region', { name: 'Linked contacts' })).toBeVisible()
  await expect(panel.getByRole('heading', { level: 4 })).toHaveText(['Current contact'])
  await expect(panel.getByText('current@example.com', { exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Delayed contact', exact: true })).toHaveCount(0)
  await expect(firstCard.getByRole('region', { name: 'Linked contacts' })).toHaveCount(0)
  await expect(firstCard.getByRole('button', { name: 'Show contacts', exact: true })).toHaveAttribute('aria-expanded', 'false')
  await expect(secondCard.getByRole('button', { name: 'Hide contacts', exact: true })).toHaveAttribute('aria-expanded', 'true')
  await expect(panel.getByRole('status')).toHaveCount(0)
  await expect(panel.getByRole('alert')).toHaveCount(0)
  expect(state.contactRequests).toEqual([
    { companyID: firstCompany.company_id, limit: 25, offset: 0 },
    { companyID: secondCompany.company_id, limit: 25, offset: 0 },
  ])
  expect(state.lists).toEqual([0])
})
