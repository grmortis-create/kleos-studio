// General: agency identity (reports + outreach signature) and AI language / tone.
import { toast } from 'sonner'
import { Building2, Globe, Languages, Mail, PenLine, User } from 'lucide-react'
import type { Settings } from '@/lib/types'
import { Field, Input, Segmented, Skeleton } from '@/components/ui'
import { FormCard, SaveBar, SettingsSection, useIsAdmin, useSettingsForm } from './shared'

const KEYS = ['agencyName', 'agencyEmail', 'agencyWebsite', 'agencySender', 'aiLanguage', 'aiTone'] as const

const TONES = [
  'Friendly and energetic',
  'Professional and clear',
  'Playful, Gen-Z',
  'Educational, calm',
  'Bold and curious',
]

const emailOk = (v: string) => !v || /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v)
const urlOk = (v: string) => !v || /^https?:\/\/[^\s.]+\.[^\s]+$/i.test(v)

export function GeneralTab() {
  const f = useSettingsForm(KEYS)
  const admin = useIsAdmin()
  if (!f.draft) return <Skeleton className="h-[520px]" />
  const d = f.draft
  const invalid = !emailOk(d.agencyEmail) || !urlOk(d.agencyWebsite)

  return (
    <div className="space-y-8">
      <SettingsSection
        title="Agency"
        description={
          <>
            <p>Shown on audit reports and used to sign outreach e-mails written by the AI.</p>
          </>
        }
        aside={
          <div className="rounded-xl border border-line bg-surface p-4">
            <div className="text-[11.5px] font-semibold tracking-[0.06em] text-fg-3 uppercase">Signature preview</div>
            <div className="mt-2 text-[13px] leading-relaxed text-fg-2">
              Με εκτίμηση,
              <br />
              <span className="font-medium text-fg">{d.agencySender || 'Your name'}</span>
              <br />
              {d.agencyName || 'Agency name'}
              {d.agencyWebsite && (
                <>
                  {' · '}
                  <span className="text-accent">{d.agencyWebsite.replace(/^https?:\/\//, '')}</span>
                </>
              )}
              {d.agencyEmail && (
                <>
                  <br />
                  <span className="text-fg-3">{d.agencyEmail}</span>
                </>
              )}
            </div>
          </div>
        }
      >
        <FormCard>
          <div className="grid gap-4 md:grid-cols-2">
            <Field label="Agency name">
              <Input icon={<Building2 />} value={d.agencyName} onChange={(e) => f.set({ agencyName: e.target.value })} placeholder="Kleos Studio" disabled={!admin} />
            </Field>
            <Field label="Sender" hint="The person who signs outreach.">
              <Input icon={<User />} value={d.agencySender} onChange={(e) => f.set({ agencySender: e.target.value })} placeholder="Μαρία Παπαδοπούλου" disabled={!admin} />
            </Field>
            <Field label="E-mail" error={!emailOk(d.agencyEmail) ? 'This does not look like an e-mail address.' : undefined}>
              <Input
                icon={<Mail />}
                type="email"
                value={d.agencyEmail}
                onChange={(e) => f.set({ agencyEmail: e.target.value.trim() })}
                placeholder="hello@agency.gr"
                disabled={!admin}
              />
            </Field>
            <Field label="Website" error={!urlOk(d.agencyWebsite) ? 'Start with https:// (e.g. https://agency.gr).' : undefined}>
              <Input
                icon={<Globe />}
                value={d.agencyWebsite}
                onChange={(e) => f.set({ agencyWebsite: e.target.value.trim() })}
                placeholder="https://agency.gr"
                disabled={!admin}
              />
            </Field>
          </div>
        </FormCard>
      </SettingsSection>

      <SettingsSection
        title="AI writing"
        description={
          <>
            <p>Default language and voice for every AI suggestion. Each generation can still override them.</p>
            <p>
              <b className="text-fg-2">Auto</b> writes in the language of the creator's channel - Greek for Greek channels, with Greeklish
              variants in tags.
            </p>
          </>
        }
      >
        <FormCard>
          <Field label="AI language">
            <Segmented<Settings['aiLanguage']>
              value={d.aiLanguage}
              onChange={(v) => f.set({ aiLanguage: v })}
              options={[
                { value: 'auto', label: 'Auto', icon: <Languages className="size-3.5" /> },
                { value: 'el', label: 'Ελληνικά' },
                { value: 'en', label: 'English' },
              ]}
            />
          </Field>
          <Field label="AI tone" hint="A short description of the voice, e.g. “friendly, energetic, no clickbait”. Empty = match the creator's style.">
            <Input icon={<PenLine />} value={d.aiTone} onChange={(e) => f.set({ aiTone: e.target.value })} placeholder="Match the creator's style" disabled={!admin} />
          </Field>
          <div className="-mt-2 flex flex-wrap gap-1.5">
            {TONES.map((t) => (
              <button
                key={t}
                type="button"
                disabled={!admin}
                onClick={() => f.set({ aiTone: t })}
                className="rounded-full border border-line bg-surface-2 px-2.5 py-1 text-[12px] text-fg-2 transition-colors hover:border-line-strong hover:text-fg disabled:opacity-50"
              >
                {t}
              </button>
            ))}
          </div>
        </FormCard>
      </SettingsSection>

      <SaveBar dirty={f.dirty} saving={f.saving} onReset={f.reset} onSave={() => (invalid ? toast.error('Fix the highlighted fields first') : f.save())} />
    </div>
  )
}
