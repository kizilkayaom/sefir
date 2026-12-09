import { useState } from 'react'

import { CompanyContacts } from '@/components/company-contacts'
import { CompanyForm } from '@/components/company-form'
import { CompanyResearch } from '@/components/company-research'
import { PageControls } from '@/components/page-controls'
import { SavedCompanyResearch } from '@/components/saved-company-research'
import { Button } from '@/components/ui/button'
import { useResource } from '@/hooks/use-resource'
import { api, errorMessage } from '@/lib/api'
import type { Company, Page } from '@/types/api'

export function CompaniesPage() {
  const [offset, setOffset] = useState(0)
  const companies = useResource<Page<Company>>(`/api/companies?limit=25&offset=${offset}`)
  const [editor, setEditor] = useState<{ company: Company | null } | null>(null)
  const [notice, setNotice] = useState('')
  const [deletingID, setDeletingID] = useState<string | null>(null)
  const [deleteError, setDeleteError] = useState('')
  const [expandedCompanyID, setExpandedCompanyID] = useState<string | null>(null)
  const [savedResearchCompanyID, setSavedResearchCompanyID] = useState<string | null>(null)
  const [researchTarget, setResearchTarget] = useState<Company | null>(null)
  const busy = editor !== null || deletingID !== null || researchTarget !== null

  function refreshCompanies() {
    if (busy) return
    setExpandedCompanyID(null)
    setSavedResearchCompanyID(null)
    companies.reload()
  }

  function startEditing(company: Company | null) {
    if (busy) return
    setExpandedCompanyID(null)
    setSavedResearchCompanyID(null)
    setNotice('')
    setDeleteError('')
    setEditor({ company })
  }

  function startResearch(company: Company) {
    if (busy || !company.website_url?.trim()) return
    setExpandedCompanyID(null)
    setSavedResearchCompanyID(null)
    setNotice('')
    setDeleteError('')
    setResearchTarget(company)
  }

  async function remove(company: Company) {
    if (busy || !window.confirm(`Delete company "${company.name}"? This cannot be undone.`)) return
    setExpandedCompanyID(null)
    setSavedResearchCompanyID(null)
    setNotice('')
    setDeleteError('')
    setDeletingID(company.company_id)
    try {
      await api(`/api/companies/${encodeURIComponent(company.company_id)}`, { method: 'DELETE' })
      setNotice(`${company.name} deleted.`)
      if (offset > 0 && companies.data?.items.length === 1) setOffset(offset - 25)
      else companies.reload()
    } catch (error) {
      setDeleteError(errorMessage(error))
    } finally {
      setDeletingID(null)
    }
  }

  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-3xl font-semibold">Companies</h1>
          <p className="mt-2 text-muted-foreground">Company details and background for your outreach.</p>
        </div>
        <Button disabled={busy} onClick={() => startEditing(null)}>Add company</Button>
      </div>
      {notice && <p role="status" className="mt-4 break-words">{notice}</p>}
      {deleteError && <p role="alert" className="mt-4 text-destructive">{deleteError}</p>}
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
      <PageControls
        offset={offset}
        hasMore={companies.data?.has_more ?? false}
        loading={companies.loading || busy}
        onPage={(nextOffset) => {
          if (busy) return
          setExpandedCompanyID(null)
          setSavedResearchCompanyID(null)
          setOffset(nextOffset)
        }}
        onRefresh={refreshCompanies}
      />
      {companies.loading && <p role="status">Loading companies…</p>}
      {companies.error && (
        <div role="alert" className="space-y-3">
          <p className="text-destructive">{companies.error}</p>
          <Button variant="outline" disabled={busy} onClick={refreshCompanies}>Retry</Button>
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
            <div className="flex flex-wrap gap-2">
              <Button
                type="button"
                variant="outline"
                disabled={busy}
                aria-expanded={expandedCompanyID === company.company_id}
                onClick={() => {
                  if (busy) return
                  setSavedResearchCompanyID(null)
                  setExpandedCompanyID((current) =>
                    current === company.company_id ? null : company.company_id,
                  )
                }}
              >
                {expandedCompanyID === company.company_id ? 'Hide contacts' : 'Show contacts'}
              </Button>
              <Button
                type="button"
                variant="outline"
                disabled={busy}
                aria-expanded={savedResearchCompanyID === company.company_id}
                onClick={() => {
                  if (busy) return
                  setExpandedCompanyID(null)
                  setSavedResearchCompanyID((current) =>
                    current === company.company_id ? null : company.company_id,
                  )
                }}
              >
                {savedResearchCompanyID === company.company_id ? 'Hide saved research' : 'Show saved research'}
              </Button>
              <Button variant="outline" disabled={busy} onClick={() => startEditing(company)}>Edit {company.name}</Button>
              <Button
                type="button"
                variant="outline"
                disabled={busy || !company.website_url?.trim()}
                aria-expanded={researchTarget?.company_id === company.company_id}
                onClick={() => startResearch(company)}
              >
                Research website
              </Button>
              <Button variant="destructive" disabled={busy} onClick={() => remove(company)}>
                {deletingID === company.company_id ? 'Deleting…' : `Delete ${company.name}`}
              </Button>
            </div>
            {!company.website_url?.trim() && <p className="text-sm text-muted-foreground">Add a website to research this company.</p>}
            {researchTarget?.company_id === company.company_id && (
              <CompanyResearch key={company.company_id} company={researchTarget} onClose={() => setResearchTarget(null)} />
            )}
            {expandedCompanyID === company.company_id && (
              <CompanyContacts key={company.company_id} companyID={company.company_id} />
            )}
            {savedResearchCompanyID === company.company_id && (
              <SavedCompanyResearch key={company.company_id} companyID={company.company_id} />
            )}
          </li>
        ))}
      </ul>
    </>
  )
}
