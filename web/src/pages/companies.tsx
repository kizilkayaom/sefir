import { useState } from 'react'

import { CompanyForm } from '@/components/company-form'
import { PageControls } from '@/components/page-controls'
import { Button } from '@/components/ui/button'
import { useResource } from '@/hooks/use-resource'
import type { Company, Page } from '@/types/api'

export function CompaniesPage() {
  const [offset, setOffset] = useState(0)
  const companies = useResource<Page<Company>>(`/api/companies?limit=25&offset=${offset}`)
  const [editor, setEditor] = useState<{ company: Company | null } | null>(null)
  const [notice, setNotice] = useState('')

  function startEditing(company: Company | null) {
    if (editor) return
    setNotice('')
    setEditor({ company })
  }

  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-3xl font-semibold">Companies</h1>
          <p className="mt-2 text-muted-foreground">Company details and background for your outreach.</p>
        </div>
        <Button disabled={editor !== null} onClick={() => startEditing(null)}>Add company</Button>
      </div>
      {notice && <p role="status" className="mt-4 break-words">{notice}</p>}
      {editor && (
        <div className="mt-6 max-w-2xl">
          <CompanyForm
            key={editor.company?.company_id ?? 'new'}
            company={editor.company}
            onCancel={() => setEditor(null)}
            onSaved={(saved) => {
              setEditor(null)
              setNotice(`${saved.name} ${editor.company ? 'updated' : 'added'}.`)
              if (!editor.company && offset !== 0) setOffset(0)
              else companies.reload()
            }}
          />
        </div>
      )}
      <PageControls offset={offset} hasMore={companies.data?.has_more ?? false} loading={companies.loading || editor !== null} onPage={setOffset} onRefresh={companies.reload} />
      {companies.loading && <p role="status">Loading companies…</p>}
      {companies.error && (
        <div role="alert" className="space-y-3">
          <p className="text-destructive">{companies.error}</p>
          <Button variant="outline" disabled={editor !== null} onClick={companies.reload}>Retry</Button>
        </div>
      )}
      {companies.data?.items.length === 0 && (
        <p>{offset === 0 ? 'No companies yet.' : 'No companies on this page.'}</p>
      )}
      <ul className="space-y-3">
        {companies.data?.items.map((company) => (
          <li key={company.company_id} className="min-w-0 space-y-3 rounded-xl border bg-card p-5">
            <h2 className="break-words text-lg font-semibold">{company.name}</h2>
            <dl className="grid gap-3 text-sm sm:grid-cols-2">
              {company.sector && (
                <div className="min-w-0">
                  <dt className="font-medium">Sector</dt>
                  <dd className="mt-1 break-words text-muted-foreground">{company.sector}</dd>
                </div>
              )}
              {company.website_url && (
                <div className="min-w-0">
                  <dt className="font-medium">Website</dt>
                  <dd className="mt-1 break-all text-muted-foreground">{company.website_url}</dd>
                </div>
              )}
              {company.contact_email && (
                <div className="min-w-0">
                  <dt className="font-medium">Contact email</dt>
                  <dd className="mt-1 break-all text-muted-foreground">{company.contact_email}</dd>
                </div>
              )}
            </dl>
            {company.summary && <p className="whitespace-pre-wrap break-words text-sm">{company.summary}</p>}
            <Button variant="outline" disabled={editor !== null} onClick={() => startEditing(company)}>Edit {company.name}</Button>
          </li>
        ))}
      </ul>
    </>
  )
}
