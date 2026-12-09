import type { CompanyResearchFinding } from '@/types/api'

export const fieldLabels: Record<CompanyResearchFinding['field'], string> = {
  sector: 'Sector',
  product: 'Product',
  summary: 'Summary',
  contact_email: 'Contact email',
}

export function validSourceURL(value: unknown): value is string {
  if (typeof value !== 'string' || value.length > 2048 || !/^https?:\/\//i.test(value) || /\s/u.test(value) ||
    Array.from(value).some((character) => character.charCodeAt(0) < 32 || character.charCodeAt(0) === 127)) return false
  try {
    const url = new URL(value)
    return !!url.hostname && !url.username && !url.password
  } catch {
    return false
  }
}
