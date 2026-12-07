import { useEffect, useId, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { ChevronDown } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { useResource } from '@/hooks/use-resource'
import { api, errorMessage } from '@/lib/api'
import type { AISettings, Company, CompanyResearchFinding, CompanyResearchResult } from '@/types/api'

const fieldLabels: Record<CompanyResearchFinding['field'], string> = {
  sector: 'Sector',
  product: 'Product',
  summary: 'Summary',
  contact_email: 'Contact email',
}

function validSourceURL(value: unknown): value is string {
  if (typeof value !== 'string' || value.length > 2048 || !/^https?:\/\//i.test(value) || /\s/u.test(value) ||
    Array.from(value).some((character) => character.charCodeAt(0) < 32 || character.charCodeAt(0) === 127)) return false
  try {
    const url = new URL(value)
    return !!url.hostname && !url.username && !url.password
  } catch {
    return false
  }
}

function validResearchText(value: unknown, limit: number): value is string {
  return typeof value === 'string' && !!value.trim() && !value.includes('\0') && Array.from(value).length <= limit
}

function validResearchResult(value: unknown): value is CompanyResearchResult {
  if (!value || typeof value !== 'object') return false
  const result = value as Partial<CompanyResearchResult>
  if (!validSourceURL(result.website_url) || typeof result.retrieved_at !== 'string' ||
    !Number.isFinite(Date.parse(result.retrieved_at)) || !Array.isArray(result.findings) || result.findings.length > 20) return false
  return result.findings.every((finding: unknown) => {
    if (!finding || typeof finding !== 'object') return false
    const item = finding as Partial<CompanyResearchFinding>
    return typeof item.field === 'string' && Object.hasOwn(fieldLabels, item.field) &&
      validResearchText(item.value, item.field === 'sector' ? 200 : 1000) &&
      validResearchText(item.evidence, 500) && item.source_url === result.website_url
  })
}

export function CompanyResearch({ company, onClose }: {
  company: Company
  onClose: () => void
}) {
  const id = useId()
  const ai = useResource<AISettings>('/api/settings/ai')
  const [provider, setProvider] = useState('')
  const [result, setResult] = useState<CompanyResearchResult | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const activeRequest = useRef<AbortController | null>(null)
  const heading = useRef<HTMLHeadingElement>(null)
  const providerID = provider || ai.data?.default_provider || ''
  const selectedProvider = ai.data?.providers.find((item) => item.id === providerID)
  const canResearch = !busy && !ai.loading && !ai.error && !!selectedProvider && !!company.website_url?.trim()

  useEffect(() => {
    heading.current?.focus()
    return () => activeRequest.current?.abort()
  }, [])

  async function research(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!canResearch || !selectedProvider || activeRequest.current) return
    const controller = new AbortController()
    activeRequest.current = controller
    setBusy(true)
    setError('')
    setResult(null)
    try {
      const response = await api<unknown>(`/api/companies/${encodeURIComponent(company.company_id)}/research`, {
        method: 'POST',
        signal: controller.signal,
        body: JSON.stringify({ provider: selectedProvider.id }),
      })
      if (controller.signal.aborted || activeRequest.current !== controller) return
      if (!validResearchResult(response)) throw new Error('The server returned invalid company research. Please try again.')
      setResult(response)
    } catch (error) {
      if (!controller.signal.aborted && activeRequest.current === controller) setError(errorMessage(error))
    } finally {
      if (!controller.signal.aborted && activeRequest.current === controller) {
        activeRequest.current = null
        setBusy(false)
      }
    }
  }

  function close() {
    activeRequest.current?.abort()
    activeRequest.current = null
    onClose()
  }

  return (
    <section aria-labelledby={`${id}-heading`} className="min-w-0 space-y-5 rounded-lg border bg-background p-4 sm:p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h3 ref={heading} id={`${id}-heading`} tabIndex={-1} className="break-words text-lg font-semibold">Research {company.name}</h3>
          <p className="mt-1 break-all text-sm text-muted-foreground">{company.website_url}</p>
          <p className="mt-2 text-sm leading-6 text-muted-foreground">Review suggested company details and the website excerpts that support them. Your saved company details stay unchanged.</p>
        </div>
        <Button type="button" variant="outline" onClick={close}>{busy ? 'Cancel research' : 'Close research'}</Button>
      </div>
      <form aria-label="Research company website" onSubmit={research} className="space-y-4">
        <fieldset disabled={busy} className="min-w-0 space-y-4">
          {ai.loading && <p role="status">Loading AI providers…</p>}
          {ai.error && (
            <div className="space-y-2">
              <p role="alert" className="text-destructive">{ai.error}</p>
              <Button type="button" variant="outline" onClick={ai.reload}>Retry AI providers</Button>
            </div>
          )}
          {ai.data && ai.data.providers.length === 0 && (
            <p role="status" className="text-sm text-muted-foreground">AI research is not configured on this installation.</p>
          )}
          {ai.data && ai.data.providers.length > 0 && (
            <div>
              <label htmlFor={`${id}-provider`} className="block text-sm font-medium">AI provider</label>
              <div className="relative mt-2 max-w-md">
                <select
                  id={`${id}-provider`}
                  className="field appearance-none pr-10"
                  required
                  value={selectedProvider?.id ?? ''}
                  aria-describedby={`${id}-data-notice`}
                  onChange={(event) => { setProvider(event.target.value); setError('') }}
                >
                  <option value="" disabled>Select an AI provider</option>
                  {ai.data.providers.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
                </select>
                <ChevronDown aria-hidden="true" className="pointer-events-none absolute right-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
              </div>
              {selectedProvider && <p className="mt-2 break-words text-sm text-muted-foreground">Model: {selectedProvider.model}</p>}
              <p id={`${id}-data-notice`} className="mt-2 text-sm leading-6 text-muted-foreground">
                {selectedProvider
                  ? `Research sends the company name, website URL, and extracted website text to ${selectedProvider.name}.`
                  : 'Choose which provider receives the company name, website URL, and extracted website text.'}
              </p>
              {selectedProvider?.id === 'openrouter' && (
                <p className="mt-2 text-sm leading-6 text-muted-foreground">OpenRouter forwards this information to the provider serving your selected model.</p>
              )}
            </div>
          )}
          {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
          {busy && <p role="status" className="text-sm">Researching the company website. This may take a minute.</p>}
          <Button type="submit" disabled={!canResearch}>{busy ? 'Researching…' : result ? 'Research again' : 'Research website'}</Button>
        </fieldset>
      </form>
      {result && (
        <div className="min-w-0 space-y-4">
          <div>
            <h4 className="font-semibold">Research findings</h4>
            <p className="mt-1 text-sm text-muted-foreground">Retrieved <time dateTime={result.retrieved_at}>{new Date(result.retrieved_at).toLocaleString()}</time></p>
            <a href={result.website_url} target="_blank" rel="noopener noreferrer" className="mt-1 inline-block break-all text-sm underline underline-offset-4">{result.website_url}</a>
          </div>
          {result.findings.length === 0 ? (
            <p role="status">No supported company information found.</p>
          ) : (
            <ul aria-label="Research findings" className="space-y-3">
              {result.findings.map((finding, index) => (
                <li key={index} className="min-w-0 space-y-3 rounded-lg border p-4">
                  <div>
                    <h5 className="text-sm font-semibold">{fieldLabels[finding.field]}</h5>
                    <p className="mt-1 whitespace-pre-wrap break-words">{finding.value}</p>
                  </div>
                  <div>
                    <p className="text-sm font-medium">Supporting evidence</p>
                    <blockquote className="mt-2 whitespace-pre-wrap break-words border-l-2 pl-3 text-sm leading-6 text-muted-foreground">{finding.evidence}</blockquote>
                  </div>
                  <a href={finding.source_url} target="_blank" rel="noopener noreferrer" className="inline-block break-all text-sm underline underline-offset-4">Source: {finding.source_url}</a>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </section>
  )
}
