import React, { useEffect, useState } from 'react'
import { Copy, Check, Plus, Trash2, KeyRound, Gift, Lock, Download, Megaphone, Search, BookOpen, ExternalLink } from 'lucide-react'
import {
  apiRequest,
  downloadCsv,
  getConsoleBase,
  type APIKeyItem,
  type PublicCatalogItem,
  type TrendPoint,
  type User,
  type UserGroup,
} from '../lib/api'
import { formatMicro, toMicro, formatTime } from '../lib/utils'
import { ApiDocDrawer } from '../components/ApiDocDrawer'
import { TrendChart } from '../components/TrendChart'
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  Input,
  Label,
  Modal,
  Select,
} from '../components/ui/primitives'

// ---------------- Dashboard (Overview + Trend + Redeem + Password) ----------------
export function DashboardPage({
  user,
  group,
  currency,
  notice,
  onRefreshMe,
}: {
  user: User
  group: UserGroup
  currency: string
  notice?: string
  onRefreshMe: () => void
}) {
  const [stats, setStats] = useState<any>(null)
  const [trend, setTrend] = useState<TrendPoint[]>([])
  const [redeemCode, setRedeemCode] = useState('')
  const [redeemMsg, setRedeemMsg] = useState('')
  const [oldPwd, setOldPwd] = useState('')
  const [newPwd, setNewPwd] = useState('')
  const [pwdMsg, setPwdMsg] = useState('')

  useEffect(() => {
    apiRequest('/user/stats').then(setStats).catch(() => {})
    apiRequest<{ series: TrendPoint[] }>('/user/stats/trend?days=7')
      .then((r) => setTrend(r.series || []))
      .catch(() => {})
  }, [])

  const handleRedeem = async (e: React.FormEvent) => {
    e.preventDefault()
    setRedeemMsg('')
    try {
      const res = await apiRequest<{ credited: number }>('/user/redeem', {
        method: 'POST',
        body: { code: redeemCode.trim() },
      })
      setRedeemCode('')
      setRedeemMsg(`兑换成功，已到账 ${currency}${formatMicro(res.credited)}`)
      onRefreshMe()
    } catch (err: any) {
      setRedeemMsg(err.message || '兑换失败')
    }
  }

  const handlePwd = async (e: React.FormEvent) => {
    e.preventDefault()
    setPwdMsg('')
    try {
      await apiRequest('/auth/password', {
        method: 'POST',
        body: { old_password: oldPwd, new_password: newPwd },
      })
      setOldPwd('')
      setNewPwd('')
      setPwdMsg('密码修改成功')
    } catch (err: any) {
      setPwdMsg(err.message || '修改失败')
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">个人总览</h1>
        <p className="text-xs text-zinc-500 mt-0.5">查看账户余额、近 7 日调用趋势与自助充值</p>
      </div>

      {notice && notice.trim() !== '' && (
        <div className="flex items-start gap-2.5 rounded-lg border border-zinc-200 bg-zinc-50 px-4 py-3 text-xs text-zinc-800">
          <Megaphone className="mt-0.5 h-3.5 w-3.5 shrink-0 text-zinc-900" />
          <div className="whitespace-pre-wrap">{notice}</div>
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Card>
          <CardHeader className="pb-1">
            <CardDescription>当前可用余额</CardDescription>
            <CardTitle className="text-2xl font-mono">
              {currency}{formatMicro(user.balance)}
            </CardTitle>
          </CardHeader>
          <CardContent className="pt-0 text-xs text-zinc-500">
            分组：{group?.name || 'default'}（{((group?.discount_rate || 10000) / 100).toFixed(0)}%）
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription>累计已消费</CardDescription>
            <CardTitle className="text-2xl font-mono">
              {currency}{formatMicro(user.used_quota)}
            </CardTitle>
          </CardHeader>
          <CardContent className="pt-0 text-xs text-zinc-500">仅统计成功计费请求</CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription>历史请求次数</CardDescription>
            <CardTitle className="text-2xl font-mono">{stats?.total_requests ?? 0}</CardTitle>
          </CardHeader>
          <CardContent className="pt-0 text-xs text-zinc-500">
            成功计费 {stats?.charged_count ?? 0} 次
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription>账号角色</CardDescription>
            <CardTitle className="text-2xl uppercase">{user.role}</CardTitle>
          </CardHeader>
          <CardContent className="pt-0 text-xs text-zinc-500">
            用户：{user.username}
          </CardContent>
        </Card>
      </div>

      <TrendChart
        title="近 7 日调用与消费趋势"
        description="按自然日汇总的个人接口请求量与计费金额"
        series={trend}
        currency={currency}
      />

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Gift className="h-4 w-4" /> 兑换码充值
            </CardTitle>
            <CardDescription>输入管理员发放的卡密（RDM-开头）即时增加余额</CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleRedeem} className="flex gap-2">
              <Input
                value={redeemCode}
                onChange={(e) => setRedeemCode(e.target.value)}
                placeholder="RDM-XXXXXXXXXXXXXXXX"
                required
              />
              <Button type="submit">兑换</Button>
            </form>
            {redeemMsg && <p className="mt-2 text-xs text-zinc-700">{redeemMsg}</p>}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Lock className="h-4 w-4" /> 修改登录密码
            </CardTitle>
            <CardDescription>建议首次登录后立即修改默认密码</CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={handlePwd} className="space-y-3">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <Input
                  type="password"
                  value={oldPwd}
                  onChange={(e) => setOldPwd(e.target.value)}
                  placeholder="当前密码"
                  required
                />
                <Input
                  type="password"
                  value={newPwd}
                  onChange={(e) => setNewPwd(e.target.value)}
                  placeholder="新密码（至少6位）"
                  required
                />
              </div>
              <div className="flex flex-wrap items-center justify-between gap-3">
                <span className="text-xs text-zinc-700">{pwdMsg}</span>
                <Button type="submit" variant="outline" size="sm">更新密码</Button>
              </div>
            </form>
          </CardContent>
        </Card>
      </div>
    </div>
  )
}

// ---------------- API Keys (with Route Whitelist & Expiration) ----------------
export function KeysPage({ currency }: { currency: string }) {
  const [keys, setKeys] = useState<APIKeyItem[]>([])
  const [routes, setRoutes] = useState<Array<{ id: number; name: string; path: string }>>([])
  const [openCreate, setOpenCreate] = useState(false)
  const [createdRaw, setCreatedRaw] = useState('')
  const [copied, setCopied] = useState(false)
  const [name, setName] = useState('')
  const [quotaStr, setQuotaStr] = useState('')
  const [rpm, setRpm] = useState('0')
  const [qps, setQps] = useState('0')
  const [rpd, setRpd] = useState('0')
  const [ipText, setIpText] = useState('')
  const [selectedRoutes, setSelectedRoutes] = useState<number[]>([])
  const [expiresDate, setExpiresDate] = useState('')
  const [err, setErr] = useState('')

  const load = () => {
    apiRequest<{ items: APIKeyItem[] }>('/user/keys')
      .then((r) => setKeys(r.items || []))
      .catch(() => {})
  }

  useEffect(() => {
    load()
    apiRequest<{ items: Array<{ id: number; name: string; path: string }> }>('/user/catalog')
      .then((r) => setRoutes(r.items || []))
      .catch(() => {})
  }, [])

  const openCreateModal = () => {
    setCreatedRaw('')
    setErr('')
    setOpenCreate(true)
  }

  const toggleRoute = (id: number) => {
    setSelectedRoutes((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))
  }

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault()
    setErr('')
    try {
      const ips = ipText.split(',').map((s) => s.trim()).filter(Boolean)
      const expiresAt = expiresDate ? new Date(`${expiresDate}T23:59:59`).toISOString() : null
      const res = await apiRequest<{ raw_key: string }>('/user/keys', {
        method: 'POST',
        body: {
          name: name.trim() || 'default',
          quota_limit: quotaStr ? toMicro(quotaStr) : 0,
          rate_limit_rpm: parseInt(rpm || '0', 10),
          rate_limit_qps: parseInt(qps || '0', 10),
          rate_limit_rpd: parseInt(rpd || '0', 10),
          ip_whitelist: ips.length ? ips : null,
          allowed_routes: selectedRoutes.length ? selectedRoutes : null,
          expires_at: expiresAt,
        },
      })
      setCreatedRaw(res.raw_key)
      setName('')
      setQuotaStr('')
      setRpm('0')
      setQps('0')
      setRpd('0')
      setIpText('')
      setSelectedRoutes([])
      setExpiresDate('')
      load()
    } catch (e: any) {
      setErr(e.message)
    }
  }

  const handleToggle = async (k: APIKeyItem) => {
    await apiRequest(`/user/keys/${k.id}`, {
      method: 'PUT',
      body: { ...k, status: k.status === 1 ? 0 : 1 },
    })
    load()
  }

  const handleDelete = async (id: number) => {
    if (!confirm('确认永久删除该 API Key？')) return
    await apiRequest(`/user/keys/${id}`, { method: 'DELETE' })
    load()
  }

  const copyRaw = () => {
    navigator.clipboard.writeText(createdRaw)
    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">API 密钥</h1>
          <p className="text-xs text-zinc-500 mt-0.5">
            创建并管理网关访问凭据，支持单 Key 限额、路由白名单、IP 白名单与有效期
          </p>
        </div>
        <Button onClick={openCreateModal}>
          <Plus className="h-4 w-4" /> 创建密钥
        </Button>
      </div>

      <Card>
        <CardContent className="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-zinc-200 bg-zinc-50/70 text-xs text-zinc-500">
                <tr>
                  <th className="px-4 py-3 font-medium">名称</th>
                  <th className="px-4 py-3 font-medium">前缀</th>
                  <th className="px-4 py-3 font-medium">已用 / 上限</th>
                  <th className="px-4 py-3 font-medium">限流 & 范围</th>
                  <th className="px-4 py-3 font-medium">有效期</th>
                  <th className="px-4 py-3 font-medium">状态</th>
                  <th className="px-4 py-3 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {keys.length === 0 && (
                  <tr>
                    <td colSpan={7} className="px-4 py-8 text-center text-xs text-zinc-400">
                      暂无 API Key，点击右上角创建
                    </td>
                  </tr>
                )}
                {keys.map((k) => (
                  <tr key={k.id} className="hover:bg-zinc-50/50">
                    <td className="px-4 py-3 font-medium text-zinc-900 whitespace-nowrap">{k.name}</td>
                    <td className="px-4 py-3 font-mono text-xs text-zinc-600 whitespace-nowrap">{k.key_prefix}...</td>
                    <td className="px-4 py-3 font-mono text-xs whitespace-nowrap tabular-nums">
                      {currency}{formatMicro(k.quota_used)} /{' '}
                      {k.quota_limit > 0 ? `${currency}${formatMicro(k.quota_limit)}` : '不限'}
                    </td>
                    <td className="px-4 py-3 text-xs text-zinc-600 whitespace-nowrap">
                      <div className="flex items-center gap-2">
                        <span className="font-mono tabular-nums">
                          {k.rate_limit_qps || '∞'} QPS / {k.rate_limit_rpm || '∞'} RPM / {k.rate_limit_rpd || '∞'} RPD
                        </span>
                        <Badge variant="outline" className="h-5 px-1.5 text-[10px]">
                          {k.allowed_routes && k.allowed_routes.length > 0
                            ? `限 ${k.allowed_routes.length} 个路由`
                            : '全部路由'}
                        </Badge>
                        {k.ip_whitelist && k.ip_whitelist.length > 0 && (
                          <Badge variant="outline" className="h-5 px-1.5 text-[10px]">
                            IP白名单({k.ip_whitelist.length})
                          </Badge>
                        )}
                      </div>
                    </td>
                    <td className="px-4 py-3 text-xs text-zinc-500 whitespace-nowrap">
                      {k.expires_at ? formatTime(k.expires_at).slice(0, 10) : '永久'}
                    </td>
                    <td className="px-4 py-3 whitespace-nowrap">
                      <Badge variant={k.status === 1 ? 'default' : 'secondary'}>
                        {k.status === 1 ? '启用' : '停用'}
                      </Badge>
                    </td>
                    <td className="px-4 py-3 text-right whitespace-nowrap">
                      <div className="inline-flex items-center justify-end gap-1.5">
                        <Button variant="outline" size="sm" onClick={() => handleToggle(k)}>
                          {k.status === 1 ? '停用' : '启用'}
                        </Button>
                        <Button variant="outline" size="icon" onClick={() => handleDelete(k.id)} title="删除密钥">
                          <Trash2 className="h-3.5 w-3.5" />
                        </Button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>

      <Modal
        open={openCreate}
        onClose={() => setOpenCreate(false)}
        title={createdRaw ? '密钥创建成功' : '创建新 API Key'}
        description={createdRaw ? '明文密钥仅展示一次，请立即妥善保存' : '为应用分配独立的访问凭据与安全策略'}
      >
        {createdRaw ? (
          <div className="space-y-5">
            <div className="flex items-center gap-2 rounded-md border border-zinc-200 bg-zinc-50 p-3 font-mono text-xs break-all">
              <KeyRound className="h-4 w-4 shrink-0" />
              <span className="flex-1">{createdRaw}</span>
              <Button variant="outline" size="sm" onClick={copyRaw}>
                {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                {copied ? '已复制' : '复制'}
              </Button>
            </div>
            <div className="flex justify-end">
              <Button onClick={() => setOpenCreate(false)}>完成</Button>
            </div>
          </div>
        ) : (
          <form onSubmit={handleCreate} className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-1">
                <Label>密钥名称</Label>
                <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="如：生产环境客户端" required />
              </div>
              <div className="space-y-1">
                <Label>到期日期（留空永不过期）</Label>
                <Input type="date" value={expiresDate} onChange={(e) => setExpiresDate(e.target.value)} />
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <div className="space-y-1">
                <Label>额度上限 ({currency})</Label>
                <Input value={quotaStr} onChange={(e) => setQuotaStr(e.target.value)} placeholder="0 不限" />
              </div>
              <div className="space-y-1">
                <Label>RPM 限流</Label>
                <Input type="number" value={rpm} onChange={(e) => setRpm(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label>QPS 限流</Label>
                <Input type="number" value={qps} onChange={(e) => setQps(e.target.value)} />
              </div>
            </div>
            <div className="space-y-1">
              <Label>每日限流 RPD (0 不限)</Label>
              <Input type="number" value={rpd} onChange={(e) => setRpd(e.target.value)} />
            </div>
            <div className="space-y-1">
              <Label>IP 白名单（可选，逗号分隔，支持 CIDR）</Label>
              <Input value={ipText} onChange={(e) => setIpText(e.target.value)} placeholder="10.0.0.1, 192.168.1.0/24" />
            </div>
            {routes.length > 0 && (
              <div className="space-y-1.5">
                <Label>允许访问的路由白名单（不勾选则允许全部）</Label>
                <div className="max-h-32 overflow-y-auto rounded-md border border-zinc-200 p-2 space-y-1">
                  {routes.map((rt) => (
                    <label key={rt.id} className="flex items-center gap-2 text-xs text-zinc-700 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={selectedRoutes.includes(rt.id)}
                        onChange={() => toggleRoute(rt.id)}
                      />
                      <span className="font-medium text-zinc-900">{rt.name}</span>
                      <span className="font-mono text-zinc-400">{rt.path}</span>
                    </label>
                  ))}
                </div>
              </div>
            )}
            {err && <div className="text-xs text-zinc-900">{err}</div>}
            <div className="flex justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setOpenCreate(false)}>取消</Button>
              <Button type="submit">创建</Button>
            </div>
          </form>
        )}
      </Modal>
    </div>
  )
}

// ---------------- API Catalog ----------------
export function CatalogPage({ currency }: { currency: string }) {
  const [items, setItems] = useState<PublicCatalogItem[]>([])
  const [docItem, setDocItem] = useState<PublicCatalogItem | null>(null)
  useEffect(() => {
    apiRequest<{ items: PublicCatalogItem[] }>('/user/catalog')
      .then((r) => setItems(r.items || []))
      .catch(() => {})
  }, [])

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">API 目录与定价</h1>
          <p className="text-xs text-zinc-500 mt-0.5">当前网关开放调用的接口及您所在分组折后单价，点击「查看文档」查看参数与示例</p>
        </div>
        <a
          href={`${getConsoleBase()}/api/public/openapi.json`}
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1.5 rounded-md border border-zinc-200 bg-white px-2.5 py-1.5 text-xs font-medium text-zinc-700 hover:bg-zinc-50"
        >
          OpenAPI 3.0 JSON <ExternalLink className="h-3.5 w-3.5" />
        </a>
      </div>
      <Card>
        <CardContent className="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-zinc-200 bg-zinc-50/70 text-xs text-zinc-500">
                <tr>
                  <th className="px-4 py-3 font-medium">接口名称</th>
                  <th className="px-4 py-3 font-medium">网关路径</th>
                  <th className="px-4 py-3 font-medium">方法</th>
                  <th className="px-4 py-3 font-medium">计费模式</th>
                  <th className="px-4 py-3 font-medium">折后单价</th>
                  <th className="px-4 py-3 font-medium">限速</th>
                  <th className="px-4 py-3 font-medium">说明</th>
                  <th className="px-4 py-3 text-right font-medium">文档</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {items.length === 0 && (
                  <tr><td colSpan={8} className="px-4 py-8 text-center text-xs text-zinc-400">暂无可用接口</td></tr>
                )}
                {items.map((it) => {
                  const limits: string[] = []
                  if (it.rate_limit_qps > 0) limits.push(`${it.rate_limit_qps}/s`)
                  if (it.rate_limit_rpm > 0) limits.push(`${it.rate_limit_rpm}/m`)
                  if ((it.rate_limit_rpd ?? 0) > 0) limits.push(`${it.rate_limit_rpd}/d`)
                  return (
                  <tr key={it.id} className="hover:bg-zinc-50/50">
                    <td className="px-4 py-3 font-medium">{it.name}</td>
                    <td className="px-4 py-3 font-mono text-xs">{it.path}</td>
                    <td className="px-4 py-3 font-mono text-xs">
                      {(it.methods && it.methods.length ? it.methods : ['ANY']).join(', ')}
                    </td>
                    <td className="px-4 py-3"><Badge variant="outline">{it.billing_mode}</Badge></td>
                    <td className="px-4 py-3 font-mono text-xs">
                      {it.billing_mode === 'free' ? '免费' : `${currency}${formatMicro(it.effective_price_micro ?? it.price_micro)} / 次`}
                    </td>
                    <td className="px-4 py-3 font-mono text-xs text-zinc-600 whitespace-nowrap">
                      {limits.length > 0 ? limits.join(' · ') : '不限速'}
                    </td>
                    <td className="px-4 py-3 text-xs text-zinc-500">{it.description || '-'}</td>
                    <td className="px-4 py-3 text-right">
                      <Button variant="outline" size="sm" onClick={() => setDocItem(it)}>
                        <BookOpen className="h-3.5 w-3.5" /> 查看文档
                      </Button>
                    </td>
                  </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>
      <ApiDocDrawer item={docItem} currencySymbol={currency} onClose={() => setDocItem(null)} />
    </div>
  )
}

// ---------------- Usage Logs (with Filter & CSV Export) ----------------
export function LogsPage({ adminScope, currency }: { adminScope?: boolean; currency: string }) {
  const [items, setItems] = useState<any[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)

  const [pathKw, setPathKw] = useState('')
  const [statusCode, setStatusCode] = useState('')
  const [chargedFilter, setChargedFilter] = useState('')
  const [userIdFilter, setUserIdFilter] = useState('')
  const [exporting, setExporting] = useState(false)

  const buildQuery = (p: number, extraCsv = false) => {
    const sp = new URLSearchParams()
    if (!extraCsv) {
      sp.set('page', String(p))
      sp.set('page_size', '20')
    } else {
      sp.set('format', 'csv')
    }
    if (pathKw.trim()) sp.set('path', pathKw.trim())
    if (statusCode.trim()) sp.set('status_code', statusCode.trim())
    if (chargedFilter) sp.set('charged', chargedFilter)
    if (adminScope && userIdFilter.trim()) sp.set('user_id', userIdFilter.trim())
    return sp.toString()
  }

  const load = (p = page) => {
    const base = adminScope ? '/admin/logs' : '/user/logs'
    apiRequest<{ items: any[]; total: number }>(`${base}?${buildQuery(p)}`)
      .then((r) => {
        setItems(r.items || [])
        setTotal(r.total || 0)
      })
      .catch(() => {})
  }

  useEffect(() => {
    load(page)
  }, [page, adminScope])

  const handleSearch = (e: React.FormEvent) => {
    e.preventDefault()
    setPage(1)
    load(1)
  }

  const handleExport = async () => {
    setExporting(true)
    try {
      const base = adminScope ? '/admin/logs' : '/user/logs'
      await downloadCsv(`${base}?${buildQuery(1, true)}`, adminScope ? 'all_usage_logs.csv' : 'my_usage_logs.csv')
    } catch (e: any) {
      alert(e.message || '导出失败')
    } finally {
      setExporting(false)
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">{adminScope ? '全站调用日志' : '我的调用日志'}</h1>
          <p className="text-xs text-zinc-500 mt-0.5">共 {total} 条记录</p>
        </div>
        <Button variant="outline" size="sm" onClick={handleExport} disabled={exporting}>
          <Download className="h-3.5 w-3.5" /> {exporting ? '导出中...' : '导出 CSV'}
        </Button>
      </div>

      {/* Filter Bar */}
      <form onSubmit={handleSearch} className="flex flex-wrap items-center gap-2 rounded-lg border border-zinc-200 bg-white p-3">
        <Input
          className="w-full sm:w-48 h-8 text-xs"
          value={pathKw}
          onChange={(e) => setPathKw(e.target.value)}
          placeholder="路径关键字 (如 /v1/)"
        />
        <Input
          className="w-[calc(50%-4px)] sm:w-28 h-8 text-xs"
          value={statusCode}
          onChange={(e) => setStatusCode(e.target.value)}
          placeholder="状态码 (200)"
        />
        <Select
          className="w-full sm:w-32 h-8 text-xs"
          value={chargedFilter}
          onChange={(e) => setChargedFilter(e.target.value)}
        >
          <option value="">全部计费状态</option>
          <option value="true">已计费</option>
          <option value="false">未计费/退款</option>
        </Select>
        {adminScope && (
          <Input
            className="w-[calc(50%-4px)] sm:w-28 h-8 text-xs"
            value={userIdFilter}
            onChange={(e) => setUserIdFilter(e.target.value)}
            placeholder="用户 ID"
          />
        )}
        <Button type="submit" size="sm">
          <Search className="h-3.5 w-3.5" /> 筛选
        </Button>
      </form>

      <Card>
        <CardContent className="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-zinc-200 bg-zinc-50/70 text-zinc-500">
                <tr>
                  <th className="px-4 py-2.5 font-medium">时间</th>
                  {adminScope && <th className="px-4 py-2.5 font-medium">用户ID</th>}
                  <th className="px-4 py-2.5 font-medium">方法 / 路径</th>
                  <th className="px-4 py-2.5 font-medium">状态码</th>
                  <th className="px-4 py-2.5 font-medium">耗时</th>
                  <th className="px-4 py-2.5 font-medium">计费</th>
                  <th className="px-4 py-2.5 font-medium">来源 IP</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {items.length === 0 && (
                  <tr>
                    <td colSpan={adminScope ? 7 : 6} className="px-4 py-8 text-center text-zinc-400">
                      暂无日志
                    </td>
                  </tr>
                )}
                {items.map((it) => (
                  <tr key={it.id} className="hover:bg-zinc-50/50">
                    <td className="px-4 py-2.5 whitespace-nowrap text-zinc-500">{formatTime(it.created_at)}</td>
                    {adminScope && <td className="px-4 py-2.5 font-mono">#{it.user_id}</td>}
                    <td className="px-4 py-2.5 font-mono">
                      <span className="font-semibold">{it.method}</span> {it.request_path}
                    </td>
                    <td className="px-4 py-2.5">
                      <Badge variant={it.gateway_status < 400 ? 'outline' : 'default'}>{it.gateway_status}</Badge>
                    </td>
                    <td className="px-4 py-2.5 font-mono">{it.latency_ms}ms</td>
                    <td className="px-4 py-2.5 font-mono">
                      {it.charged ? `${currency}${formatMicro(it.charge_amount)}` : '未计费'}
                    </td>
                    <td className="px-4 py-2.5 font-mono text-zinc-500">{it.client_ip}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>

      {total > 20 && (
        <div className="flex items-center justify-end gap-2">
          <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
            上一页
          </Button>
          <span className="text-xs text-zinc-500">第 {page} 页</span>
          <Button variant="outline" size="sm" disabled={page * 20 >= total} onClick={() => setPage((p) => p + 1)}>
            下一页
          </Button>
        </div>
      )}
    </div>
  )
}

// ---------------- Billing Transactions ----------------
export function TransactionsPage({ currency }: { currency: string }) {
  const [items, setItems] = useState<any[]>([])
  useEffect(() => {
    apiRequest<{ items: any[] }>('/user/transactions?page=1&page_size=50')
      .then((r) => setItems(r.items || []))
      .catch(() => {})
  }, [])

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">账单流水</h1>
        <p className="text-xs text-zinc-500 mt-0.5">充值、兑换码、注册赠额及余额变动明细</p>
      </div>
      <Card>
        <CardContent className="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-zinc-200 bg-zinc-50/70 text-zinc-500">
                <tr>
                  <th className="px-4 py-2.5 font-medium">时间</th>
                  <th className="px-4 py-2.5 font-medium">类型</th>
                  <th className="px-4 py-2.5 font-medium">金额变动</th>
                  <th className="px-4 py-2.5 font-medium">变动后余额</th>
                  <th className="px-4 py-2.5 font-medium">备注</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {items.length === 0 && (
                  <tr><td colSpan={5} className="px-4 py-8 text-center text-zinc-400">暂无流水</td></tr>
                )}
                {items.map((it) => (
                  <tr key={it.id} className="hover:bg-zinc-50/50">
                    <td className="px-4 py-2.5 text-zinc-500">{formatTime(it.created_at)}</td>
                    <td className="px-4 py-2.5"><Badge variant="secondary">{it.type}</Badge></td>
                    <td className="px-4 py-2.5 font-mono font-medium">
                      {it.amount >= 0 ? '+' : ''}{currency}{formatMicro(it.amount)}
                    </td>
                    <td className="px-4 py-2.5 font-mono">{currency}{formatMicro(it.balance_after)}</td>
                    <td className="px-4 py-2.5 text-zinc-600">{it.remark || it.ref_id || '-'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
