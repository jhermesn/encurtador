import messages from './messages.json'

export interface Link {
  slug: string
  short_url: string
  target_url: string
  is_protected: boolean
  created_at: string
  expires_at?: string
}

export interface NewLink {
  slug?: string
  target_url: string
  password?: string
  expires_at?: string
}

const errorMessages: Record<string, string> = messages.errors

async function request(path: string, init?: RequestInit): Promise<Response> {
  let response: Response
  try {
    // An expired Access session answers with a redirect to the login page.
    response = await fetch(path, { ...init, redirect: 'error' })
  } catch {
    throw new Error(messages.errors.unauthenticated)
  }
  if (!response.ok) {
    const problem: { code?: string } = await response.json().catch(() => ({}))
    throw new Error(errorMessages[problem.code ?? ''] ?? messages.errors.unknown)
  }
  return response
}

export async function listLinks(): Promise<Link[]> {
  return (await request('/api/links')).json()
}

export async function createLink(link: NewLink): Promise<Link> {
  const response = await request('/api/links', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(link),
  })
  return response.json()
}

export async function deleteLink(slug: string): Promise<void> {
  await request(`/api/links/${slug}`, { method: 'DELETE' })
}
