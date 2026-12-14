import React, { useEffect, useState } from 'react'
import { Trash2, Search } from 'lucide-react'
import { apiRequest, type APIKeyItem, type AuditLogItem } from '../lib/api'
import { formatMicro, formatTime } from '../lib/utils'
import { Badge, Button, Card, CardContent, Input } from '../components/ui/primitives'

// ============================================================================
// Admin Global API Keys Page
// ============================================================================

export function AdminKeysPage({ currency }: { currency: string }) {
  const [items, setItems] = useState<APIKeyItem[]>([])
  const [loading, setLoading] = useState(true)
  const [kw, setKw] = useState('')

  const load = () => {
    setLoading(true)
    apiRequest<{ items: APIKeyItem[] }>('/admin/keys')
      .then((r) => setItems(r.items || []))
      .catch(() => {})
      .finally(() => setLoading(false))
  }

  useEffect(() => {
    load()
  }, [])

  const handleToggle = async (k: APIKeyItem) => {
    await apiRequest(`/admin/keys/${k.id}`, {
      method: 'PUT',
      body: { ...k, status: k.status === 1 ? 0 : 1 },
    })
    load()
  }

  const handleDelete = async (id: number) => {
    if (!confirm(`确定永久删除密钥 #${id} 吗？`)) return
    await apiRequest(`/admin/keys/${id}`, { method: 'DELETE' })
    load()
  }

  const filtered = items.filter((k) => {
    const q = kw.trim().toLowerCase()
    if (!q) return true
    return (
      k.name.toLowerCase().includes(q) ||
      k.key_prefix.toLowerCase().includes(q) ||
      String(k.user_id) === q
    )
  })

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">全局密钥管理</h1>
          <p className="text-xs text-zinc-500 mt-0.5">查看并管控全站所有用户的 API Key（共 {items.length} 个）</p>
        </div>
        <div className="w-64">
          <Input
            value={kw}
            onChange={(e) => setKw(e.target.value)}
            placeholder="搜索名称 / 前缀 / 用户ID"
            className="h-8 text-xs"
          />
        </div>
      </div>

      <Card>
        <CardContent className="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-zinc-200 bg-zinc-50/70 text-zinc-500">
                <tr>
                  <th className="px-4 py-2.5 font-medium">ID / 用户</th>
                  <th className="px-4 py-2.5 font-medium">名称 / 前缀</th>
                  <th className="px-4 py-2.5 font-medium">已用 / 上限</th>
                  <th className="px-4 py-2.5 font-medium">限流</th>
                  <th className="px-4 py-2.5 font-medium">有效期</th>
                  <th className="px-4 py-2.5 font-medium">状态</th>
                  <th className="px-4 py-2.5 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {loading ? (
                  <tr><td colSpan={7} className="px-4 py-8 text-center text-zinc-400">加载中...</td></tr>
                ) : filtered.length === 0 ? (
                  <tr><td colSpan={7} className="px-4 py-8 text-center text-zinc-400">暂无匹配的密钥</td></tr>
                ) : (
                  filtered.map((k) => (
                    <tr key={k.id} className="hover:bg-zinc-50/50">
                      <td className="px-4 py-2.5 font-mono">
                        #{k.id} <span className="text-zinc-400">· User #{k.user_id}</span>
                      </td>
                      <td className="px-4 py-2.5">
                        <div className="font-medium text-zinc-900">{k.name}</div>
                        <div className="font-mono text-zinc-500">{k.key_prefix}...</div>
                      </td>
                      <td className="px-4 py-2.5 font-mono">
                        {currency}{formatMicro(k.quota_used)} /{' '}
                        {k.quota_limit > 0 ? `${currency}${formatMicro(k.quota_limit)}` : '不限'}
                      </td>
                      <td className="px-4 py-2.5 font-mono text-zinc-600">
                        {k.rate_limit_qps || '∞'} QPS / {k.rate_limit_rpm || '∞'} RPM / {k.rate_limit_rpd || '∞'} RPD
                      </td>
                      <td className="px-4 py-2.5 text-zinc-500">
                        {k.expires_at ? formatTime(k.expires_at).slice(0, 10) : '永久'}
                      </td>
                      <td className="px-4 py-2.5">
                        <Badge variant={k.status === 1 ? 'default' : 'secondary'}>
                          {k.status === 1 ? '启用' : '停用'}
                        </Badge>
                      </td>
                      <td className="px-4 py-2.5 text-right space-x-1.5 whitespace-nowrap">
                        <Button variant="outline" size="sm" onClick={() => handleToggle(k)}>
                          {k.status === 1 ? '停用' : '启用'}
                        </Button>
                        <Button variant="ghost" size="icon" onClick={() => handleDelete(k.id)}>
                          <Trash2 className="h-3.5 w-3.5" />
                        </Button>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}

// ============================================================================
// Admin Audit Logs Page
// ============================================================================

export function AuditLogsPage() {
  const [items, setItems] = useState<AuditLogItem[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [actionKw, setActionKw] = useState('')
  const [userKw, setUserKw] = useState('')

  const load = (p = page) => {
    const sp = new URLSearchParams({ page: String(p), page_size: '20' })
    if (actionKw.trim()) sp.set('action', actionKw.trim())
    if (userKw.trim()) sp.set('username', userKw.trim())
    apiRequest<{ items: AuditLogItem[]; total: number }>(`/admin/audit-logs?${sp.toString()}`)
      .then((r) => {
        setItems(r.items || [])
        setTotal(r.total || 0)
      })
      .catch(() => {})
  }

  useEffect(() => {
    load(page)
  }, [page])

  const handleFilter = (e: React.FormEvent) => {
    e.preventDefault()
    setPage(1)
    load(1)
  }

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">管理员操作审计日志</h1>
        <p className="text-xs text-zinc-500 mt-0.5">追踪调账、改价、站点设置修改、卡密生成等敏感操作（共 {total} 条）</p>
      </div>

      <form onSubmit={handleFilter} className="flex flex-wrap items-center gap-2 rounded-lg border border-zinc-200 bg-white p-3">
        <Input
          className="w-44 h-8 text-xs"
          value={actionKw}
          onChange={(e) => setActionKw(e.target.value)}
          placeholder="操作动作 (如 topup)"
        />
        <Input
          className="w-40 h-8 text-xs"
          value={userKw}
          onChange={(e) => setUserKw(e.target.value)}
          placeholder="操作者用户名"
        />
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
                  <th className="px-4 py-2.5 font-medium">操作者</th>
                  <th className="px-4 py-2.5 font-medium">动作</th>
                  <th className="px-4 py-2.5 font-medium">目标</th>
                  <th className="px-4 py-2.5 font-medium">详情</th>
                  <th className="px-4 py-2.5 font-medium">来源 IP</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {items.length === 0 ? (
                  <tr><td colSpan={6} className="px-4 py-8 text-center text-zinc-400">暂无审计记录</td></tr>
                ) : (
                  items.map((it) => (
                    <tr key={it.id} className="hover:bg-zinc-50/50">
                      <td className="px-4 py-2.5 whitespace-nowrap text-zinc-500">{formatTime(it.created_at)}</td>
                      <td className="px-4 py-2.5 font-medium">{it.username || `#${it.user_id}`}</td>
                      <td className="px-4 py-2.5"><Badge variant="outline" className="font-mono">{it.action}</Badge></td>
                      <td className="px-4 py-2.5 font-mono text-zinc-600">{it.target_type} #{it.target_id}</td>
                      <td className="px-4 py-2.5 text-zinc-700">{it.detail || '—'}</td>
                      <td className="px-4 py-2.5 font-mono text-zinc-500">{it.client_ip}</td>
                    </tr>
                  ))
                )}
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
