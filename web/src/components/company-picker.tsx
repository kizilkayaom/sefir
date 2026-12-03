import { useId, useState } from 'react'
import { ChevronDown } from 'lucide-react'

import { PageControls } from '@/components/page-controls'
import { Button } from '@/components/ui/button'
import { useResource } from '@/hooks/use-resource'
import type { Company, Page } from '@/types/api'

type CompanyPickerProps = {
  value: string
  onChange: (companyID: string) => void
  disabled: boolean
}

export function CompanyPicker({ value, onChange, disabled }: CompanyPickerProps) {
  const selectID = useId()
  const [offset, setOffset] = useState(0)
  const companies = useResource<Page<Company>>(`/api/companies?limit=25&offset=${offset}`)
  const choices = [...(companies.data?.items ?? [])]
  const listed = choices.some((company) => company.company_id === value)
  const selected = useResource<Company>(value && !listed ? `/api/companies/${encodeURIComponent(value)}` : null)
  if (selected.data && !listed) choices.unshift(selected.data)
  const unresolved = value && !choices.some((company) => company.company_id === value)

  return (
    <div role="group" aria-label="Company selection" className="min-w-0 space-y-3">
      <label htmlFor={selectID} className="block text-sm font-medium">Company (optional)</label>
      <div className="relative min-w-0">
        <select
          id={selectID}
          className="field min-w-0 appearance-none pr-10"
          disabled={disabled}
          value={value}
          onChange={(event) => onChange(event.target.value)}
        >
          <option value="">No linked company</option>
          {unresolved && (
            <option value={value}>
              {selected.loading ? 'Loading selected company…' : 'Selected company (details unavailable)'}
            </option>
          )}
          {choices.map((company) => (
            <option key={company.company_id} value={company.company_id}>{company.name}</option>
          ))}
        </select>
        <ChevronDown aria-hidden="true" className="pointer-events-none absolute right-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
      </div>
      {companies.loading && <p role="status">Loading companies…</p>}
      {selected.loading && <p role="status">Loading selected company…</p>}
      {companies.error && (
        <div role="alert" className="space-y-2">
          <p className="text-destructive">Could not load companies: {companies.error}</p>
          <Button type="button" variant="outline" disabled={disabled} onClick={companies.reload}>
            Retry companies
          </Button>
        </div>
      )}
      {selected.error && (
        <div role="alert" className="space-y-2">
          <p className="text-destructive">Could not load the selected company: {selected.error}</p>
          <Button type="button" variant="outline" disabled={disabled} onClick={selected.reload}>
            Retry selected company
          </Button>
        </div>
      )}
      {companies.data?.items.length === 0 && (
        <p role="status" className="text-sm text-muted-foreground">
          {offset === 0 ? 'No companies yet.' : 'No companies on this page.'}
        </p>
      )}
      <PageControls
        offset={offset}
        hasMore={companies.data?.has_more ?? false}
        loading={companies.loading || disabled}
        onPage={setOffset}
        onRefresh={() => { companies.reload(); selected.reload() }}
      />
    </div>
  )
}
