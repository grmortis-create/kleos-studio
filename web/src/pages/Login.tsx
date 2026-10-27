import { useState } from 'react'
import { useNavigate } from 'react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Lock } from 'lucide-react'
import { api } from '@/lib/api'
import { Button, Field, Input } from '@/components/ui'
import { LogoMark } from '@/components/layout/Logo'

export default function Login() {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const nav = useNavigate()
  const qc = useQueryClient()
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  if (me.data?.mode === 'setup') {
    return (
      <div className="flex min-h-full items-center justify-center px-4">
        <div className="card w-full max-w-md space-y-4 p-7 text-center">
          <LogoMark size={44} />
          <h1 className="text-xl font-semibold text-fg">This studio needs accounts first</h1>
          <p className="text-[13.5px] text-fg-2">
            It is shared over the internet, so sign-in is required. On the studio computer, open Kleos Studio and create the first
            admin account in Settings → Team &amp; API (or run <code className="font-mono">scripts\share.ps1</code>, which does it for you).
          </p>
        </div>
      </div>
    )
  }
  return (
    <div className="flex min-h-full items-center justify-center px-4">
      <form
        className="card w-full max-w-sm space-y-5 p-7"
        onSubmit={async (e) => {
          e.preventDefault()
          setBusy(true)
          setError('')
          try {
            await api.login(email, password)
            await qc.invalidateQueries({ queryKey: ['me'] })
            nav('/')
          } catch (err) {
            setError((err as Error).message)
          } finally {
            setBusy(false)
          }
        }}
      >
        <div className="flex flex-col items-center gap-3 text-center">
          <LogoMark size={44} />
          <div>
            <h1 className="text-xl font-semibold text-fg">
              Kleos <span className="brand-text">Studio</span>
            </h1>
            <p className="mt-1 text-[13px] text-fg-3">Sign in to your team workspace</p>
          </div>
        </div>
        <Field label="E-mail">
          <Input type="email" autoFocus required value={email} onChange={(e) => setEmail(e.target.value)} />
        </Field>
        <Field label="Password" error={error}>
          <Input type="password" required value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        <Button type="submit" variant="brand" size="lg" className="w-full" loading={busy} icon={<Lock className="size-4" />}>
          Sign in
        </Button>
      </form>
    </div>
  )
}
