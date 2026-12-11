import { readFile } from 'node:fs/promises'
import { expect, test } from '@playwright/test'
import type { Page } from '@playwright/test'

const contact = {
  id: '33333333-3333-4333-8333-333333333333',
  name: 'Alex Example',
  email: 'alex@example.com',
  organization: 'Example team',
  company_id: null as string | null,
  role: 'Engineer',
  context: '',
  status: 'confirmed',
  created_at: '2026-10-28T09:00:00Z',
}
const linkedContact = { ...contact, company_id: '22222222-2222-4222-8222-222222222222' }
const companyContextNotice = 'This draft includes the linked company’s details and up to 20 most recently saved research findings.'
const draft = {
  draft_id: '11111111-1111-4111-8111-111111111111',
  version: 1,
  contact_id: contact.id,
  recipient_email: contact.email,
  subject: 'An introduction',
  body: 'Hi Alex,\n\nThis is a fictional test email.\n\nThanks.',
  body_html: '',
  content_hash: 'a'.repeat(64),
  created_at: '2026-10-28T09:00:00Z',
}
const missingRecipient = { ...draft, draft_id: '22222222-2222-4222-8222-222222222222', subject: 'Needs a recipient', recipient_email: null }
const delivery = {
  outbox_id: '44444444-4444-4444-8444-444444444444',
  draft_id: draft.draft_id,
  version: 1,
  subject: draft.subject,
  recipient_email: draft.recipient_email,
  approved_by: 'Owner',
  state: 'sent',
  attempts: 1,
  gmail_message_id: 'gmail-test',
  last_error: null,
  updated_at: '2026-10-28T09:00:00Z',
}
const writingProfile = {
  profile_id: '55555555-5555-4555-8555-555555555555',
  name: 'Personal introduction',
  language: 'en',
  content: 'Keep the opening brief.\n\n  Preserve this indentation.\n---\n<img src="invalid" onerror="alert(1)">\n' + 'word'.repeat(80),
  format_version: 1,
  revision: 3,
  created_at: '2026-11-12T09:00:00Z',
  updated_at: '2026-11-12T09:00:00Z',
}
const uploadedWritingProfile = {
  ...writingProfile,
  profile_id: '66666666-6666-4666-8666-666666666666',
  name: 'Warm and direct',
  content: 'Use a friendly greeting and short sentences.\n',
  revision: 1,
}
const writingProfileFile = {
  name: 'warm.MD',
  mimeType: 'text/markdown',
  buffer: Buffer.from(`---\nformat_version: 1\nname: Warm and direct\nlanguage: en\n---\n${uploadedWritingProfile.content}`),
}

const resumeFile = {
  name: 'resume.PDF',
  mimeType: 'application/pdf',
  buffer: Buffer.from('%PDF-1.7\nFictional PDF bytes\x00\xff', 'latin1'),
}
const extractedResume = {
  text: 'Fictional resume extracted from a PDF.\n\nGo and Python experience.',
  page_count: 2,
}

async function mockAPI(page: Page) {
  const state = {
    authenticated: true,
    deletionError: false,
    deletionRequests: [] as { confirmation: string }[],
    deletionWait: null as Promise<void> | null,
    signupAvailable: false as boolean | undefined,
    setupError: false,
    googleAvailable: true,
    passwordAvailable: true,
    googleLinked: false,
    googleError: false,
    googleAccountExists: true,
    googleRequests: [] as string[],
    defaultPreset: 'prof',
    accountError: false,
    accountWait: null as Promise<void> | null,
    presetRequests: [] as { preset_id: string }[],
    presetSaveError: false,
    presetSaveWait: null as Promise<void> | null,
    writingProfiles: [] as typeof writingProfile[],
    writingProfilesError: false,
    writingProfilesWait: null as Promise<void> | null,
    writingProfileRequests: [] as { limit: number, offset: number }[],
    writingProfileUploads: [] as { name: string, content: string }[],
    writingProfileUploadError: null as { status: number, error: string } | null,
    writingProfileUploadWait: null as Promise<void> | null,
    writingProfileDeletes: [] as string[],
    writingProfileDeleteError: false,
    writingProfileDeleteWait: null as Promise<void> | null,
    writingProfileExports: [] as string[],
    writingProfileExportError: null as { status: number, error: string } | null,
    writingProfileExportWait: null as Promise<void> | null,
    setupRequests: [] as Record<string, string>[],
    expired: false,
    drafts: [draft, missingRecipient],
    contacts: [contact],
    approved: false,
    draftError: false,
    status: 'NOT_STARTED',
    failure: '',
    approvalRequests: [] as { content_hash: string }[],
    savedContact: null as Record<string, unknown> | null,
    generated: false,
    generationRequests: [] as Record<string, string>[],
    generationError: false,
    generationWait: null as Promise<void> | null,
    resumeUploads: [] as { name: string, bytes: number[] }[],
    resumeResult: extractedResume as unknown,
    resumeError: null as { status: number, error: string } | null,
    resumeWait: null as Promise<void> | null,
    polishingRequests: [] as { path: string, input: Record<string, string> }[],
    polishingWait: null as Promise<void> | null,
    polishingError: false,
    polishingOverrides: {} as Record<string, unknown>,
    providerError: false,
    aiOperator: false,
    providerSaveError: false,
    providerModelError: false,
    modelRequests: [] as { provider: string, method: string }[],
    providerModels: {
      cohere: [{ id: 'command-a-plus-05-2026', name: 'command-a-plus-05-2026' }],
      anthropic: [{ id: 'claude-sonnet-5-5', name: 'Claude Sonnet 5.5' }, { id: 'claude-opus-5-5', name: 'Claude Opus 5.5' }],
      openai: [{ id: 'gpt-6-luna', name: 'gpt-6-luna' }, { id: 'gpt-6.1-sol', name: 'gpt-6.1-sol' }],
      openrouter: [{ id: 'openai/gpt-6-luna', name: 'OpenAI: GPT-6 Luna' }, { id: 'vendor/model:free', name: 'Free text model' }],
    } as Record<string, { id: string, name: string }[]>,
    providerUpdates: [] as { provider: string, api_key: string, model: string }[],
    defaultProvider: 'cohere' as string | null,
    providers: [
      { id: 'cohere', name: 'Cohere', model: 'command-a-plus-05-2026' },
      { id: 'anthropic', name: 'Anthropic (Claude)', model: 'claude-sonnet-5-5' },
      { id: 'openai', name: 'OpenAI (GPT)', model: 'gpt-6-luna' },
      { id: 'openrouter', name: 'OpenRouter', model: 'openai/gpt-6-luna' },
    ],
    manualRequest: null as Record<string, string> | null,
    editRequests: [] as Record<string, unknown>[],
    editError: false,
    editWait: null as Promise<void> | null,
  }
  await page.route('**/api/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    const method = request.method()
    const reply = (body: unknown, status = 200) => route.fulfill({ status, json: body })
    if (path === '/api/session') return reply({ authenticated: state.authenticated, signup_available: state.signupAvailable, google_available: state.googleAvailable, password_available: state.passwordAvailable, owner: 'Owner', csrf_token: 'csrf-test' })
    if (path === '/api/auth/google') {
      const mode = request.postDataJSON().mode
      state.googleRequests.push(mode)
      if (mode === 'signup' && !state.signupAvailable) return reply({ error: 'Registration is closed on this instance. Existing accounts can still sign in.' }, 403)
      if (state.googleError) return reply({ error: 'Google sign-in is temporarily unavailable. Please try again.' }, 503)
      if (!state.signupAvailable && !state.googleAccountExists) return reply({ url: 'http://127.0.0.1:4173/?auth=signup_closed#signin' })
      state.authenticated = true
      return reply({ url: 'http://127.0.0.1:4173/?google-return=1#drafts' })
    }
    if (path === '/api/signup') {
      state.setupRequests.push(request.postDataJSON())
      if (!state.signupAvailable) return reply({ error: 'Registration is closed on this instance. Existing accounts can still sign in.' }, 403)
      if (state.setupError) return reply({ error: 'Could not save your account. Please try again.' }, 503)
      state.authenticated = true
      return reply({ authenticated: true, owner: 'Owner', csrf_token: 'csrf-test' })
    }
    if (path === '/api/login') {
      const input = request.postDataJSON()
      if (input.username !== 'Owner' || input.password !== 'letter1!') return reply({ error: 'Incorrect username or password' }, 401)
      state.authenticated = true
      return reply({ authenticated: true, owner: 'Owner', csrf_token: 'csrf-test' })
    }
    if (state.expired || !state.authenticated) return reply({ error: 'Sign in to continue' }, 401)
    if (method !== 'GET') expect(request.headers()['x-csrf-token']).toBe('csrf-test')
    if (path === '/api/resume/extract' && method === 'POST') {
      const contentType = request.headers()['content-type']
      expect(contentType).toMatch(/^multipart\/form-data; boundary=/)
      const data = await new Response(request.postDataBuffer(), { headers: { 'Content-Type': contentType } }).formData()
      expect([...data.keys()]).toEqual(['resume'])
      const file = data.get('resume')
      if (!(file instanceof File)) throw new Error('Expected a résumé file')
      state.resumeUploads.push({ name: file.name, bytes: Array.from(new Uint8Array(await file.arrayBuffer())) })
      const result = state.resumeResult
      const error = state.resumeError
      if (state.resumeWait) await state.resumeWait
      if (error) return reply({ error: error.error }, error.status)
      return reply(result)
    }
    if (path === '/api/settings/account' && method === 'DELETE') {
      state.deletionRequests.push(request.postDataJSON())
      if (state.deletionWait) await state.deletionWait
      if (state.deletionError) return reply({ error: 'Database operation failed. Please try again.' }, 503)
      state.authenticated = false
      return reply({ status: 'deletion_requested' }, 202)
    }
    if (path === '/api/settings/account') {
      if (state.accountWait) await state.accountWait
      if (state.accountError) return reply({ error: 'Could not load account settings.' }, 503)
      return reply({ google_available: state.googleAvailable, google_linked: state.googleLinked, google_email: state.googleLinked ? 'owner@example.com' : '', default_preset_id: state.defaultPreset })
    }
    if (path === '/api/settings/account/style' && method === 'PUT') {
      const input = request.postDataJSON()
      state.presetRequests.push(input)
      if (state.presetSaveWait) await state.presetSaveWait
      if (state.presetSaveError) return reply({ error: 'Database operation failed. Please try again.' }, 503)
      state.defaultPreset = input.preset_id
      return reply({ default_preset_id: state.defaultPreset })
    }
    if (path === '/api/settings/writing-styles' && method === 'POST') {
      const contentType = request.headers()['content-type']
      expect(contentType).toMatch(/^multipart\/form-data; boundary=/)
      const data = await new Response(request.postDataBuffer(), { headers: { 'Content-Type': contentType } }).formData()
      expect([...data.keys()]).toEqual(['profile'])
      const file = data.get('profile')
      if (!(file instanceof File)) throw new Error('Expected a profile file')
      state.writingProfileUploads.push({ name: file.name, content: await file.text() })
      if (state.writingProfileUploadWait) await state.writingProfileUploadWait
      if (state.writingProfileUploadError) return reply({ error: state.writingProfileUploadError.error }, state.writingProfileUploadError.status)
      state.writingProfiles.unshift(uploadedWritingProfile)
      return reply(uploadedWritingProfile, 201)
    }
    if (path.startsWith('/api/settings/writing-styles/') && path.endsWith('/export') && method === 'GET') {
      const id = decodeURIComponent(path.split('/').at(-2)!)
      state.writingProfileExports.push(id)
      if (state.writingProfileExportWait) await state.writingProfileExportWait
      if (state.writingProfileExportError) return reply({ error: state.writingProfileExportError.error }, state.writingProfileExportError.status)
      const profile = state.writingProfiles.find((item) => item.profile_id === id)
      if (!profile) return reply({ error: 'Record not found' }, 404)
      return route.fulfill({
        contentType: 'text/markdown; charset=utf-8',
        headers: { 'Content-Disposition': `attachment; filename="writing-profile-${id}.md"` },
        body: `---\nformat_version: ${profile.format_version}\nname: ${JSON.stringify(profile.name)}\nlanguage: ${profile.language}\n---\n${profile.content}`,
      })
    }
    if (path.startsWith('/api/settings/writing-styles/') && method === 'DELETE') {
      const id = decodeURIComponent(path.split('/').at(-1)!)
      state.writingProfileDeletes.push(id)
      if (state.writingProfileDeleteWait) await state.writingProfileDeleteWait
      if (state.writingProfileDeleteError) return reply({ error: 'Database operation failed. Please try again.' }, 503)
      if (!state.writingProfiles.some((profile) => profile.profile_id === id)) return reply({ error: 'Record not found' }, 404)
      state.writingProfiles = state.writingProfiles.filter((profile) => profile.profile_id !== id)
      return reply({ status: 'deleted' })
    }
    if (path === '/api/settings/writing-styles' && method === 'GET') {
      const params = new URL(request.url()).searchParams
      const limit = Number(params.get('limit'))
      const offset = Number(params.get('offset'))
      state.writingProfileRequests.push({ limit, offset })
      if (state.writingProfilesWait) await state.writingProfilesWait
      if (state.writingProfilesError) return reply({ error: 'Could not load writing profiles.' }, 503)
      const items = state.writingProfiles.slice(offset, offset + limit)
      return reply({ items, has_more: offset + limit < state.writingProfiles.length, offset, next_offset: offset + items.length })
    }
    if (path === '/api/settings/ai') {
      if (state.providerError) return reply({ error: 'Could not load AI providers.' }, 503)
      const options = [
        { id: 'cohere', name: 'Cohere', model: 'command-a-plus-05-2026' },
        { id: 'anthropic', name: 'Anthropic (Claude)', model: 'claude-sonnet-5-5' },
        { id: 'openai', name: 'OpenAI (GPT)', model: 'gpt-6-luna' },
        { id: 'openrouter', name: 'OpenRouter', model: 'openai/gpt-6-luna' },
      ].map((provider) => ({ ...provider, ...state.providers.find((item) => item.id === provider.id), configured: state.providers.some((item) => item.id === provider.id) }))
      return reply({ default_provider: state.defaultProvider, providers: state.providers, can_manage: state.aiOperator, options: state.aiOperator ? options : undefined })
    }
    if (path.startsWith('/api/settings/ai/') && path.endsWith('/models')) {
      if (!state.aiOperator) return reply({ error: 'Only the installation operator can change shared AI settings' }, 403)
      const provider = path.split('/')[4]
      state.modelRequests.push({ provider, method })
      if (state.providerModelError) return reply({ error: 'Could not fetch models. Try again or enter a model ID manually.' }, 503)
      return reply({ models: state.providerModels[provider] ?? [] })
    }
    if (path.startsWith('/api/settings/ai/')) {
      if (!state.aiOperator) return reply({ error: 'Only the installation operator can change shared AI settings' }, 403)
      if (state.providerSaveError) return reply({ error: 'Could not save AI settings.' }, 503)
      const provider = path.split('/').at(-1)!
      if (provider === 'default') {
        state.defaultProvider = request.postDataJSON().provider || state.providers[0]?.id || null
      } else if (method === 'DELETE') {
        state.providers = state.providers.filter((item) => item.id !== provider)
        if (state.defaultProvider === provider) state.defaultProvider = state.providers[0]?.id || null
      } else {
        const input = request.postDataJSON()
        state.providerUpdates.push({ provider, ...input })
        const name = { cohere: 'Cohere', anthropic: 'Anthropic (Claude)', openai: 'OpenAI (GPT)', openrouter: 'OpenRouter' }[provider]!
        state.providers = [...state.providers.filter((item) => item.id !== provider), { id: provider, name, model: input.model }]
        state.defaultProvider ??= provider
      }
      return reply({ saved: true })
    }
    if (path === '/api/settings/account/google') {
      state.googleRequests.push('link')
      state.googleLinked = true
      return reply({ url: 'http://127.0.0.1:4173/?auth=linked#settings' })
    }
    if (path === '/api/logout') {
      state.authenticated = false
      return reply({ authenticated: false })
    }
    if (path === '/api/drafts' && method === 'GET') {
      if (state.draftError) return reply({ error: 'Database unavailable' }, 503)
      return reply({ items: state.drafts, has_more: false, offset: 0, next_offset: state.drafts.length })
    }
    if (path.endsWith('/status')) {
      return reply({
        workflow: { status: state.approved ? 'COMPLETED' : state.status, failure: state.failure || null },
        delivery: state.approved ? delivery : null,
      })
    }
    if (path.endsWith('/approve')) {
      state.approvalRequests.push(request.postDataJSON())
      state.approved = true
      return reply({ workflow: { status: 'RUNNING' } }, 202)
    }
    if (path === '/api/drafts' && method === 'POST') {
      expect(request.postDataJSON().contact_id).toBe(contact.id)
      expect(request.postDataJSON().cv_text).toContain('Fictional resume')
      state.generationRequests.push(request.postDataJSON())
      if (state.generationWait) await state.generationWait
      if (state.generationError) return reply({ error: 'Draft generation failed. Check the selected AI provider.' }, 502)
      state.generated = true
      return reply(draft, 201)
    }
    if (path === '/api/drafts/manual') {
      const input = request.postDataJSON()
      state.manualRequest = input
      const saved = { ...draft, draft_id: '55555555-5555-4555-8555-555555555555', ...input, content_hash: 'b'.repeat(64) }
      state.drafts.unshift(saved)
      return reply(saved, 201)
    }
    if (path.endsWith('/edit')) {
      const input = request.postDataJSON()
      state.editRequests.push(input)
      if (state.editWait) await state.editWait
      if (state.editError) return reply({ error: 'A newer version exists. Copy your edits before refreshing.' }, 409)
      const original = state.drafts.find((item) => path === `/api/drafts/${item.draft_id}/versions/${item.version}/edit`)
      if (!original) return reply({ error: 'Record not found' }, 404)
      const saved = { ...original, ...input, version: original.version + 1, content_hash: 'b'.repeat(64) }
      state.drafts.unshift(saved)
      return reply(saved, 201)
    }
    if (path.endsWith('/polish')) {
      const input = request.postDataJSON()
      const original = state.drafts.find((item) => path === `/api/drafts/${item.draft_id}/versions/${item.version}/polish`)
      state.polishingRequests.push({ path, input })
      if (!original) return reply({ error: 'Record not found' }, 404)
      if (state.polishingWait) await state.polishingWait
      if (state.polishingError) return reply({ error: 'Email polishing failed. Please try again.' }, 502)
      return reply({
        draft_id: original.draft_id,
        version: original.version,
        source_content_hash: original.content_hash,
        subject: `Polished: ${original.subject}`,
        body: 'Hi Alex,\n\nHere is a fictional polished email.\n\nThanks.',
        body_html: '',
        preset_id: input.profile_id ? `custom:${input.profile_id}` : input.preset_id,
        preset_revision: input.profile_id ? writingProfile.revision : 1,
        ...state.polishingOverrides,
      })
    }
    if (path.startsWith('/api/drafts/')) {
      const found = state.drafts.find((item) => path === `/api/drafts/${item.draft_id}/versions/${item.version}`)
      return found ? reply(found) : reply({ error: 'Record not found' }, 404)
    }
    if (path.startsWith('/api/contacts') && method !== 'GET') {
      state.savedContact = request.postDataJSON()
      return reply({ ...contact, ...state.savedContact })
    }
    if (path === '/api/contacts') return reply({ items: state.contacts, has_more: false, offset: 0, next_offset: state.contacts.length })
    if (path === '/api/companies') return reply({ items: [], has_more: false, offset: 0, next_offset: 0 })
    if (path === '/api/activity') return reply({ items: state.approved ? [delivery] : [], has_more: false, offset: 0, next_offset: 0 })
    if (path === '/api/settings/gmail') return reply({ connected: true, email: 'owner@example.com' })
    if (path === '/api/settings/gmail/connect') return reply({ url: 'http://127.0.0.1:4173/?gmail=connected#settings' })
    return reply({ error: 'Unexpected test request' }, 500)
  })
  return state
}

test('owner can sign in and sign out', async ({ page }) => {
  const state = await mockAPI(page)
  state.authenticated = false
  await page.goto('/')
  await page.getByRole('link', { name: 'Sign in', exact: true }).click()
  await page.getByLabel('Username', { exact: true }).fill('Owner')
  await expect(page.getByLabel('Confirm password', { exact: true })).toHaveCount(0)
  await page.getByLabel('Password', { exact: true }).fill('wrong')
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveText('Incorrect username or password')
  await page.getByLabel('Password', { exact: true }).fill('letter1!')
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Account: Owner' }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await expect(page.getByRole('heading', { name: 'A better first hello.' })).toBeVisible()
})

test('signup shows live requirements and requires matching passwords', async ({ page }) => {
  const state = await mockAPI(page)
  state.signupAvailable = true
  state.authenticated = false
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/')
  await page.getByRole('link', { name: 'Create your account', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Create your account' })).toBeVisible()
  const create = page.getByRole('button', { name: 'Create account', exact: true })
  const username = page.getByLabel('Username', { exact: true })
  const password = page.getByLabel('Password', { exact: true })
  const confirmation = page.getByLabel('Confirm password', { exact: true })
  const rules = page.locator('#password-requirements li')
  await expect(create).toBeDisabled()
  await expect(rules).toHaveCount(4)
  for (const rule of await rules.all()) {
    await expect(rule).toHaveAttribute('data-met', 'false')
    await expect(rule).toHaveClass(/text-muted-foreground/)
  }
  await username.fill('a b')
  await expect(page.locator('#username-requirements li')).toHaveAttribute('data-met', 'false')
  await username.fill('Owner')
  await expect(page.locator('#username-requirements li')).toHaveAttribute('data-met', 'true')
  await password.fill('letter')
  await expect(rules.nth(0)).toHaveAttribute('data-met', 'false')
  await expect(rules.nth(1)).toHaveAttribute('data-met', 'true')
  await password.fill('letter1')
  await expect(rules.nth(2)).toHaveAttribute('data-met', 'true')
  await expect(rules.nth(3)).toHaveAttribute('data-met', 'false')
  await password.fill('letter1!')
  for (const rule of await rules.all()) {
    await expect(rule).toHaveAttribute('data-met', 'true')
    await expect(rule).toHaveClass(/text-emerald-700/)
  }
  await confirmation.fill('letter1?')
  await expect(create).toBeDisabled()
  await expect(confirmation).toHaveAttribute('aria-invalid', 'true')
  await confirmation.press('Enter')
  expect(state.setupRequests).toHaveLength(0)
  await confirmation.fill('letter1!')
  await expect(page.locator('#password-match li')).toHaveAttribute('data-met', 'true')
  await expect(create).toBeEnabled()
  await password.fill('letter1')
  await expect(create).toBeDisabled()
  await expect(page.locator('#password-match li')).toHaveAttribute('data-met', 'false')
  await password.fill('letter1!')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await create.click()
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toBeVisible()
  expect(state.setupRequests).toEqual([{ username: 'Owner', password: 'letter1!', confirm_password: 'letter1!' }])
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toBeVisible()
})

test('account setup keeps inputs available after a server error', async ({ page }) => {
  const state = await mockAPI(page)
  state.signupAvailable = true
  state.authenticated = false
  state.setupError = true
  await page.goto('/#signup')
  await page.getByLabel('Username', { exact: true }).fill('Owner')
  await page.getByLabel('Password', { exact: true }).fill('letter1!')
  await page.getByLabel('Confirm password', { exact: true }).fill('letter1!')
  await page.getByRole('button', { name: 'Create account', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveText('Could not save your account. Please try again.')
  await expect(page.getByLabel('Confirm password', { exact: true })).toHaveValue('letter1!')
  await expect(page.getByRole('button', { name: 'Create account', exact: true })).toBeEnabled()
  state.setupError = false
  await page.getByRole('button', { name: 'Create account', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toBeVisible()
})

test('approval requires review and sends the exact content hash once', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  const approve = page.getByRole('button', { name: 'Approve and send', exact: true })
  await expect(approve).toBeDisabled()
  await expect(page.getByText(draft.body)).toHaveCSS('white-space', 'pre-wrap')
  await page.getByRole('checkbox', { name: /I reviewed version 1/ }).check()
  await approve.click()
  await expect(page.getByText('Delivery:', { exact: false })).toContainText('sent')
  await expect(approve).toBeDisabled()
  expect(state.approvalRequests).toEqual([{ content_hash: draft.content_hash }])
  await page.getByRole('link', { name: 'Activity', exact: true }).click()
  await expect(page.getByText('Delivery:', { exact: false })).toContainText('sent')
})

test('missing recipient and failed workflows cannot be approved', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/')
  await page.getByRole('button', { name: /Needs a recipient/ }).click()
  await expect(page.getByRole('button', { name: 'Approve and send' })).toBeDisabled()
  await expect(page.getByText('Edit this draft and enter a recipient before approving.')).toBeVisible()
  state.status = 'FAILED'
  state.failure = 'Delivery was not confirmed'
  await page.getByRole('button', { name: /An introduction/ }).click()
  await expect(page.getByText('Delivery was not confirmed')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Approve and send' })).toBeDisabled()
  expect(state.approvalRequests).toHaveLength(0)
})

test('mobile selection shows a reading pane and back restores the list', async ({ page }) => {
  await mockAPI(page)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  await expect(page.getByRole('button', { name: /Needs a recipient/ })).toBeHidden()
  await expect(page.locator('body')).toHaveJSProperty('scrollWidth', 390)
  await page.getByRole('button', { name: 'Back to drafts' }).click()
  await expect(page.getByRole('button', { name: /Needs a recipient/ })).toBeVisible()
})

test('errors can be retried and empty results are shown honestly', async ({ page }) => {
  const state = await mockAPI(page)
  state.draftError = true
  await page.goto('/')
  await expect(page.getByRole('alert')).toHaveText('Database unavailable')
  state.draftError = false
  state.drafts = []
  await page.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(page.getByText('No drafts loaded')).toBeVisible()
})

test('contact changes and draft generation use the API', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/#contacts')
  await page.getByLabel('Name', { exact: true }).fill('New contact')
  await page.getByLabel('Email', { exact: true }).fill('new@example.com')
  await page.getByLabel('I have checked these contact details.').check()
  await page.getByRole('button', { name: 'Save contact' }).click()
  await expect(page.getByText('Contact saved.')).toBeVisible()
  expect(state.savedContact?.status).toBe('confirmed')
  await page.getByRole('button', { name: 'Draft email' }).click()
  await expect(page.getByLabel('Writing style')).toHaveValue('prof')
  await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
  await page.getByRole('button', { name: 'Generate draft' }).click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generated).toBe(true)
  expect(state.generationRequests).toHaveLength(1)
  expect(state.generationRequests[0].provider).toBe('cohere')
  expect(state.generationRequests[0].preset_id).toBe('prof')
  expect(state.approvalRequests).toHaveLength(0)
})

test('résumé PDF upload previews editable text and generates only after review', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/#new')
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  const file = page.getByLabel('Résumé PDF', { exact: true })
  const text = page.getByLabel('Résumé text', { exact: true })
  await expect(page.getByRole('button', { name: 'Extract résumé text', exact: true })).toBeDisabled()
  await file.setInputFiles(resumeFile)
  expect(state.resumeUploads).toHaveLength(0)
  await page.getByRole('button', { name: 'Extract résumé text', exact: true }).click()
  await expect(text).toHaveValue(extractedResume.text)
  await expect(page.getByText('Extracted text from 2 pages. Review and edit it before generating a draft.', { exact: true })).toBeVisible()
  expect(state.resumeUploads).toEqual([{ name: resumeFile.name, bytes: Array.from(resumeFile.buffer) }])
  expect(state.generationRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
  await expect(file).toHaveValue('')
  await expect(page.getByRole('button', { name: 'Replace résumé text', exact: true })).toBeDisabled()
  const input = page.getByRole('region', { name: 'Résumé input', exact: true })
  await input.screenshot({ path: test.info().outputPath('resume-input-desktop.png') })
  await page.setViewportSize({ width: 390, height: 844 })
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(page.locator('html')).toHaveClass(/dark/)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await input.screenshot({ path: test.info().outputPath('resume-input-mobile-dark.png') })
  const reviewed = 'Fictional resume reviewed and corrected before generation.'
  await text.fill(reviewed)
  await page.getByRole('button', { name: 'Generate draft', exact: true }).click()
  await expect(page.getByRole('heading', { name: draft.subject, exact: true })).toBeVisible()
  expect(state.generationRequests).toEqual([{
    contact_id: contact.id, cv_text: reviewed, provider: 'cohere', preset_id: 'prof',
  }])
  expect(state.approvalRequests).toHaveLength(0)
  await page.getByRole('link', { name: 'New draft', exact: true }).click()
  await expect(text).toHaveValue('')
  await expect(file).toHaveValue('')
})

test('résumé uploads preserve current text after failure and replace it on retry', async ({ page }) => {
  const state = await mockAPI(page)
  state.resumeError = { status: 422, error: 'No readable text found. Upload a PDF with selectable text or paste your résumé text.' }
  await page.goto('/#new')
  const text = page.getByLabel('Résumé text', { exact: true })
  const file = page.getByLabel('Résumé PDF', { exact: true })
  const original = 'Fictional resume entered manually.'
  await text.fill(original)
  await file.setInputFiles(resumeFile)
  await expect(text).toHaveValue(original)
  expect(state.resumeUploads).toHaveLength(0)
  await page.getByRole('button', { name: 'Replace résumé text', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveText(state.resumeError.error)
  await expect(text).toHaveValue(original)
  await expect(text).toBeEnabled()
  await expect(file).toBeEnabled()
  await expect(page.getByRole('button', { name: 'Replace résumé text', exact: true })).toBeEnabled()
  state.resumeError = null
  state.resumeResult = { text: 'Fictional resume from the replacement PDF.', page_count: 1 }
  await page.getByRole('button', { name: 'Replace résumé text', exact: true }).click()
  await expect(text).toHaveValue('Fictional resume from the replacement PDF.')
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(page.getByText('Extracted text from 1 page. Review and edit it before generating a draft.', { exact: true })).toBeVisible()
  await file.setInputFiles(resumeFile)
  await expect(page.getByText(/Extracted text from/)).toHaveCount(0)
  state.resumeResult = extractedResume
  await page.getByRole('button', { name: 'Replace résumé text', exact: true }).click()
  await expect(text).toHaveValue(extractedResume.text)
  expect(state.resumeUploads).toHaveLength(3)
  expect(state.generationRequests).toHaveLength(0)
})

test('résumé uploads reject invalid files locally and accept the exact file limit', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/#new')
  const text = page.getByLabel('Résumé text', { exact: true })
  const file = page.getByLabel('Résumé PDF', { exact: true })
  const original = 'Fictional resume to preserve.'
  await text.fill(original)
  for (const item of [
    { file: { ...resumeFile, name: 'resume.txt', mimeType: 'text/plain' }, error: 'Choose a PDF (.pdf) file.' },
    { file: { ...resumeFile, buffer: Buffer.alloc(0) }, error: 'PDF file must not be empty.' },
    { file: { ...resumeFile, buffer: Buffer.alloc(5 * 1024 * 1024 + 1, 'x') }, error: 'PDF file must not exceed 5 MiB.' },
  ]) {
    await file.setInputFiles(item.file)
    await expect(page.getByRole('alert')).toHaveCount(0)
    await page.getByRole('button', { name: 'Replace résumé text', exact: true }).click()
    await expect(page.getByRole('alert')).toHaveText(item.error)
    await expect(text).toHaveValue(original)
    expect(state.resumeUploads).toHaveLength(0)
  }
  await file.setInputFiles({ ...resumeFile, mimeType: '', buffer: Buffer.alloc(5 * 1024 * 1024, 'x') })
  await page.getByRole('button', { name: 'Replace résumé text', exact: true }).click()
  await expect(text).toHaveValue(extractedResume.text)
  expect(state.resumeUploads).toHaveLength(1)
  expect(state.resumeUploads[0].bytes.length).toBe(5 * 1024 * 1024)
  expect(state.generationRequests).toHaveLength(0)
})

test('résumé extraction rejects invalid responses without overwriting edited text', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/#new')
  const text = page.getByLabel('Résumé text', { exact: true })
  const original = 'Fictional resume edited by the user.'
  await text.fill(original)
  await page.getByLabel('Résumé PDF', { exact: true }).setInputFiles(resumeFile)
  for (const result of [
    { page_count: 1 },
    { text: '  \n ', page_count: 1 },
    { text: 'é'.repeat(50001), page_count: 1 },
    { text: 'Fictional resume', page_count: 21 },
    { text: 'Fictional resume', page_count: '2' },
  ]) {
    state.resumeResult = result
    await page.getByRole('button', { name: 'Replace résumé text', exact: true }).click()
    await expect(page.getByRole('alert')).toHaveText('The server returned invalid résumé text. Please try again.')
    await expect(text).toHaveValue(original)
    await expect(page.getByRole('button', { name: 'Replace résumé text', exact: true })).toBeEnabled()
  }
  state.resumeResult = extractedResume
  await page.getByRole('button', { name: 'Replace résumé text', exact: true }).click()
  await expect(text).toHaveValue(extractedResume.text)
  await expect(page.getByRole('alert')).toHaveCount(0)
  expect(state.resumeUploads).toHaveLength(6)
  expect(state.generationRequests).toHaveLength(0)
})

test('résumé extraction prevents duplicate uploads, edits, mode changes, and generation while pending', async ({ page }) => {
  const state = await mockAPI(page)
  let finishExtraction!: () => void
  state.resumeWait = new Promise<void>((resolve) => { finishExtraction = resolve })
  await page.goto('/#new')
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  const text = page.getByLabel('Résumé text', { exact: true })
  await text.fill('Fictional resume to preserve while waiting.')
  const file = page.getByLabel('Résumé PDF', { exact: true })
  await file.setInputFiles(resumeFile)
  try {
    await page.getByRole('button', { name: 'Replace résumé text', exact: true }).evaluate((button: HTMLButtonElement) => {
      button.click()
      button.click()
    })
    await expect.poll(() => state.resumeUploads.length).toBe(1)
    await expect(page.getByText('Extracting résumé text…', { exact: true })).toBeVisible()
    await expect(text).toHaveValue('Fictional resume to preserve while waiting.')
    await expect(text).toBeDisabled()
    await expect(file).toBeDisabled()
    await expect(page.getByRole('button', { name: 'Extracting…', exact: true })).toBeDisabled()
    await expect(page.getByRole('button', { name: 'Write yourself', exact: true })).toBeDisabled()
    await expect(page.getByRole('button', { name: 'Generate with AI', exact: true })).toBeDisabled()
    await expect(page.getByRole('button', { name: 'Generate draft', exact: true })).toBeDisabled()
    await page.locator('form').dispatchEvent('submit')
    expect(state.generationRequests).toHaveLength(0)
    expect(state.resumeUploads).toHaveLength(1)
  } finally {
    state.resumeWait = null
    finishExtraction()
  }
  await expect(text).toHaveValue(extractedResume.text)
  await expect(text).toBeEnabled()
  await expect(file).toBeEnabled()
  await expect(page.getByRole('button', { name: 'Write yourself', exact: true })).toBeEnabled()
  await expect(page.getByRole('button', { name: 'Generate draft', exact: true })).toBeEnabled()
  let finishGeneration!: () => void
  state.generationWait = new Promise<void>((resolve) => { finishGeneration = resolve })
  await file.setInputFiles(resumeFile)
  try {
    await page.getByRole('button', { name: 'Generate draft', exact: true }).click()
    await expect.poll(() => state.generationRequests.length).toBe(1)
    await expect(file).toBeDisabled()
    await expect(text).toBeDisabled()
    await expect(page.getByRole('button', { name: 'Replace résumé text', exact: true })).toBeDisabled()
    expect(state.resumeUploads).toHaveLength(1)
  } finally {
    state.generationWait = null
    finishGeneration()
  }
  await expect(page.getByRole('heading', { name: draft.subject, exact: true })).toBeVisible()
})

test('résumé extraction warns before leaving, aborts on unmount, and ignores late results', async ({ page }) => {
  const state = await mockAPI(page)
  let finishExtraction!: () => void
  state.resumeWait = new Promise<void>((resolve) => { finishExtraction = resolve })
  await page.goto('/#new')
  await page.getByLabel('Résumé PDF', { exact: true }).setInputFiles(resumeFile)
  try {
    await page.getByRole('button', { name: 'Extract résumé text', exact: true }).click()
    await expect.poll(() => state.resumeUploads.length).toBe(1)
    page.once('dialog', async (dialog) => {
      expect(dialog.message()).toBe('Cancel résumé extraction and discard unsaved changes?')
      await dialog.dismiss()
    })
    await page.getByRole('link', { name: 'Contacts', exact: true }).click()
    await expect(page.getByRole('button', { name: 'Extracting…', exact: true })).toBeVisible()
    const aborted = page.waitForEvent('requestfailed', (request) => request.url().endsWith('/api/resume/extract'))
    page.once('dialog', (dialog) => dialog.accept())
    await page.getByRole('link', { name: 'Contacts', exact: true }).click()
    await aborted
    await page.getByRole('link', { name: 'New draft', exact: true }).click()
    await expect(page.getByLabel('Résumé text', { exact: true })).toHaveValue('')
    state.resumeWait = null
    state.resumeResult = { text: 'Fictional resume from a newer upload.', page_count: 1 }
    await page.getByLabel('Résumé PDF', { exact: true }).setInputFiles(resumeFile)
    await page.getByRole('button', { name: 'Extract résumé text', exact: true }).click()
    await expect(page.getByLabel('Résumé text', { exact: true })).toHaveValue('Fictional resume from a newer upload.')
  } finally {
    state.resumeWait = null
    finishExtraction()
  }
  await expect(page.getByRole('button', { name: 'Write yourself', exact: true })).toBeEnabled()
  await expect(page.getByLabel('Résumé text', { exact: true })).toHaveValue('Fictional resume from a newer upload.')
  expect(state.resumeUploads).toHaveLength(2)
  expect(state.generationRequests).toHaveLength(0)
})

test('résumé edits survive cancelled Back, Forward, and multi-entry history navigation', async ({ page }) => {
  await mockAPI(page)
  await page.goto('/#drafts')
  await page.getByRole('link', { name: 'Contacts', exact: true }).click()
  await page.getByRole('heading', { name: 'Contacts', exact: true }).waitFor()
  await page.getByRole('link', { name: 'New draft', exact: true }).click()
  await page.getByLabel('Résumé text', { exact: true }).waitFor()
  await page.getByRole('link', { name: 'Activity', exact: true }).click()
  await page.getByRole('heading', { name: 'Activity', exact: true }).waitFor()
  await page.goBack()
  const text = page.getByLabel('Résumé text', { exact: true })
  await text.fill('Fictional resume with unsaved corrections.')
  const historyLength = await page.evaluate(() => history.length)

  for (const delta of [-1, 1, -2, -1]) {
    let dismiss!: () => void
    const dismissed = new Promise<void>((resolve) => { dismiss = resolve })
    page.once('dialog', async (dialog) => {
      expect(dialog.message()).toBe('Discard your unsaved résumé and email changes?')
      await dialog.dismiss()
      dismiss()
    })
    await page.evaluate((value) => history.go(value), delta)
    await dismissed
    await expect(page).toHaveURL(/#new$/)
    await expect(text).toHaveValue('Fictional resume with unsaved corrections.')
    expect(await page.evaluate(() => history.length)).toBe(historyLength)
  }

  page.once('dialog', (dialog) => dialog.accept())
  await page.goBack()
  await expect(page.getByRole('heading', { name: 'Contacts', exact: true })).toBeVisible()
  await page.goForward()
  await expect(text).toHaveValue('')
  await page.goForward()
  await expect(page.getByRole('heading', { name: 'Activity', exact: true })).toBeVisible()
})

test('résumé extraction survives cancelled browser Back and aborts after confirmed Back', async ({ page }) => {
  const state = await mockAPI(page)
  let finishExtraction!: () => void
  state.resumeWait = new Promise<void>((resolve) => { finishExtraction = resolve })
  await page.goto('/#contacts')
  await page.getByRole('link', { name: 'New draft', exact: true }).click()
  await page.getByLabel('Résumé text', { exact: true }).fill('Fictional resume to preserve.')
  await page.getByLabel('Résumé PDF', { exact: true }).setInputFiles(resumeFile)
  try {
    await page.getByRole('button', { name: 'Replace résumé text', exact: true }).click()
    await expect.poll(() => state.resumeUploads.length).toBe(1)
    page.once('dialog', async (dialog) => {
      expect(dialog.message()).toBe('Cancel résumé extraction and discard unsaved changes?')
      await dialog.dismiss()
    })
    await page.goBack()
    await expect(page).toHaveURL(/#new$/)
    await expect(page.getByLabel('Résumé text', { exact: true })).toHaveValue('Fictional resume to preserve.')
    await expect(page.getByRole('button', { name: 'Extracting…', exact: true })).toBeVisible()
    const aborted = page.waitForEvent('requestfailed', (request) => request.url().endsWith('/api/resume/extract'))
    page.once('dialog', (dialog) => dialog.accept())
    await page.goBack()
    await aborted
    await expect(page.getByRole('heading', { name: 'Contacts', exact: true })).toBeVisible()
    await page.goForward()
    await expect(page.getByLabel('Résumé text', { exact: true })).toHaveValue('')
    await expect(page.getByRole('button', { name: 'Write yourself', exact: true })).toBeEnabled()
  } finally {
    state.resumeWait = null
    finishExtraction()
  }
  expect(state.generationRequests).toHaveLength(0)
})

test('résumé text remains editable without uploading and is protected across mode changes and navigation', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/#new')
  const text = page.getByLabel('Résumé text', { exact: true })
  const original = 'Fictional resume entered without a PDF.'
  await text.fill(original)
  await page.getByRole('button', { name: 'Write yourself', exact: true }).click()
  await expect(text).toHaveCount(0)
  await expect(page.getByLabel('Résumé PDF', { exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: 'Generate with AI', exact: true }).click()
  await expect(text).toHaveValue(original)
  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toBe('Discard your unsaved résumé and email changes?')
    await dialog.dismiss()
  })
  await page.getByRole('link', { name: 'Contacts', exact: true }).click()
  await expect(text).toHaveValue(original)
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('link', { name: 'Contacts', exact: true }).click()
  await expect(text).toHaveCount(0)
  expect(state.resumeUploads).toHaveLength(0)
  expect(state.generationRequests).toHaveLength(0)
})

test('résumé text enforces the UTF-8 byte limit in the button and submit handler', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/#new')
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  const text = page.getByLabel('Résumé text', { exact: true })
  const generate = page.getByRole('button', { name: 'Generate draft', exact: true })
  const exact = 'Fictional resume' + 'é'.repeat(49992)
  expect(Buffer.byteLength(exact)).toBe(100000)
  await text.fill(exact + 'é')
  await expect(page.getByRole('alert')).toHaveText('Keep résumé text within 100,000 bytes.')
  await expect(text).toHaveAttribute('aria-invalid', 'true')
  await expect(generate).toBeDisabled()
  await page.locator('form').dispatchEvent('submit')
  expect(state.generationRequests).toHaveLength(0)
  await text.fill('   ')
  await expect(generate).toBeDisabled()
  await page.locator('form').dispatchEvent('submit')
  expect(state.generationRequests).toHaveLength(0)
  await text.fill(exact)
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(text).toHaveAttribute('aria-invalid', 'false')
  await expect(generate).toBeEnabled()
  await generate.click()
  await expect(page.getByRole('heading', { name: draft.subject, exact: true })).toBeVisible()
  expect(state.generationRequests).toHaveLength(1)
  expect(state.generationRequests[0].cv_text).toBe(exact)
  expect(state.resumeUploads).toHaveLength(0)
})

test('résumé uploads return to sign in when the session expires', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/#new')
  await page.getByLabel('Résumé text', { exact: true }).fill('Fictional resume that must leave the view on sign out.')
  await page.getByLabel('Résumé PDF', { exact: true }).setInputFiles(resumeFile)
  state.expired = true
  await page.getByRole('button', { name: 'Replace résumé text', exact: true }).click()
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
  await expect(page.getByLabel('Résumé text', { exact: true })).toHaveCount(0)
  expect(state.generationRequests).toHaveLength(0)
})

test('company-aware drafting notices follow the selected contact and keep company data out of requests', async ({ page }) => {
  const state = await mockAPI(page)
  const unlinkedContact = { ...contact, id: '77777777-7777-4777-8777-777777777777', name: 'Jordan Example' }
  state.contacts = [linkedContact, unlinkedContact]
  await page.goto('/#new')
  const picker = page.getByLabel('Contact', { exact: true })
  const notice = page.locator('#provider-data-notice')
  const companyNotice = page.getByText(companyContextNotice, { exact: true })
  await expect(notice).toHaveText("Generating this draft sends your résumé text and selected contact's details to Cohere.")
  await expect(companyNotice).toHaveCount(0)
  await picker.selectOption(linkedContact.id)
  await expect(companyNotice).toBeVisible()
  await expect(picker).toHaveAttribute('aria-describedby', 'company-context-notice')
  await expect(notice).toHaveText("Generating this draft sends your résumé text, selected contact's details, and linked company details and saved research to Cohere.")
  await picker.selectOption(unlinkedContact.id)
  await expect(companyNotice).toHaveCount(0)
  await expect(picker).not.toHaveAttribute('aria-describedby', 'company-context-notice')
  await expect(notice).toHaveText("Generating this draft sends your résumé text and selected contact's details to Cohere.")
  await picker.selectOption(linkedContact.id)
  await expect(companyNotice).toBeVisible()
  await picker.selectOption('')
  await expect(companyNotice).toHaveCount(0)
  await expect(notice).not.toContainText('linked company')
  await picker.selectOption(linkedContact.id)
  await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
  await page.getByRole('button', { name: 'Generate draft', exact: true }).click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generationRequests).toEqual([{
    contact_id: linkedContact.id,
    cv_text: 'Fictional resume for automated testing.',
    provider: 'cohere',
    preset_id: 'prof',
  }])
  expect(state.approvalRequests).toHaveLength(0)
})

test('company-aware drafting notices combine linked research and custom writing profiles', async ({ page }) => {
  const state = await mockAPI(page)
  const unlinkedContact = { ...contact, id: '77777777-7777-4777-8777-777777777777', name: 'Jordan Example' }
  state.contacts = [linkedContact, unlinkedContact]
  state.writingProfiles = [writingProfile]
  await page.goto('/#new')
  const contactPicker = page.getByLabel('Contact', { exact: true })
  const style = page.getByLabel('Writing style', { exact: true })
  const notice = page.locator('#provider-data-notice')
  await contactPicker.selectOption(linkedContact.id)
  await style.selectOption('custom')
  await page.getByLabel('Custom writing profile', { exact: true }).selectOption(writingProfile.profile_id)
  await expect(notice).toHaveText("Generating this draft sends your résumé text, selected contact's details, linked company details and saved research, and selected writing profile to Cohere.")
  await expect(page.getByText(companyContextNotice, { exact: true })).toBeVisible()
  await contactPicker.selectOption(unlinkedContact.id)
  await expect(notice).toHaveText("Generating this draft sends your résumé text, selected contact's details, and selected writing profile to Cohere.")
  await expect(page.getByText(companyContextNotice, { exact: true })).toHaveCount(0)
  await contactPicker.selectOption(linkedContact.id)
  await style.selectOption('formal')
  await expect(notice).toHaveText("Generating this draft sends your résumé text, selected contact's details, and linked company details and saved research to Cohere.")
  await style.selectOption('custom')
  await expect(page.getByLabel('Custom writing profile', { exact: true })).toHaveValue(writingProfile.profile_id)
  await expect(notice).toHaveText("Generating this draft sends your résumé text, selected contact's details, linked company details and saved research, and selected writing profile to Cohere.")
  await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
  await page.getByRole('button', { name: 'Generate draft', exact: true }).click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generationRequests).toEqual([{
    contact_id: linkedContact.id,
    cv_text: 'Fictional resume for automated testing.',
    provider: 'cohere',
    profile_id: writingProfile.profile_id,
  }])
  expect(state.approvalRequests).toHaveLength(0)
})

test('company-aware drafting notices follow provider selection including OpenRouter', async ({ page }) => {
  const state = await mockAPI(page)
  state.contacts = [linkedContact]
  state.defaultProvider = null
  state.writingProfiles = [writingProfile]
  await page.goto('/#new')
  await page.getByLabel('Contact', { exact: true }).selectOption(linkedContact.id)
  const provider = page.getByLabel('AI provider')
  const notice = page.locator('#provider-data-notice')
  const forwarding = page.getByText('OpenRouter forwards this information to the provider serving your selected model.', { exact: true })
  await expect(provider).toHaveValue('')
  await expect(notice).toHaveText('Choose which provider receives your résumé text, contact details, and linked company details and saved research.')
  await expect(forwarding).toHaveCount(0)
  await page.getByLabel('Writing style', { exact: true }).selectOption('custom')
  await expect(notice).toHaveText('Choose which provider receives your résumé text, contact details, linked company details and saved research, and writing profile.')
  await page.getByLabel('Writing style', { exact: true }).selectOption('prof')
  for (const choice of [...state.providers, state.providers[0]]) {
    await provider.selectOption(choice.id)
    await expect(notice).toHaveText(`Generating this draft sends your résumé text, selected contact's details, and linked company details and saved research to ${choice.name}.`)
    await expect(page.getByText(`Model: ${choice.model}`, { exact: true })).toBeVisible()
    await expect(page.getByText(companyContextNotice, { exact: true })).toBeVisible()
    if (choice.id === 'openrouter') {
      await expect(forwarding).toBeVisible()
    } else {
      await expect(forwarding).toHaveCount(0)
    }
  }
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(notice).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  expect(state.generationRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
})

test('company-aware drafting notices disappear in manual mode and return in AI mode', async ({ page }) => {
  const state = await mockAPI(page)
  state.contacts = [linkedContact]
  state.writingProfiles = [writingProfile]
  await page.goto('/#new')
  await page.getByLabel('Contact', { exact: true }).selectOption(linkedContact.id)
  await page.getByLabel('AI provider').selectOption('openrouter')
  await page.getByLabel('Writing style', { exact: true }).selectOption('custom')
  await page.getByLabel('Custom writing profile', { exact: true }).selectOption(writingProfile.profile_id)
  const notice = page.locator('#provider-data-notice')
  const companyNotice = page.getByText(companyContextNotice, { exact: true })
  const forwarding = page.getByText('OpenRouter forwards this information to the provider serving your selected model.', { exact: true })
  await expect(notice).toBeVisible()
  await expect(companyNotice).toBeVisible()
  await expect(forwarding).toBeVisible()
  await page.getByRole('button', { name: 'Write yourself', exact: true }).click()
  await expect(notice).toHaveCount(0)
  await expect(companyNotice).toHaveCount(0)
  await expect(forwarding).toHaveCount(0)
  await expect(page.getByLabel('Contact', { exact: true })).not.toHaveAttribute('aria-describedby', 'company-context-notice')
  await expect(page.getByLabel('AI provider')).toHaveCount(0)
  await page.getByRole('button', { name: 'Generate with AI', exact: true }).click()
  await expect(page.getByLabel('AI provider')).toHaveValue('openrouter')
  await expect(page.getByLabel('Custom writing profile', { exact: true })).toHaveValue(writingProfile.profile_id)
  await expect(notice).toHaveText("Generating this draft sends your résumé text, selected contact's details, linked company details and saved research, and selected writing profile to OpenRouter.")
  await expect(companyNotice).toBeVisible()
  await expect(forwarding).toBeVisible()
  await page.getByRole('button', { name: 'Write yourself', exact: true }).click()
  await expect(notice).toHaveCount(0)
  await expect(companyNotice).toHaveCount(0)
  await expect(forwarding).toHaveCount(0)
  await page.getByLabel('Subject', { exact: true }).fill('A manual draft')
  await page.getByRole('textbox', { name: 'Email body' }).fill('A fictional introduction.')
  await page.getByRole('button', { name: 'Save draft', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'A manual draft' })).toBeVisible()
  expect(state.manualRequest).toMatchObject({
    contact_id: linkedContact.id,
    subject: 'A manual draft',
    body: 'A fictional introduction.',
  })
  expect(Object.keys(state.manualRequest!).sort()).toEqual(['body', 'body_html', 'contact_id', 'subject'])
  expect(state.generationRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
})

test('draft generation uses the selected custom writing profile', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile]
  await page.goto('/#new')
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
  await expect(page.getByLabel('AI provider')).toHaveValue('cohere')
  await page.getByLabel('Writing style', { exact: true }).selectOption('custom')
  const picker = page.getByLabel('Custom writing profile', { exact: true })
  const generate = page.getByRole('button', { name: 'Generate draft', exact: true })
  await expect(picker).toBeEnabled()
  await expect(picker).toHaveValue('')
  await expect(generate).toBeDisabled()
  await page.locator('form').dispatchEvent('submit')
  expect(state.generationRequests).toHaveLength(0)
  await picker.selectOption(writingProfile.profile_id)
  await expect(picker).toHaveValue(writingProfile.profile_id)
  await expect(generate).toBeEnabled()
  await expect(page.getByText("Generating this draft sends your résumé text, selected contact's details, and selected writing profile to Cohere.", { exact: true })).toBeVisible()
  await generate.click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generationRequests).toEqual([{
    contact_id: contact.id,
    cv_text: 'Fictional resume for automated testing.',
    provider: 'cohere',
    profile_id: writingProfile.profile_id,
  }])
  expect(state.approvalRequests).toHaveLength(0)
})

test('draft generation switches from a custom writing profile to a built-in preset', async ({ page }) => {
  const state = await mockAPI(page)
  state.defaultPreset = 'warm_prof'
  state.writingProfiles = [writingProfile]
  await page.goto('/#new')
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
  const style = page.getByLabel('Writing style', { exact: true })
  await expect(style).toHaveValue('warm_prof')
  await style.selectOption('custom')
  await page.getByLabel('Custom writing profile', { exact: true }).selectOption(writingProfile.profile_id)
  await style.selectOption('formal')
  await expect(page.getByLabel('Custom writing profile', { exact: true })).toHaveCount(0)
  await expect(page.getByText("Generating this draft sends your résumé text and selected contact's details to Cohere.", { exact: true })).toBeVisible()
  expect(state.generationRequests).toHaveLength(0)
  await page.getByRole('button', { name: 'Generate draft', exact: true }).click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generationRequests).toEqual([{
    contact_id: contact.id,
    cv_text: 'Fictional resume for automated testing.',
    provider: 'cohere',
    preset_id: 'formal',
  }])
  expect(state.defaultPreset).toBe('warm_prof')
  expect(state.presetRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
})

test('draft generation keeps a custom writing profile selected across pages and refreshes', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = Array.from({ length: 26 }, (_, index) => ({
    ...writingProfile,
    profile_id: `55555555-5555-4555-8555-${String(index + 1).padStart(12, '0')}`,
    name: `Writing profile ${index + 1}`,
  }))
  const firstProfile = state.writingProfiles[0]
  const lastProfile = state.writingProfiles[25]
  await page.goto('/#new')
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
  await page.getByLabel('Writing style', { exact: true }).selectOption('custom')
  const picker = page.getByLabel('Custom writing profile', { exact: true })
  const previous = page.getByRole('button', { name: 'Previous', exact: true }).last()
  const next = page.getByRole('button', { name: 'Next', exact: true }).last()
  const refresh = page.getByRole('button', { name: 'Refresh', exact: true }).last()
  await expect(picker.locator('option')).toHaveCount(26)
  await picker.selectOption(firstProfile.profile_id)
  await expect(previous).toBeDisabled()
  await next.click()
  await expect(picker.locator('option')).toHaveCount(3)
  await expect(picker).toHaveValue(firstProfile.profile_id)
  await expect(picker.locator('option:checked')).toHaveText(`${firstProfile.name} — en`)
  await expect(previous).toBeEnabled()
  await expect(next).toBeDisabled()
  state.writingProfiles[25] = { ...lastProfile, name: 'Refreshed writing profile' }
  await refresh.click()
  await expect(picker.getByRole('option', { name: 'Refreshed writing profile — en', exact: true })).toHaveCount(1)
  await expect(picker).toHaveValue(firstProfile.profile_id)
  await picker.selectOption(lastProfile.profile_id)
  await previous.click()
  await expect(picker.locator('option')).toHaveCount(27)
  await expect(picker).toHaveValue(lastProfile.profile_id)
  await expect(picker.locator('option:checked')).toHaveText('Refreshed writing profile — en')
  expect(state.writingProfileRequests).toEqual([
    { limit: 25, offset: 0 },
    { limit: 25, offset: 25 },
    { limit: 25, offset: 25 },
    { limit: 25, offset: 0 },
  ])
  expect(state.generationRequests).toHaveLength(0)
  await page.getByRole('button', { name: 'Generate draft', exact: true }).click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generationRequests).toEqual([{
    contact_id: contact.id,
    cv_text: 'Fictional resume for automated testing.',
    provider: 'cohere',
    profile_id: lastProfile.profile_id,
  }])
  expect(state.approvalRequests).toHaveLength(0)
})

test('draft generation handles custom writing profile loading, errors, retry, and empty results', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfilesError = true
  let finishLoading!: () => void
  state.writingProfilesWait = new Promise<void>((resolve) => { finishLoading = resolve })
  await page.goto('/#new')
  const picker = page.getByLabel('Custom writing profile', { exact: true })
  const generate = page.getByRole('button', { name: 'Generate draft', exact: true })
  try {
    await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
    await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
    await expect(page.getByLabel('AI provider')).toHaveValue('cohere')
    await page.getByLabel('Writing style', { exact: true }).selectOption('custom')
    await expect(page.getByText('Loading writing profiles…', { exact: true })).toBeVisible()
    await expect(page.getByText('No custom writing profiles yet.', { exact: true })).toHaveCount(0)
    await expect(picker).toBeDisabled()
    await expect(generate).toBeDisabled()
    for (const name of ['Previous', 'Next', 'Refresh']) {
      await expect(page.getByRole('button', { name, exact: true }).last()).toBeDisabled()
    }
    await page.locator('form').dispatchEvent('submit')
    expect(state.generationRequests).toHaveLength(0)
  } finally {
    state.writingProfilesWait = null
    finishLoading()
  }
  await expect(page.getByRole('alert')).toContainText('Could not load writing profiles.')
  await expect(page.getByText('Loading writing profiles…', { exact: true })).toHaveCount(0)
  await expect(page.getByText('No custom writing profiles yet.', { exact: true })).toHaveCount(0)
  await expect(picker).toBeDisabled()
  await expect(generate).toBeDisabled()
  state.writingProfilesError = false
  await page.getByRole('button', { name: 'Retry writing profiles', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(page.getByText('No custom writing profiles yet.', { exact: true })).toBeVisible()
  await expect(picker.locator('option')).toHaveCount(1)
  await expect(picker).toHaveValue('')
  await expect(generate).toBeDisabled()
  await page.locator('form').dispatchEvent('submit')
  expect(state.generationRequests).toHaveLength(0)
  state.writingProfiles = [writingProfile]
  await page.getByRole('button', { name: 'Refresh', exact: true }).last().click()
  await expect(picker.locator('option')).toHaveCount(2)
  await expect(page.getByText('No custom writing profiles yet.', { exact: true })).toHaveCount(0)
  await expect(picker).toHaveValue('')
  await expect(generate).toBeDisabled()
  await picker.selectOption(writingProfile.profile_id)
  await expect(generate).toBeEnabled()
  await generate.click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generationRequests).toEqual([{
    contact_id: contact.id,
    cv_text: 'Fictional resume for automated testing.',
    provider: 'cohere',
    profile_id: writingProfile.profile_id,
  }])
  expect(state.approvalRequests).toHaveLength(0)
})

test('draft generation preserves a custom writing profile after failure and locks controls while pending', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile]
  state.generationError = true
  let finishGeneration!: () => void
  state.generationWait = new Promise<void>((resolve) => { finishGeneration = resolve })
  await page.goto('/#new')
  const picker = page.getByLabel('Custom writing profile', { exact: true })
  try {
    await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
    await page.getByLabel('AI provider').selectOption('anthropic')
    await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
    await page.getByLabel('Writing style', { exact: true }).selectOption('custom')
    await picker.selectOption(writingProfile.profile_id)
    await page.getByRole('button', { name: 'Generate draft', exact: true }).click()
    await expect.poll(() => state.generationRequests.length).toBe(1)
    await expect(page.getByText('Generating your draft. This may take a minute.', { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Generating…', exact: true })).toBeDisabled()
    await expect(page.locator('form').locator('input:enabled, select:enabled, textarea:enabled, button:enabled')).toHaveCount(0)
    await page.locator('form').dispatchEvent('submit')
    expect(state.generationRequests).toHaveLength(1)
  } finally {
    state.generationWait = null
    finishGeneration()
  }
  await expect(page.getByRole('alert')).toHaveText('Draft generation failed. Check the selected AI provider.')
  await expect(page.getByLabel('Contact', { exact: true })).toHaveValue(contact.id)
  await expect(page.getByLabel('AI provider')).toHaveValue('anthropic')
  await expect(page.getByLabel('Writing style', { exact: true })).toHaveValue('custom')
  await expect(picker).toHaveValue(writingProfile.profile_id)
  await expect(picker).toBeEnabled()
  await expect(page.getByLabel('Résumé text')).toHaveValue('Fictional resume for automated testing.')
  const expectedRequest = {
    contact_id: contact.id,
    cv_text: 'Fictional resume for automated testing.',
    provider: 'anthropic',
    profile_id: writingProfile.profile_id,
  }
  expect(state.generationRequests).toEqual([expectedRequest])
  state.generationError = false
  await page.getByRole('button', { name: 'Generate draft', exact: true }).click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generationRequests).toEqual([expectedRequest, expectedRequest])
  expect(state.presetRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
})

test('manual drafting works without selecting a custom writing profile', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile]
  await page.goto('/#new')
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
  await expect(page.getByLabel('AI provider')).toHaveValue('cohere')
  await page.getByLabel('Writing style', { exact: true }).selectOption('custom')
  const picker = page.getByLabel('Custom writing profile', { exact: true })
  await expect(picker).toBeEnabled()
  await expect(picker).toHaveValue('')
  await expect(page.getByRole('button', { name: 'Generate draft', exact: true })).toBeDisabled()
  await page.getByRole('button', { name: 'Write yourself', exact: true }).click()
  await expect(picker).toHaveCount(0)
  await expect(page.getByLabel('Writing style', { exact: true })).toHaveCount(0)
  await page.getByLabel('Subject', { exact: true }).fill('A manual draft')
  await page.getByRole('textbox', { name: 'Email body' }).fill('A fictional introduction.')
  await page.getByRole('button', { name: 'Save draft', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'A manual draft' })).toBeVisible()
  expect(state.manualRequest).toMatchObject({
    contact_id: contact.id,
    subject: 'A manual draft',
    body: 'A fictional introduction.',
  })
  expect(state.manualRequest).not.toHaveProperty('preset_id')
  expect(state.manualRequest).not.toHaveProperty('profile_id')
  expect(state.manualRequest).not.toHaveProperty('custom_profile')
  expect(state.generationRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
})

for (const provider of ['anthropic', 'openai', 'openrouter']) {
  test(`draft generation uses the selected ${provider} provider`, async ({ page }) => {
    const state = await mockAPI(page)
    await page.goto('/#new')
    await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
    await page.getByLabel('AI provider').selectOption(provider)
    const choice = state.providers.find((item) => item.id === provider)!
    await expect(page.getByText(`Model: ${choice.model}`)).toBeVisible()
    await expect(page.getByText(`Generating this draft sends your résumé text and selected contact's details to ${choice.name}.`)).toBeVisible()
    if (provider === 'openrouter') {
      await expect(page.getByText('OpenRouter forwards this information to the provider serving your selected model.')).toBeVisible()
    }
    await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
    if (provider === 'anthropic') {
      await page.setViewportSize({ width: 390, height: 844 })
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
      await page.screenshot({ path: test.info().outputPath('ai-provider-mobile.png'), fullPage: true })
    }
    await page.getByRole('button', { name: 'Generate draft' }).click()
    await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
    expect(state.generationRequests).toHaveLength(1)
    expect(state.generationRequests[0].provider).toBe(provider)
    expect(state.approvalRequests).toHaveLength(0)
  })
}

test('an OpenAI-only installation uses its configured default', async ({ page }) => {
  const state = await mockAPI(page)
  state.providers = state.providers.filter((item) => item.id === 'openai')
  state.defaultProvider = 'openai'
  await page.goto('/#new')
  await expect(page.getByLabel('AI provider')).toHaveValue('openai')
  await expect(page.getByLabel('AI provider').locator('option')).toHaveCount(2)
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
  await page.getByRole('button', { name: 'Generate draft' }).click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generationRequests[0].provider).toBe('openai')
})

test('draft generation waits for the saved writing style and retries account loading', async ({ page }) => {
  const state = await mockAPI(page)
  state.defaultPreset = 'formal'
  state.accountError = true
  let finishLoading!: () => void
  state.accountWait = new Promise<void>((resolve) => { finishLoading = resolve })
  await page.goto('/#new')
  try {
    await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
    await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
    await expect(page.getByLabel('AI provider')).toHaveValue('cohere')
    await expect(page.getByText('Loading writing style…', { exact: true })).toBeVisible()
    await expect(page.getByLabel('Writing style')).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Generate draft' })).toBeDisabled()
    await page.locator('form').dispatchEvent('submit')
    expect(state.generationRequests).toHaveLength(0)
  } finally {
    finishLoading()
  }
  await expect(page.getByRole('alert')).toHaveText('Could not load account settings.')
  await expect(page.getByRole('button', { name: 'Generate draft' })).toBeDisabled()
  state.accountError = false
  await page.getByRole('button', { name: 'Retry writing style' }).click()
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(page.getByLabel('Writing style')).toHaveValue('formal')
  await page.getByRole('button', { name: 'Generate draft' }).click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generationRequests).toHaveLength(1)
  expect(state.generationRequests[0].preset_id).toBe('formal')
  expect(state.presetRequests).toHaveLength(0)
})

test('manual drafting remains available without an AI provider or account settings', async ({ page }) => {
  const state = await mockAPI(page)
  state.providers = []
  state.defaultProvider = null
  state.accountError = true
  await page.goto('/#new')
  await expect(page.getByText('AI generation is not configured on this installation. You can still choose Write yourself.')).toBeVisible()
  await expect(page.getByRole('alert')).toHaveText('Could not load account settings.')
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
  await expect(page.getByRole('button', { name: 'Generate draft' })).toBeDisabled()
  await page.getByRole('button', { name: 'Write yourself' }).click()
  await expect(page.getByLabel('Writing style')).toHaveCount(0)
  await expect(page.getByRole('alert')).toHaveCount(0)
  await page.getByLabel('Subject', { exact: true }).fill('A manual draft')
  await page.getByRole('textbox', { name: 'Email body' }).fill('A fictional introduction.')
  await page.getByRole('button', { name: 'Save draft', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'A manual draft' })).toBeVisible()
  expect(state.generationRequests).toHaveLength(0)
  expect(state.manualRequest?.subject).toBe('A manual draft')
  expect(state.manualRequest).not.toHaveProperty('preset_id')
})

test('AI configuration errors can be retried and generation failures preserve the choice', async ({ page }) => {
  const state = await mockAPI(page)
  state.defaultPreset = 'warm_prof'
  state.providerError = true
  await page.goto('/#new')
  await expect(page.getByRole('alert')).toHaveText('Could not load AI providers.')
  await expect(page.getByRole('button', { name: 'Generate draft' })).toBeDisabled()
  state.providerError = false
  await page.getByRole('button', { name: 'Retry AI providers' }).click()
  await page.getByLabel('AI provider').selectOption('anthropic')
  await expect(page.getByLabel('Writing style')).toHaveValue('warm_prof')
  await page.getByLabel('Writing style').selectOption('formal')
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  await page.getByLabel('Résumé text').fill('Fictional resume for automated testing.')
  state.generationError = true
  await page.getByRole('button', { name: 'Generate draft' }).click()
  await expect(page.getByRole('alert')).toHaveText('Draft generation failed. Check the selected AI provider.')
  await expect(page.getByLabel('AI provider')).toHaveValue('anthropic')
  await expect(page.getByLabel('Writing style')).toHaveValue('formal')
  await expect(page.getByLabel('Résumé text')).toHaveValue('Fictional resume for automated testing.')
  expect(state.generationRequests).toHaveLength(1)
  expect(state.generationRequests[0].provider).toBe('anthropic')
  expect(state.generationRequests[0].preset_id).toBe('formal')
  state.generationError = false
  await page.getByRole('button', { name: 'Generate draft' }).click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generationRequests).toHaveLength(2)
  expect(state.generationRequests[1].provider).toBe('anthropic')
  expect(state.generationRequests[1].preset_id).toBe('formal')
  expect(state.defaultPreset).toBe('warm_prof')
  expect(state.presetRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
})

test('account deletion requires exact confirmation and clears the workspace', async ({ page }) => {
  const state = await mockAPI(page)
  let finishDeletion!: () => void
  state.deletionWait = new Promise<void>((resolve) => { finishDeletion = resolve })
  await page.goto('/#settings')
  const button = page.getByRole('button', { name: 'Permanently delete account' })
  const confirmation = page.getByLabel('Type DELETE to confirm')
  await expect(button).toBeDisabled()
  await confirmation.fill('delete')
  await expect(button).toBeDisabled()
  await confirmation.press('Enter')
  expect(state.deletionRequests).toHaveLength(0)
  await confirmation.fill('DELETE')
  await button.click()
  await expect(page.getByRole('button', { name: 'Requesting deletion…' })).toBeDisabled()
  await expect(confirmation).toBeDisabled()
  await expect.poll(() => state.deletionRequests.length).toBe(1)
  finishDeletion()
  await expect(page.getByRole('heading', { name: 'Account deletion requested' })).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Main navigation' })).toHaveCount(0)
  expect(state.deletionRequests).toEqual([{ confirmation: 'DELETE' }])
  await page.getByRole('button', { name: 'Back to home' }).click()
  await page.goto('/#drafts')
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
  await expect(page.getByText(draft.subject, { exact: true })).toHaveCount(0)
})

test('failed account deletion preserves the session and can be retried', async ({ page }) => {
  const state = await mockAPI(page)
  state.deletionError = true
  await page.goto('/#settings')
  await page.getByLabel('Type DELETE to confirm').fill('DELETE')
  const button = page.getByRole('button', { name: 'Permanently delete account' })
  await button.click()
  await expect(page.getByRole('alert')).toHaveText('Database operation failed. Please try again.')
  await expect(button).toBeEnabled()
  await expect(page.getByLabel('Type DELETE to confirm')).toHaveValue('DELETE')
  expect(state.authenticated).toBe(true)
  state.deletionError = false
  await button.click()
  await expect(page.getByRole('heading', { name: 'Account deletion requested' })).toBeVisible()
  expect(state.deletionRequests).toHaveLength(2)
})

test('settings shows the connected account and session expiry returns to login', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/#settings')
  await expect(page.getByText('owner@example.com')).toBeVisible()
  await page.getByRole('button', { name: 'Reconnect Gmail' }).click()
  await expect(page.getByText('Gmail authorization saved.')).toBeVisible()
  state.expired = true
  await page.getByRole('button', { name: 'Check connection' }).click()
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
})

test('account writing style loads the saved preference and persists changes after refresh', async ({ page }) => {
  const state = await mockAPI(page)
  state.defaultPreset = 'warm_prof'
  let finishSave!: () => void
  state.presetSaveWait = new Promise<void>((resolve) => { finishSave = resolve })
  await page.goto('/#settings')
  const preset = page.getByLabel('Default writing style')
  await expect(preset).toHaveValue('warm_prof')
  await preset.selectOption('formal')
  await page.getByRole('button', { name: 'Save writing style' }).click()
  try {
    await expect(page.getByRole('button', { name: 'Saving…', exact: true })).toBeDisabled()
    await expect(preset).toBeDisabled()
    await expect.poll(() => state.presetRequests).toEqual([{ preset_id: 'formal' }])
    expect(state.defaultPreset).toBe('warm_prof')
  } finally {
    finishSave()
  }
  await expect(page.getByRole('status').filter({ hasText: 'Default writing style saved.' })).toBeVisible()
  await expect(preset).toBeEnabled()
  await expect(preset).toHaveValue('formal')
  await page.reload()
  await expect(preset).toHaveValue('formal')
  expect(state.presetRequests).toEqual([{ preset_id: 'formal' }])
})

test('a failed writing style save preserves the selection for retry', async ({ page }) => {
  const state = await mockAPI(page)
  state.presetSaveError = true
  await page.goto('/#settings')
  const preset = page.getByLabel('Default writing style')
  await expect(preset).toHaveValue('prof')
  await preset.selectOption('technical')
  await page.getByRole('button', { name: 'Save writing style' }).click()
  await expect(page.getByRole('alert')).toContainText('Database operation failed.')
  await expect(preset).toHaveValue('technical')
  await expect(preset).toBeEnabled()
  await expect(page.getByText('Default writing style saved.', { exact: true })).toHaveCount(0)
  expect(state.defaultPreset).toBe('prof')
  state.presetSaveError = false
  await page.getByRole('button', { name: 'Save writing style' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Default writing style saved.' })).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(preset).toHaveValue('technical')
  expect(state.presetRequests).toEqual([{ preset_id: 'technical' }, { preset_id: 'technical' }])
  expect(state.defaultPreset).toBe('technical')
})

test('custom writing profiles show metadata and a plain text preview on desktop and mobile', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile]
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  await expect(profiles.getByRole('heading', { name: writingProfile.name })).toBeVisible()
  await expect(profiles.getByText('en · Revision 3')).toBeVisible()
  await expect(profiles.locator('pre')).toBeHidden()
  const preview = profiles.getByText('Preview writing style', { exact: true })
  await preview.focus()
  await page.keyboard.press('Enter')
  await expect(profiles.locator('pre')).toBeVisible()
  await expect(profiles.locator('pre')).toHaveText(writingProfile.content, { useInnerText: false })
  expect(await profiles.locator('pre').textContent()).toBe(writingProfile.content)
  await expect(profiles.locator('img')).toHaveCount(0)
  await profiles.screenshot({ path: test.info().outputPath('writing-profiles-desktop.png') })
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await profiles.screenshot({ path: test.info().outputPath('writing-profiles-mobile.png') })
  await preview.click()
  await expect(profiles.locator('pre')).toBeHidden()
})

test('custom writing profiles support pagination and refreshing the current page', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = Array.from({ length: 26 }, (_, index) => ({
    ...writingProfile, profile_id: `profile-${index}`, name: `Writing profile ${index + 1}`,
  }))
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  await expect(profiles.getByRole('listitem')).toHaveCount(25)
  await expect(profiles.getByRole('button', { name: 'Previous' })).toBeDisabled()
  await profiles.getByRole('button', { name: 'Next' }).click()
  await expect(profiles.getByText('Page 2', { exact: true })).toBeVisible()
  await expect(profiles.getByRole('listitem')).toHaveCount(1)
  await expect(profiles.getByRole('heading', { name: 'Writing profile 26', exact: true })).toBeVisible()
  await expect(profiles.getByRole('button', { name: 'Next' })).toBeDisabled()
  state.writingProfiles[25] = { ...state.writingProfiles[25], name: 'Updated writing profile', revision: 4 }
  await profiles.getByRole('button', { name: 'Refresh' }).click()
  await expect(profiles.getByRole('heading', { name: 'Updated writing profile' })).toBeVisible()
  await expect(profiles.getByText('en · Revision 4')).toBeVisible()
  await profiles.getByRole('button', { name: 'Previous' }).click()
  await expect(profiles.getByText('Page 1', { exact: true })).toBeVisible()
  await expect(profiles.getByRole('listitem')).toHaveCount(25)
  expect(state.writingProfileRequests).toEqual([
    { limit: 25, offset: 0 },
    { limit: 25, offset: 25 },
    { limit: 25, offset: 25 },
    { limit: 25, offset: 0 },
  ])
})

test('custom writing profiles distinguish loading and errors from an empty list and allow retry', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfilesError = true
  let finishLoading!: () => void
  state.writingProfilesWait = new Promise<void>((resolve) => { finishLoading = resolve })
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  try {
    await expect(profiles.getByRole('status')).toHaveText('Loading writing profiles…')
    await expect(profiles.getByText('No custom writing profiles yet.')).toHaveCount(0)
    for (const name of ['Previous', 'Next', 'Refresh']) {
      await expect(profiles.getByRole('button', { name, exact: true })).toBeDisabled()
    }
  } finally {
    finishLoading()
  }
  await expect(profiles.getByRole('alert')).toContainText('Could not load writing profiles.')
  await expect(profiles.getByRole('status')).toHaveCount(0)
  await expect(profiles.getByText('No custom writing profiles yet.')).toHaveCount(0)
  state.writingProfilesError = false
  await profiles.getByRole('button', { name: 'Retry' }).click()
  await expect(profiles.getByText('No custom writing profiles yet.')).toBeVisible()
  await expect(profiles.getByRole('alert')).toHaveCount(0)
  await expect(profiles.getByRole('listitem')).toHaveCount(0)
  await expect(profiles.getByRole('button', { name: 'Next' })).toBeDisabled()
})

test('editing a writing profile locks list actions and refreshes the saved revision', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile, ...Array.from({ length: 25 }, (_, index) => ({
    ...uploadedWritingProfile, profile_id: `profile-${index}`, name: `Other profile ${index + 1}`,
  }))]
  const updated = { ...writingProfile, name: 'Updated introduction', content: 'Use short paragraphs.\n', revision: 4 }
  const markdown = '---\nformat_version: 1\nname: Updated introduction\nlanguage: en\n---\nUse short paragraphs.\n'
  const updates: { expected_revision: number, markdown: string }[] = []
  let finishSave!: () => void
  const saveWait = new Promise<void>((resolve) => { finishSave = resolve })
  await page.route(`**/api/settings/writing-styles/${writingProfile.profile_id}`, async (route) => {
    expect(route.request().method()).toBe('PUT')
    expect(route.request().headers()['x-csrf-token']).toBe('csrf-test')
    updates.push(route.request().postDataJSON())
    await saveWait
    state.writingProfiles[0] = updated
    await route.fulfill({ json: updated })
  })
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  const upload = profiles.getByRole('form', { name: 'Upload writing profile' })
  await upload.getByLabel('Markdown profile').setInputFiles(writingProfileFile)
  await expect(profiles.getByRole('button', { name: 'Next', exact: true })).toBeEnabled()
  await profiles.getByRole('button', { name: 'Edit profile', exact: true }).first().click()
  const editor = profiles.getByRole('form', { name: 'Edit writing profile' })
  const text = editor.getByLabel('Markdown profile')
  await expect(text).toHaveValue(`---\nformat_version: 1\nname: "Personal introduction"\nlanguage: "en"\n---\n${writingProfile.content}`)
  await expect(editor.getByRole('button', { name: 'Save profile' })).toBeDisabled()
  try {
    await expect(upload.getByLabel('Markdown profile')).toBeDisabled()
    await expect(upload.getByRole('button', { name: 'Upload profile' })).toBeDisabled()
    for (const name of ['Previous', 'Next', 'Refresh', 'Edit profile', 'Delete profile', 'Export profile']) {
      await expect(profiles.getByRole('button', { name, exact: true }).first()).toBeDisabled()
      await expect(profiles.getByRole('button', { name, exact: true }).last()).toBeDisabled()
    }
    await text.fill(markdown)
    await editor.getByRole('button', { name: 'Save profile' }).click()
    await expect(editor.getByRole('button', { name: 'Saving…' })).toBeDisabled()
    await expect(editor.getByRole('button', { name: 'Cancel editing' })).toBeDisabled()
    await expect(text).toBeDisabled()
    await expect.poll(() => updates).toEqual([{ expected_revision: 3, markdown }])
  } finally {
    finishSave()
  }
  await expect(editor).toHaveCount(0)
  await expect(profiles.getByRole('status')).toHaveText('Writing profile saved.')
  await expect(profiles.getByRole('heading', { name: updated.name, exact: true })).toBeVisible()
  await expect(profiles.getByText('en · Revision 4')).toBeVisible()
  await expect(profiles.getByRole('button', { name: 'Next', exact: true })).toBeEnabled()
  await expect(upload.getByRole('button', { name: 'Upload profile' })).toBeEnabled()
  expect(state.writingProfileRequests).toEqual([{ limit: 25, offset: 0 }, { limit: 25, offset: 0 }])
  expect(state.writingProfileUploads).toHaveLength(0)
  expect(state.writingProfileDeletes).toHaveLength(0)
  expect(state.writingProfileExports).toHaveLength(0)
  await profiles.getByRole('button', { name: 'Edit profile', exact: true }).first().click()
  await expect(profiles.getByText('Writing profile saved.', { exact: true })).toHaveCount(0)
  await expect(editor.getByText('Update the name, language, and writing guidance. Saving updates revision 4.')).toBeVisible()
  await expect(text).toHaveValue('---\nformat_version: 1\nname: "Updated introduction"\nlanguage: "en"\n---\nUse short paragraphs.\n')
  await editor.getByRole('button', { name: 'Cancel editing' }).click()
  await expect(editor).toHaveCount(0)
})

test('writing profile conflicts preserve edits and cancellation protects unsaved changes', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile]
  let updates = 0
  await page.route(`**/api/settings/writing-styles/${writingProfile.profile_id}`, async (route) => {
    updates++
    await route.fulfill({ status: 409, json: { error: 'This writing profile has changed. Reload it before saving.' } })
  })
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  await profiles.getByRole('button', { name: 'Edit profile', exact: true }).click()
  const editor = profiles.getByRole('form', { name: 'Edit writing profile' })
  const text = editor.getByLabel('Markdown profile')
  const markdown = (await text.inputValue()) + '\nKeep these unsaved changes.\n'
  await text.fill(markdown)
  await editor.getByRole('button', { name: 'Save profile' }).click()
  await expect(editor.getByRole('alert')).toHaveText('This writing profile has changed. Reload it before saving.')
  await expect(text).toHaveValue(markdown)
  await expect(editor.getByRole('button', { name: 'Save profile' })).toBeEnabled()
  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toBe('Discard your unsaved writing profile changes?')
    await dialog.dismiss()
  })
  await editor.getByRole('button', { name: 'Cancel editing' }).click()
  await expect(text).toHaveValue(markdown)
  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toBe('Discard your unsaved writing profile changes?')
    await dialog.dismiss()
  })
  await page.getByRole('link', { name: 'Contacts', exact: true }).click()
  await expect(text).toHaveValue(markdown)
  page.once('dialog', (dialog) => dialog.accept())
  await editor.getByRole('button', { name: 'Cancel editing' }).click()
  await expect(editor).toHaveCount(0)
  await expect(profiles.getByRole('button', { name: 'Refresh', exact: true })).toBeEnabled()
  await expect(profiles.getByText('Writing profile saved.', { exact: true })).toHaveCount(0)
  expect(updates).toBe(1)
  expect(state.writingProfiles).toEqual([writingProfile])
  expect(state.writingProfileRequests).toEqual([{ limit: 25, offset: 0 }])
})

test('uploading a writing profile sends the file and refreshes the first page', async ({ page }) => {
  const state = await mockAPI(page)
  let finishUpload!: () => void
  state.writingProfileUploadWait = new Promise<void>((resolve) => { finishUpload = resolve })
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  const form = profiles.getByRole('form', { name: 'Upload writing profile' })
  const input = form.getByLabel('Markdown profile')
  await expect(profiles.getByText('No custom writing profiles yet.')).toBeVisible()
  await expect(form.getByRole('button', { name: 'Upload profile' })).toBeDisabled()
  await input.setInputFiles(writingProfileFile)
  await form.getByRole('button', { name: 'Upload profile' }).click()
  try {
    await expect(input).toBeDisabled()
    await expect(form.getByRole('button', { name: 'Uploading…' })).toBeDisabled()
    await expect(profiles.getByRole('button', { name: 'Refresh' })).toBeDisabled()
    await expect.poll(() => state.writingProfileUploads).toEqual([
      { name: writingProfileFile.name, content: writingProfileFile.buffer.toString() },
    ])
  } finally {
    finishUpload()
  }
  await expect(form.getByRole('status')).toHaveText('Writing profile uploaded.')
  await expect(profiles.getByRole('heading', { name: uploadedWritingProfile.name })).toBeVisible()
  await expect(profiles.getByText('No custom writing profiles yet.')).toHaveCount(0)
  await expect(input).toBeEnabled()
  await expect(input).toHaveValue('')
  await expect(form.getByRole('button', { name: 'Upload profile' })).toBeDisabled()
  expect(state.writingProfileRequests).toEqual([{ limit: 25, offset: 0 }, { limit: 25, offset: 0 }])
  await input.setInputFiles(writingProfileFile)
  await expect(form.getByRole('status')).toHaveCount(0)
  await expect(form.getByRole('button', { name: 'Upload profile' })).toBeEnabled()
  await input.setInputFiles([])
  await expect(form.getByRole('button', { name: 'Upload profile' })).toBeDisabled()
})

test('uploading a writing profile from another page returns to the newest profiles', async ({ page }) => {
  const state = await mockAPI(page)
  let finishUpload!: () => void
  state.writingProfileUploadWait = new Promise<void>((resolve) => { finishUpload = resolve })
  state.writingProfiles = Array.from({ length: 26 }, (_, index) => ({
    ...writingProfile, profile_id: `profile-${index}`, name: `Writing profile ${index + 1}`,
  }))
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  await profiles.getByRole('button', { name: 'Next' }).click()
  await expect(profiles.getByRole('heading', { name: 'Writing profile 26' })).toBeVisible()
  await profiles.getByLabel('Markdown profile').setInputFiles(writingProfileFile)
  await profiles.getByRole('button', { name: 'Upload profile', exact: true }).click()
  try {
    await expect(profiles.getByRole('button', { name: 'Uploading…' })).toBeDisabled()
    await expect(profiles.getByRole('button', { name: 'Delete profile', exact: true })).toBeDisabled()
    await expect(profiles.getByRole('button', { name: 'Export profile', exact: true })).toBeDisabled()
    await expect(profiles.getByRole('button', { name: 'Previous' })).toBeDisabled()
    expect(state.writingProfileDeletes).toHaveLength(0)
  } finally {
    finishUpload()
  }
  await expect(profiles.getByText('Page 1', { exact: true })).toBeVisible()
  await expect(profiles.getByRole('listitem').first()).toContainText(uploadedWritingProfile.name)
  await expect(profiles.getByRole('listitem')).toHaveCount(25)
  expect(state.writingProfileRequests).toEqual([
    { limit: 25, offset: 0 }, { limit: 25, offset: 25 }, { limit: 25, offset: 0 },
  ])
})

test('writing profile uploads reject invalid files before making a request', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/#settings')
  const form = page.getByRole('form', { name: 'Upload writing profile' })
  const input = form.getByLabel('Markdown profile')
  const cases = [
    { name: 'profile.txt', buffer: writingProfileFile.buffer, error: 'Choose a Markdown (.md) file.' },
    { name: 'empty.md', buffer: Buffer.alloc(0), error: 'Profile file must not be empty.' },
    { name: 'large.md', buffer: Buffer.alloc(32 * 1024 + 1, 'a'), error: 'Profile file must not exceed 32 KiB.' },
  ]
  for (const file of cases) {
    await input.setInputFiles({ name: file.name, mimeType: 'text/markdown', buffer: file.buffer })
    await expect(form.getByRole('alert')).toHaveCount(0)
    await form.getByRole('button', { name: 'Upload profile' }).click()
    await expect(form.getByRole('alert')).toHaveText(file.error)
    await expect(input).toBeEnabled()
  }
  expect(state.writingProfileUploads).toHaveLength(0)
  await input.setInputFiles(writingProfileFile)
  await expect(form.getByRole('alert')).toHaveCount(0)
})

for (const failure of [
  { status: 422, error: 'profile frontmatter must include a name' },
  { status: 503, error: 'Database operation failed. Please try again.' },
]) {
  test(`writing profile upload failure ${failure.status} preserves the selected file for retry`, async ({ page }) => {
    const state = await mockAPI(page)
    state.writingProfiles = [writingProfile]
    state.writingProfileUploadError = failure
    await page.goto('/#settings')
    const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
    const form = profiles.getByRole('form', { name: 'Upload writing profile' })
    const input = form.getByLabel('Markdown profile')
    await input.setInputFiles(writingProfileFile)
    await form.getByRole('button', { name: 'Upload profile' }).click()
    await expect(form.getByRole('alert')).toHaveText(failure.error)
    await expect(form.getByRole('status')).toHaveCount(0)
    await expect(input).toHaveValue(/warm\.MD$/)
    await expect(input).toBeEnabled()
    await expect(profiles.getByRole('heading', { name: writingProfile.name })).toBeVisible()
    state.writingProfileUploadError = null
    await form.getByRole('button', { name: 'Upload profile' }).click()
    await expect(form.getByRole('status')).toHaveText('Writing profile uploaded.')
    await expect(form.getByRole('alert')).toHaveCount(0)
    await expect(input).toHaveValue('')
    await expect(profiles.getByRole('heading', { name: uploadedWritingProfile.name })).toBeVisible()
    expect(state.writingProfileUploads).toEqual([
      { name: writingProfileFile.name, content: writingProfileFile.buffer.toString() },
      { name: writingProfileFile.name, content: writingProfileFile.buffer.toString() },
    ])
  })
}

test('deleting a writing profile requires confirmation and disables controls until it finishes', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile, uploadedWritingProfile]
  let finishDelete!: () => void
  state.writingProfileDeleteWait = new Promise<void>((resolve) => { finishDelete = resolve })
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  const target = profiles.getByRole('listitem').filter({ has: page.getByRole('heading', { name: writingProfile.name }) })
  const other = profiles.getByRole('listitem').filter({ has: page.getByRole('heading', { name: uploadedWritingProfile.name }) })
  const input = profiles.getByLabel('Markdown profile')
  await input.setInputFiles(writingProfileFile)
  page.once('dialog', async (dialog) => {
    expect(dialog.type()).toBe('confirm')
    expect(dialog.message()).toBe(`Delete writing profile "${writingProfile.name}"? This cannot be undone.`)
    await dialog.dismiss()
  })
  await target.getByRole('button', { name: 'Delete profile' }).click()
  await expect(target).toBeVisible()
  expect(state.writingProfileDeletes).toHaveLength(0)
  page.once('dialog', (dialog) => dialog.accept())
  await target.getByRole('button', { name: 'Delete profile' }).click()
  try {
    await expect(target.getByRole('button', { name: 'Deleting…' })).toBeDisabled()
    await expect(other.getByRole('button', { name: 'Delete profile' })).toBeDisabled()
    await expect(target.getByRole('button', { name: 'Export profile' })).toBeDisabled()
    await expect(other.getByRole('button', { name: 'Export profile' })).toBeDisabled()
    await expect(input).toBeDisabled()
    await expect(profiles.getByRole('button', { name: 'Upload profile', exact: true })).toBeDisabled()
    await expect(profiles.getByRole('button', { name: 'Refresh' })).toBeDisabled()
    await expect.poll(() => state.writingProfileDeletes).toEqual([writingProfile.profile_id])
  } finally {
    finishDelete()
  }
  await expect(profiles.getByRole('status').filter({ hasText: 'Writing profile deleted.' })).toBeVisible()
  await expect(target).toHaveCount(0)
  await expect(other).toBeVisible()
  await expect(input).toBeEnabled()
  await expect(input).toHaveValue(/warm\.MD$/)
  await expect(profiles.getByRole('button', { name: 'Upload profile', exact: true })).toBeEnabled()
  await expect(other.getByRole('button', { name: 'Delete profile' })).toBeEnabled()
  expect(state.writingProfileRequests).toEqual([{ limit: 25, offset: 0 }, { limit: 25, offset: 0 }])
  expect(state.writingProfileUploads).toHaveLength(0)
  await page.reload()
  await expect(profiles.getByRole('listitem')).toHaveCount(1)
  await expect(other).toBeVisible()
  await expect(target).toHaveCount(0)
})

test('deleting the last writing profile on a later page returns to the previous page', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = Array.from({ length: 26 }, (_, index) => ({
    ...writingProfile, profile_id: `00000000-0000-4000-8000-${String(index + 1).padStart(12, '0')}`, name: `Writing profile ${index + 1}`,
  }))
  const lastID = state.writingProfiles[25].profile_id
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  await profiles.getByRole('button', { name: 'Next' }).click()
  await expect(profiles.getByRole('heading', { name: 'Writing profile 26', exact: true })).toBeVisible()
  page.once('dialog', (dialog) => dialog.accept())
  await profiles.getByRole('button', { name: 'Delete profile' }).click()
  await expect(profiles.getByRole('status').filter({ hasText: 'Writing profile deleted.' })).toBeVisible()
  await expect(profiles.getByText('Page 1', { exact: true })).toBeVisible()
  await expect(profiles.getByRole('listitem')).toHaveCount(25)
  await expect(profiles.getByRole('heading', { name: 'Writing profile 26', exact: true })).toHaveCount(0)
  await expect(profiles.getByRole('button', { name: 'Next' })).toBeDisabled()
  await expect(profiles.getByRole('button', { name: 'Previous' })).toBeDisabled()
  expect(state.writingProfileDeletes).toEqual([lastID])
  expect(state.writingProfileRequests).toEqual([
    { limit: 25, offset: 0 }, { limit: 25, offset: 25 }, { limit: 25, offset: 0 },
  ])
})

test('failed writing profile deletion preserves the list and can be retried', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile]
  state.writingProfileDeleteError = true
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  page.on('dialog', (dialog) => dialog.accept())
  await profiles.getByRole('button', { name: 'Delete profile' }).click()
  await expect(profiles.getByRole('alert')).toHaveText('Database operation failed. Please try again.')
  await expect(profiles.getByRole('heading', { name: writingProfile.name })).toBeVisible()
  await expect(profiles.getByRole('status')).toHaveCount(0)
  await expect(profiles.getByRole('form', { name: 'Upload writing profile' }).getByRole('alert')).toHaveCount(0)
  await expect(profiles.getByRole('button', { name: 'Delete profile' })).toBeEnabled()
  state.writingProfileDeleteError = false
  await profiles.getByRole('button', { name: 'Delete profile' }).click()
  await expect(profiles.getByRole('status').filter({ hasText: 'Writing profile deleted.' })).toBeVisible()
  await expect(profiles.getByRole('alert')).toHaveCount(0)
  await expect(profiles.getByText('No custom writing profiles yet.')).toBeVisible()
  await expect(profiles.getByRole('listitem')).toHaveCount(0)
  expect(state.writingProfileDeletes).toEqual([writingProfile.profile_id, writingProfile.profile_id])
  await profiles.getByLabel('Markdown profile').setInputFiles(writingProfileFile)
  await profiles.getByRole('button', { name: 'Upload profile', exact: true }).click()
  await expect(profiles.getByText('Writing profile deleted.', { exact: true })).toHaveCount(0)
  await expect(profiles.getByRole('form', { name: 'Upload writing profile' }).getByRole('status')).toHaveText('Writing profile uploaded.')
  await expect(profiles.getByRole('heading', { name: uploadedWritingProfile.name })).toBeVisible()
})

test('exporting a writing profile downloads Markdown and disables controls while pending', async ({ page }) => {
  const state = await mockAPI(page)
  const profile = { ...writingProfile, name: 'Sıcak: "doğrudan"', language: 'tr', content: 'Kısa cümleler kullan.\n\n' + writingProfile.content }
  state.writingProfiles = [profile, uploadedWritingProfile]
  let finishExport!: () => void
  state.writingProfileExportWait = new Promise<void>((resolve) => { finishExport = resolve })
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  const target = profiles.getByRole('listitem').filter({ has: page.getByRole('heading', { name: profile.name }) })
  const other = profiles.getByRole('listitem').filter({ has: page.getByRole('heading', { name: uploadedWritingProfile.name }) })
  const input = profiles.getByLabel('Markdown profile')
  await input.setInputFiles(writingProfileFile)
  const downloaded = page.waitForEvent('download')
  await target.getByRole('button', { name: 'Export profile' }).click()
  try {
    await expect(target.getByRole('button', { name: 'Exporting…' })).toBeDisabled()
    await expect(other.getByRole('button', { name: 'Export profile' })).toBeDisabled()
    await expect(target.getByRole('button', { name: 'Delete profile' })).toBeDisabled()
    await expect(other.getByRole('button', { name: 'Delete profile' })).toBeDisabled()
    await expect(input).toBeDisabled()
    for (const name of ['Upload profile', 'Previous', 'Next', 'Refresh']) {
      await expect(profiles.getByRole('button', { name, exact: true })).toBeDisabled()
    }
    await expect.poll(() => state.writingProfileExports).toEqual([profile.profile_id])
  } finally {
    finishExport()
  }
  const download = await downloaded
  expect(download.suggestedFilename()).toBe(`writing-profile-${profile.profile_id}.md`)
  const path = await download.path()
  expect(path).not.toBeNull()
  expect(await readFile(path!, 'utf8')).toBe(
    `---\nformat_version: 1\nname: ${JSON.stringify(profile.name)}\nlanguage: tr\n---\n${profile.content}`,
  )
  await expect(target.getByRole('button', { name: 'Export profile' })).toBeEnabled()
  await expect(other.getByRole('button', { name: 'Export profile' })).toBeEnabled()
  await expect(input).toBeEnabled()
  await expect(input).toHaveValue(/warm\.MD$/)
  await expect(profiles.getByRole('button', { name: 'Upload profile', exact: true })).toBeEnabled()
  await expect(profiles.getByRole('button', { name: 'Refresh' })).toBeEnabled()
  await expect(profiles.getByRole('alert')).toHaveCount(0)
  await expect(profiles.getByRole('listitem')).toHaveCount(2)
  await expect(page.locator('a[href^="blob:"]')).toHaveCount(0)
  expect(page.url()).toContain('/#settings')
  expect(state.writingProfileRequests).toEqual([{ limit: 25, offset: 0 }])
  expect(state.writingProfileUploads).toHaveLength(0)
  expect(state.writingProfileDeletes).toHaveLength(0)
})

for (const failure of [
  { status: 404, error: 'Record not found' },
  { status: 503, error: 'Database operation failed. Please try again.' },
]) {
  test(`writing profile export failure ${failure.status} preserves the profile and can be retried`, async ({ page }) => {
    const state = await mockAPI(page)
    state.writingProfiles = [writingProfile]
    state.writingProfileExportError = failure
    let downloads = 0
    page.on('download', () => { downloads++ })
    await page.goto('/#settings')
    const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
    const button = profiles.getByRole('button', { name: 'Export profile' })
    await button.click()
    await expect(profiles.getByRole('alert')).toHaveText(failure.error)
    await expect(button).toBeEnabled()
    await expect(profiles.getByRole('heading', { name: writingProfile.name })).toBeVisible()
    expect(downloads).toBe(0)
    state.writingProfileExportError = null
    const downloaded = page.waitForEvent('download')
    await button.click()
    const download = await downloaded
    expect(download.suggestedFilename()).toBe(`writing-profile-${writingProfile.profile_id}.md`)
    await expect(button).toBeEnabled()
    await expect(profiles.getByRole('alert')).toHaveCount(0)
    expect(downloads).toBe(1)
    expect(state.writingProfileExports).toEqual([writingProfile.profile_id, writingProfile.profile_id])
    expect(state.writingProfileRequests).toEqual([{ limit: 25, offset: 0 }])
  })
}

test('writing profile export shows a fallback error for a non-JSON response', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile]
  await page.route('**/api/settings/writing-styles/*/export', (route) =>
    route.fulfill({ status: 502, contentType: 'text/html', body: '<h1>Bad gateway</h1>' }),
  )
  let downloads = 0
  page.on('download', () => { downloads++ })
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  await profiles.getByRole('button', { name: 'Export profile' }).click()
  await expect(profiles.getByRole('alert')).toHaveText('The request failed. Please try again.')
  await expect(profiles.getByRole('button', { name: 'Export profile' })).toBeEnabled()
  await expect(profiles.getByRole('heading', { name: writingProfile.name })).toBeVisible()
  expect(downloads).toBe(0)
})

test('writing profile export returns to sign in when the session expires', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile]
  let downloads = 0
  page.on('download', () => { downloads++ })
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  await expect(profiles.getByRole('heading', { name: writingProfile.name })).toBeVisible()
  state.expired = true
  await profiles.getByRole('button', { name: 'Export profile' }).click()
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
  await expect(profiles).toHaveCount(0)
  expect(downloads).toBe(0)
})

test('writing profile export errors are cleared by new uploads and deletions', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile]
  state.writingProfileExportError = { status: 503, error: 'Database operation failed. Please try again.' }
  await page.goto('/#settings')
  const profiles = page.getByRole('region', { name: 'Custom writing profiles' })
  const target = profiles.getByRole('listitem').filter({ has: page.getByRole('heading', { name: writingProfile.name }) })
  await target.getByRole('button', { name: 'Export profile' }).click()
  await expect(profiles.getByRole('alert')).toHaveText(state.writingProfileExportError.error)
  await profiles.getByLabel('Markdown profile').setInputFiles(writingProfileFile)
  await profiles.getByRole('button', { name: 'Upload profile', exact: true }).click()
  await expect(profiles.getByRole('form', { name: 'Upload writing profile' }).getByRole('status')).toHaveText('Writing profile uploaded.')
  await expect(profiles.getByRole('alert')).toHaveCount(0)
  await target.getByRole('button', { name: 'Export profile' }).click()
  await expect(profiles.getByRole('alert')).toHaveText(state.writingProfileExportError.error)
  await expect(profiles.getByText('Writing profile uploaded.', { exact: true })).toHaveCount(0)
  page.once('dialog', (dialog) => dialog.accept())
  await target.getByRole('button', { name: 'Delete profile' }).click()
  await expect(profiles.getByRole('status').filter({ hasText: 'Writing profile deleted.' })).toBeVisible()
  await expect(profiles.getByRole('alert')).toHaveCount(0)
  await expect(target).toHaveCount(0)
})


test('the operator can save, replace, and remove shared AI configuration', async ({ page }) => {
  const state = await mockAPI(page)
  state.aiOperator = true
  state.providers = []
  state.defaultProvider = null
  await page.goto('/#settings')
  const key = page.getByLabel('OpenAI (GPT) API key', { exact: true })
  await expect(key).toHaveAttribute('type', 'password')
  expect(state.modelRequests).toHaveLength(0)
  await key.fill('test-openai-key')
  await page.getByRole('button', { name: 'Save OpenAI (GPT)', exact: true }).click()
  await expect(page.getByText('OpenAI (GPT) settings saved.')).toBeVisible()
  await expect(key).toHaveValue('')
  expect(state.providerUpdates[0]).toEqual({ provider: 'openai', api_key: 'test-openai-key', model: 'gpt-6-luna' })
  await page.getByLabel('OpenAI (GPT) model', { exact: true }).fill('gpt-6.1-sol')
  await page.getByRole('option', { name: 'gpt-6.1-sol', exact: true }).click()
  await page.getByRole('button', { name: 'Save OpenAI (GPT)', exact: true }).click()
  await expect(page.getByLabel('OpenAI (GPT) model', { exact: true })).toHaveValue('gpt-6.1-sol')
  expect(state.providerUpdates.at(-1)?.api_key).toBe('')
  await key.fill('replacement-test-key')
  await page.getByRole('button', { name: 'Save OpenAI (GPT)', exact: true }).click()
  await expect(key).toHaveValue('')
  expect(state.providerUpdates.at(-1)?.api_key).toBe('replacement-test-key')
  await page.getByLabel('Default AI provider').selectOption('openai')
  await page.getByRole('button', { name: 'Save default provider' }).click()
  await expect(page.getByText('Default AI provider saved.')).toBeVisible()
  await page.reload()
  await expect(key).toHaveValue('')
  await expect(page.getByLabel('OpenAI (GPT) model', { exact: true })).toHaveValue('gpt-6.1-sol')
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: test.info().outputPath('ai-settings-operator-mobile.png'), fullPage: true })
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Remove key and disable' }).click()
  await expect(page.getByText('OpenAI (GPT) disabled. Its saved key has been removed.')).toBeVisible()
  await expect(key).toHaveValue('')
  expect(state.providers).toHaveLength(0)
  expect(state.defaultProvider).toBeNull()
})

test('shared key forms are hidden from ordinary accounts', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/#settings')
  await expect(page.getByRole('heading', { name: 'AI providers' })).toBeVisible()
  await expect(page.getByText('gpt-6-luna', { exact: true })).toBeVisible()
  await expect(page.getByLabel('OpenAI (GPT) API key', { exact: true })).toHaveCount(0)
  await expect(page.getByLabel('OpenRouter API key', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Save default provider' })).toHaveCount(0)
  expect(state.modelRequests).toHaveLength(0)
})

test('OpenRouter can be configured on its own with discovered and manual model variants', async ({ page }) => {
  const state = await mockAPI(page)
  state.aiOperator = true
  state.providers = []
  state.defaultProvider = null
  await page.goto('/#settings')
  const form = page.getByRole('form', { name: 'OpenRouter configuration' })
  await form.getByLabel('OpenRouter API key', { exact: true }).fill('openrouter-test-key')
  await form.getByRole('button', { name: 'Save OpenRouter', exact: true }).click()
  await expect(page.getByText('OpenRouter settings saved.')).toBeVisible()
  await expect(form.getByRole('button', { name: 'Refresh OpenRouter models' })).toBeEnabled()
  await form.getByLabel('OpenRouter model', { exact: true }).fill('Free')
  await page.getByRole('option', { name: /Free text model/ }).click()
  await form.getByRole('button', { name: 'Save OpenRouter', exact: true }).click()
  await expect(form.getByLabel('OpenRouter model', { exact: true })).toHaveValue('vendor/model:free')
  expect(state.providerUpdates.at(-1)?.model).toBe('vendor/model:free')
  await form.getByRole('button', { name: 'Enter model ID manually' }).click()
  await form.getByLabel('OpenRouter model', { exact: true }).fill('vendor/custom-model:free')
  await form.getByRole('button', { name: 'Save OpenRouter', exact: true }).click()
  await expect(form.getByLabel('OpenRouter model', { exact: true })).toHaveValue('vendor/custom-model:free')
  expect(state.providerUpdates.at(-1)?.model).toBe('vendor/custom-model:free')
  await page.getByLabel('Default AI provider').selectOption('openrouter')
  await page.getByRole('button', { name: 'Save default provider' }).click()
  await expect(page.getByText('Default AI provider saved.')).toBeVisible()
  await page.goto('/#new')
  await expect(page.getByLabel('AI provider')).toHaveValue('openrouter')
  await expect(page.getByLabel('AI provider').locator('option')).toHaveCount(2)
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  await page.getByLabel('Résumé text').fill('Fictional resume.')
  await page.getByRole('button', { name: 'Generate draft' }).click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.generationRequests[0].provider).toBe('openrouter')
})

test('model discovery supports search, keyboard selection, and refresh without changing the model', async ({ page }) => {
  const state = await mockAPI(page)
  state.aiOperator = true
  await page.goto('/#settings')
  const form = page.getByRole('form', { name: 'Anthropic (Claude) configuration' })
  const model = form.getByLabel('Anthropic (Claude) model', { exact: true })
  await expect(form.getByRole('button', { name: 'Refresh Anthropic (Claude) models' })).toBeEnabled()
  await model.fill('Opus')
  await expect(page.getByRole('option', { name: /Claude Opus 5.5/ })).toBeVisible()
  await model.press('ArrowDown')
  await model.press('Enter')
  await expect(model).toHaveValue('claude-opus-5-5')
  expect(state.providerUpdates).toHaveLength(0)
  state.providerModels.anthropic = [{ id: 'claude-new-model', name: 'Claude New Model' }]
  await form.getByRole('button', { name: 'Refresh Anthropic (Claude) models' }).click()
  await expect(form.getByText('The current model is not in the fetched list. Your selection is kept until you change it.')).toBeVisible()
  await expect(model).toHaveValue('claude-opus-5-5')
  expect(state.modelRequests.some((request) => request.provider === 'anthropic' && request.method === 'POST')).toBe(true)
  await form.getByRole('button', { name: 'Save Anthropic (Claude)', exact: true }).click()
  await expect(page.getByText('Anthropic (Claude) settings saved.')).toBeVisible()
  expect(state.providerUpdates.at(-1)?.model).toBe('claude-opus-5-5')
  await page.setViewportSize({ width: 390, height: 844 })
  await form.getByRole('button', { name: 'Show Anthropic (Claude) models' }).click()
  await expect(page.getByRole('option', { name: /Claude New Model/ })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: test.info().outputPath('ai-model-picker-mobile.png'), fullPage: true })
})

test('discovery errors allow manual entry and an empty refresh preserves the selected ID', async ({ page }) => {
  const state = await mockAPI(page)
  state.aiOperator = true
  state.providerModelError = true
  await page.goto('/#settings')
  const form = page.getByRole('form', { name: 'OpenAI (GPT) configuration' })
  await expect(form.getByRole('alert')).toHaveText('Could not fetch models. Try again or enter a model ID manually.')
  await form.getByRole('button', { name: 'Enter model ID manually' }).click()
  await form.getByLabel('OpenAI (GPT) model', { exact: true }).fill('gpt-custom-text')
  state.providerModelError = false
  state.providerModels.openai = []
  await form.getByRole('button', { name: 'Refresh OpenAI (GPT) models' }).click()
  await expect(form.getByText('No compatible models were found. You can enter a model ID manually.')).toBeVisible()
  await expect(form.getByLabel('OpenAI (GPT) model', { exact: true })).toHaveValue('gpt-custom-text')
  await form.getByRole('button', { name: 'Save OpenAI (GPT)', exact: true }).click()
  await expect(page.getByText('OpenAI (GPT) settings saved.')).toBeVisible()
  expect(state.providerUpdates.at(-1)).toEqual({ provider: 'openai', model: 'gpt-custom-text', api_key: '' })
})

test('a failed key save preserves inputs and a successful retry clears the key', async ({ page }) => {
  const state = await mockAPI(page)
  state.aiOperator = true
  state.providerSaveError = true
  await page.goto('/#settings')
  const key = page.getByLabel('Anthropic (Claude) API key', { exact: true })
  await key.fill('test-anthropic-key')
  await page.getByRole('button', { name: 'Show Anthropic (Claude) API key' }).click()
  await expect(key).toHaveAttribute('type', 'text')
  await page.getByRole('button', { name: 'Hide Anthropic (Claude) API key' }).click()
  await page.getByRole('button', { name: 'Save Anthropic (Claude)', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveText('Could not save AI settings.')
  await expect(key).toHaveValue('test-anthropic-key')
  state.providerSaveError = false
  await page.getByRole('button', { name: 'Save Anthropic (Claude)', exact: true }).click()
  await expect(page.getByText('Anthropic (Claude) settings saved.')).toBeVisible()
  await expect(key).toHaveValue('')
  await expect(key).toHaveAttribute('type', 'password')
})

test('editing saves formatting in a new version that requires fresh approval', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('checkbox', { name: /I reviewed version 1/ }).check()
  await page.getByRole('button', { name: 'Edit draft', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Approve and send' })).toHaveCount(0)
  await page.getByLabel('To', { exact: true }).fill('revised@example.com')
  await page.getByLabel('Subject', { exact: true }).fill('Revised subject')
  const editor = page.getByRole('textbox', { name: 'Email body' })
  await editor.fill('Hi Alex, revised message.')
  await editor.press('ControlOrMeta+a')
  await page.getByRole('button', { name: 'Bold', exact: true }).click()
  await expect(editor.locator('strong')).toHaveText('Hi Alex, revised message.')
  await page.getByRole('button', { name: 'Save new version' }).click()
  await expect(page.getByRole('heading', { name: 'Revised subject', exact: true })).toBeVisible()
  await expect(page.locator('article strong')).toHaveText('Hi Alex, revised message.')
  await expect(page.getByRole('checkbox', { name: /I reviewed version 2/ })).not.toBeChecked()
  await expect(page.getByRole('button', { name: 'Approve and send' })).toBeDisabled()
  expect(state.editRequests[0].content_hash).toBe(draft.content_hash)
  expect(state.editRequests[0].body_html).toContain('<strong>')
  expect(state.editRequests[0].recipient_email).toBe('revised@example.com')
  await expect(page.locator('article').getByText('revised@example.com', { exact: true })).toBeVisible()
  await expect(page.getByRole('checkbox', { name: /I reviewed version 2/ })).toHaveAccessibleName(/revised@example.com/)
  expect(state.drafts.find((item) => item.version === 1 && item.draft_id === draft.draft_id)?.subject).toBe(draft.subject)
  expect(state.drafts.find((item) => item.version === 1 && item.draft_id === draft.draft_id)?.recipient_email).toBe(draft.recipient_email)
  expect(state.contacts[0].email).toBe(contact.email)
  expect(state.approvalRequests).toHaveLength(0)
  await page.getByRole('checkbox', { name: /I reviewed version 2/ }).check()
  await page.getByRole('button', { name: 'Approve and send' }).click()
  expect(state.approvalRequests).toEqual([{ content_hash: 'b'.repeat(64) }])
  await page.getByRole('link', { name: 'Contacts', exact: true }).click()
  await page.getByRole('link', { name: 'Drafts', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Revised subject', exact: true })).toBeVisible()
})

test('writing an email supports lists, links, undo, redo, and mobile layout', async ({ page }) => {
  const state = await mockAPI(page)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/#new')
  await page.getByRole('button', { name: 'Write yourself' }).click()
  await page.getByLabel('Contact', { exact: true }).selectOption(contact.id)
  await page.getByLabel('Subject', { exact: true }).fill('A handwritten email')
  const editor = page.getByRole('textbox', { name: 'Email body' })
  await editor.fill('My work')
  await editor.press('ControlOrMeta+a')
  await page.getByRole('button', { name: 'Italic', exact: true }).click()
  await expect(editor.locator('em')).toHaveText('My work')
  await page.getByRole('button', { name: 'Undo', exact: true }).click()
  await expect(editor.locator('em')).toHaveCount(0)
  await page.getByRole('button', { name: 'Redo', exact: true }).click()
  await expect(editor.locator('em')).toHaveText('My work')
  await page.getByRole('button', { name: 'Bullet list', exact: true }).click()
  await expect(editor.locator('ul li')).toHaveText('My work')
  await page.getByRole('button', { name: 'Numbered list', exact: true }).click()
  await expect(editor.locator('ol li')).toHaveText('My work')
  await page.getByRole('button', { name: 'Link', exact: true }).click()
  await page.getByLabel('Link URL').fill('javascript:alert(1)')
  await expect(page.getByRole('button', { name: 'Apply link' })).toBeDisabled()
  await page.getByLabel('Link URL').fill('https://example.com/work')
  await page.getByRole('button', { name: 'Apply link' }).click()
  await expect(editor.locator('a')).toHaveAttribute('href', 'https://example.com/work')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: test.info().outputPath('email-editor-mobile.png'), fullPage: true })
  await page.getByRole('button', { name: 'Save draft', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'A handwritten email' })).toBeVisible()
  await expect(page.locator('article a')).toHaveAttribute('href', 'https://example.com/work')
  expect(state.manualRequest?.body_html).toContain('<ol>')
  expect(state.generated).toBe(false)
  expect(state.approvalRequests).toHaveLength(0)
})

test('stale edit errors preserve text and cancelling protects unsaved changes', async ({ page }) => {
  const state = await mockAPI(page)
  state.editError = true
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('button', { name: 'Edit draft', exact: true }).click()
  await page.getByRole('textbox', { name: 'Email body' }).fill('Keep my unsaved edits')
  await page.getByRole('button', { name: 'Save new version' }).click()
  await expect(page.getByRole('alert')).toContainText('A newer version exists')
  await expect(page.getByRole('textbox', { name: 'Email body' })).toHaveText('Keep my unsaved edits')
  page.once('dialog', (dialog) => dialog.dismiss())
  await page.getByRole('button', { name: 'Cancel editing' }).click()
  await expect(page.getByRole('textbox', { name: 'Email body' })).toBeVisible()
  page.once('dialog', (dialog) => dialog.dismiss())
  await page.getByRole('link', { name: 'Contacts', exact: true }).click()
  await expect(page.getByRole('textbox', { name: 'Email body' })).toBeVisible()
  page.once('dialog', (dialog) => dialog.dismiss())
  await page.getByRole('button', { name: 'Account: Owner' }).click()
  await page.getByRole('menuitem', { name: 'Sign out', exact: true }).click()
  await expect(page.getByRole('textbox', { name: 'Email body' })).toBeVisible()
  await page.keyboard.press('Escape')
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Cancel editing' }).click()
  await expect(page.getByRole('heading', { name: draft.subject })).toBeVisible()
  expect(state.approvalRequests).toHaveLength(0)
})

test('polishing uses saved defaults and discards suggestions without saving or approving', async ({ page }) => {
  const state = await mockAPI(page)
  state.defaultProvider = 'openai'
  state.defaultPreset = 'formal'
  const originals = structuredClone(state.drafts)
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('checkbox', { name: /I reviewed version 1/ }).check()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Approve and send' })).toHaveCount(0)
  await expect(page.getByLabel('AI provider', { exact: true })).toHaveValue('openai')
  await expect(page.getByLabel('Writing style', { exact: true })).toHaveValue('formal')
  await expect(page.getByText('Polishing sends this saved email to OpenAI (GPT).', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
  await expect(page.getByRole('article', { name: 'Original', exact: true })).toContainText(draft.body)
  await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toContainText(`Polished: ${draft.subject}`)
  await expect(page.getByText('Review names, facts, dates, and links before accepting. This suggestion has not been saved or sent.', { exact: true })).toBeVisible()
  expect(state.polishingRequests).toEqual([{
    path: `/api/drafts/${draft.draft_id}/versions/1/polish`,
    input: { content_hash: draft.content_hash, provider: 'openai', preset_id: 'formal' },
  }])
  page.once('dialog', (dialog) => dialog.dismiss())
  await page.getByRole('button', { name: 'Back to draft', exact: true }).click()
  await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Discard suggestion', exact: true }).click()
  await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toHaveCount(0)
  await expect(page.getByLabel('Writing style', { exact: true })).toHaveValue('formal')
  await page.getByRole('button', { name: 'Back to draft', exact: true }).click()
  await expect(page.getByRole('checkbox', { name: /I reviewed version 1/ })).not.toBeChecked()
  await expect(page.getByRole('button', { name: 'Approve and send' })).toBeDisabled()
  expect(state.drafts).toEqual(originals)
  expect(state.editRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
  expect(state.presetRequests).toHaveLength(0)
})

test('accepting a polishing suggestion saves plain text and requires fresh approval', async ({ page }) => {
  const state = await mockAPI(page)
  state.defaultPreset = 'formal'
  const original = structuredClone(state.drafts[0])
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('checkbox', { name: /I reviewed version 1/ }).check()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
  await page.getByRole('button', { name: 'Accept suggestion', exact: true }).click()
  await expect(page.getByRole('heading', { name: `Polished: ${draft.subject}`, exact: true })).toBeVisible()
  await expect(page.getByRole('checkbox', { name: /I reviewed version 2/ })).not.toBeChecked()
  await expect(page.getByRole('button', { name: 'Approve and send' })).toBeDisabled()
  await expect(page.locator('article').getByText(draft.recipient_email, { exact: true })).toBeVisible()
  expect(state.editRequests).toEqual([{
    subject: `Polished: ${draft.subject}`,
    body: 'Hi Alex,\n\nHere is a fictional polished email.\n\nThanks.',
    body_html: '',
    content_hash: draft.content_hash,
    preset_id: 'formal',
    preset_revision: 1,
  }])
  expect(state.drafts[0]).toMatchObject({
    ...state.editRequests[0], draft_id: draft.draft_id, version: 2,
    recipient_email: draft.recipient_email, content_hash: 'b'.repeat(64),
  })
  expect(state.drafts.find((item) => item.draft_id === draft.draft_id && item.version === 1)).toEqual(original)
  expect(state.polishingRequests).toHaveLength(1)
  expect(state.approvalRequests).toHaveLength(0)
  await page.getByRole('link', { name: 'Contacts', exact: true }).click()
  await expect(page).toHaveURL(/#contacts$/)
  await page.getByRole('link', { name: 'Drafts', exact: true }).click()
  await expect(page.getByRole('heading', { name: `Polished: ${draft.subject}`, exact: true })).toBeVisible()
})

test('accepting a polishing suggestion preserves HTML, custom style revision, and a missing recipient', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile]
  state.drafts = [{ ...missingRecipient, body: 'Hello Alex.', body_html: '<p>Hello <strong>Alex</strong>.</p>' }]
  state.polishingOverrides = { body: 'Hi Alex.', body_html: '<p>Hi <strong>Alex</strong>.</p>' }
  const original = structuredClone(state.drafts[0])
  await page.goto('/')
  await page.getByRole('button', { name: /Needs a recipient/ }).click()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  await page.getByLabel('Writing style', { exact: true }).selectOption('custom')
  await page.getByLabel('Custom writing profile', { exact: true }).selectOption(writingProfile.profile_id)
  await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
  state.writingProfiles = [{ ...writingProfile, revision: 4 }]
  await page.getByRole('button', { name: 'Accept suggestion', exact: true }).click()
  await expect(page.getByRole('heading', { name: `Polished: ${missingRecipient.subject}`, exact: true })).toBeVisible()
  await expect(page.locator('article strong')).toHaveText('Alex')
  await expect(page.getByText('Edit this draft and enter a recipient before approving.', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Approve and send' })).toBeDisabled()
  expect(state.editRequests).toEqual([{
    subject: `Polished: ${missingRecipient.subject}`,
    body: 'Hi Alex.',
    body_html: '<p>Hi <strong>Alex</strong>.</p>',
    content_hash: missingRecipient.content_hash,
    preset_id: `custom:${writingProfile.profile_id}`,
    preset_revision: 3,
  }])
  expect(state.drafts[0]).toMatchObject({
    ...state.editRequests[0], draft_id: missingRecipient.draft_id, version: 2,
    recipient_email: null, content_hash: 'b'.repeat(64),
  })
  expect(state.drafts[1]).toEqual(original)
  expect(state.approvalRequests).toHaveLength(0)
})

test('polishing save errors retain the suggestion and unsaved changes for retry', async ({ page }) => {
  const state = await mockAPI(page)
  state.editError = true
  const originals = structuredClone(state.drafts)
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
  await page.getByRole('button', { name: 'Accept suggestion', exact: true }).click()
  await expect(page.getByRole('alert')).toContainText('A newer version exists')
  await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toContainText(`Polished: ${draft.subject}`)
  await expect(page.getByRole('button', { name: 'Accept suggestion', exact: true })).toBeEnabled()
  await expect(page.getByRole('button', { name: 'Discard suggestion', exact: true })).toBeEnabled()
  await expect(page.getByRole('button', { name: 'Back to draft', exact: true })).toBeEnabled()
  page.once('dialog', (dialog) => dialog.dismiss())
  await page.getByRole('link', { name: 'Contacts', exact: true }).click()
  page.once('dialog', (dialog) => dialog.dismiss())
  await page.getByRole('button', { name: /Needs a recipient/ }).click()
  await expect(page.getByRole('alert')).toContainText('A newer version exists')
  expect(state.drafts).toEqual(originals)
  state.editError = false
  await page.getByRole('button', { name: 'Accept suggestion', exact: true }).click()
  await expect(page.getByRole('checkbox', { name: /I reviewed version 2/ })).not.toBeChecked()
  await expect(page.getByRole('alert')).toHaveCount(0)
  expect(state.editRequests).toHaveLength(2)
  expect(state.editRequests[1]).toEqual(state.editRequests[0])
  expect(state.polishingRequests).toHaveLength(1)
  expect(state.approvalRequests).toHaveLength(0)
})

test('polishing saves prevent duplicates and warn before leaving without applying late responses', async ({ page }) => {
  const state = await mockAPI(page)
  let finishSaving!: () => void
  state.editWait = new Promise<void>((resolve) => { finishSaving = resolve })
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
  try {
    await page.getByRole('button', { name: 'Accept suggestion', exact: true }).evaluate((button) => {
      button.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      button.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    })
    await expect.poll(() => state.editRequests.length).toBe(1)
    await expect(page.getByRole('button', { name: 'Saving…', exact: true })).toBeDisabled()
    await expect(page.getByRole('button', { name: 'Discard suggestion', exact: true })).toBeDisabled()
    await expect(page.getByRole('button', { name: 'Back to draft', exact: true })).toBeDisabled()
    await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toBeVisible()
    page.once('dialog', async (dialog) => {
      expect(dialog.message()).toContain('Saving may still complete after you leave.')
      await dialog.dismiss()
    })
    await page.getByRole('link', { name: 'Contacts', exact: true }).click()
    page.once('dialog', async (dialog) => {
      expect(dialog.message()).toContain('Saving may still complete after you leave.')
      await dialog.dismiss()
    })
    await page.getByRole('button', { name: /Needs a recipient/ }).click()
    await expect(page.getByRole('button', { name: 'Saving…', exact: true })).toBeDisabled()
    const aborted = page.waitForEvent('requestfailed', (request) => request.url().endsWith('/edit'))
    page.once('dialog', (dialog) => dialog.accept())
    await page.getByRole('button', { name: /Needs a recipient/ }).click()
    await aborted
    await expect(page.getByRole('heading', { name: missingRecipient.subject, exact: true })).toBeVisible()
  } finally {
    state.editWait = null
    finishSaving()
  }
  await expect.poll(() => state.drafts.some((item) => item.draft_id === draft.draft_id && item.version === 2)).toBe(true)
  await expect(page.getByRole('heading', { name: missingRecipient.subject, exact: true })).toBeVisible()
  await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toHaveCount(0)
  expect(state.editRequests).toHaveLength(1)
  expect(state.approvalRequests).toHaveLength(0)
})

test('polishing keeps custom profile selections after failure and prevents duplicate requests', async ({ page }) => {
  const state = await mockAPI(page)
  state.writingProfiles = [writingProfile]
  state.polishingError = true
  let finishPolishing!: () => void
  state.polishingWait = new Promise<void>((resolve) => { finishPolishing = resolve })
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  await page.getByLabel('AI provider', { exact: true }).selectOption('openrouter')
  await expect(page.getByText('OpenRouter forwards this information to the provider serving your selected model.', { exact: true })).toBeVisible()
  await page.getByLabel('Writing style', { exact: true }).selectOption('custom')
  await expect(page.getByRole('button', { name: 'Suggest wording', exact: true })).toBeDisabled()
  await page.getByLabel('Custom writing profile', { exact: true }).selectOption(writingProfile.profile_id)
  await expect(page.getByText('Polishing sends this saved email and your selected writing profile to OpenRouter.', { exact: true })).toBeVisible()
  try {
    await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
    await expect.poll(() => state.polishingRequests.length).toBe(1)
    await expect(page.getByRole('form', { name: 'Polish wording' }).locator('input:enabled, select:enabled, button:enabled')).toHaveCount(0)
    await page.getByRole('form', { name: 'Polish wording' }).evaluate((form: HTMLFormElement) => form.requestSubmit())
    await expect(page.getByText('Polishing your draft. This may take a minute.', { exact: true })).toBeVisible()
    expect(state.polishingRequests).toHaveLength(1)
  } finally {
    state.polishingWait = null
    finishPolishing()
  }
  await expect(page.getByRole('alert')).toHaveText('Email polishing failed. Please try again.')
  await expect(page.getByLabel('AI provider', { exact: true })).toHaveValue('openrouter')
  await expect(page.getByLabel('Writing style', { exact: true })).toHaveValue('custom')
  await expect(page.getByLabel('Custom writing profile', { exact: true })).toHaveValue(writingProfile.profile_id)
  state.polishingError = false
  await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
  await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toBeVisible()
  expect(state.polishingRequests.map((request) => request.input)).toEqual(Array(2).fill({
    content_hash: draft.content_hash, provider: 'openrouter', profile_id: writingProfile.profile_id,
  }))
  expect(state.editRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
})

test('polishing rejects mismatched and malformed suggestions and allows retry', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  for (const override of [
    { draft_id: missingRecipient.draft_id },
    { version: 2 },
    { source_content_hash: 'b'.repeat(64) },
  ]) {
    state.polishingOverrides = override
    await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
    await expect(page.getByRole('alert')).toHaveText('The suggestion does not match this draft. Reload the draft and try again.')
    await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toHaveCount(0)
  }
  state.polishingOverrides = { body: { unexpected: 'object' } }
  await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveText('The server returned an invalid polishing suggestion.')
  state.polishingOverrides = {}
  await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
  await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toBeVisible()
  expect(state.polishingRequests).toHaveLength(5)
  expect(state.editRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
})

test('polishing handles settings loading, retries, and an unconfigured installation', async ({ page }) => {
  const state = await mockAPI(page)
  state.providerError = true
  state.accountError = true
  let finishAccount!: () => void
  state.accountWait = new Promise<void>((resolve) => { finishAccount = resolve })
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  try {
    await expect(page.getByText('Loading writing style…', { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Retry AI providers', exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Suggest wording', exact: true })).toBeDisabled()
  } finally {
    state.accountWait = null
    finishAccount()
  }
  await expect(page.getByRole('button', { name: 'Retry writing style', exact: true })).toBeVisible()
  const providers = state.providers
  state.providers = []
  state.providerError = false
  state.accountError = false
  await page.getByRole('button', { name: 'Retry AI providers', exact: true }).click()
  await page.getByRole('button', { name: 'Retry writing style', exact: true }).click()
  await expect(page.getByText('AI polishing is not configured on this installation. Your saved draft is unchanged.', { exact: true })).toBeVisible()
  await expect(page.getByLabel('Writing style', { exact: true })).toHaveValue('prof')
  await expect(page.getByRole('button', { name: 'Suggest wording', exact: true })).toBeDisabled()
  expect(state.polishingRequests).toHaveLength(0)
  state.providers = providers
  await page.getByRole('button', { name: 'Back to draft', exact: true }).click()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Suggest wording', exact: true })).toBeEnabled()
})

test('polishing cancellation aborts a pending request and leaves the draft unchanged', async ({ page }) => {
  const state = await mockAPI(page)
  let finishPolishing!: () => void
  state.polishingWait = new Promise<void>((resolve) => { finishPolishing = resolve })
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  try {
    await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
    await expect.poll(() => state.polishingRequests.length).toBe(1)
    page.once('dialog', (dialog) => dialog.dismiss())
    await page.getByRole('button', { name: 'Cancel polishing', exact: true }).click()
    await expect(page.getByRole('button', { name: 'Polishing…', exact: true })).toBeVisible()
    const aborted = page.waitForEvent('requestfailed', (request) => request.url().endsWith('/polish'))
    page.once('dialog', (dialog) => dialog.accept())
    await page.getByRole('button', { name: 'Cancel polishing', exact: true }).click()
    await aborted
    await expect(page.getByRole('heading', { name: draft.subject, exact: true })).toBeVisible()
  } finally {
    state.polishingWait = null
    finishPolishing()
  }
  await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: /Needs a recipient/ }).click()
  await expect(page.getByRole('heading', { name: missingRecipient.subject, exact: true })).toBeVisible()
  expect(state.editRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
})

test('polishing protects draft switching and ignores an old response after unmount', async ({ page }) => {
  const state = await mockAPI(page)
  let finishPolishing!: () => void
  state.polishingWait = new Promise<void>((resolve) => { finishPolishing = resolve })
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  try {
    await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
    await expect.poll(() => state.polishingRequests.length).toBe(1)
    page.once('dialog', (dialog) => dialog.dismiss())
    await page.getByRole('button', { name: /Needs a recipient/ }).click()
    await expect(page.getByRole('button', { name: 'Polishing…', exact: true })).toBeVisible()
    const aborted = page.waitForEvent('requestfailed', (request) => request.url().endsWith('/polish'))
    page.once('dialog', (dialog) => dialog.accept())
    await page.getByRole('button', { name: /Needs a recipient/ }).click()
    await aborted
    await expect(page.getByRole('heading', { name: missingRecipient.subject, exact: true })).toBeVisible()
    state.polishingWait = null
    await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
    await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
    await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toContainText(`Polished: ${missingRecipient.subject}`)
  } finally {
    state.polishingWait = null
    finishPolishing()
  }
  page.once('dialog', (dialog) => dialog.dismiss())
  await page.getByRole('link', { name: 'Contacts', exact: true }).click()
  await expect(page.getByRole('article', { name: 'Suggested wording', exact: true })).toContainText(`Polished: ${missingRecipient.subject}`)
  expect(state.polishingRequests).toHaveLength(2)
  expect(state.editRequests).toHaveLength(0)
  expect(state.approvalRequests).toHaveLength(0)
})

test('polishing compares sanitized formatted emails on desktop and mobile', async ({ page }) => {
  const state = await mockAPI(page)
  state.drafts = [{ ...draft, body_html: '<p>Hello <strong>Alex</strong>.</p>' }]
  state.polishingOverrides = { body_html: '<p>Hi <strong>Alex</strong>.</p><img src="invalid" onerror="window.badPolish=true"><script>window.badPolish=true</script><a href="javascript:alert(1)">Unsafe link</a>' }
  await page.setViewportSize({ width: 1440, height: 1000 })
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('button', { name: 'Polish wording', exact: true }).click()
  await page.getByRole('button', { name: 'Suggest wording', exact: true }).click()
  const original = page.getByRole('article', { name: 'Original', exact: true })
  const suggestion = page.getByRole('article', { name: 'Suggested wording', exact: true })
  await expect(original.locator('strong')).toHaveText('Alex')
  await expect(suggestion.locator('strong')).toHaveText('Alex')
  await expect(suggestion.locator('img, script, a[href]')).toHaveCount(0)
  expect(await page.evaluate(() => 'badPolish' in window)).toBe(false)
  expect((await suggestion.boundingBox())!.x).toBeGreaterThan((await original.boundingBox())!.x)
  await page.screenshot({ path: test.info().outputPath('polish-desktop.png'), fullPage: true })
  await page.setViewportSize({ width: 390, height: 844 })
  expect((await suggestion.boundingBox())!.y).toBeGreaterThan((await original.boundingBox())!.y)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: test.info().outputPath('polish-mobile.png'), fullPage: true })
})

test('polishing uses the same workflow restrictions as editing', async ({ page }) => {
  const state = await mockAPI(page)
  state.status = 'RUNNING'
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await expect(page.getByRole('button', { name: 'Edit draft', exact: true })).toBeDisabled()
  await expect(page.getByRole('button', { name: 'Polish wording', exact: true })).toBeDisabled()
  state.status = 'NOT_STARTED'
  await page.getByRole('button', { name: 'Refresh status', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Polish wording', exact: true })).toBeEnabled()
  expect(state.polishingRequests).toHaveLength(0)
})

test('rich preview removes active content and preserves readable formatting', async ({ page }) => {
  const state = await mockAPI(page)
  state.drafts = [{ ...draft, body_html: '<p>Hello <strong>Alex</strong><img src="invalid" onerror="window.badPreview=true"></p><script>window.badPreview=true</script><a href="javascript:alert(1)">bad link</a>' }]
  await page.goto('/')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await expect(page.locator('article strong')).toHaveText('Alex')
  await expect(page.locator('article img, article script, article a[href]')).toHaveCount(0)
  expect(await page.evaluate(() => 'badPreview' in window)).toBe(false)
})

test('dark mode follows the system and persists explicit choices through sign in', async ({ page }) => {
  const state = await mockAPI(page)
  state.authenticated = false
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('/')
  const appearance = page.getByRole('button', { name: /^Theme:/ })
  await expect(appearance).toHaveAccessibleName('Theme: system. Switch to light mode')
  await expect(page.locator('html')).toHaveClass('dark')
  await expect(page.locator('body')).toHaveCSS('background-color', 'rgb(17, 24, 22)')
  await appearance.click()
  await expect(page.locator('html')).not.toHaveClass('dark')
  await page.reload()
  await expect(appearance).toHaveAccessibleName('Theme: light. Switch to dark mode')
  await expect(page.locator('html')).not.toHaveClass('dark')
  await appearance.click()
  await appearance.click()
  await expect(page.locator('html')).toHaveClass('dark')
  await page.emulateMedia({ colorScheme: 'light' })
  await expect(page.locator('html')).not.toHaveClass('dark')
  await appearance.click()
  await appearance.click()
  await page.getByRole('link', { name: 'Sign in', exact: true }).click()
  await page.getByLabel('Username', { exact: true }).fill('Owner')
  await page.getByLabel('Password', { exact: true }).fill('letter1!')
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toBeVisible()
  await expect(appearance).toHaveAccessibleName('Theme: dark. Switch to system mode')
  await page.reload()
  await expect(page.locator('html')).toHaveClass('dark')
  await page.getByRole('button', { name: /An introduction/ }).click()
  await page.getByRole('button', { name: 'Edit draft', exact: true }).click()
  await expect(page.getByRole('textbox', { name: 'Email body' })).toBeVisible()
  await page.screenshot({ path: test.info().outputPath('dark-email-editor.png'), fullPage: true })
})

test('a missing recipient can be supplied while editing and invalid addresses cannot be saved', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/')
  await page.getByRole('button', { name: /Needs a recipient/ }).click()
  await page.getByRole('button', { name: 'Edit draft', exact: true }).click()
  const to = page.getByLabel('To', { exact: true })
  const save = page.getByRole('button', { name: 'Save new version' })
  await expect(to).toHaveValue('')
  await expect(save).toBeDisabled()
  await to.fill('not-an-email')
  await save.click()
  expect(await to.evaluate((input: HTMLInputElement) => input.checkValidity())).toBe(false)
  expect(state.editRequests).toHaveLength(0)
  await to.fill('recipient@example.com')
  await save.click()
  await expect(page.locator('article').getByText('recipient@example.com', { exact: true })).toBeVisible()
  await expect(page.getByRole('checkbox', { name: /I reviewed version 2/ })).not.toBeChecked()
  expect(state.approvalRequests).toHaveLength(0)
})

test('landing introduces the product and connects Google signup to the workspace', async ({ page }) => {
  const state = await mockAPI(page)
  state.signupAvailable = true
  state.authenticated = false
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'A better first hello.' })).toBeVisible()
  await expect(page.getByText('Example draft', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'See how it works' }).click()
  await expect(page.getByRole('heading', { name: 'Your voice. A little head start.' })).toBeInViewport()
  await page.getByRole('link', { name: 'Back to top ↑' }).click()
  await expect(page.getByRole('heading', { name: 'A better first hello.' })).toBeInViewport()
  await page.screenshot({ path: test.info().outputPath('landing-desktop.png'), fullPage: true })
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.getByRole('button', { name: /^Theme:/ }).click()
  await page.getByRole('button', { name: /^Theme:/ }).click()
  await expect(page.locator('html')).toHaveClass('dark')
  await page.screenshot({ path: test.info().outputPath('landing-mobile-dark.png'), fullPage: true, animations: 'disabled' })
  await page.getByRole('button', { name: 'Sign up with Google', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toBeVisible()
  expect(state.googleRequests).toEqual(['signup'])
  expect(state.approvalRequests).toHaveLength(0)
})

test('account menu supports keyboard navigation and links Google separately from Gmail', async ({ page }) => {
  const state = await mockAPI(page)
  await page.goto('/')
  await expect(page.getByRole('navigation', { name: 'Main navigation' }).getByText('Settings', { exact: true })).toHaveCount(0)
  const account = page.getByRole('button', { name: 'Account: Owner' })
  await account.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('menu')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('menu')).toBeHidden()
  await expect(account).toBeFocused()
  await account.click()
  await page.getByRole('menuitem', { name: 'Settings', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Settings', exact: true })).toBeVisible()
  await expect(page.getByRole('menu')).toBeHidden()
  await page.getByRole('button', { name: 'Link Google account' }).click()
  await expect(page.getByText('Google sign-in is linked to your account.')).toBeVisible()
  await expect(page.getByText('Google sign-in linked as')).toContainText('owner@example.com')
  await expect(page.getByRole('heading', { name: 'Gmail connection' })).toBeVisible()
  expect(state.googleRequests).toEqual(['link'])
  await expect(page.getByRole('heading', { name: 'Your workspace and data' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Source code', exact: true })).toHaveAttribute('href', 'https://github.com/kizilkayaom/sefir')
  await expect(page.getByRole('link', { name: 'Setup guide', exact: true })).toHaveAttribute('href', 'https://github.com/kizilkayaom/sefir#run-with-docker-compose')
  await page.getByRole('link', { name: 'About self-hosting' }).click()
  await expect(page.getByRole('heading', { name: 'Your workspace, on your own machine.' })).toBeInViewport()
  await page.getByRole('link', { name: 'Open your workspace' }).first().click()
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toBeVisible()
})

test('Google sign-in failures and unavailable configuration keep password sign-in usable', async ({ page }) => {
  const state = await mockAPI(page)
  state.authenticated = false
  state.googleError = true
  await page.goto('/#signin')
  await page.getByRole('button', { name: 'Sign in with Google', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveText('Google sign-in is temporarily unavailable. Please try again.')
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
  state.googleAvailable = false
  await page.reload()
  await expect(page.getByRole('button', { name: 'Sign in with Google', exact: true })).toBeDisabled()
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
  state.googleAvailable = true
  state.googleError = false
  state.passwordAvailable = false
  await page.goto('/?auth=cancelled#signin')
  await expect(page.getByRole('alert')).toHaveText('Google sign-in was cancelled. You can try again.')
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Sign in with Google', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toBeVisible()
  expect(state.googleRequests).toEqual(['signin', 'signin'])
})

test('sign in offers signup and Google works without connecting an existing account', async ({ page }) => {
  const state = await mockAPI(page)
  state.signupAvailable = true
  state.authenticated = false
  await page.goto('/#signin')
  await page.getByRole('link', { name: 'Sign up', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Create your account' })).toBeVisible()
  await expect(page.getByLabel('Confirm password', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'Sign in', exact: true }).click()
  await expect(page.getByLabel('Confirm password', { exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: 'Sign in with Google', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toBeVisible()
  expect(state.googleRequests).toEqual(['signin'])
  expect(state.setupRequests).toHaveLength(0)
})

test('self-hosting links are available while registration stays closed', async ({ page }) => {
  const state = await mockAPI(page)
  state.authenticated = false
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Existing accounts only' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Sign up with Google' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'View source on GitHub' })).toHaveAttribute('href', 'https://github.com/kizilkayaom/sefir')
  await expect(page.getByRole('link', { name: 'Read the setup guide' })).toHaveAttribute('href', 'https://github.com/kizilkayaom/sefir#run-with-docker-compose')
  await expect(page.getByRole('link', { name: 'Create your account' })).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Know where your data goes.' })).toBeVisible()
  await expect(page.getByText(/Generating a draft sends the résumé text and contact details you provide to your selected AI provider/)).toBeVisible()
  await page.getByRole('link', { name: 'Run Sefir yourself', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Your workspace, on your own machine.' })).toBeInViewport()
  await expect(page.getByText(/You can inspect and adapt the source under the Apache-2.0 license/)).toBeVisible()
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Your workspace, on your own machine.' })).toBeInViewport()
  await page.screenshot({ path: test.info().outputPath('landing-self-hosted-desktop.png'), fullPage: true })
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.screenshot({ path: test.info().outputPath('landing-self-hosted-mobile-dark.png'), fullPage: true, animations: 'disabled' })
  await page.goto('/#signup')
  await expect(page.getByRole('heading', { name: 'Registration is closed' })).toBeVisible()
  await expect(page.getByLabel('Username', { exact: true })).toHaveCount(0)
  await expect(page.getByLabel('Password', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Sign up with Google' })).toHaveCount(0)
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: test.info().outputPath('signup-closed.png'), fullPage: true })
  state.signupAvailable = undefined
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Registration is closed' })).toBeVisible()
  await page.getByRole('link', { name: 'Sign in', exact: true }).click()
  await expect(page.getByRole('link', { name: 'Sign up', exact: true })).toHaveCount(0)
  await page.getByRole('link', { name: 'Run your own Sefir', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Your workspace, on your own machine.' })).toBeInViewport()
  await page.getByRole('link', { name: 'Sign in to your account' }).click()
  await page.getByLabel('Username', { exact: true }).fill('Owner')
  await page.getByLabel('Password', { exact: true }).fill('letter1!')
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toBeVisible()
  expect(state.setupRequests).toHaveLength(0)
  expect(state.googleRequests).toHaveLength(0)
})

test('unregistered Google users see closed registration while returning users can sign in', async ({ page }) => {
  const state = await mockAPI(page)
  state.authenticated = false
  state.googleAccountExists = false
  await page.goto('/#signin')
  await page.getByRole('button', { name: 'Sign in with Google', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveText('Registration is closed on this instance. Please use an existing Sefir account to sign in.')
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toHaveCount(0)
  state.googleAccountExists = true
  await page.getByRole('button', { name: 'Sign in with Google', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Drafts', exact: true })).toBeVisible()
  expect(state.googleRequests).toEqual(['signin', 'signin'])
  expect(state.setupRequests).toHaveLength(0)
})
