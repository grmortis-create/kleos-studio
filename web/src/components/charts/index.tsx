// Chart kit on Recharts. Rules (data-viz method): thin marks, 2px lines,
// 4px rounded bar ends, hairline grid, one axis, legend for >= 2 series,
// tooltips where values lead and labels follow, text never in series colors.
import { useId, type ReactNode } from 'react'
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Line,
  LineChart,
  PolarAngleAxis,
  PolarGrid,
  PolarRadiusAxis,
  Radar,
  RadarChart,
  ResponsiveContainer,
  Scatter,
  ScatterChart,
  Tooltip as RTooltip,
  XAxis,
  YAxis,
  ZAxis,
  ReferenceLine,
} from 'recharts'
import { bandColor, cn, compact, score as fmtScore } from '@/lib/format'

export interface Series {
  key: string
  label: string
  color: string
  dashed?: boolean
}

/* ------------------------------------------------------------------ */
/* Tooltip + legend                                                    */
/* ------------------------------------------------------------------ */

export function TooltipCard({ title, rows }: { title?: ReactNode; rows: { label: ReactNode; value: ReactNode; color?: string; line?: boolean }[] }) {
  return (
    <div className="min-w-36 rounded-lg border border-line-strong bg-surface-2/95 px-3 py-2 shadow-xl backdrop-blur">
      {title && <div className="mb-1.5 text-[11.5px] font-medium text-fg-3">{title}</div>}
      <div className="space-y-1">
        {rows.map((r, i) => (
          <div key={i} className="flex items-center justify-between gap-4">
            <span className="flex items-center gap-1.5 text-[12px] text-fg-2">
              {r.color && (r.line === false ? (
                <span className="size-2 rounded-sm" style={{ background: r.color }} />
              ) : (
                <span className="h-[2px] w-3 rounded-full" style={{ background: r.color }} />
              ))}
              {r.label}
            </span>
            <span className="text-[13px] font-semibold tabular text-fg">{r.value}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

export function Legend({ series, kind = 'line', className }: { series: Series[]; kind?: 'line' | 'rect'; className?: string }) {
  if (series.length < 2) return null
  return (
    <div className={cn('flex flex-wrap items-center gap-x-4 gap-y-1', className)}>
      {series.map((s) => (
        <span key={s.key} className="inline-flex items-center gap-1.5 text-[12px] text-fg-2">
          {kind === 'line' ? (
            <span className="h-[2px] w-3.5 rounded-full" style={{ background: s.color }} />
          ) : (
            <span className="size-2.5 rounded-[3px]" style={{ background: s.color }} />
          )}
          {s.label}
        </span>
      ))}
    </div>
  )
}

const axisProps = {
  tickLine: false,
  axisLine: false,
  tick: { fill: 'var(--fg-3)', fontSize: 11 },
} as const

/* ------------------------------------------------------------------ */
/* Trend (lines with crosshair)                                       */
/* ------------------------------------------------------------------ */

export function TrendChart<T extends Record<string, any>>({
  data,
  xKey,
  series,
  height = 220,
  yDomain = [0, 10],
  formatX,
  formatY = (v: number) => fmtScore(v),
  formatTick = (v: number) => String(Math.round(v * 10) / 10),
  area,
  showLegend = true,
}: {
  data: T[]
  xKey: keyof T & string
  series: Series[]
  height?: number
  yDomain?: [number | 'auto', number | 'auto']
  formatX?: (v: any) => string
  formatY?: (v: number) => string
  formatTick?: (v: number) => string
  area?: boolean
  showLegend?: boolean
}) {
  const gid = useId().replace(/:/g, '')
  const Chart = area ? AreaChart : LineChart
  return (
    <div className="w-full">
      {showLegend && <Legend series={series} className="mb-2" />}
      <div style={{ height }}>
        <ResponsiveContainer width="100%" height="100%">
          <Chart data={data} margin={{ top: 8, right: 12, bottom: 0, left: 0 }}>
            {area && (
              <defs>
                {series.map((s) => (
                  <linearGradient key={s.key} id={`${gid}-${s.key}`} x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor={s.color} stopOpacity={0.18} />
                    <stop offset="100%" stopColor={s.color} stopOpacity={0} />
                  </linearGradient>
                ))}
              </defs>
            )}
            <CartesianGrid vertical={false} strokeDasharray="0" />
            <XAxis dataKey={xKey as any} {...axisProps} tickFormatter={formatX} minTickGap={24} />
            <YAxis {...axisProps} domain={yDomain} tickFormatter={formatTick} width={36} allowDecimals={false} />
            <RTooltip
              cursor={{ stroke: 'var(--line-strong)', strokeWidth: 1 }}
              content={({ active, payload, label }) =>
                active && payload?.length ? (
                  <TooltipCard
                    title={formatX ? formatX(label) : String(label)}
                    rows={series
                      .map((s) => {
                        const p = payload.find((x) => x.dataKey === s.key)
                        return p && p.value !== undefined && p.value !== null
                          ? { label: s.label, value: formatY(Number(p.value)), color: s.color }
                          : null
                      })
                      .filter(Boolean) as any}
                  />
                ) : null
              }
            />
            {series.map((s) =>
              area ? (
                <Area
                  key={s.key}
                  type="monotone"
                  dataKey={s.key}
                  stroke={s.color}
                  strokeWidth={2}
                  fill={`url(#${gid}-${s.key})`}
                  dot={false}
                  activeDot={{ r: 4.5, strokeWidth: 2, stroke: 'var(--surface)' }}
                  connectNulls
                  isAnimationActive={false}
                />
              ) : (
                <Line
                  key={s.key}
                  type="monotone"
                  dataKey={s.key}
                  stroke={s.color}
                  strokeWidth={2}
                  strokeDasharray={s.dashed ? '4 4' : undefined}
                  dot={data.length <= 2 ? { r: 4, strokeWidth: 2, stroke: 'var(--surface)', fill: s.color } : false}
                  activeDot={{ r: 4.5, strokeWidth: 2, stroke: 'var(--surface)' }}
                  connectNulls
                  isAnimationActive={false}
                />
              ),
            )}
          </Chart>
        </ResponsiveContainer>
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Radar of elements                                                   */
/* ------------------------------------------------------------------ */

export function ElementRadar({
  data,
  series,
  height = 260,
}: {
  data: { element: string; [k: string]: number | string }[]
  series: Series[]
  height?: number
}) {
  return (
    <div className="w-full">
      <Legend series={series} kind="rect" className="mb-1 justify-center" />
      <div style={{ height }}>
        <ResponsiveContainer width="100%" height="100%">
          <RadarChart data={data} outerRadius="72%" margin={{ top: 8, right: 24, bottom: 8, left: 24 }}>
            <PolarGrid gridType="polygon" />
            <PolarAngleAxis dataKey="element" tick={{ fill: 'var(--fg-2)', fontSize: 12 }} />
            <PolarRadiusAxis domain={[0, 10]} tickCount={6} tick={false} axisLine={false} />
            <RTooltip
              content={({ active, payload, label }) =>
                active && payload?.length ? (
                  <TooltipCard
                    title={label}
                    rows={series.map((s) => {
                      const p = payload.find((x) => x.dataKey === s.key)
                      return { label: s.label, value: fmtScore(Number(p?.value ?? 0)), color: s.color, line: false }
                    })}
                  />
                ) : null
              }
            />
            {series.map((s, i) => (
              <Radar
                key={s.key}
                dataKey={s.key}
                stroke={s.color}
                strokeWidth={2}
                strokeDasharray={s.dashed ? '4 4' : undefined}
                fill={s.color}
                fillOpacity={i === 0 ? 0.16 : 0.04}
                dot={{ r: 3, fill: s.color, strokeWidth: 0 }}
                isAnimationActive={false}
              />
            ))}
          </RadarChart>
        </ResponsiveContainer>
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Score distribution (10 buckets)                                     */
/* ------------------------------------------------------------------ */

export function DistributionChart({ buckets, height = 180, unit = 'videos' }: { buckets: number[]; height?: number; unit?: string }) {
  const data = Array.from({ length: 10 }, (_, i) => ({ bucket: `${i + 1}`, count: buckets?.[i] ?? 0, mid: i + 1.5 }))
  return (
    <div style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} margin={{ top: 16, right: 4, bottom: 0, left: 0 }} barCategoryGap={4}>
          <CartesianGrid vertical={false} />
          <XAxis dataKey="bucket" {...axisProps} />
          <YAxis {...axisProps} allowDecimals={false} width={32} />
          <RTooltip
            cursor={{ fill: 'var(--surface-2)' }}
            content={({ active, payload }) =>
              active && payload?.length ? (
                <TooltipCard
                  title={`Score ${payload[0].payload.bucket}.0 – ${payload[0].payload.bucket}.9`}
                  rows={[{ label: unit, value: compact(Number(payload[0].value)), color: bandColor(payload[0].payload.mid), line: false }]}
                />
              ) : null
            }
          />
          <Bar dataKey="count" radius={[4, 4, 0, 0]} maxBarSize={24} isAnimationActive={false} label={{ position: 'top', fill: 'var(--fg-3)', fontSize: 10, formatter: (v: any) => (Number(v) > 0 ? v : '') }}>
            {data.map((d) => (
              <Cell key={d.bucket} fill={bandColor(d.mid)} />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Horizontal bars (categorical)                                       */
/* ------------------------------------------------------------------ */

export function HBarChart({
  data,
  height,
  max,
  format = (v: number) => compact(v),
  barColor,
}: {
  data: { label: string; value: number; color?: string; hint?: string }[]
  height?: number
  max?: number
  format?: (v: number) => string
  barColor?: string
}) {
  const h = height ?? Math.max(120, data.length * 30 + 10)
  return (
    <div style={{ height: h }}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} layout="vertical" margin={{ top: 0, right: 40, bottom: 0, left: 0 }} barCategoryGap={6}>
          <XAxis type="number" hide domain={[0, max ?? 'auto']} />
          <YAxis type="category" dataKey="label" {...axisProps} width={120} tick={{ fill: 'var(--fg-2)', fontSize: 12 }} />
          <RTooltip
            cursor={{ fill: 'var(--surface-2)' }}
            content={({ active, payload }) =>
              active && payload?.length ? (
                <TooltipCard
                  title={payload[0].payload.label}
                  rows={[{ label: payload[0].payload.hint ?? 'Value', value: format(Number(payload[0].value)), color: payload[0].payload.color ?? barColor, line: false }]}
                />
              ) : null
            }
          />
          <Bar dataKey="value" radius={[0, 4, 4, 0]} maxBarSize={18} isAnimationActive={false} label={{ position: 'right', fill: 'var(--fg-2)', fontSize: 11, formatter: (v: any) => format(Number(v)) }}>
            {data.map((d, i) => (
              <Cell key={i} fill={d.color ?? barColor ?? 'var(--s1)'} />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Stacked columns by day (usage)                                      */
/* ------------------------------------------------------------------ */

export function StackedColumns<T extends Record<string, any>>({
  data,
  xKey,
  series,
  height = 200,
  formatX,
  formatY = (v: number) => compact(v),
}: {
  data: T[]
  xKey: keyof T & string
  series: Series[]
  height?: number
  formatX?: (v: any) => string
  formatY?: (v: number) => string
}) {
  return (
    <div className="w-full">
      <Legend series={series} kind="rect" className="mb-2" />
      <div style={{ height }}>
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={data} margin={{ top: 4, right: 4, bottom: 0, left: 0 }} barCategoryGap="22%">
            <CartesianGrid vertical={false} />
            <XAxis dataKey={xKey as any} {...axisProps} tickFormatter={formatX} minTickGap={16} />
            <YAxis {...axisProps} tickFormatter={formatY} width={40} allowDecimals={false} />
            <RTooltip
              cursor={{ fill: 'var(--surface-2)' }}
              content={({ active, payload, label }) =>
                active && payload?.length ? (
                  <TooltipCard
                    title={formatX ? formatX(label) : String(label)}
                    rows={series
                      .map((s) => {
                        const p = payload.find((x) => x.dataKey === s.key)
                        return p && Number(p.value) > 0 ? { label: s.label, value: formatY(Number(p.value)), color: s.color, line: false } : null
                      })
                      .filter(Boolean) as any}
                  />
                ) : null
              }
            />
            {series.map((s, i) => (
              <Bar
                key={s.key}
                dataKey={s.key}
                stackId="a"
                fill={s.color}
                stroke="var(--surface)"
                strokeWidth={1}
                maxBarSize={24}
                radius={i === series.length - 1 ? [4, 4, 0, 0] : [0, 0, 0, 0]}
                isAnimationActive={false}
              />
            ))}
          </BarChart>
        </ResponsiveContainer>
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Scatter: performance vs score                                       */
/* ------------------------------------------------------------------ */

export interface ScatterPoint {
  x: number
  y: number
  z?: number
  label: string
  id: string | number
  color?: string
  sub?: string
}

export function ScatterPlot({
  points,
  xLabel,
  yLabel,
  height = 260,
  formatX = (v: number) => fmtScore(v),
  formatY = (v: number) => compact(v),
  xDomain = [1, 10],
  logY,
  logX,
  onPointClick,
  refY,
}: {
  points: ScatterPoint[]
  xLabel: string
  yLabel: string
  height?: number
  formatX?: (v: number) => string
  formatY?: (v: number) => string
  xDomain?: [number | 'auto', number | 'auto']
  logY?: boolean
  logX?: boolean
  onPointClick?: (p: ScatterPoint) => void
  refY?: number
}) {
  const data = points.filter((p) => p.x > 0 && (!logY || p.y > 0))
  const logTicks = (vals: number[]) => {
    const lo = Math.floor(Math.log10(Math.max(1, Math.min(...vals))))
    const hi = Math.ceil(Math.log10(Math.max(10, ...vals)))
    return Array.from({ length: hi - lo + 1 }, (_, i) => 10 ** (lo + i))
  }
  return (
    <div style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <ScatterChart margin={{ top: 10, right: 16, bottom: 18, left: 18 }}>
          <CartesianGrid />
          <XAxis
            type="number"
            dataKey="x"
            domain={logX ? ['auto', 'auto'] : xDomain}
            scale={logX ? 'log' : 'auto'}
            ticks={logX && data.length ? logTicks(data.map((d) => d.x)) : undefined}
            {...axisProps}
            tickFormatter={formatX}
            label={{ value: xLabel, position: 'insideBottom', offset: -10, fill: 'var(--fg-3)', fontSize: 11 }}
          />
          <YAxis
            type="number"
            dataKey="y"
            {...axisProps}
            scale={logY ? 'log' : 'auto'}
            domain={logY ? ['auto', 'auto'] : [0, 'auto']}
            ticks={logY && data.length ? logTicks(data.map((d) => d.y)) : undefined}
            tickFormatter={formatY}
            width={48}
            label={{ value: yLabel, angle: -90, position: 'left', offset: 4, fill: 'var(--fg-3)', fontSize: 11, style: { textAnchor: 'middle' } }}
          />
          <ZAxis type="number" dataKey="z" range={[60, 60]} />
          {refY !== undefined && <ReferenceLine y={refY} stroke="var(--line-strong)" />}
          <RTooltip
            cursor={false}
            content={({ active, payload }) => {
              if (!active || !payload?.length) return null
              const p = payload[0].payload as ScatterPoint
              return (
                <TooltipCard
                  title={<span className="block max-w-64 truncate text-fg">{p.label}</span>}
                  rows={[
                    { label: xLabel, value: formatX(p.x), color: p.color ?? bandColor(p.x), line: false },
                    { label: yLabel, value: formatY(p.y) },
                    ...(p.sub ? [{ label: 'Note', value: p.sub }] : []),
                  ]}
                />
              )
            }}
          />
          <Scatter
            data={data}
            isAnimationActive={false}
            onClick={(d: any) => onPointClick?.(d?.payload ?? d)}
            shape={(props: any) => (
              <g style={{ cursor: onPointClick ? 'pointer' : 'default' }}>
                <circle cx={props.cx} cy={props.cy} r={12} fill="transparent" />
                <circle cx={props.cx} cy={props.cy} r={5} fill={props.payload.color ?? bandColor(props.payload.x)} stroke="var(--surface)" strokeWidth={2} />
              </g>
            )}
          />
        </ScatterChart>
      </ResponsiveContainer>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Sparkline                                                           */
/* ------------------------------------------------------------------ */

export function Sparkline({ values, color = 'var(--accent)', height = 32, width = 96 }: { values: number[]; color?: string; height?: number; width?: number }) {
  if (values.length < 2) return <div style={{ height, width }} />
  const min = Math.min(...values)
  const max = Math.max(...values)
  const span = max - min || 1
  const pts = values.map((v, i) => [(i / (values.length - 1)) * (width - 4) + 2, height - 3 - ((v - min) / span) * (height - 6)])
  const d = pts.map((p, i) => `${i ? 'L' : 'M'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ')
  const last = pts[pts.length - 1]
  return (
    <svg width={width} height={height} aria-hidden>
      <path d={d} fill="none" stroke={color} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
      <circle cx={last[0]} cy={last[1]} r={3} fill={color} stroke="var(--surface)" strokeWidth={1.5} />
    </svg>
  )
}
