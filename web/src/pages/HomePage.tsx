import React, { useEffect, useState } from 'react'
import { ArrowRight, BookOpen, ExternalLink, Megaphone, ShieldCheck, Zap, Layers, Terminal } from 'lucide-react'
import { ApiDocDrawer } from '../components/ApiDocDrawer'
import { BrandLogo } from '../components/BrandLogo'
import { apiRequest, getConsoleBase, type PublicCatalogItem, type PublicStatus, type User } from '../lib/api'
import { formatMicro } from '../lib/utils'
import { Badge, Button, Card, CardContent, CardHeader, CardTitle } from '../components/ui/primitives'

export function HomePage({
  status,
  user,
  onNavigate,
}: {
  status: PublicStatus
  user: User | null
  onNavigate: (path: 'login' | 'register' | 'app') => void
}) {
  const [catalog, setCatalog] = useState<PublicCatalogItem[]>([])
  const [loading, setLoading] = useState(true)
  const [docItem, setDocItem] = useState<PublicCatalogItem | null>(null)

  useEffect(() => {
    apiRequest<{ items: PublicCatalogItem[] }>('/public/catalog')
      .then((res) => setCatalog(res.items || []))
      .catch(() => {})
      .finally(() => setLoading(false))
  }, [])

  const currency = status.currency_symbol || '¥'
  const origin = typeof window !== 'undefined' ? window.location.origin : 'http://localhost:8080'
  const samplePath = catalog[0]?.path || '/v1/example'

  return (
    <div className="min-h-screen flex flex-col bg-white text-zinc-950">
      <header className="sticky top-0 z-30 border-b border-zinc-200 bg-white/90 backdrop-blur-sm">
        <div className="mx-auto flex h-14 max-w-6xl items-center justify-between px-4 md:px-6">
          <div className="flex items-center gap-2.5">
            <BrandLogo siteIcon={status.site_icon} siteName={status.site_name} />
            <span className="text-sm font-semibold tracking-tight">{status.site_name}</span>
          </div>
          <div className="flex items-center gap-2">
            {user ? (
              <Button size="sm" onClick={() => onNavigate('app')}>
                进入控制台 <ArrowRight className="h-3.5 w-3.5" />
              </Button>
            ) : (
              <>
                <Button variant="ghost" size="sm" onClick={() => onNavigate('login')}>
                  登录
                </Button>
                {status.allow_register && (
                  <Button size="sm" onClick={() => onNavigate('register')}>
                    免费注册
                  </Button>
                )}
              </>
            )}
          </div>
        </div>
      </header>

      {status.notice && status.notice.trim() !== '' && (
        <div className="border-b border-zinc-200 bg-zinc-50">
          <div className="mx-auto flex max-w-6xl items-center gap-2.5 px-4 py-2.5 text-xs text-zinc-800 md:px-6">
            <Megaphone className="h-3.5 w-3.5 shrink-0 text-zinc-900" />
            <span className="whitespace-pre-wrap">{status.notice}</span>
          </div>
        </div>
      )}

      <main className="flex-1">
        <section className="border-b border-zinc-200 bg-zinc-50/40">
          <div className="mx-auto max-w-6xl px-4 py-16 md:px-6 md:py-24">
            <div className="max-w-2xl space-y-5">
              <Badge variant="outline" className="font-mono text-[11px]">
                HTTP API Aggregation Gateway
              </Badge>
              <h1 className="text-3xl font-bold tracking-tight text-zinc-950 md:text-4xl">
                {status.home_title || '统一 HTTP API 聚合与商业化网关'}
              </h1>
              <p className="text-sm leading-relaxed text-zinc-600 md:text-base">
                {status.home_subtitle ||
                  '一站式管理多源上游接口、动态路由改写、Key 鉴权限流与按次精准计费。'}
              </p>
              <div className="flex flex-wrap items-center gap-3 pt-2">
                {user ? (
                  <Button onClick={() => onNavigate('app')}>
                    打开控制台 <ArrowRight className="h-4 w-4" />
                  </Button>
                ) : (
                  <>
                    <Button onClick={() => onNavigate(status.allow_register ? 'register' : 'login')}>
                      开始使用 <ArrowRight className="h-4 w-4" />
                    </Button>
                    <Button variant="outline" onClick={() => onNavigate('login')}>
                      已有账号登录
                    </Button>
                  </>
                )}
              </div>
            </div>

            <div className="mt-12 grid grid-cols-1 gap-4 md:grid-cols-3">
              <Card>
                <CardHeader className="pb-2">
                  <Layers className="h-4 w-4 text-zinc-900 mb-1" />
                  <CardTitle>多源聚合与动态改写</CardTitle>
                </CardHeader>
                <CardContent className="text-xs text-zinc-500 leading-relaxed">
                  统一对外路径与鉴权格式，后端按优先级与权重调度多个上游，自动完成 Path、Header 与 Query 改写。
                </CardContent>
              </Card>
              <Card>
                <CardHeader className="pb-2">
                  <ShieldCheck className="h-4 w-4 text-zinc-900 mb-1" />
                  <CardTitle>精细 Key 权限与限流</CardTitle>
                </CardHeader>
                <CardContent className="text-xs text-zinc-500 leading-relaxed">
                  支持单 Key 额度上限、路由白名单、IP 白名单、过期时间及 RPM/QPS 滑动窗口限流。
                </CardContent>
              </Card>
              <Card>
                <CardHeader className="pb-2">
                  <Zap className="h-4 w-4 text-zinc-900 mb-1" />
                  <CardTitle>按成功精准计费</CardTitle>
                </CardHeader>
                <CardContent className="text-xs text-zinc-500 leading-relaxed">
                  支持按 HTTP 状态码与 JSON 业务字段判定成功，上游异常或业务失败自动退还预扣额度。
                </CardContent>
              </Card>
            </div>
          </div>
        </section>

        {status.home_content && status.home_content.trim() !== '' && (
          <section className="mx-auto max-w-6xl px-4 pt-12 md:px-6">
            <Card>
              <CardContent className="p-6 text-sm leading-relaxed text-zinc-800 whitespace-pre-wrap">
                {status.home_content}
              </CardContent>
            </Card>
          </section>
        )}

        <section className="mx-auto max-w-6xl px-4 py-12 md:px-6">
          <div className="mb-5 flex flex-wrap items-end justify-between gap-3">
            <div>
              <h2 className="text-lg font-semibold tracking-tight">开放接口目录与定价</h2>
              <p className="text-xs text-zinc-500 mt-0.5">
                以下为当前网关已上线的接口基准价，点击「查看文档」查看参数说明与调用示例
              </p>
            </div>
            <div className="flex items-center gap-2">
              <a
                href={`${getConsoleBase()}/api/public/openapi.json`}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1.5 rounded-md border border-zinc-200 bg-white px-2.5 py-1 text-xs font-medium text-zinc-700 hover:bg-zinc-50"
              >
                OpenAPI 3.0 JSON <ExternalLink className="h-3 w-3" />
              </a>
              <Badge variant="secondary">{catalog.length} 个接口</Badge>
            </div>
          </div>

          <Card>
            <CardContent className="p-0">
              <div className="overflow-x-auto">
                <table className="w-full text-sm">
                  <thead>
                    <tr className="border-b border-zinc-200 text-left text-xs text-zinc-500">
                      <th className="px-4 py-3 font-medium">接口名称</th>
                      <th className="px-4 py-3 font-medium">路径 / 方法</th>
                      <th className="px-4 py-3 font-medium">计费模式</th>
                      <th className="px-4 py-3 font-medium">基准单价</th>
                      <th className="px-4 py-3 font-medium">限速</th>
                      <th className="px-4 py-3 font-medium">说明</th>
                      <th className="px-4 py-3 text-right font-medium">文档</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-zinc-100">
                    {loading ? (
                      <tr>
                        <td colSpan={7} className="px-4 py-8 text-center text-xs text-zinc-400">
                          加载接口目录中...
                        </td>
                      </tr>
                    ) : catalog.length === 0 ? (
                      <tr>
                        <td colSpan={7} className="px-4 py-8 text-center text-xs text-zinc-400">
                          暂未发布公开接口，管理员可在后台「路由映射」中添加
                        </td>
                      </tr>
                    ) : (
                      catalog.map((item) => {
                        const limits: string[] = []
                        if (item.rate_limit_qps > 0) limits.push(`${item.rate_limit_qps}/s`)
                        if (item.rate_limit_rpm > 0) limits.push(`${item.rate_limit_rpm}/m`)
                        if ((item.rate_limit_rpd ?? 0) > 0) limits.push(`${item.rate_limit_rpd}/d`)
                        return (
                        <tr key={item.id} className="hover:bg-zinc-50/60">
                          <td className="px-4 py-3 font-medium text-zinc-950">{item.name}</td>
                          <td className="px-4 py-3">
                            <div className="flex items-center gap-1.5">
                              <Badge variant="outline" className="font-mono text-[10px]">
                                {item.methods && item.methods.length > 0 ? item.methods.join('/') : 'ALL'}
                              </Badge>
                              <code className="font-mono text-xs text-zinc-800">{item.path}</code>
                            </div>
                          </td>
                          <td className="px-4 py-3">
                            <Badge variant="secondary">{item.billing_mode}</Badge>
                          </td>
                          <td className="px-4 py-3 font-mono text-xs font-medium">
                            {item.billing_mode === 'free'
                              ? '免费'
                              : `${currency}${formatMicro(item.price_micro)} / 次`}
                          </td>
                          <td className="px-4 py-3 font-mono text-xs text-zinc-600 whitespace-nowrap">
                            {limits.length > 0 ? limits.join(' · ') : '不限速'}
                          </td>
                          <td className="px-4 py-3 text-xs text-zinc-500">{item.description || '—'}</td>
                          <td className="px-4 py-3 text-right">
                            <Button variant="outline" size="sm" onClick={() => setDocItem(item)}>
                              <BookOpen className="h-3.5 w-3.5" /> 查看文档
                            </Button>
                          </td>
                        </tr>
                        )
                      })
                    )}
                  </tbody>
                </table>
              </div>
            </CardContent>
          </Card>
        </section>

        <section className="mx-auto max-w-6xl px-4 pb-16 md:px-6">
          <Card>
            <CardHeader className="pb-2">
              <div className="flex items-center gap-2">
                <Terminal className="h-4 w-4 text-zinc-900" />
                <CardTitle>快速接入示例</CardTitle>
              </div>
            </CardHeader>
            <CardContent>
              <pre className="overflow-x-auto rounded-md bg-zinc-950 p-4 font-mono text-xs text-zinc-100 leading-relaxed">
{`curl -X GET "${origin}${samplePath}" \\
  -H "Authorization: Bearer gw-your-api-key"`}
              </pre>
            </CardContent>
          </Card>
        </section>
      </main>

      <footer className="border-t border-zinc-200 bg-white">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-4 py-5 text-xs text-zinc-500 md:px-6">
          <span>{status.footer_text || `© ${new Date().getFullYear()} ${status.site_name}`}</span>
          <span className="font-mono text-[11px] text-zinc-400">API Gateway</span>
        </div>
      </footer>

      <ApiDocDrawer item={docItem} currencySymbol={currency} onClose={() => setDocItem(null)} />
    </div>
  )
}
