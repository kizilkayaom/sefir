import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'

import { Button } from '@/components/ui/button'
import { useUnsavedChanges } from '@/hooks/use-unsaved-changes'
import { api, errorMessage } from '@/lib/api'
import type { Company, CompanyInput } from '@/types/api'

export function CompanyForm({ company, onSaved, onCancel }: {
  company: Company | null
  onSaved: (company: Company) => void
  onCancel: () => void
}) {
  const [initial] = useState<CompanyInput>(() => ({
    name: company?.name ?? '',
    website_url: company?.website_url ?? '',
    contact_email: company?.contact_email ?? '',
    sector: company?.sector ?? '',
    summary: company?.summary ?? '',
  }))
  const [form, setForm] = useState(initial)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const nameInput = useRef<HTMLInputElement>(null)
  const request = useRef<AbortController | null>(null)
  const dirty = Object.entries(initial).some(([field, value]) => form[field as keyof CompanyInput] !== value)
  const valid = form.name.trim().length > 0
  const discardMessage = 'Discard your unsaved company changes?'
  useUnsavedChanges(dirty || busy, busy ? 'A company is being saved. Leave this page? The save may still complete.' : discardMessage)

  useEffect(() => {
    nameInput.current?.focus()
    return () => request.current?.abort()
  }, [])

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (request.current || busy || !dirty || !valid) return
    const controller = new AbortController()
    request.current = controller
    setBusy(true)
    setError('')
    try {
      const saved = await api<Company>(company ? `/api/companies/${encodeURIComponent(company.company_id)}` : '/api/companies', {
        method: company ? 'PUT' : 'POST',
        body: JSON.stringify(form),
        signal: controller.signal,
      })
      if (!controller.signal.aborted) onSaved(saved)
    } catch (error) {
      if (!controller.signal.aborted) setError(errorMessage(error))
    } finally {
      if (request.current === controller) request.current = null
      if (!controller.signal.aborted) setBusy(false)
    }
  }

  return (
    <form onSubmit={save} aria-label={company ? 'Edit company' : 'Add company'} className="space-y-4 rounded-xl border bg-card p-6">
      <div>
        <h2 className="text-xl font-semibold">{company ? 'Edit company' : 'Add company'}</h2>
        <p className="mt-1 text-sm text-muted-foreground">{company ? 'Leave optional fields blank to clear their saved values.' : 'Only the company name is required.'}</p>
      </div>
      <fieldset disabled={busy} className="space-y-4">
        <label className="block text-sm font-medium">Name
          <input ref={nameInput} className="field mt-1" type="text" autoComplete="organization" required value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} />
        </label>
        <label className="block text-sm font-medium">Website URL
          <input className="field mt-1" type="url" placeholder="https://example.com" value={form.website_url} onChange={(event) => setForm({ ...form, website_url: event.target.value })} />
        </label>
        <label className="block text-sm font-medium">Contact email
          <input className="field mt-1" type="email" value={form.contact_email} onChange={(event) => setForm({ ...form, contact_email: event.target.value })} />
        </label>
        <label className="block text-sm font-medium">Sector
          <input className="field mt-1" type="text" value={form.sector} onChange={(event) => setForm({ ...form, sector: event.target.value })} />
        </label>
        <label className="block text-sm font-medium">Summary
          <textarea className="field mt-1 min-h-32" value={form.summary} onChange={(event) => setForm({ ...form, summary: event.target.value })} />
        </label>
      </fieldset>
      {error && <p role="alert" className="break-words text-sm text-destructive">{error}</p>}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={busy || !dirty || !valid}>{busy ? 'Saving…' : 'Save company'}</Button>
        <Button type="button" variant="outline" disabled={busy} onClick={() => {
          if (dirty && !window.confirm(discardMessage)) return
          onCancel()
        }}>Cancel</Button>
      </div>
    </form>
  )
}
