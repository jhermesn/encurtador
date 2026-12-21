import { Check, Copy, Lock, Trash2 } from 'lucide-react'
import { useState } from 'react'
import type { Link } from './api'

const COPIED_FEEDBACK_MS = 2000
const ICON_BUTTON =
  'grid size-11 shrink-0 place-items-center rounded-lg text-zinc-300 hover:bg-zinc-800 focus-visible:outline-2 focus-visible:outline-zinc-400'

const dateFormat = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'medium' })

interface Props {
  links: Link[]
  onDelete: (slug: string) => void
}

export default function LinkList({ links, onDelete }: Props) {
  if (links.length === 0) {
    return <p className="text-zinc-400">Nenhum link ainda. Crie o primeiro acima.</p>
  }
  return (
    <ul className="divide-y divide-zinc-800">
      {links.map((link) => (
        <LinkRow key={link.slug} link={link} onDelete={onDelete} />
      ))}
    </ul>
  )
}

function LinkRow({ link, onDelete }: { link: Link; onDelete: Props['onDelete'] }) {
  const [isCopied, setIsCopied] = useState(false)
  const [isConfirming, setIsConfirming] = useState(false)

  async function handleCopy() {
    await navigator.clipboard.writeText(link.short_url)
    setIsCopied(true)
    setTimeout(() => setIsCopied(false), COPIED_FEEDBACK_MS)
  }

  return (
    <li className="flex items-center gap-1 py-3">
      <div className="mr-auto min-w-0">
        <p className="flex items-center gap-2 font-medium">
          <a href={link.short_url} className="truncate hover:underline">
            {link.short_url.replace(/^https?:\/\//, '')}
          </a>
          {link.is_protected && (
            <Lock aria-label="Protegido por senha" className="size-4 shrink-0" />
          )}
        </p>
        <p className="truncate text-sm text-zinc-400">{link.target_url}</p>
        {link.expires_at && (
          <p className="text-sm text-zinc-400">
            Vale até {dateFormat.format(new Date(link.expires_at))}
          </p>
        )}
      </div>
      {isConfirming ? (
        <>
          <button
            type="button"
            onClick={() => onDelete(link.slug)}
            className="min-h-11 rounded-lg bg-red-300 px-3 text-sm font-semibold text-zinc-950"
          >
            Apagar
          </button>
          <button
            type="button"
            onClick={() => setIsConfirming(false)}
            className="min-h-11 rounded-lg px-3 text-sm text-zinc-300 hover:bg-zinc-800"
          >
            Manter
          </button>
        </>
      ) : (
        <>
          <button
            type="button"
            onClick={handleCopy}
            aria-label={isCopied ? 'Copiado' : `Copiar ${link.slug}`}
            className={ICON_BUTTON}
          >
            {isCopied ? <Check className="size-5" /> : <Copy className="size-5" />}
          </button>
          <button
            type="button"
            onClick={() => setIsConfirming(true)}
            aria-label={`Apagar ${link.slug}`}
            className={ICON_BUTTON}
          >
            <Trash2 className="size-5" />
          </button>
        </>
      )}
    </li>
  )
}
