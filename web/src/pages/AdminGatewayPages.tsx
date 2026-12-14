import React, { useEffect, useState } from 'react'
import { Plus, Pencil, Trash2, Link2, Activity, Play } from 'lucide-react'
import { OpenAPISpecEditor } from '../components/OpenAPISpecEditor'
import { RoutePlaygroundModal } from '../components/RoutePlaygroundModal'
import {
  apiRequest,
  type UpstreamItem,
  type RouteItem,
  type BindingItem,
  type UserGroup,
  type RateLimitRule,
} from '../lib/api'
import { formatMicro, toMicro } from '../lib/utils'
import {
  Button,
  Input,
  Textarea,
  Select,
  Label,
  Badge,
  Card,
  CardContent,
  Modal,
} from '../components/ui/primitives'

function safeJsonParse<T>(str: string, fallback: T): T {
  const trimmed = str.trim()
  if (!trimmed) return fallback
  return JSON.parse(trimmed) as T
}

function splitCsv(s: string): string[] {
  return s
    .split(',')
    .map((x) => x.trim())
    .filter(Boolean)
}

// ============================================================================
// Upstreams Page
// ============================================================================

export function UpstreamsPage() {
  const [items, setItems] = useState<UpstreamItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const [modalOpen, setModalOpen] = useState(false)
  const [editing, setEditing] = useState<UpstreamItem | null>(null)
  const [name, setName] = useState('')
  const [baseUrl, setBaseUrl] = useState('')
  const [authType, setAuthType] = useState('none')
  const [token, setToken] = useState('')
  const [headerName, setHeaderName] = useState('X-API-Key')
  const [queryName, setQueryName] = useState('api_key')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [varsJson, setVarsJson] = useState('')
  const [headersJson, setHeadersJson] = useState('')
  const [queryJson, setQueryJson] = useState('')
  const [timeoutMs, setTimeoutMs] = useState('15000')
  const [cbThreshold, setCbThreshold] = useState('5')
  const [rateLimitQps, setRateLimitQps] = useState('0')
  const [rateLimitRpm, setRateLimitRpm] = useState('0')
  const [rateLimitRpd, setRateLimitRpd] = useState('0')
  const [status, setStatus] = useState('1')
  const [saving, setSaving] = useState(false)
  const [formErr, setFormErr] = useState('')
  const [testingId, setTestingId] = useState<number | null>(null)
  const [testMap, setTestMap] = useState<Record<number, { ok: boolean; label: string }>>({})
  const handleTestUpstream = async (u: UpstreamItem) => {
    setTestingId(u.id)
    try {
      const res = await apiRequest<any>('/admin/upstreams/' + u.id + '/test', { method: 'POST', body: {} })
      const entry = {
        ok: !!res.ok,
        label: res.error ? ('失败: ' + String(res.error).slice(0, 28)) : ('HTTP ' + res.status_code + ' · ' + res.latency_ms + 'ms'),
      }
      setTestMap((prev) => ({ ...prev, [u.id]: entry }))
    } catch (e: any) {
      const entry = { ok: false, label: e.message || '探测异常' }
      setTestMap((prev) => ({ ...prev, [u.id]: entry }))
    } finally {
      setTestingId(null)
    }
  }

  const load = async () => {
    setLoading(true)
    setError('')
    try {
      const res = await apiRequest<{ items: UpstreamItem[] }>('/admin/upstreams')
      setItems(res.items || [])
    } catch (err: any) {
      setError(err.message || '加载失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const openCreate = () => {
    setEditing(null)
    setName('')
    setBaseUrl('https://')
    setAuthType('none')
    setToken('')
    setHeaderName('X-API-Key')
    setQueryName('api_key')
    setUsername('')
    setPassword('')
    setVarsJson('')
    setHeadersJson('')
    setQueryJson('')
    setTimeoutMs('15000')
    setCbThreshold('5')
    setRateLimitQps('0')
    setRateLimitRpm('0')
    setRateLimitRpd('0')
    setStatus('1')
    setFormErr('')
    setModalOpen(true)
  }

  const openEdit = (u: UpstreamItem) => {
    setEditing(u)
    setName(u.name)
    setBaseUrl(u.base_url)
    setAuthType(u.auth_type || 'none')
    setToken(u.auth_config?.token || '')
    setHeaderName(u.auth_config?.header_name || 'X-API-Key')
    setQueryName(u.auth_config?.query_name || 'api_key')
    setUsername(u.auth_config?.username || '')
    setPassword(u.auth_config?.password || '')
    setVarsJson(
      u.auth_config?.vars && Object.keys(u.auth_config.vars).length > 0
        ? JSON.stringify(u.auth_config.vars, null, 2)
        : ''
    )
    setHeadersJson(
      u.default_headers && Object.keys(u.default_headers).length > 0
        ? JSON.stringify(u.default_headers, null, 2)
        : ''
    )
    setQueryJson(
      u.default_query && Object.keys(u.default_query).length > 0
        ? JSON.stringify(u.default_query, null, 2)
        : ''
    )
    setTimeoutMs(String(u.timeout_ms || 15000))
    setCbThreshold(String(u.cb_fail_threshold || 5))
    setRateLimitQps(String(u.rate_limit_qps || 0))
    setRateLimitRpm(String(u.rate_limit_rpm || 0))
    setRateLimitRpd(String(u.rate_limit_rpd || 0))
    setStatus(String(u.status ?? 1))
    setFormErr('')
    setModalOpen(true)
  }

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault()
    setFormErr('')
    setSaving(true)
    try {
      const vars = safeJsonParse<Record<string, string>>(varsJson, {})
      const default_headers = safeJsonParse<Record<string, string>>(headersJson, {})
      const default_query = safeJsonParse<Record<string, string>>(queryJson, {})

      const payload = {
        name: name.trim(),
        base_url: baseUrl.trim(),
        auth_type: authType,
        auth_config: {
          token: token || undefined,
          header_name: authType === 'header' ? headerName : undefined,
          query_name: authType === 'query' ? queryName : undefined,
          username: authType === 'basic' ? username : undefined,
          password: authType === 'basic' ? password : undefined,
          vars: Object.keys(vars).length > 0 ? vars : undefined,
        },
        default_headers: Object.keys(default_headers).length > 0 ? default_headers : null,
        default_query: Object.keys(default_query).length > 0 ? default_query : null,
        timeout_ms: parseInt(timeoutMs, 10) || 15000,
        cb_fail_threshold: parseInt(cbThreshold, 10) || 5,
        rate_limit_qps: Math.max(0, parseInt(rateLimitQps, 10) || 0),
        rate_limit_rpm: Math.max(0, parseInt(rateLimitRpm, 10) || 0),
        rate_limit_rpd: Math.max(0, parseInt(rateLimitRpd, 10) || 0),
        status: parseInt(status, 10),
      }

      if (editing) {
        await apiRequest(`/admin/upstreams/${editing.id}`, { method: 'PUT', body: payload })
      } else {
        await apiRequest('/admin/upstreams', { method: 'POST', body: payload })
      }
      setModalOpen(false)
      load()
    } catch (err: any) {
      setFormErr(err.message || '保存失败（请检查 JSON 格式）')
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = async (u: UpstreamItem) => {
    if (!confirm(`确定删除上游 "${u.name}" 吗？`)) return
    try {
      await apiRequest(`/admin/upstreams/${u.id}`, { method: 'DELETE' })
      load()
    } catch (err: any) {
      alert(err.message || '删除失败')
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">上游服务管理</h1>
          <p className="text-xs text-zinc-500 mt-0.5">配置下游实际 API 源站、鉴权凭据、超时与熔断阈值</p>
        </div>
        <Button onClick={openCreate}>
          <Plus className="h-4 w-4" /> 新建上游
        </Button>
      </div>

      {error && <div className="rounded-md border border-zinc-300 bg-zinc-50 px-3 py-2 text-xs">{error}</div>}

      <Card>
        <CardContent className="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-zinc-200 text-left text-xs text-zinc-500">
                  <th className="px-4 py-3 font-medium">ID / 名称</th>
                  <th className="px-4 py-3 font-medium">Base URL</th>
                  <th className="px-4 py-3 font-medium">鉴权方式</th>
                  <th className="px-4 py-3 font-medium">超时 / 熔断 / 全局限流</th>
                  <th className="px-4 py-3 font-medium">状态</th>
                  <th className="px-4 py-3 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {loading ? (
                  <tr>
                    <td colSpan={6} className="px-4 py-8 text-center text-xs text-zinc-400">加载中...</td>
                  </tr>
                ) : items.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="px-4 py-8 text-center text-xs text-zinc-400">暂无上游服务</td>
                  </tr>
                ) : (
                  items.map((u) => (
                    <tr key={u.id} className="hover:bg-zinc-50/60">
                      <td className="px-4 py-3">
                        <div className="font-medium text-zinc-950">{u.name}</div>
                        <div className="text-xs text-zinc-400">#{u.id}</div>
                      </td>
                      <td className="px-4 py-3 font-mono text-xs text-zinc-700">{u.base_url}</td>
                      <td className="px-4 py-3">
                        <Badge variant="outline">{u.auth_type || 'none'}</Badge>
                      </td>
                      <td className="px-4 py-3 text-xs text-zinc-600">
                        <div>{u.timeout_ms}ms / {u.cb_fail_threshold}次</div>
                        {((u.rate_limit_qps ?? 0) + (u.rate_limit_rpm ?? 0) + (u.rate_limit_rpd ?? 0)) > 0 ? (
                          <div className="mt-0.5 font-mono text-[11px] text-zinc-500">
                            限流: {[
                              u.rate_limit_qps ? (u.rate_limit_qps + ' QPS') : '',
                              u.rate_limit_rpm ? (u.rate_limit_rpm + ' RPM') : '',
                              u.rate_limit_rpd ? (u.rate_limit_rpd + ' RPD') : '',
                            ].filter(Boolean).join(' · ')}
                          </div>
                        ) : (
                          <div className="mt-0.5 text-[11px] text-zinc-400">全局不限流</div>
                        )}
                      </td>
                      <td className="px-4 py-3">
                        <Badge variant={u.status === 1 ? 'default' : 'secondary'}>
                          {u.status === 1 ? '启用' : '停用'}
                        </Badge>
                      </td>
                      <td className="px-4 py-3 text-right space-x-1.5 whitespace-nowrap">
                        {testMap[u.id] && (
                          <Badge variant={testMap[u.id].ok ? 'outline' : 'secondary'} className="mr-1 font-mono text-[10px]">
                            {testMap[u.id].label}
                          </Badge>
                        )}
                        <Button variant="outline" size="sm" disabled={testingId === u.id} onClick={() => handleTestUpstream(u)}>
                          <Activity className="h-3.5 w-3.5" /> {testingId === u.id ? '探测中' : '测活'}
                        </Button>
                        <Button variant="ghost" size="icon" onClick={() => openEdit(u)} title="编辑">
                          <Pencil className="h-3.5 w-3.5" />
                        </Button>
                        <Button variant="ghost" size="icon" onClick={() => handleDelete(u)} title="删除">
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

      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        title={editing ? `编辑上游 #${editing.id}` : '新建上游服务'}
        description="修改保存后网关路由快照将自动热更新"
        maxWidth="max-w-xl"
      >
        <form onSubmit={handleSave} className="space-y-5">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1">
              <Label>名称</Label>
              <Input value={name} onChange={(e) => setName(e.target.value)} required placeholder="例如：高德地图源站" />
            </div>
            <div className="space-y-1">
              <Label>状态</Label>
              <Select value={status} onChange={(e) => setStatus(e.target.value)}>
                <option value="1">启用</option>
                <option value="0">停用</option>
              </Select>
            </div>
          </div>

          <div className="space-y-1">
            <Label>Base URL</Label>
            <Input value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} required placeholder="https://api.example.com" />
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div className="space-y-1">
              <Label>鉴权方式</Label>
              <Select value={authType} onChange={(e) => setAuthType(e.target.value)}>
                <option value="none">无 (none)</option>
                <option value="bearer">Bearer Token</option>
                <option value="header">自定义 Header</option>
                <option value="query">Query 参数</option>
                <option value="basic">Basic Auth</option>
              </Select>
            </div>
            <div className="space-y-1">
              <Label>超时 (ms)</Label>
              <Input type="number" value={timeoutMs} onChange={(e) => setTimeoutMs(e.target.value)} />
            </div>
            <div className="space-y-1">
              <Label>熔断失败阈值</Label>
              <Input type="number" value={cbThreshold} onChange={(e) => setCbThreshold(e.target.value)} />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div className="space-y-1">
              <Label>全局 QPS (0 不限)</Label>
              <Input type="number" min={0} value={rateLimitQps} onChange={(e) => setRateLimitQps(e.target.value)} />
            </div>
            <div className="space-y-1">
              <Label>全局 RPM (0 不限)</Label>
              <Input type="number" min={0} value={rateLimitRpm} onChange={(e) => setRateLimitRpm(e.target.value)} />
            </div>
            <div className="space-y-1">
              <Label>全局 RPD / 日 (0 不限)</Label>
              <Input type="number" min={0} value={rateLimitRpd} onChange={(e) => setRateLimitRpd(e.target.value)} />
            </div>
          </div>

          {(authType === 'bearer' || authType === 'header' || authType === 'query') && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              {authType === 'header' && (
                <div className="space-y-1">
                  <Label>Header 名称</Label>
                  <Input value={headerName} onChange={(e) => setHeaderName(e.target.value)} />
                </div>
              )}
              {authType === 'query' && (
                <div className="space-y-1">
                  <Label>Query 参数名</Label>
                  <Input value={queryName} onChange={(e) => setQueryName(e.target.value)} />
                </div>
              )}
              <div className={authType === 'bearer' ? 'col-span-2 space-y-1' : 'space-y-1'}>
                <Label>凭据 / Token (可在改写中用 $&#123;upstream.token&#125; 引用)</Label>
                <Input value={token} onChange={(e) => setToken(e.target.value)} placeholder="sk-..." />
              </div>
            </div>
          )}

          {authType === 'basic' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-1">
                <Label>Username</Label>
                <Input value={username} onChange={(e) => setUsername(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label>Password</Label>
                <Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} />
              </div>
            </div>
          )}

          <div className="space-y-1">
            <Label>扩展变量 JSON (可选，供 $&#123;upstream.xxx&#125; 引用)</Label>
            <Textarea rows={2} value={varsJson} onChange={(e) => setVarsJson(e.target.value)} placeholder='{"app_id": "12345"}' />
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1">
              <Label>默认附加 Headers JSON (可选)</Label>
              <Textarea rows={2} value={headersJson} onChange={(e) => setHeadersJson(e.target.value)} placeholder='{"X-Source": "gw"}' />
            </div>
            <div className="space-y-1">
              <Label>默认附加 Query JSON (可选)</Label>
              <Textarea rows={2} value={queryJson} onChange={(e) => setQueryJson(e.target.value)} placeholder='{"format": "json"}' />
            </div>
          </div>

          {formErr && <p className="text-xs text-zinc-900 bg-zinc-100 rounded-md px-3 py-2">{formErr}</p>}

          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => setModalOpen(false)}>取消</Button>
            <Button type="submit" disabled={saving}>{saving ? '保存中...' : '保存'}</Button>
          </div>
        </form>
      </Modal>
    </div>
  )
}

// ============================================================================
// Routes & Bindings Page
// ============================================================================

export function RoutesPage({ currencySymbol }: { currencySymbol: string }) {
  const [routes, setRoutes] = useState<RouteItem[]>([])
  const [upstreams, setUpstreams] = useState<UpstreamItem[]>([])
  const [groups, setGroups] = useState<UserGroup[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  // Route modal state
  const [routeModalOpen, setRouteModalOpen] = useState(false)
  const [editingRoute, setEditingRoute] = useState<RouteItem | null>(null)
  const [rName, setRName] = useState('')
  const [rPath, setRPath] = useState('/v1/')
  const [rMethods, setRMethods] = useState('')
  const [rRequireAuth, setRRequireAuth] = useState(true)
  const [rBillMode, setRBillMode] = useState('per_success')
  const [rPriceYuan, setRPriceYuan] = useState('0.01')
  const [rHttpStatus, setRHttpStatus] = useState('200')
  const [rJsonPath, setRJsonPath] = useState('')
  const [rJsonOp, setRJsonOp] = useState('eq')
  const [rJsonVal, setRJsonVal] = useState('')
  const [rRpm, setRRpm] = useState('0')
  const [rQps, setRQps] = useState('0')
  const [rRpd, setRRpd] = useState('0')
  const [rGroupLimits, setRGroupLimits] = useState<Record<string, { qps: string; rpm: string; rpd: string }>>({})
  const [rDesc, setRDesc] = useState('')
  const [rStatus, setRStatus] = useState('1')
  const [rOpenAPISpec, setROpenAPISpec] = useState<Record<string, unknown> | undefined>(undefined)
  const [rModalTab, setRModalTab] = useState<'basic' | 'openapi'>('basic')
  const [rSaving, setRSaving] = useState(false)
  const [rErr, setRErr] = useState('')

  // Bindings modal state
  const [bindModalRoute, setBindModalRoute] = useState<RouteItem | null>(null)
  const [playgroundRoute, setPlaygroundRoute] = useState<RouteItem | null>(null)
  const [bindings, setBindings] = useState<BindingItem[]>([])
  const [bindLoading, setBindLoading] = useState(false)
  const [editingBinding, setEditingBinding] = useState<BindingItem | null>(null)
  const [bUpstreamId, setBUpstreamId] = useState('')
  const [bPriority, setBPriority] = useState('10')
  const [bWeight, setBWeight] = useState('100')
  const [bCostYuan, setBCostYuan] = useState('0')
  const [bStatus, setBStatus] = useState('1')
  const [bPathMode, setBPathMode] = useState('replace')
  const [bPathTarget, setBPathTarget] = useState('')
  const [bStripPrefix, setBStripPrefix] = useState('')
  const [bHdrPassAll, setBHdrPassAll] = useState(true)
  const [bHdrDrop, setBHdrDrop] = useState('Authorization')
  const [bHdrSetJson, setBHdrSetJson] = useState('')
  const [bHdrRenameJson, setBHdrRenameJson] = useState('')
  const [bQryPassAll, setBQryPassAll] = useState(true)
  const [bQryDrop, setBQryDrop] = useState('')
  const [bQrySetJson, setBQrySetJson] = useState('')
  const [bQryRenameJson, setBQryRenameJson] = useState('')
  const [bSaving, setBSaving] = useState(false)
  const [bErr, setBErr] = useState('')

  const loadAll = async () => {
    setLoading(true)
    setError('')
    try {
      const [rRes, uRes, gRes] = await Promise.all([
        apiRequest<{ items: RouteItem[] }>('/admin/routes'),
        apiRequest<{ items: UpstreamItem[] }>('/admin/upstreams'),
        apiRequest<{ items: UserGroup[] }>('/admin/groups'),
      ])
      setRoutes(rRes.items || [])
      setUpstreams(uRes.items || [])
      setGroups(gRes.items || [])
    } catch (err: any) {
      setError(err.message || '加载失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadAll()
  }, [])

  const openCreateRoute = () => {
    setEditingRoute(null)
    setRName('')
    setRPath('/v1/')
    setRMethods('')
    setRRequireAuth(true)
    setRBillMode('per_success')
    setRPriceYuan('0.01')
    setRHttpStatus('200')
    setRJsonPath('')
    setRJsonOp('eq')
    setRJsonVal('')
    setRRpm('0')
    setRQps('0')
    setRRpd('0')
    setRGroupLimits({})
    setRDesc('')
    setRStatus('1')
    setROpenAPISpec(undefined)
    setRModalTab('basic')
    setRErr('')
    setRouteModalOpen(true)
  }

  const openEditRoute = (r: RouteItem) => {
    setEditingRoute(r)
    setRName(r.name)
    setRPath(r.path)
    setRMethods((r.methods || []).join(', '))
    setRRequireAuth(r.require_auth)
    setRBillMode(r.billing_spec?.mode || 'free')
    setRPriceYuan(formatMicro(r.billing_spec?.price_micro || 0))
    setRHttpStatus((r.billing_spec?.charge_condition?.http_status || []).join(', '))
    const jm = r.billing_spec?.charge_condition?.json_match
    setRJsonPath(jm?.path || '')
    setRJsonOp(jm?.operator || 'eq')
    setRJsonVal(jm?.value !== undefined ? String(jm.value) : '')
    setRRpm(String(r.rate_limit_rpm || 0))
    setRQps(String(r.rate_limit_qps || 0))
    setRRpd(String(r.rate_limit_rpd || 0))
    const glMap: Record<string, { qps: string; rpm: string; rpd: string }> = {}
    if (r.group_limits) {
      for (const [gid, rule] of Object.entries(r.group_limits)) {
        glMap[gid] = {
          qps: rule?.qps ? String(rule.qps) : '',
          rpm: rule?.rpm ? String(rule.rpm) : '',
          rpd: rule?.rpd ? String(rule.rpd) : '',
        }
      }
    }
    setRGroupLimits(glMap)
    setRDesc(r.description || '')
    setRStatus(String(r.status ?? 1))
    setROpenAPISpec(r.openapi_spec ? (r.openapi_spec as Record<string, unknown>) : undefined)
    setRModalTab('basic')
    setRErr('')
    setRouteModalOpen(true)
  }

  const handleSaveRoute = async (e: React.FormEvent) => {
    e.preventDefault()
    setRErr('')
    setRSaving(true)
    try {
      const methods = splitCsv(rMethods).map((m) => m.toUpperCase())
      const httpStatus = splitCsv(rHttpStatus)
        .map((x) => parseInt(x, 10))
        .filter((n) => !Number.isNaN(n))

      let jsonMatch: any = null
      if (rJsonPath.trim()) {
        let parsedVal: any = rJsonVal.trim()
        if (parsedVal === 'true') parsedVal = true
        else if (parsedVal === 'false') parsedVal = false
        else if (parsedVal !== '' && !Number.isNaN(Number(parsedVal))) parsedVal = Number(parsedVal)
        jsonMatch = {
          path: rJsonPath.trim(),
          operator: rJsonOp,
          value: rJsonOp === 'exists' ? undefined : parsedVal,
        }
      }

      const payload = {
        name: rName.trim(),
        path: rPath.trim(),
        methods: methods.length > 0 ? methods : null,
        require_auth: rRequireAuth,
        billing_spec: {
          mode: rBillMode,
          price_micro: toMicro(rPriceYuan),
          charge_condition: {
            http_status: httpStatus.length > 0 ? httpStatus : undefined,
            json_match: jsonMatch,
          },
        },
        rate_limit_rpm: parseInt(rRpm, 10) || 0,
        rate_limit_qps: parseInt(rQps, 10) || 0,
        rate_limit_rpd: parseInt(rRpd, 10) || 0,
        group_limits: (() => {
          const out: Record<string, RateLimitRule> = {}
          for (const [gid, vals] of Object.entries(rGroupLimits)) {
            const qps = parseInt(vals.qps, 10) || 0
            const rpm = parseInt(vals.rpm, 10) || 0
            const rpd = parseInt(vals.rpd, 10) || 0
            if (qps > 0 || rpm > 0 || rpd > 0) {
              out[gid] = { qps, rpm, rpd }
            }
          }
          return Object.keys(out).length > 0 ? out : null
        })(),
        description: rDesc.trim(),
        openapi_spec: rOpenAPISpec ?? null,
        status: parseInt(rStatus, 10),
      }

      if (editingRoute) {
        await apiRequest(`/admin/routes/${editingRoute.id}`, { method: 'PUT', body: payload })
      } else {
        await apiRequest('/admin/routes', { method: 'POST', body: payload })
      }
      setRouteModalOpen(false)
      loadAll()
    } catch (err: any) {
      setRErr(err.message || '保存失败')
    } finally {
      setRSaving(false)
    }
  }

  const handleDeleteRoute = async (r: RouteItem) => {
    if (!confirm(`确定删除路由 "${r.name}" (${r.path}) 吗？`)) return
    try {
      await apiRequest(`/admin/routes/${r.id}`, { method: 'DELETE' })
      loadAll()
    } catch (err: any) {
      alert(err.message || '删除失败')
    }
  }

  // Bindings management
  const resetBindingForm = (firstUpstreamId?: number) => {
    setEditingBinding(null)
    setBUpstreamId(firstUpstreamId ? String(firstUpstreamId) : upstreams[0] ? String(upstreams[0].id) : '')
    setBPriority('10')
    setBWeight('100')
    setBCostYuan('0')
    setBStatus('1')
    setBPathMode('passthrough')
    setBPathTarget('')
    setBStripPrefix('')
    setBHdrPassAll(true)
    setBHdrDrop('Authorization')
    setBHdrSetJson('')
    setBHdrRenameJson('')
    setBQryPassAll(true)
    setBQryDrop('')
    setBQrySetJson('')
    setBQryRenameJson('')
    setBErr('')
  }

  const openBindings = async (r: RouteItem) => {
    setBindModalRoute(r)
    resetBindingForm()
    setBindLoading(true)
    try {
      const res = await apiRequest<{ items: BindingItem[] }>(`/admin/routes/${r.id}/bindings`)
      setBindings(res.items || [])
    } catch (err: any) {
      setBErr(err.message || '加载绑定失败')
    } finally {
      setBindLoading(false)
    }
  }

  const loadBindingsForCurrent = async () => {
    if (!bindModalRoute) return
    const res = await apiRequest<{ items: BindingItem[] }>(`/admin/routes/${bindModalRoute.id}/bindings`)
    setBindings(res.items || [])
  }

  const startEditBinding = (b: BindingItem) => {
    setEditingBinding(b)
    setBUpstreamId(String(b.upstream_id))
    setBPriority(String(b.priority))
    setBWeight(String(b.weight))
    setBCostYuan(formatMicro(b.cost_price || 0))
    setBStatus(String(b.status ?? 1))
    const ts = b.transform_spec
    setBPathMode(ts?.path_rewrite?.mode || 'passthrough')
    setBPathTarget(ts?.path_rewrite?.target || '')
    setBStripPrefix(ts?.path_rewrite?.strip_prefix || '')
    setBHdrPassAll(ts?.headers?.passthrough_all ?? true)
    setBHdrDrop((ts?.headers?.drop || []).join(', '))
    setBHdrSetJson(ts?.headers?.set && Object.keys(ts.headers.set).length ? JSON.stringify(ts.headers.set, null, 2) : '')
    setBHdrRenameJson(ts?.headers?.rename && Object.keys(ts.headers.rename).length ? JSON.stringify(ts.headers.rename, null, 2) : '')
    setBQryPassAll(ts?.query?.passthrough_all ?? true)
    setBQryDrop((ts?.query?.drop || []).join(', '))
    setBQrySetJson(ts?.query?.set && Object.keys(ts.query.set).length ? JSON.stringify(ts.query.set, null, 2) : '')
    setBQryRenameJson(ts?.query?.rename && Object.keys(ts.query.rename).length ? JSON.stringify(ts.query.rename, null, 2) : '')
    setBErr('')
  }

  const handleSaveBinding = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!bindModalRoute) return
    setBErr('')
    setBSaving(true)
    try {
      const uid = parseInt(bUpstreamId, 10)
      if (!uid) throw new Error('请选择上游服务')

      const hdrSet = safeJsonParse<Record<string, string>>(bHdrSetJson, {})
      const hdrRename = safeJsonParse<Record<string, string>>(bHdrRenameJson, {})
      const qrySet = safeJsonParse<Record<string, string>>(bQrySetJson, {})
      const qryRename = safeJsonParse<Record<string, string>>(bQryRenameJson, {})

      const payload = {
        upstream_id: uid,
        priority: parseInt(bPriority, 10) || 10,
        weight: parseInt(bWeight, 10) || 100,
        cost_price: toMicro(bCostYuan),
        status: parseInt(bStatus, 10),
        transform_spec: {
          path_rewrite: {
            mode: bPathMode,
            target: bPathTarget.trim(),
            strip_prefix: bStripPrefix.trim() || undefined,
          },
          headers: {
            passthrough_all: bHdrPassAll,
            drop: splitCsv(bHdrDrop),
            set: Object.keys(hdrSet).length ? hdrSet : undefined,
            rename: Object.keys(hdrRename).length ? hdrRename : undefined,
          },
          query: {
            passthrough_all: bQryPassAll,
            drop: splitCsv(bQryDrop),
            set: Object.keys(qrySet).length ? qrySet : undefined,
            rename: Object.keys(qryRename).length ? qryRename : undefined,
          },
        },
      }

      if (editingBinding) {
        await apiRequest(`/admin/bindings/${editingBinding.id}`, { method: 'PUT', body: payload })
      } else {
        await apiRequest(`/admin/routes/${bindModalRoute.id}/bindings`, { method: 'POST', body: payload })
      }
      resetBindingForm()
      await loadBindingsForCurrent()
    } catch (err: any) {
      setBErr(err.message || '保存绑定失败')
    } finally {
      setBSaving(false)
    }
  }

  const handleDeleteBinding = async (b: BindingItem) => {
    if (!confirm(`确定移除绑定 #${b.id} 吗？`)) return
    try {
      await apiRequest(`/admin/bindings/${b.id}`, { method: 'DELETE' })
      await loadBindingsForCurrent()
    } catch (err: any) {
      alert(err.message || '删除失败')
    }
  }

  const upstreamName = (id: number) => upstreams.find((u) => u.id === id)?.name || `#${id}`

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">路由与改写映射</h1>
          <p className="text-xs text-zinc-500 mt-0.5">定义网关对外 Path、计费策略，并绑定一个或多个上游源站与改写规则</p>
        </div>
        <Button onClick={openCreateRoute}>
          <Plus className="h-4 w-4" /> 新建路由
        </Button>
      </div>

      {error && <div className="rounded-md border border-zinc-300 bg-zinc-50 px-3 py-2 text-xs">{error}</div>}

      <Card>
        <CardContent className="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-zinc-200 text-left text-xs text-zinc-500">
                  <th className="px-4 py-3 font-medium">路由名称 / Path</th>
                  <th className="px-4 py-3 font-medium">方法</th>
                  <th className="px-4 py-3 font-medium">鉴权 / 计费</th>
                  <th className="px-4 py-3 font-medium">单价</th>
                  <th className="px-4 py-3 font-medium">状态</th>
                  <th className="px-4 py-3 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {loading ? (
                  <tr>
                    <td colSpan={6} className="px-4 py-8 text-center text-xs text-zinc-400">加载中...</td>
                  </tr>
                ) : routes.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="px-4 py-8 text-center text-xs text-zinc-400">暂无路由</td>
                  </tr>
                ) : (
                  routes.map((r) => (
                    <tr key={r.id} className="hover:bg-zinc-50/60">
                      <td className="px-4 py-3">
                        <div className="font-medium text-zinc-950">{r.name}</div>
                        <div className="font-mono text-xs text-zinc-500">{r.path}</div>
                      </td>
                      <td className="px-4 py-3 text-xs font-mono">
                        {r.methods && r.methods.length > 0 ? r.methods.join(', ') : 'ALL'}
                      </td>
                      <td className="px-4 py-3 space-x-1">
                        <Badge variant="outline">{r.require_auth ? '需 Key' : '公开'}</Badge>
                        <Badge variant="secondary">{r.billing_spec?.mode || 'free'}</Badge>
                      </td>
                      <td className="px-4 py-3 font-mono text-xs">
                        {currencySymbol}{formatMicro(r.billing_spec?.price_micro || 0)}
                      </td>
                      <td className="px-4 py-3">
                        <Badge variant={r.status === 1 ? 'default' : 'secondary'}>
                          {r.status === 1 ? '启用' : '停用'}
                        </Badge>
                      </td>
                      <td className="px-4 py-3 text-right space-x-1 whitespace-nowrap">
                        <Button variant="outline" size="sm" onClick={() => setPlaygroundRoute(r)}>
                          <Play className="h-3.5 w-3.5" /> 调试
                        </Button>
                        <Button variant="outline" size="sm" onClick={() => openBindings(r)}>
                          <Link2 className="h-3.5 w-3.5" /> 上游绑定
                        </Button>
                        <Button variant="ghost" size="icon" onClick={() => openEditRoute(r)} title="编辑">
                          <Pencil className="h-3.5 w-3.5" />
                        </Button>
                        <Button variant="ghost" size="icon" onClick={() => handleDeleteRoute(r)} title="删除">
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

      <RoutePlaygroundModal route={playgroundRoute} onClose={() => setPlaygroundRoute(null)} />

      {/* Route Create/Edit Modal */}
      <Modal
        open={routeModalOpen}
        onClose={() => setRouteModalOpen(false)}
        title={editingRoute ? `编辑路由 #${editingRoute.id}` : '新建网关路由'}
        description="支持静态路径、:param 路径参数与 *wildcard 通配符，可配置 OpenAPI 3.0 接口文档"
        maxWidth="max-w-2xl"
      >
        <form onSubmit={handleSaveRoute} className="space-y-5">
          <div className="flex items-center gap-1 border-b border-zinc-200 pb-2">
            <button
              type="button"
              onClick={() => setRModalTab('basic')}
              className={
                'rounded-md px-3 py-1.5 text-xs font-medium transition-colors ' +
                (rModalTab === 'basic'
                  ? 'bg-zinc-900 text-white'
                  : 'text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900')
              }
            >
              基础与计费
            </button>
            <button
              type="button"
              onClick={() => setRModalTab('openapi')}
              className={
                'inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors ' +
                (rModalTab === 'openapi'
                  ? 'bg-zinc-900 text-white'
                  : 'text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900')
              }
            >
              OpenAPI 文档
              {rOpenAPISpec ? (
                <span className="inline-block h-1.5 w-1.5 rounded-full bg-emerald-500" />
              ) : null}
            </button>
          </div>

          <div className={rModalTab === 'basic' ? 'space-y-5' : 'hidden'}>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1">
              <Label>路由名称</Label>
              <Input value={rName} onChange={(e) => setRName(e.target.value)} required placeholder="例如：天气查询 API" />
            </div>
            <div className="space-y-1">
              <Label>状态</Label>
              <Select value={rStatus} onChange={(e) => setRStatus(e.target.value)}>
                <option value="1">启用</option>
                <option value="0">停用</option>
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div className="col-span-2 space-y-1">
              <Label>网关 Path</Label>
              <Input value={rPath} onChange={(e) => setRPath(e.target.value)} required placeholder="/v1/weather/:city" />
            </div>
            <div className="space-y-1">
              <Label>HTTP Methods (留空为全部)</Label>
              <Input value={rMethods} onChange={(e) => setRMethods(e.target.value)} placeholder="GET, POST" />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div className="space-y-1">
              <Label>计费模式</Label>
              <Select value={rBillMode} onChange={(e) => setRBillMode(e.target.value)}>
                <option value="free">免费 (free)</option>
                <option value="per_call">按次计费 (per_call)</option>
                <option value="per_success">按成功计费 (per_success)</option>
              </Select>
            </div>
            <div className="space-y-1">
              <Label>单次价格 ({currencySymbol})</Label>
              <Input value={rPriceYuan} onChange={(e) => setRPriceYuan(e.target.value)} placeholder="0.01" />
            </div>
            <div className="space-y-1">
              <Label>需 API Key 鉴权</Label>
              <Select value={rRequireAuth ? '1' : '0'} onChange={(e) => setRRequireAuth(e.target.value === '1')}>
                <option value="1">是（默认）</option>
                <option value="0">否（公开接口）</option>
              </Select>
            </div>
          </div>

          {rBillMode === 'per_success' && (
            <div className="rounded-md border border-zinc-200 bg-zinc-50/70 p-3 space-y-3">
              <div className="text-xs font-medium text-zinc-700">成功计费判定条件 (不满足则自动退款)</div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div className="space-y-1">
                  <Label>成功 HTTP 状态码 (逗号分隔)</Label>
                  <Input value={rHttpStatus} onChange={(e) => setRHttpStatus(e.target.value)} placeholder="200, 201" />
                </div>
                <div className="space-y-1">
                  <Label>JSON 业务字段路径 (gjson, 可选)</Label>
                  <Input value={rJsonPath} onChange={(e) => setRJsonPath(e.target.value)} placeholder="code 或 data.ok" />
                </div>
              </div>
              {rJsonPath.trim() && (
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                  <div className="space-y-1">
                    <Label>匹配操作符</Label>
                    <Select value={rJsonOp} onChange={(e) => setRJsonOp(e.target.value)}>
                      <option value="eq">等于 (eq)</option>
                      <option value="ne">不等于 (ne)</option>
                      <option value="exists">存在 (exists)</option>
                    </Select>
                  </div>
                  <div className="space-y-1">
                    <Label>期望值</Label>
                    <Input value={rJsonVal} onChange={(e) => setRJsonVal(e.target.value)} placeholder="0 或 true" />
                  </div>
                </div>
              )}
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div className="space-y-1">
              <Label>默认 QPS (0 不限)</Label>
              <Input type="number" min={0} value={rQps} onChange={(e) => setRQps(e.target.value)} />
            </div>
            <div className="space-y-1">
              <Label>默认 RPM (0 不限)</Label>
              <Input type="number" min={0} value={rRpm} onChange={(e) => setRRpm(e.target.value)} />
            </div>
            <div className="space-y-1">
              <Label>默认 RPD / 日 (0 不限)</Label>
              <Input type="number" min={0} value={rRpd} onChange={(e) => setRRpd(e.target.value)} />
            </div>
          </div>

          {groups.length > 0 && (
            <div className="rounded-md border border-zinc-200 bg-zinc-50/50 p-3 space-y-2">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <span className="text-xs font-medium text-zinc-800">各分组专属限额（按用户生效，留空或 0 不限制）</span>
              </div>
              <div className="overflow-x-auto">
                <table className="w-full text-xs" style={{ minWidth: '420px' }}>
                  <thead>
                    <tr className="text-left text-zinc-500 border-b border-zinc-200">
                      <th className="py-2 pr-3 font-medium">用户分组</th>
                      <th className="py-2 px-1.5 font-medium">QPS</th>
                      <th className="py-2 px-1.5 font-medium">RPM</th>
                      <th className="py-2 pl-1.5 font-medium">RPD (每日)</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-zinc-100">
                    {groups.map((g) => {
                      const gid = String(g.id)
                      const cur = rGroupLimits[gid] || { qps: '', rpm: '', rpd: '' }
                      const updateField = (field: 'qps' | 'rpm' | 'rpd', val: string) => {
                        setRGroupLimits((prev) => ({
                          ...prev,
                          [gid]: { ...cur, [field]: val },
                        }))
                      }
                      return (
                        <tr key={g.id}>
                          <td className="py-2 pr-3 font-medium text-zinc-800 whitespace-nowrap">
                            {g.name} <span className="text-zinc-400 font-normal">#{g.id}</span>
                          </td>
                          <td className="py-2 px-1.5">
                            <Input
                              type="number"
                              min={0}
                              className="h-7 text-xs"
                              placeholder="不限"
                              value={cur.qps}
                              onChange={(e) => updateField('qps', e.target.value)}
                            />
                          </td>
                          <td className="py-2 px-1.5">
                            <Input
                              type="number"
                              min={0}
                              className="h-7 text-xs"
                              placeholder="不限"
                              value={cur.rpm}
                              onChange={(e) => updateField('rpm', e.target.value)}
                            />
                          </td>
                          <td className="py-2 pl-1.5">
                            <Input
                              type="number"
                              min={0}
                              className="h-7 text-xs"
                              placeholder="不限"
                              value={cur.rpd}
                              onChange={(e) => updateField('rpd', e.target.value)}
                            />
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          <div className="space-y-1">
            <Label>接口说明 (展示在用户 API 目录中)</Label>
            <Input value={rDesc} onChange={(e) => setRDesc(e.target.value)} placeholder="简短描述该接口的功能与用途" />
          </div>
          </div>

          {rModalTab === 'openapi' ? (
            <OpenAPISpecEditor
              value={rOpenAPISpec}
              onChange={setROpenAPISpec}
              routePath={rPath}
            />
          ) : null}

          {rErr && <p className="text-xs text-zinc-900 bg-zinc-100 rounded-md px-3 py-2">{rErr}</p>}

          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => setRouteModalOpen(false)}>取消</Button>
            <Button type="submit" disabled={rSaving}>{rSaving ? '保存中...' : '保存'}</Button>
          </div>
        </form>
      </Modal>

      {/* Bindings Manager Modal */}
      <Modal
        open={!!bindModalRoute}
        onClose={() => setBindModalRoute(null)}
        title={bindModalRoute ? `上游绑定与改写规则 — ${bindModalRoute.name}` : ''}
        description={bindModalRoute ? `网关路径: ${bindModalRoute.path}（按 Priority 降序 + Weight 加权调度）` : ''}
        maxWidth="max-w-3xl"
      >
        <div className="space-y-5">
          {/* Existing Bindings List */}
          <div className="rounded-md border border-zinc-200 overflow-x-auto">
            <table className="w-full text-xs">
              <thead>
                <tr className="border-b border-zinc-200 bg-zinc-50 text-left text-zinc-500">
                  <th className="px-4 py-3 font-medium">上游</th>
                  <th className="px-4 py-3 font-medium">优先级 / 权重</th>
                  <th className="px-4 py-3 font-medium">路径改写</th>
                  <th className="px-4 py-3 font-medium">状态</th>
                  <th className="px-4 py-3 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {bindLoading ? (
                  <tr><td colSpan={5} className="px-3 py-4 text-center text-zinc-400">加载中...</td></tr>
                ) : bindings.length === 0 ? (
                  <tr><td colSpan={5} className="px-3 py-4 text-center text-zinc-400">暂未绑定上游，请在下方添加</td></tr>
                ) : (
                  bindings.map((b) => (
                    <tr key={b.id}>
                      <td className="px-4 py-3 font-medium">{upstreamName(b.upstream_id)}</td>
                      <td className="px-4 py-3 font-mono">P:{b.priority} / W:{b.weight}</td>
                      <td className="px-4 py-3 font-mono text-zinc-600">
                        {b.transform_spec?.path_rewrite?.mode || 'passthrough'}{' '}
                        {b.transform_spec?.path_rewrite?.target || b.transform_spec?.path_rewrite?.strip_prefix || ''}
                      </td>
                      <td className="px-3 py-2">
                        <Badge variant={b.status === 1 ? 'default' : 'secondary'}>
                          {b.status === 1 ? '启用' : '停用'}
                        </Badge>
                      </td>
                      <td className="px-4 py-3 text-right space-x-1.5 whitespace-nowrap">
                        <Button variant="ghost" size="sm" onClick={() => startEditBinding(b)}>编辑</Button>
                        <Button variant="ghost" size="sm" onClick={() => handleDeleteBinding(b)}>删除</Button>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>

          {/* Add/Edit Binding Form */}
          <form onSubmit={handleSaveBinding} className="rounded-md border border-zinc-200 p-4 space-y-3 bg-zinc-50/40">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="text-xs font-semibold text-zinc-900">
                {editingBinding ? `编辑绑定 #${editingBinding.id}` : '添加新上游绑定'}
              </div>
              {editingBinding && (
                <Button type="button" variant="ghost" size="sm" onClick={() => resetBindingForm()}>
                  取消编辑
                </Button>
              )}
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
              <div className="col-span-2 space-y-1">
                <Label>上游服务</Label>
                <Select value={bUpstreamId} onChange={(e) => setBUpstreamId(e.target.value)} required>
                  <option value="">请选择...</option>
                  {upstreams.map((u) => (
                    <option key={u.id} value={u.id}>{u.name} (#{u.id})</option>
                  ))}
                </Select>
              </div>
              <div className="space-y-1">
                <Label>优先级</Label>
                <Input type="number" value={bPriority} onChange={(e) => setBPriority(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label>权重</Label>
                <Input type="number" value={bWeight} onChange={(e) => setBWeight(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label>状态</Label>
                <Select value={bStatus} onChange={(e) => setBStatus(e.target.value)}>
                  <option value="1">启用</option>
                  <option value="0">停用</option>
                </Select>
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <div className="space-y-1">
                <Label>Path 改写模式</Label>
                <Select value={bPathMode} onChange={(e) => setBPathMode(e.target.value)}>
                  <option value="passthrough">透传 (passthrough)</option>
                  <option value="replace">替换模板 (replace)</option>
                  <option value="prefix">加前缀 (prefix)</option>
                  <option value="strip_prefix">去前缀 (strip_prefix)</option>
                </Select>
              </div>
              <div className="space-y-1">
                <Label>目标 Path / 前缀 (支持 $&#123;param.xxx&#125;)</Label>
                <Input value={bPathTarget} onChange={(e) => setBPathTarget(e.target.value)} placeholder="/api/v2/weather/${param.city}" />
              </div>
              <div className="space-y-1">
                <Label>成本单价 ({currencySymbol})</Label>
                <Input value={bCostYuan} onChange={(e) => setBCostYuan(e.target.value)} placeholder="0" />
              </div>
            </div>

            {bPathMode === 'strip_prefix' && (
              <div className="space-y-1">
                <Label>剥离前缀 (strip_prefix)</Label>
                <Input value={bStripPrefix} onChange={(e) => setBStripPrefix(e.target.value)} placeholder="/v1/proxy" />
              </div>
            )}

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-1">
              <div className="space-y-2 rounded-md border border-zinc-200 bg-white p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="text-xs font-medium">Headers 改写</span>
                  <label className="flex items-center gap-1.5 text-xs text-zinc-600 cursor-pointer">
                    <input type="checkbox" checked={bHdrPassAll} onChange={(e) => setBHdrPassAll(e.target.checked)} />
                    透传全部
                  </label>
                </div>
                <div className="space-y-1">
                  <Label>剔除 Headers (逗号分隔)</Label>
                  <Input value={bHdrDrop} onChange={(e) => setBHdrDrop(e.target.value)} placeholder="Authorization, Cookie" />
                </div>
                <div className="space-y-1">
                  <Label>注入 / 覆盖 Headers JSON</Label>
                  <Textarea rows={2} value={bHdrSetJson} onChange={(e) => setBHdrSetJson(e.target.value)} placeholder='{"X-Key": "${upstream.token}"}' />
                </div>
                <div className="space-y-1">
                  <Label>重命名 Headers JSON</Label>
                  <Textarea rows={2} value={bHdrRenameJson} onChange={(e) => setBHdrRenameJson(e.target.value)} placeholder='{"X-Old": "X-New"}' />
                </div>
              </div>

              <div className="space-y-2 rounded-md border border-zinc-200 bg-white p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="text-xs font-medium">Query 参数改写</span>
                  <label className="flex items-center gap-1.5 text-xs text-zinc-600 cursor-pointer">
                    <input type="checkbox" checked={bQryPassAll} onChange={(e) => setBQryPassAll(e.target.checked)} />
                    透传全部
                  </label>
                </div>
                <div className="space-y-1">
                  <Label>剔除 Query (逗号分隔)</Label>
                  <Input value={bQryDrop} onChange={(e) => setBQryDrop(e.target.value)} placeholder="debug, trace" />
                </div>
                <div className="space-y-1">
                  <Label>注入 / 覆盖 Query JSON</Label>
                  <Textarea rows={2} value={bQrySetJson} onChange={(e) => setBQrySetJson(e.target.value)} placeholder='{"key": "${upstream.token}"}' />
                </div>
                <div className="space-y-1">
                  <Label>重命名 Query JSON</Label>
                  <Textarea rows={2} value={bQryRenameJson} onChange={(e) => setBQryRenameJson(e.target.value)} placeholder='{"q": "keyword"}' />
                </div>
              </div>
            </div>

            {bErr && <p className="text-xs text-zinc-900 bg-zinc-100 rounded-md px-3 py-2">{bErr}</p>}

            <div className="flex justify-end">
              <Button type="submit" disabled={bSaving}>
                {bSaving ? '保存中...' : editingBinding ? '更新绑定' : '添加绑定'}
              </Button>
            </div>
          </form>
        </div>
      </Modal>
    </div>
  )
}
