import { type FormEvent, useState } from 'react'
import type { NewLink } from './api'
import messages from './messages.json'

const HOUR_IN_MS = 3_600_000

interface Props {
  onCreate: (link: NewLink) => Promise<void>
}

function readForm(form: HTMLFormElement): NewLink {
  const data = new FormData(form)
  const text = (name: string) => String(data.get(name) ?? '').trim() || undefined
  const hours = Number(data.get('expiry'))
  return {
    target_url: text('target') ?? '',
    slug: text('slug')?.toLowerCase(),
    password: String(data.get('password') ?? '') || undefined,
    expires_at: hours ? new Date(Date.now() + hours * HOUR_IN_MS).toISOString() : undefined,
  }
}

export default function LinkForm({ onCreate }: Props) {
  const [error, setError] = useState('')
  const [isSaving, setIsSaving] = useState(false)

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = event.currentTarget
    setError('')
    setIsSaving(true)
    try {
      await onCreate(readForm(form))
      form.reset()
    } catch (reason) {
      setError((reason as Error).message)
    } finally {
      setIsSaving(false)
    }
  }

  return (
    <form
      onSubmit={handleSubmit}
      className="grid gap-5 rounded-2xl border border-zinc-800 bg-zinc-900 p-6 sm:grid-cols-2 sm:p-8"
    >
      <label className="grid gap-1.5 text-sm sm:col-span-2">
        Endereço de destino
        <input
          name="target"
          type="url"
          required
          placeholder="https://exemplo.com/pagina"
          className="field"
        />
      </label>
      <label className="grid gap-1.5 text-sm sm:col-span-2">
        Final do link (opcional)
        <input
          name="slug"
          pattern="[A-Za-z0-9\-]{2,50}"
          title={messages.errors.invalid_slug}
          placeholder="meu-evento"
          autoCapitalize="none"
          className="field"
        />
      </label>
      <label className="grid gap-1.5 text-sm">
        Validade
        <select name="expiry" className="field">
          {messages.expiries.map(({ label, hours }) => (
            <option key={label} value={hours}>
              {label}
            </option>
          ))}
        </select>
      </label>
      <label className="grid gap-1.5 text-sm">
        Senha (opcional)
        <input
          name="password"
          type="password"
          maxLength={72}
          autoComplete="new-password"
          className="field"
        />
      </label>
      {error && (
        <p role="alert" className="text-sm text-red-300 sm:col-span-2">
          {error}
        </p>
      )}
      <button
        type="submit"
        disabled={isSaving}
        className="rounded-lg bg-zinc-50 px-4 py-2.5 font-semibold text-zinc-950 hover:bg-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-400 disabled:opacity-60 sm:col-span-2"
      >
        Criar link
      </button>
    </form>
  )
}
