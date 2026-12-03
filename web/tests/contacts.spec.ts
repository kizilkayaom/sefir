import { expect, test } from '@playwright/test'
import type { Page } from '@playwright/test'

import type { Company, Contact, ContactInput } from '../src/types/api'

async function mockContactsAPI(page: Page) {
  const companies = Array.from({ length: 26 }, (_, index): Company => ({
    company_id: `${String(index + 1).padStart(8, '0')}-1111-4111-8111-111111111111`,
    name: `Company ${index + 1}`,
    website_url: null, contact_email: null, sector: null, summary: null,
    created_at: '2026-12-03T09:00:00Z', updated_at: '2026-12-03T09:00:00Z',
  }))
  const state = {
    companies,
    contacts: [
      {
        id: 'aaaaaaaa-1111-4111-8111-111111111111', name: 'Alex Example', email: 'alex@example.com',
        organization: 'Independent organization notes', company_id: companies[25].company_id,
        role: 'Engineer', context: 'Existing notes', status: 'confirmed', created_at: '2026-12-03T09:00:00Z',
      },
      {
        id: 'bbbbbbbb-1111-4111-8111-111111111111', name: 'Blair Example', email: 'blair@example.com',
        organization: 'Another organization', company_id: companies[0].company_id,
        role: '', context: '', status: 'proposed', created_at: '2026-12-03T09:00:00Z',
      },
    ] as Contact[],
    lists: [] as number[],
    lookups: [] as string[],
    finishedLookups: [] as string[],
    listError: '',
    lookupError: '',
    listWait: null as Promise<void> | null,
    lookupWait: null as Promise<void> | null,
    saves: [] as { method: string, id: string | null, input: ContactInput, csrf: string | undefined }[],
    saveError: '',
    saveWait: null as Promise<void> | null,
  }
  await page.route('**/api/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const reply = (body: unknown, status = 200) => route.fulfill({ status, json: body })
    if (url.pathname === '/api/session') {
      return reply({ authenticated: true, owner: 'Owner', csrf_token: 'csrf-test' })
    }
    if (url.pathname === '/api/companies' && request.method() === 'GET') {
      const offset = Number(url.searchParams.get('offset'))
      const limit = Number(url.searchParams.get('limit'))
      state.lists.push(offset)
      if (state.listWait) await state.listWait
      if (state.listError) return reply({ error: state.listError }, 503)
      const items = state.companies.slice(offset, offset + limit)
      return reply({ items, offset, next_offset: offset + items.length, has_more: offset + limit < state.companies.length })
    }
    const lookup = /^\/api\/companies\/([^/]+)$/.exec(url.pathname)
    if (lookup && request.method() === 'GET') {
      state.lookups.push(lookup[1])
      if (state.lookupWait) await state.lookupWait
      state.finishedLookups.push(lookup[1])
      if (state.lookupError) return reply({ error: state.lookupError }, 503)
      const company = state.companies.find((item) => item.company_id === lookup[1])
      return company ? reply(company) : reply({ error: 'Record not found' }, 404)
    }
    if (url.pathname === '/api/contacts' && request.method() === 'GET') {
      return reply({ items: state.contacts, offset: 0, next_offset: state.contacts.length, has_more: false })
    }
    const update = /^\/api\/contacts\/([^/]+)$/.exec(url.pathname)
    if ((url.pathname === '/api/contacts' && request.method() === 'POST') || (update && request.method() === 'PUT')) {
      const input = request.postDataJSON() as ContactInput
      const id = update?.[1] ?? null
      state.saves.push({ method: request.method(), id, input, csrf: request.headers()['x-csrf-token'] })
      if (state.saveWait) await state.saveWait
      if (state.saveError) return reply({ error: state.saveError }, 422)
      const saved: Contact = {
        ...input, id: id ?? 'cccccccc-1111-4111-8111-111111111111',
        company_id: input.company_id || null, created_at: '2026-12-03T09:00:00Z',
      }
      if (id) state.contacts = state.contacts.map((contact) => contact.id === id ? saved : contact)
      else state.contacts.unshift(saved)
      return reply(saved)
    }
    return reply({ error: 'Unexpected test request' }, 404)
  })
  return state
}

test('contact company selection survives pagination and is included when creating a contact', async ({ page }) => {
  const state = await mockContactsAPI(page)
  const company = state.companies[25]
  company.name = 'Long company name '.repeat(10).trim()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/#contacts')
  const picker = page.getByRole('group', { name: 'Company selection' })
  const select = picker.getByRole('combobox', { name: 'Company (optional)' })
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill('New contact')
  await page.getByRole('textbox', { name: 'Organization', exact: true }).fill('My own organization notes')
  await picker.getByRole('button', { name: 'Next', exact: true }).click()
  await select.selectOption(company.company_id)
  await picker.getByRole('button', { name: 'Previous', exact: true }).click()
  await expect(select.locator('option:checked')).toHaveText(company.name)
  await expect(select).toHaveValue(company.company_id)
  await picker.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(select.locator('option:checked')).toHaveText(company.name)
  await expect(page.getByRole('textbox', { name: 'Organization', exact: true })).toHaveValue('My own organization notes')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  expect(state.saves).toHaveLength(0)
  expect(state.lists).toEqual([0, 25, 0, 0])
  let release!: () => void
  state.saveWait = new Promise<void>((resolve) => { release = resolve })
  try {
    await page.getByRole('button', { name: 'Save contact', exact: true }).click()
    await expect.poll(() => state.saves.length).toBe(1)
    await expect(select).toBeDisabled()
    for (const name of ['Previous', 'Next', 'Refresh']) {
      await expect(picker.getByRole('button', { name, exact: true })).toBeDisabled()
    }
  } finally {
    release()
  }
  await expect(page.getByText('Contact saved.', { exact: true })).toBeVisible()
  await expect(select).toHaveValue('')
  await expect(page.getByRole('textbox', { name: 'Name', exact: true })).toHaveValue('')
  expect(state.saves).toEqual([{
    method: 'POST', id: null, csrf: 'csrf-test',
    input: {
      name: 'New contact', email: '', organization: 'My own organization notes', company_id: company.company_id,
      role: '', context: '', status: 'proposed',
    },
  }])
})

test('contact company editing loads the existing selection and supports replacing and clearing it', async ({ page }) => {
  const state = await mockContactsAPI(page)
  const contact = state.contacts[0]
  await page.goto('/#contacts')
  const select = page.getByRole('combobox', { name: 'Company (optional)' })
  for (const companyID of [contact.company_id!, state.companies[0].company_id, '']) {
    await page.getByRole('button', { name: 'Edit Alex Example', exact: true }).click()
    if (state.saves.length === 0) {
      await expect(select).toHaveValue(contact.company_id!)
      await expect(select.locator('option:checked')).toHaveText('Company 26')
      expect(state.lookups).toContain(contact.company_id)
    }
    await select.selectOption(companyID)
    await expect(page.getByRole('textbox', { name: 'Organization', exact: true })).toHaveValue(contact.organization!)
    await page.getByRole('button', { name: 'Save contact', exact: true }).click()
    await expect(page.getByText('Contact saved.', { exact: true })).toBeVisible()
    expect(state.saves.at(-1)).toMatchObject({
      method: 'PUT', id: contact.id, csrf: 'csrf-test',
      input: { company_id: companyID, organization: contact.organization },
    })
  }
  await page.getByRole('button', { name: 'Edit Alex Example', exact: true }).click()
  await expect(select).toHaveValue('')
  expect(state.saves).toHaveLength(3)
})

test('contact company loading and failures preserve the selection and still allow unlinking', async ({ page }) => {
  const state = await mockContactsAPI(page)
  let releaseList!: () => void
  let releaseLookup!: () => void
  state.listWait = new Promise<void>((resolve) => { releaseList = resolve })
  state.lookupWait = new Promise<void>((resolve) => { releaseLookup = resolve })
  state.listError = 'Company list unavailable'
  state.lookupError = 'Company details unavailable'
  await page.goto('/#contacts')
  const picker = page.getByRole('group', { name: 'Company selection' })
  const select = picker.getByRole('combobox')
  try {
    await page.getByRole('button', { name: 'Edit Alex Example', exact: true }).click()
    await expect(select).toHaveValue(state.contacts[0].company_id!)
    await expect(picker.getByRole('status')).toHaveText(['Loading companies…', 'Loading selected company…'])
    await expect(picker.getByText('No companies yet.', { exact: true })).toHaveCount(0)
    await expect(select).toBeEnabled()
  } finally {
    releaseList()
    releaseLookup()
  }
  await expect(picker.getByRole('alert')).toHaveCount(2)
  await expect(select).toHaveValue(state.contacts[0].company_id!)
  await expect(select.locator('option:checked')).toHaveText('Selected company (details unavailable)')
  await select.selectOption('')
  await page.getByRole('button', { name: 'Save contact', exact: true }).click()
  await expect(page.getByText('Contact saved.', { exact: true })).toBeVisible()
  expect(state.saves).toHaveLength(1)
  expect(state.saves[0].input.company_id).toBe('')
})

test('contact company requests can be retried and save failures keep the selected company', async ({ page }) => {
  const state = await mockContactsAPI(page)
  state.listError = 'Company list unavailable'
  state.lookupError = 'Company details unavailable'
  await page.goto('/#contacts')
  await page.getByRole('button', { name: 'Edit Alex Example', exact: true }).click()
  const picker = page.getByRole('group', { name: 'Company selection' })
  const select = picker.getByRole('combobox')
  await expect(picker.getByRole('alert')).toHaveCount(2)
  state.lookupError = ''
  await picker.getByRole('button', { name: 'Retry selected company' }).click()
  await expect(select.locator('option:checked')).toHaveText('Company 26')
  state.listError = ''
  await picker.getByRole('button', { name: 'Retry companies', exact: true }).click()
  await expect(picker.getByRole('alert')).toHaveCount(0)
  await expect(select.getByRole('option', { name: 'Company 1', exact: true })).toHaveCount(1)
  state.saveError = 'The selected company is unavailable'
  await page.getByRole('textbox', { name: 'Context', exact: true }).fill('Keep these notes')
  await page.getByRole('button', { name: 'Save contact', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveText(state.saveError)
  await expect(select).toHaveValue(state.companies[25].company_id)
  await expect(page.getByRole('textbox', { name: 'Context', exact: true })).toHaveValue('Keep these notes')
  await select.selectOption(state.companies[0].company_id)
  state.saveError = ''
  await page.getByRole('button', { name: 'Save contact', exact: true }).click()
  await expect(page.getByText('Contact saved.', { exact: true })).toBeVisible()
  expect(state.saves.map((save) => save.input.company_id)).toEqual([state.companies[25].company_id, state.companies[0].company_id])
  expect(state.saves[1].input.context).toBe('Keep these notes')
})

test('late company lookups cannot replace another contact selection after cancellation', async ({ page }) => {
  const state = await mockContactsAPI(page)
  let release!: () => void
  state.lookupWait = new Promise<void>((resolve) => { release = resolve })
  await page.goto('/#contacts')
  const select = page.getByRole('combobox', { name: 'Company (optional)' })
  try {
    await expect(select.getByRole('option', { name: 'Company 1', exact: true })).toHaveCount(1)
    await page.getByRole('button', { name: 'Edit Alex Example', exact: true }).click()
    await expect.poll(() => state.lookups).toContain(state.companies[25].company_id)
    await page.getByRole('button', { name: 'Cancel edit' }).click()
    await expect(select).toHaveValue('')
    await page.getByRole('button', { name: 'Edit Blair Example', exact: true }).click()
    await expect(select).toHaveValue(state.companies[0].company_id)
  } finally {
    release()
  }
  await expect.poll(() => state.finishedLookups).toContain(state.companies[25].company_id)
  await expect(select).toHaveValue(state.companies[0].company_id)
  await expect(select.locator('option:checked')).toHaveText('Company 1')
  expect(state.saves).toHaveLength(0)
})

test('an empty company catalogue allows saving a contact without a company', async ({ page }) => {
  const state = await mockContactsAPI(page)
  state.companies = []
  await page.goto('/#contacts')
  const picker = page.getByRole('group', { name: 'Company selection' })
  await expect(picker.getByRole('status')).toHaveText('No companies yet.')
  await expect(picker.getByRole('combobox')).toHaveValue('')
  await expect(picker.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill('Unlinked contact')
  await page.getByRole('button', { name: 'Save contact', exact: true }).click()
  await expect(page.getByText('Contact saved.', { exact: true })).toBeVisible()
  expect(state.saves).toHaveLength(1)
  expect(state.saves[0].input.company_id).toBe('')
})
