import { useEffect, useState } from 'react'
import { createLink, deleteLink, type Link, listLinks, type NewLink } from './api'
import LinkForm from './LinkForm'
import LinkList from './LinkList'

export default function App() {
  const [links, setLinks] = useState<Link[]>()
  const [error, setError] = useState('')

  useEffect(() => {
    listLinks()
      .then(setLinks)
      .catch((reason: Error) => setError(reason.message))
  }, [])

  async function handleCreate(input: NewLink) {
    const created = await createLink(input)
    setLinks((current = []) => [created, ...current])
  }

  async function handleDelete(slug: string) {
    setError('')
    try {
      await deleteLink(slug)
      setLinks((current) => current?.filter((link) => link.slug !== slug))
    } catch (reason) {
      setError((reason as Error).message)
    }
  }

  return (
    <main className="mx-auto grid w-full grid-cols-1 max-w-2xl gap-10 px-4 py-10 sm:py-16">
      <h1 className="text-3xl font-bold tracking-tight">Encurtador</h1>
      <LinkForm onCreate={handleCreate} />
      <section aria-labelledby="links-title" className="grid grid-cols-1 gap-4">
        <h2 id="links-title" className="text-lg font-semibold">
          Seus links
        </h2>
        {error && (
          <p role="alert" className="text-red-300">
            {error}
          </p>
        )}
        {links && <LinkList links={links} onDelete={handleDelete} />}
      </section>
    </main>
  )
}
