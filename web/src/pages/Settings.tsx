import { useSearchParams } from 'react-router'
import { AtSign, Building2, HardDrive, Lock, MonitorPlay, Scale, Server, Upload, Users } from 'lucide-react'
import { Badge, PageHeader, Tabs } from '@/components/ui'
import { GeneralTab } from '@/components/settings/GeneralTab'
import { YouTubeTab } from '@/components/settings/YouTubeTab'
import { ScoringTab } from '@/components/settings/ScoringTab'
import { PublishingTab } from '@/components/settings/PublishingTab'
import { ServicesTab } from '@/components/settings/ServicesTab'
import { TeamTab } from '@/components/settings/TeamTab'
import { SystemTab } from '@/components/settings/SystemTab'
import { SocialSettingsCard } from '@/components/social/SocialSettingsCard'
import { useIsAdmin, useSettings } from '@/components/settings/shared'

type Tab = 'general' | 'youtube' | 'scoring' | 'publishing' | 'social' | 'services' | 'team' | 'system'
const TABS: Tab[] = ['general', 'youtube', 'scoring', 'publishing', 'social', 'services', 'team', 'system']

export default function Settings() {
  const [params, setParams] = useSearchParams()
  const raw = params.get('tab') as Tab | null
  const tab: Tab = raw && TABS.includes(raw) ? raw : 'general'
  const admin = useIsAdmin()
  const s = useSettings()

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Studio"
        title="Settings"
        subtitle="Agency details, YouTube data, scoring, publishing, Instagram & TikTok, local services, team access and backups."
        actions={
          !admin ? (
            <Badge tone="warning" icon={<Lock />}>
              Read-only - only admins can change settings
            </Badge>
          ) : undefined
        }
      />
      <Tabs
        value={tab}
        onChange={(v) => setParams({ tab: v }, { replace: true })}
        items={[
          { value: 'general', label: 'General', icon: <Building2 /> },
          { value: 'youtube', label: 'YouTube data', icon: <MonitorPlay /> },
          { value: 'scoring', label: 'Scoring', icon: <Scale /> },
          { value: 'publishing', label: 'Publishing', icon: <Upload /> },
          { value: 'social', label: 'Instagram & TikTok', icon: <AtSign /> },
          { value: 'services', label: 'Local services', icon: <Server /> },
          { value: 'team', label: 'Team & API', icon: <Users /> },
          { value: 'system', label: 'Data & system', icon: <HardDrive /> },
        ]}
      />
      {s.error && tab !== 'team' && tab !== 'system' ? (
        <div className="rounded-xl border border-line bg-surface p-6 text-[13px] text-critical-text">
          Could not load the settings: {s.error instanceof Error ? s.error.message : String(s.error)}{' '}
          <button className="ml-2 font-medium text-accent hover:underline" onClick={() => s.refetch()}>
            Try again
          </button>
        </div>
      ) : (
        <div key={tab} className="animate-fade-in">
          {tab === 'general' && <GeneralTab />}
          {tab === 'youtube' && <YouTubeTab />}
          {tab === 'scoring' && <ScoringTab />}
          {tab === 'publishing' && <PublishingTab />}
          {tab === 'social' && <SocialSettingsCard />}
          {tab === 'services' && <ServicesTab />}
          {tab === 'team' && <TeamTab />}
          {tab === 'system' && <SystemTab />}
        </div>
      )}
    </div>
  )
}
