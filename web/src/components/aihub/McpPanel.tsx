// "Connect AI agents to the studio": MCP snippets for Claude Code, Codex,
// Claude Desktop and Gemini CLI, the REST example and the list of MCP tools.
import { useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { BookOpenText, Bot, Eye, KeyRound, MessageSquareText, PencilLine, Plug, Radar, Timer } from 'lucide-react'
import { api } from '@/lib/api'
import { Badge, Card, CardBody, CardHeader, CodeBlock, CopyButton, ErrorState, Segmented, Skeleton } from '@/components/ui'
import { Callout, Code } from '@/components/settings/shared'

type Client = 'claude-code' | 'codex' | 'claude-desktop' | 'gemini' | 'rest'

const TOOL_GROUPS: { title: string; icon: ReactNode; tools: { name: string; text: string; writes?: boolean }[] }[] = [
  {
    title: 'Read the studio',
    icon: <Eye className="size-4" />,
    tools: [
      { name: 'studio_overview', text: 'Portfolio KPIs, element averages, top issues, creators that need attention and the best leads.' },
      { name: 'list_creators', text: 'Creators with their 1-10 scores per element, subscribers, status and opportunity.' },
      { name: 'get_creator', text: 'Full profile: official links, canonical socials, fix goals, scores and top issues with fixes.' },
      { name: 'list_videos', text: 'Videos of a creator with views, performance vs the channel median and element scores.' },
      { name: 'get_video_audit', text: 'One video with title, description, tags and every rubric check with its concrete fix.' },
      { name: 'get_link_report', text: 'Official links, canonical socials and wrong / broken / missing links per video.' },
      { name: 'get_keywords', text: 'Top keywords with counts in titles, tags and descriptions plus their performance.' },
      { name: 'get_methodology', text: 'Every scoring rule with thresholds, weights, rationale and research sources.' },
    ],
  },
  {
    title: 'Optimize',
    icon: <PencilLine className="size-4" />,
    tools: [
      { name: 'score_draft', text: 'Score a draft title / description / tags with the studio rubric - iterate until it improves.' },
      { name: 'save_suggestion', text: 'Save an optimization for the team to review; the studio re-scores it first.', writes: true },
      { name: 'generate_with_studio_ai', text: "Run the studio's own connected models (API or CLI) and compare them.", writes: true },
    ],
  },
  {
    title: 'Creators & leads',
    icon: <Radar className="size-4" />,
    tools: [
      { name: 'add_creator', text: 'Add a YouTube channel to the studio and start its audit.', writes: true },
      { name: 'audit_creator', text: 'Re-read a channel and its videos from YouTube and re-score everything.', writes: true },
      { name: 'find_leads', text: 'Leads ranked by opportunity: big audience, weak optimization.' },
      { name: 'list_niches', text: 'Greek Radar niche presets with their search keywords.' },
      { name: 'run_greek_radar', text: 'Search YouTube for Greek creators, quick-audit them and add them as leads.', writes: true },
    ],
  },
  {
    title: 'Jobs',
    icon: <Timer className="size-4" />,
    tools: [{ name: 'job_status', text: 'Progress and result of an audit, discovery or AI generation job.' }],
  },
]

const PROMPTS = [
  'Use kleos-studio: which of my creators has the weakest thumbnails, and why?',
  'Audit the latest video of @handle, write 5 better Greek titles, score each with score_draft and save the best as a suggestion.',
  'Find 10 Greek gaming leads with more than 50K subscribers and weak descriptions.',
  'Fix the social links in the descriptions of @handle and save the result for review.',
]

export function McpPanel() {
  const q = useQuery({ queryKey: ['integrations'], queryFn: api.integrations, staleTime: 60_000 })
  const [client, setClient] = useState<Client>('claude-code')

  if (q.isLoading) return <Skeleton className="h-[620px]" />
  if (q.error || !q.data) return <ErrorState error={q.error ?? 'No data'} onRetry={() => q.refetch()} />
  const d = q.data
  const needsToken = d.tokenNote.toLowerCase().includes('<token>') || d.tokenNote.toLowerCase().includes('create an api token')

  return (
    <div className="grid grid-cols-12 gap-4">
      <Card className="col-span-12 xl:col-span-7">
        <CardHeader
          title="Connect an AI agent"
          subtitle="Kleos Studio speaks MCP (Model Context Protocol). Plug it into your agent once and it can read audits, score drafts with the rubric and save suggestions for review."
          icon={<Plug className="size-4" />}
        />
        <CardBody className="space-y-4">
          <Segmented<Client>
            value={client}
            onChange={setClient}
            className="flex-wrap"
            options={[
              { value: 'claude-code', label: 'Claude Code' },
              { value: 'codex', label: 'Codex' },
              { value: 'claude-desktop', label: 'Claude Desktop' },
              { value: 'gemini', label: 'Gemini CLI' },
              { value: 'rest', label: 'REST API' },
            ]}
          />

          {client === 'claude-code' && (
            <div className="space-y-2.5 animate-fade-in">
              <p className="text-[13px] text-fg-2">Run once in a terminal (any folder). Claude Code starts the studio's MCP server on demand.</p>
              <CodeBlock code={d.mcp.claudeCode} />
              <p className="text-[12.5px] text-fg-3">
                Check it with <Code>claude mcp list</Code>, then ask Claude to “use kleos-studio”.
              </p>
            </div>
          )}
          {client === 'codex' && (
            <div className="space-y-2.5 animate-fade-in">
              <p className="text-[13px] text-fg-2">
                Add this to <Code>{d.mcp.codexPath}</Code> (create the file if it does not exist), then restart Codex.
              </p>
              <CodeBlock code={d.mcp.codex} />
            </div>
          )}
          {client === 'claude-desktop' && (
            <div className="space-y-2.5 animate-fade-in">
              <p className="text-[13px] text-fg-2">
                In Claude Desktop open Settings → Developer → Edit config and merge this into <Code>claude_desktop_config.json</Code>, then restart
                the app.
              </p>
              <CodeBlock code={d.mcp.claudeDesktop} />
              <p className="text-[12.5px] text-fg-3">
                Windows: <Code>%APPDATA%\Claude\claude_desktop_config.json</Code> · macOS:{' '}
                <Code>~/Library/Application Support/Claude/claude_desktop_config.json</Code>
              </p>
            </div>
          )}
          {client === 'gemini' && (
            <div className="space-y-2.5 animate-fade-in">
              <p className="text-[13px] text-fg-2">
                Merge this into <Code>{d.mcp.geminiPath}</Code>, then run <Code>/mcp</Code> inside Gemini CLI to see the tools.
              </p>
              <CodeBlock code={d.mcp.gemini} />
            </div>
          )}
          {client === 'rest' && (
            <div className="space-y-2.5 animate-fade-in">
              <p className="text-[13px] text-fg-2">
                Every screen of the studio uses the same JSON API at <Code>{d.baseUrl}/api</Code> - scripts and automations can call it directly.
              </p>
              <CodeBlock code={d.rest.example} />
            </div>
          )}

          <Callout
            tone={needsToken ? 'warning' : 'info'}
            icon={<KeyRound className="size-4 text-fg-3" />}
            title={needsToken ? 'A token is required' : 'No token needed yet'}
            action={
              <Link to="/settings?tab=team" className="text-[12.5px] font-medium whitespace-nowrap text-accent hover:underline">
                Team & API →
              </Link>
            }
          >
            {d.tokenNote}
          </Callout>

          <div className="rounded-xl border border-line bg-surface-2 px-4 py-3">
            <div className="flex items-center justify-between gap-3">
              <div className="text-[12.5px] font-medium text-fg-2">Raw stdio command (any MCP client)</div>
              <CopyButton text={d.mcp.command} size="xs" variant="ghost" />
            </div>
            <code className="mt-1.5 block font-mono text-[12px] break-all text-fg-3">{d.mcp.command}</code>
          </div>
        </CardBody>
      </Card>

      <div className="col-span-12 space-y-4 xl:col-span-5">
        <Card>
          <CardHeader title="What agents can do" subtitle="The studio stays the source of truth: agents propose, your team approves." icon={<Bot className="size-4" />} />
          <CardBody className="space-y-2.5 text-[13px] text-fg-2">
            {[
              ['Read audits', 'Scores, failing checks and concrete fixes of every creator and video.'],
              ['Score drafts', 'Iterate on titles, descriptions and tags against the same rubric your team uses.'],
              ['Save suggestions', 'Results land in the video optimizer as drafts - nothing is published without review.'],
              ['Run the studio', 'Add creators, re-audit, find Greek leads and run the studio’s own AI models.'],
            ].map(([t, s]) => (
              <div key={t} className="flex gap-3">
                <span className="mt-1.5 size-1.5 shrink-0 rounded-full bg-accent" />
                <div>
                  <span className="font-medium text-fg">{t}</span> - {s}
                </div>
              </div>
            ))}
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="Try asking" icon={<MessageSquareText className="size-4" />} />
          <CardBody className="space-y-2">
            {PROMPTS.map((p) => (
              <div key={p} className="group flex items-start gap-2 rounded-lg border border-line bg-surface-2 px-3 py-2">
                <span className="min-w-0 flex-1 text-[12.5px] text-fg-2">{p}</span>
                <span className="opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
                  <CopyButton text={p} size="xs" variant="ghost" label="Copy" />
                </span>
              </div>
            ))}
          </CardBody>
        </Card>
      </div>

      <Card className="col-span-12">
        <CardHeader
          title="MCP tools"
          subtitle={`${TOOL_GROUPS.reduce((n, g) => n + g.tools.length, 0)} tools exposed by the kleos-studio server`}
          icon={<BookOpenText className="size-4" />}
        />
        <CardBody className="grid gap-5 md:grid-cols-2 xl:grid-cols-4">
          {TOOL_GROUPS.map((g) => (
            <div key={g.title} className="min-w-0">
              <div className="mb-2 flex items-center gap-2 text-[12.5px] font-semibold text-fg-2">
                <span className="text-fg-3">{g.icon}</span>
                {g.title}
              </div>
              <ul className="space-y-2">
                {g.tools.map((t) => (
                  <li key={t.name} className="rounded-lg border border-line bg-surface-2 px-3 py-2">
                    <div className="flex items-center gap-2">
                      <code className="truncate font-mono text-[12px] font-semibold text-fg">{t.name}</code>
                      {t.writes && <Badge className="h-[18px] px-1 text-[10px]">writes</Badge>}
                    </div>
                    <div className="mt-0.5 text-[12px] leading-snug text-fg-3">{t.text}</div>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </CardBody>
      </Card>
    </div>
  )
}
