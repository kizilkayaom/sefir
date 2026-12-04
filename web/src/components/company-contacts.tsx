import { useState } from 'react'

import { PageControls } from '@/components/page-controls'
import { Button } from '@/components/ui/button'
import { useResource } from '@/hooks/use-resource'
import type { Contact, Page } from '@/types/api'

type CompanyContactsProps = {
  companyID: string
}

export function CompanyContacts({ companyID }: CompanyContactsProps) {
  const [offset, setOffset] = useState(0)
  const contacts = useResource<Page<Contact>>(
    `/api/companies/${encodeURIComponent(companyID)}/contacts?limit=25&offset=${offset}`,
  )

  return (
    <section aria-label="Linked contacts" className="min-w-0 space-y-3">
      <h3 className="font-semibold">Linked contacts</h3>
      <PageControls
        offset={offset}
        hasMore={contacts.data?.has_more ?? false}
        loading={contacts.loading}
        onPage={setOffset}
        onRefresh={contacts.reload}
      />
      {contacts.loading && <p role="status">Loading contacts…</p>}
      {contacts.error && (
        <div role="alert" className="space-y-3">
          <p className="break-words text-destructive">{contacts.error}</p>
          <Button type="button" variant="outline" onClick={contacts.reload}>Retry</Button>
        </div>
      )}
      {contacts.data?.items.length === 0 && (
        <p role="status" className="text-muted-foreground">
          {offset === 0 ? 'No linked contacts yet.' : 'No contacts on this page.'}
        </p>
      )}
      <ul className="space-y-3">
        {contacts.data?.items.map((contact) => (
          <li key={contact.id} className="min-w-0 space-y-3 rounded-lg border p-4">
            <h4 className="break-words font-medium">{contact.name || contact.email || 'Unnamed contact'}</h4>
            <dl className="grid gap-3 text-sm sm:grid-cols-2">
              {contact.email && (
                <div className="min-w-0">
                  <dt className="font-medium">Email</dt>
                  <dd className="mt-1 break-all text-muted-foreground">{contact.email}</dd>
                </div>
              )}
              {contact.role && (
                <div className="min-w-0">
                  <dt className="font-medium">Role</dt>
                  <dd className="mt-1 break-words text-muted-foreground">{contact.role}</dd>
                </div>
              )}
              <div>
                <dt className="font-medium">Status</dt>
                <dd className="mt-1 text-muted-foreground">{contact.status === 'confirmed' ? 'Confirmed' : 'Proposed'}</dd>
              </div>
            </dl>
          </li>
        ))}
      </ul>
    </section>
  )
}
