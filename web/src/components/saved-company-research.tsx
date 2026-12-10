import { useEffect, useRef, useState } from 'react'

import { PageControls } from '@/components/page-controls'
import { Button } from '@/components/ui/button'
import { useResource } from '@/hooks/use-resource'
import { api, errorMessage } from '@/lib/api'
import { fieldLabels, validSourceURL } from '@/lib/company-research'
import type { Page, SavedCompanyResearchFinding } from '@/types/api'

type SavedCompanyResearchProps = {
  companyID: string
}

export function SavedCompanyResearch({ companyID }: SavedCompanyResearchProps) {
  const [offset, setOffset] = useState(0)
  const [deletingID, setDeletingID] = useState<string | null>(null)
  const [deleteError, setDeleteError] = useState('')
  const [notice, setNotice] = useState('')
  const activeRequest = useRef<AbortController | null>(null)
  const findings = useResource<Page<SavedCompanyResearchFinding>>(
    `/api/companies/${encodeURIComponent(companyID)}/research/findings?limit=25&offset=${offset}`,
  )
  const busy = findings.loading || deletingID !== null

  useEffect(() => {
    return () => activeRequest.current?.abort()
  }, [])

  function changePage(nextOffset: number) {
    if (busy || activeRequest.current) return
    setDeleteError('')
    setNotice('')
    setOffset(nextOffset)
  }

  function refreshFindings() {
    if (busy || activeRequest.current) return
    setDeleteError('')
    setNotice('')
    findings.reload()
  }

  async function remove(finding: SavedCompanyResearchFinding) {
    if (busy || activeRequest.current ||
      !window.confirm(`Remove saved research finding "${finding.value}"? This cannot be undone.`)) return
    const controller = new AbortController()
    activeRequest.current = controller
    setDeletingID(finding.finding_id)
    setDeleteError('')
    setNotice('')
    try {
      const response = await api<unknown>(`/api/companies/${encodeURIComponent(companyID)}/research/findings/${encodeURIComponent(finding.finding_id)}`, {
        method: 'DELETE',
        signal: controller.signal,
      })
      if (controller.signal.aborted || activeRequest.current !== controller) return
      if (!response || typeof response !== 'object' || !('status' in response) || response.status !== 'deleted') {
        throw new Error('The server returned an invalid deletion response. Please try again.')
      }
      setNotice('Research finding removed.')
      if (offset > 0 && findings.data?.items.length === 1) setOffset(offset - 25)
      else findings.reload()
    } catch (error) {
      if (!controller.signal.aborted && activeRequest.current === controller) setDeleteError(errorMessage(error))
    } finally {
      if (!controller.signal.aborted && activeRequest.current === controller) {
        activeRequest.current = null
        setDeletingID(null)
      }
    }
  }

  return (
    <section aria-label="Saved research" className="min-w-0 space-y-3">
      <h3 className="font-semibold">Saved research</h3>
      <PageControls
        offset={offset}
        hasMore={findings.data?.has_more ?? false}
        loading={busy}
        onPage={changePage}
        onRefresh={refreshFindings}
      />
      {findings.loading && <p role="status">Loading saved research…</p>}
      {deletingID && <p role="status">Removing research finding…</p>}
      {notice && <p role="status">{notice}</p>}
      {deleteError && <p role="alert" className="break-words text-destructive">{deleteError}</p>}
      {findings.error && (
        <div role="alert" className="space-y-3">
          <p className="break-words text-destructive">{findings.error}</p>
          <Button type="button" variant="outline" disabled={busy} onClick={refreshFindings}>Retry</Button>
        </div>
      )}
      {findings.data?.items.length === 0 && (
        <p role="status" className="text-muted-foreground">
          {offset === 0 ? 'No saved research yet.' : 'No saved research on this page.'}
        </p>
      )}
      <ul aria-label="Saved research findings" className="space-y-3">
        {findings.data?.items.map((finding) => (
          <li key={finding.finding_id} className="min-w-0 space-y-3 rounded-lg border p-4">
            <div>
              <h4 className="text-sm font-semibold">{fieldLabels[finding.field]}</h4>
              <p className="mt-1 whitespace-pre-wrap break-words">{finding.value}</p>
            </div>
            <div>
              <p className="text-sm font-medium">Supporting evidence</p>
              <blockquote className="mt-2 whitespace-pre-wrap break-words border-l-2 pl-3 text-sm leading-6 text-muted-foreground">{finding.evidence}</blockquote>
            </div>
            {validSourceURL(finding.source_url) ? (
              <a href={finding.source_url} target="_blank" rel="noopener noreferrer" className="inline-block break-all text-sm underline underline-offset-4">Source: {finding.source_url}</a>
            ) : (
              <p className="break-all text-sm text-muted-foreground">Source: {finding.source_url}</p>
            )}
            <dl className="grid gap-3 text-sm sm:grid-cols-2">
              <div className="min-w-0">
                <dt className="font-medium">Retrieved</dt>
                <dd className="mt-1 break-words text-muted-foreground"><time dateTime={finding.retrieved_at}>{new Date(finding.retrieved_at).toLocaleString()}</time></dd>
              </div>
              <div className="min-w-0">
                <dt className="font-medium">Saved</dt>
                <dd className="mt-1 break-words text-muted-foreground"><time dateTime={finding.created_at}>{new Date(finding.created_at).toLocaleString()}</time></dd>
              </div>
            </dl>
            <Button
              type="button"
              variant="destructive"
              disabled={busy}
              aria-label={`${deletingID === finding.finding_id ? 'Removing finding' : 'Remove finding'}: ${fieldLabels[finding.field]}: ${finding.value}`}
              onClick={() => remove(finding)}
            >
              {deletingID === finding.finding_id ? 'Removing…' : 'Remove finding'}
            </Button>
          </li>
        ))}
      </ul>
    </section>
  )
}
