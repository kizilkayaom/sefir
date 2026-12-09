import { useState } from 'react'

import { PageControls } from '@/components/page-controls'
import { Button } from '@/components/ui/button'
import { useResource } from '@/hooks/use-resource'
import { fieldLabels, validSourceURL } from '@/lib/company-research'
import type { Page, SavedCompanyResearchFinding } from '@/types/api'

type SavedCompanyResearchProps = {
  companyID: string
}

export function SavedCompanyResearch({ companyID }: SavedCompanyResearchProps) {
  const [offset, setOffset] = useState(0)
  const findings = useResource<Page<SavedCompanyResearchFinding>>(
    `/api/companies/${encodeURIComponent(companyID)}/research/findings?limit=25&offset=${offset}`,
  )

  return (
    <section aria-label="Saved research" className="min-w-0 space-y-3">
      <h3 className="font-semibold">Saved research</h3>
      <PageControls
        offset={offset}
        hasMore={findings.data?.has_more ?? false}
        loading={findings.loading}
        onPage={setOffset}
        onRefresh={findings.reload}
      />
      {findings.loading && <p role="status">Loading saved research…</p>}
      {findings.error && (
        <div role="alert" className="space-y-3">
          <p className="break-words text-destructive">{findings.error}</p>
          <Button type="button" variant="outline" onClick={findings.reload}>Retry</Button>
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
          </li>
        ))}
      </ul>
    </section>
  )
}
