import React, { useState } from 'react'
import { type TrendPoint } from '../lib/api'
import { formatMicro } from '../lib/utils'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from './ui/primitives'

export function TrendChart({
  title,
  description,
  series,
  currency,
}: {
  title: string
  description?: string
  series: TrendPoint[]
  currency: string
}) {
  const [metric, setMetric] = useState<'requests' | 'revenue'>('requests')
  const [hoverIdx, setHoverIdx] = useState<number | null>(null)

  const values = series.map((p) => (metric === 'requests' ? p.requests : p.revenue))
  const maxVal = Math.max(...values, 1)
  const activePoint = hoverIdx !== null ? series[hoverIdx] : null

  return (
    <Card>
      <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-3">
        <div>
          <CardTitle>{title}</CardTitle>
          {description && <CardDescription>{description}</CardDescription>}
        </div>
        <div className="inline-flex rounded-md border border-zinc-200 bg-zinc-50 p-0.5 text-xs">
          <button
            type="button"
            onClick={() => setMetric('requests')}
            className={`rounded px-2.5 py-1 font-medium transition-colors cursor-pointer ${
              metric === 'requests' ? 'bg-zinc-900 text-white' : 'text-zinc-600 hover:text-zinc-950'
            }`}
          >
            请求量
          </button>
          <button
            type="button"
            onClick={() => setMetric('revenue')}
            className={`rounded px-2.5 py-1 font-medium transition-colors cursor-pointer ${
              metric === 'revenue' ? 'bg-zinc-900 text-white' : 'text-zinc-600 hover:text-zinc-950'
            }`}
          >
            消费额
          </button>
        </div>
      </CardHeader>
      <CardContent>
        {series.length === 0 ? (
          <div className="flex h-40 items-center justify-center text-xs text-zinc-400">暂无趋势数据</div>
        ) : (
          <div className="space-y-3">
            <div className="flex h-5 items-center justify-between text-xs text-zinc-500">
              {activePoint ? (
                <div className="flex flex-wrap items-center gap-3 font-mono text-zinc-900">
                  <span className="font-semibold">{activePoint.date}</span>
                  <span>请求 {activePoint.requests}</span>
                  <span>计费 {activePoint.charged}</span>
                  <span>错误 {activePoint.errors}</span>
                  <span>
                    金额 {currency}
                    {formatMicro(activePoint.revenue)}
                  </span>
                </div>
              ) : (
                <span>将鼠标移至柱状图查看每日明细</span>
              )}
              <span className="font-mono text-[11px] text-zinc-400">
                峰值: {metric === 'requests' ? maxVal : `${currency}${formatMicro(maxVal)}`}
              </span>
            </div>

            <div className="flex h-40 items-end gap-1.5 border-b border-zinc-200 pb-2 pt-4">
              {series.map((pt, idx) => {
                const v = metric === 'requests' ? pt.requests : pt.revenue
                const pct = Math.max((v / maxVal) * 100, v > 0 ? 4 : 1)
                const isHover = hoverIdx === idx
                const barStyle: React.CSSProperties = { height: `${pct}%` }
                return (
                  <div
                    key={pt.date}
                    onMouseEnter={() => setHoverIdx(idx)}
                    onMouseLeave={() => setHoverIdx(null)}
                    className="group flex h-full flex-1 flex-col items-center justify-end gap-1.5 cursor-pointer"
                  >
                    <div className="relative flex w-full flex-1 items-end justify-center">
                      <div
                        style={barStyle}
                        className={`w-full max-w-[36px] rounded-t-sm transition-all ${
                          v === 0
                            ? 'bg-zinc-100'
                            : isHover
                            ? 'bg-zinc-950'
                            : 'bg-zinc-800/85'
                        }`}
                      />
                    </div>
                  </div>
                )
              })}
            </div>

            <div className="flex items-center gap-1.5">
              {series.map((pt) => (
                <div key={pt.date} className="flex-1 text-center font-mono text-[10px] text-zinc-400">
                  {pt.date.slice(5)}
                </div>
              ))}
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  )
}
