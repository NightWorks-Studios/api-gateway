import React, { useEffect, useState } from 'react'
import { Plus, Pencil, Wallet, Copy, Check } from 'lucide-react'
import { apiRequest, type User, type UserGroup } from '../lib/api'
import { formatMicro, toMicro, formatTime } from '../lib/utils'
import {
  Button,
  Input,
  Select,
  Label,
  Badge,
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
  Modal,
} from '../components/ui/primitives'

// ============================================================================
// Users & Groups Page
// ============================================================================

export function UsersGroupsPage({ currencySymbol }: { currencySymbol: string }) {
  const [users, setUsers] = useState<User[]>([])
  const [groups, setGroups] = useState<UserGroup[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  // User modal
  const [userModal, setUserModal] = useState(false)
  const [editingUser, setEditingUser] = useState<User | null>(null)
  const [uUsername, setUUsername] = useState('')
  const [uPassword, setUPassword] = useState('')
  const [uEmail, setUEmail] = useState('')
  const [uRole, setURole] = useState<'user' | 'admin'>('user')
  const [uGroupId, setUGroupId] = useState('1')
  const [uBalanceYuan, setUBalanceYuan] = useState('0')
  const [uStatus, setUStatus] = useState('1')
  const [uSaving, setUSaving] = useState(false)
  const [uErr, setUErr] = useState('')

  // Topup modal
  const [topupUser, setTopupUser] = useState<User | null>(null)
  const [topupAmountYuan, setTopupAmountYuan] = useState('10')
  const [topupRemark, setTopupRemark] = useState('管理员手动充值')
  const [topupSaving, setTopupSaving] = useState(false)
  const [topupErr, setTopupErr] = useState('')

  // Group modal
  const [groupModal, setGroupModal] = useState(false)
  const [editingGroup, setEditingGroup] = useState<UserGroup | null>(null)
  const [gName, setGName] = useState('')
  const [gDiscount, setGDiscount] = useState('10000')
  const [gRpm, setGRpm] = useState('0')
  const [gSaving, setGSaving] = useState(false)
  const [gErr, setGErr] = useState('')

  const loadAll = async () => {
    setLoading(true)
    setError('')
    try {
      const [uRes, gRes] = await Promise.all([
        apiRequest<{ items: User[] }>('/admin/users'),
        apiRequest<{ items: UserGroup[] }>('/admin/groups'),
      ])
      setUsers(uRes.items || [])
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

  const groupName = (id: number) => groups.find((g) => g.id === id)?.name || `#${id}`

  const openCreateUser = () => {
    setEditingUser(null)
    setUUsername('')
    setUPassword('')
    setUEmail('')
    setURole('user')
    setUGroupId(groups[0] ? String(groups[0].id) : '1')
    setUBalanceYuan('0')
    setUStatus('1')
    setUErr('')
    setUserModal(true)
  }

  const openEditUser = (u: User) => {
    setEditingUser(u)
    setUUsername(u.username)
    setUPassword('')
    setUEmail(u.email || '')
    setURole(u.role)
    setUGroupId(String(u.group_id || 1))
    setUStatus(String(u.status ?? 1))
    setUErr('')
    setUserModal(true)
  }

  const handleSaveUser = async (e: React.FormEvent) => {
    e.preventDefault()
    setUErr('')
    setUSaving(true)
    try {
      if (editingUser) {
        const body: any = {
          email: uEmail.trim(),
          role: uRole,
          group_id: parseInt(uGroupId, 10) || 1,
          status: parseInt(uStatus, 10),
        }
        if (uPassword) body.password = uPassword
        await apiRequest(`/admin/users/${editingUser.id}`, { method: 'PUT', body })
      } else {
        await apiRequest('/admin/users', {
          method: 'POST',
          body: {
            username: uUsername.trim(),
            password: uPassword,
            email: uEmail.trim(),
            role: uRole,
            group_id: parseInt(uGroupId, 10) || 1,
            balance: toMicro(uBalanceYuan),
          },
        })
      }
      setUserModal(false)
      loadAll()
    } catch (err: any) {
      setUErr(err.message || '保存失败')
    } finally {
      setUSaving(false)
    }
  }

  const handleTopup = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!topupUser) return
    setTopupErr('')
    setTopupSaving(true)
    try {
      const amount = toMicro(topupAmountYuan)
      if (amount === 0) throw new Error('金额不能为 0')
      await apiRequest(`/admin/users/${topupUser.id}/topup`, {
        method: 'POST',
        body: { amount, remark: topupRemark.trim() },
      })
      setTopupUser(null)
      loadAll()
    } catch (err: any) {
      setTopupErr(err.message || '调账失败')
    } finally {
      setTopupSaving(false)
    }
  }

  const openCreateGroup = () => {
    setEditingGroup(null)
    setGName('')
    setGDiscount('10000')
    setGRpm('0')
    setGErr('')
    setGroupModal(true)
  }

  const openEditGroup = (g: UserGroup) => {
    setEditingGroup(g)
    setGName(g.name)
    setGDiscount(String(g.discount_rate))
    setGRpm(String(g.default_rpm))
    setGErr('')
    setGroupModal(true)
  }

  const handleSaveGroup = async (e: React.FormEvent) => {
    e.preventDefault()
    setGErr('')
    setGSaving(true)
    try {
      const body = {
        name: gName.trim(),
        discount_rate: parseInt(gDiscount, 10) || 10000,
        default_rpm: parseInt(gRpm, 10) || 0,
      }
      if (editingGroup) {
        await apiRequest(`/admin/groups/${editingGroup.id}`, { method: 'PUT', body })
      } else {
        await apiRequest('/admin/groups', { method: 'POST', body })
      }
      setGroupModal(false)
      loadAll()
    } catch (err: any) {
      setGErr(err.message || '保存失败')
    } finally {
      setGSaving(false)
    }
  }

  return (
    <div className="space-y-8">
      {/* Users Section */}
      <div className="space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-xl font-semibold tracking-tight">用户与分组管理</h1>
            <p className="text-xs text-zinc-500 mt-0.5">管理账号权限、手动充值调账及分组折扣倍率</p>
          </div>
          <Button onClick={openCreateUser}>
            <Plus className="h-4 w-4" /> 新建用户
          </Button>
        </div>

        {error && <div className="rounded-md border border-zinc-300 bg-zinc-50 px-3 py-2 text-xs">{error}</div>}

        <Card>
          <CardContent className="p-0">
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-zinc-200 text-left text-xs text-zinc-500">
                    <th className="px-4 py-3 font-medium">用户</th>
                    <th className="px-4 py-3 font-medium">角色 / 分组</th>
                    <th className="px-4 py-3 font-medium">余额</th>
                    <th className="px-4 py-3 font-medium">累计消费</th>
                    <th className="px-4 py-3 font-medium">状态</th>
                    <th className="px-4 py-3 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-zinc-100">
                  {loading ? (
                    <tr><td colSpan={6} className="px-4 py-8 text-center text-xs text-zinc-400">加载中...</td></tr>
                  ) : users.length === 0 ? (
                    <tr><td colSpan={6} className="px-4 py-8 text-center text-xs text-zinc-400">暂无用户</td></tr>
                  ) : (
                    users.map((u) => (
                      <tr key={u.id} className="hover:bg-zinc-50/60">
                        <td className="px-4 py-3">
                          <div className="font-medium text-zinc-950">{u.username}</div>
                          <div className="text-xs text-zinc-400">#{u.id} {u.email || ''}</div>
                        </td>
                        <td className="px-4 py-3 space-x-1">
                          <Badge variant={u.role === 'admin' ? 'default' : 'outline'}>{u.role}</Badge>
                          <Badge variant="secondary">{groupName(u.group_id)}</Badge>
                        </td>
                        <td className="px-4 py-3 font-mono text-xs font-medium">
                          {currencySymbol}{formatMicro(u.balance)}
                        </td>
                        <td className="px-4 py-3 font-mono text-xs text-zinc-500">
                          {currencySymbol}{formatMicro(u.used_quota)}
                        </td>
                        <td className="px-4 py-3">
                          <Badge variant={u.status === 1 ? 'default' : 'secondary'}>
                            {u.status === 1 ? '正常' : '封禁'}
                          </Badge>
                        </td>
                        <td className="px-4 py-3 text-right space-x-1 whitespace-nowrap">
                          <Button
                            variant="outline"
                            size="sm"
                            onClick={() => {
                              setTopupUser(u)
                              setTopupAmountYuan('10')
                              setTopupRemark('管理员手动充值')
                              setTopupErr('')
                            }}
                          >
                            <Wallet className="h-3.5 w-3.5" /> 充值
                          </Button>
                          <Button variant="ghost" size="icon" onClick={() => openEditUser(u)} title="编辑">
                            <Pencil className="h-3.5 w-3.5" />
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

      {/* Groups Section */}
      <div className="space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-base font-semibold tracking-tight">用户分组与折扣</h2>
            <p className="text-xs text-zinc-500">折扣以万分比计（10000 = 原价，8000 = 8折）</p>
          </div>
          <Button variant="outline" size="sm" onClick={openCreateGroup}>
            <Plus className="h-3.5 w-3.5" /> 新建分组
          </Button>
        </div>

        <Card>
          <CardContent className="p-0">
            <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-zinc-200 text-left text-xs text-zinc-500">
                  <th className="px-4 py-2.5 font-medium">ID / 名称</th>
                  <th className="px-4 py-2.5 font-medium">折扣倍率</th>
                  <th className="px-4 py-2.5 font-medium">默认 RPM</th>
                  <th className="px-4 py-2.5 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {groups.map((g) => (
                  <tr key={g.id} className="hover:bg-zinc-50/60">
                    <td className="px-4 py-2.5 font-medium">
                      {g.name} <span className="text-xs text-zinc-400">#{g.id}</span>
                    </td>
                    <td className="px-4 py-2.5 font-mono text-xs">
                      {(g.discount_rate / 100).toFixed(0)}% ({g.discount_rate})
                    </td>
                    <td className="px-4 py-2.5 font-mono text-xs">{g.default_rpm}</td>
                    <td className="px-4 py-2.5 text-right">
                      <Button variant="ghost" size="icon" onClick={() => openEditGroup(g)}>
                        <Pencil className="h-3.5 w-3.5" />
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Create/Edit User Modal */}
      <Modal
        open={userModal}
        onClose={() => setUserModal(false)}
        title={editingUser ? `编辑用户 — ${editingUser.username}` : '新建用户'}
      >
        <form onSubmit={handleSaveUser} className="space-y-5">
          {!editingUser && (
            <div className="space-y-1">
              <Label>用户名</Label>
              <Input value={uUsername} onChange={(e) => setUUsername(e.target.value)} required />
            </div>
          )}
          <div className="space-y-1">
            <Label>{editingUser ? '重置密码（留空不修改）' : '密码'}</Label>
            <Input
              type="password"
              value={uPassword}
              onChange={(e) => setUPassword(e.target.value)}
              required={!editingUser}
              placeholder={editingUser ? '不修改请留空' : '至少 6 位'}
            />
          </div>
          <div className="space-y-1">
            <Label>邮箱</Label>
            <Input value={uEmail} onChange={(e) => setUEmail(e.target.value)} placeholder="user@example.com" />
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1">
              <Label>角色</Label>
              <Select value={uRole} onChange={(e) => setURole(e.target.value as 'user' | 'admin')}>
                <option value="user">普通用户 (user)</option>
                <option value="admin">管理员 (admin)</option>
              </Select>
            </div>
            <div className="space-y-1">
              <Label>分组</Label>
              <Select value={uGroupId} onChange={(e) => setUGroupId(e.target.value)}>
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>{g.name}</option>
                ))}
              </Select>
            </div>
          </div>
          {!editingUser ? (
            <div className="space-y-1">
              <Label>初始余额 ({currencySymbol})</Label>
              <Input value={uBalanceYuan} onChange={(e) => setUBalanceYuan(e.target.value)} />
            </div>
          ) : (
            <div className="space-y-1">
              <Label>状态</Label>
              <Select value={uStatus} onChange={(e) => setUStatus(e.target.value)}>
                <option value="1">正常</option>
                <option value="0">封禁</option>
              </Select>
            </div>
          )}
          {uErr && <p className="text-xs bg-zinc-100 rounded-md px-3 py-2">{uErr}</p>}
          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => setUserModal(false)}>取消</Button>
            <Button type="submit" disabled={uSaving}>{uSaving ? '保存中...' : '保存'}</Button>
          </div>
        </form>
      </Modal>

      {/* Topup Modal */}
      <Modal
        open={!!topupUser}
        onClose={() => setTopupUser(null)}
        title={topupUser ? `余额调账 — ${topupUser.username}` : ''}
        description={topupUser ? `当前余额：${currencySymbol}${formatMicro(topupUser.balance)}（输入负数可扣减）` : ''}
      >
        <form onSubmit={handleTopup} className="space-y-5">
          <div className="space-y-1">
            <Label>调账金额 ({currencySymbol})</Label>
            <Input value={topupAmountYuan} onChange={(e) => setTopupAmountYuan(e.target.value)} required />
          </div>
          <div className="space-y-1">
            <Label>备注</Label>
            <Input value={topupRemark} onChange={(e) => setTopupRemark(e.target.value)} />
          </div>
          {topupErr && <p className="text-xs bg-zinc-100 rounded-md px-3 py-2">{topupErr}</p>}
          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => setTopupUser(null)}>取消</Button>
            <Button type="submit" disabled={topupSaving}>{topupSaving ? '提交中...' : '确认调账'}</Button>
          </div>
        </form>
      </Modal>

      {/* Group Modal */}
      <Modal
        open={groupModal}
        onClose={() => setGroupModal(false)}
        title={editingGroup ? `编辑分组 #${editingGroup.id}` : '新建分组'}
      >
        <form onSubmit={handleSaveGroup} className="space-y-5">
          <div className="space-y-1">
            <Label>分组名称</Label>
            <Input value={gName} onChange={(e) => setGName(e.target.value)} required placeholder="例如：VIP" />
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1">
              <Label>折扣万分比 (10000=100%)</Label>
              <Input type="number" value={gDiscount} onChange={(e) => setGDiscount(e.target.value)} required />
            </div>
            <div className="space-y-1">
              <Label>默认 RPM</Label>
              <Input type="number" value={gRpm} onChange={(e) => setGRpm(e.target.value)} required />
            </div>
          </div>
          {gErr && <p className="text-xs bg-zinc-100 rounded-md px-3 py-2">{gErr}</p>}
          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => setGroupModal(false)}>取消</Button>
            <Button type="submit" disabled={gSaving}>{gSaving ? '保存中...' : '保存'}</Button>
          </div>
        </form>
      </Modal>
    </div>
  )
}

// ============================================================================
// Redemptions Page
// ============================================================================

interface RedemptionItem {
  id: number
  code: string
  amount: number
  status: number
  used_by: number
  used_at: string | null
  created_at: string
}

export function RedemptionsPage({ currencySymbol }: { currencySymbol: string }) {
  const [items, setItems] = useState<RedemptionItem[]>([])
  const [loading, setLoading] = useState(true)
  const [amountYuan, setAmountYuan] = useState('10')
  const [count, setCount] = useState('5')
  const [creating, setCreating] = useState(false)
  const [copiedId, setCopiedId] = useState<number | null>(null)
  const [err, setErr] = useState('')

  const load = async () => {
    setLoading(true)
    try {
      const res = await apiRequest<{ items: RedemptionItem[] }>('/admin/redemptions')
      setItems(res.items || [])
    } catch (e: any) {
      setErr(e.message || '加载失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const handleGenerate = async (e: React.FormEvent) => {
    e.preventDefault()
    setErr('')
    setCreating(true)
    try {
      const amount = toMicro(amountYuan)
      const cnt = parseInt(count, 10) || 1
      if (amount <= 0) throw new Error('面额必须大于 0')
      await apiRequest('/admin/redemptions', {
        method: 'POST',
        body: { amount, count: cnt },
      })
      await load()
    } catch (e: any) {
      setErr(e.message || '生成失败')
    } finally {
      setCreating(false)
    }
  }

  const copyCode = (item: RedemptionItem) => {
    navigator.clipboard?.writeText(item.code)
    setCopiedId(item.id)
    setTimeout(() => setCopiedId(null), 1500)
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">兑换码管理</h1>
        <p className="text-xs text-zinc-500 mt-0.5">批量生成卡密，供用户在个人总览中自助充值余额</p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>批量生成兑换码</CardTitle>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleGenerate} className="flex flex-wrap items-end gap-3">
            <div className="w-40 space-y-1">
              <Label>单张面额 ({currencySymbol})</Label>
              <Input value={amountYuan} onChange={(e) => setAmountYuan(e.target.value)} required />
            </div>
            <div className="w-32 space-y-1">
              <Label>生成数量 (1-100)</Label>
              <Input type="number" min={1} max={100} value={count} onChange={(e) => setCount(e.target.value)} required />
            </div>
            <Button type="submit" disabled={creating}>
              <Plus className="h-4 w-4" /> {creating ? '生成中...' : '生成兑换码'}
            </Button>
          </form>
          {err && <p className="mt-2 text-xs text-zinc-900">{err}</p>}
        </CardContent>
      </Card>

      <Card>
        <CardContent className="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-zinc-200 text-left text-xs text-zinc-500">
                  <th className="px-4 py-3 font-medium">兑换码</th>
                  <th className="px-4 py-3 font-medium">面额</th>
                  <th className="px-4 py-3 font-medium">状态</th>
                  <th className="px-4 py-3 font-medium">使用者 / 时间</th>
                  <th className="px-4 py-3 font-medium text-right">复制</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {loading ? (
                  <tr><td colSpan={5} className="px-4 py-8 text-center text-xs text-zinc-400">加载中...</td></tr>
                ) : items.length === 0 ? (
                  <tr><td colSpan={5} className="px-4 py-8 text-center text-xs text-zinc-400">暂无兑换码</td></tr>
                ) : (
                  items.map((item) => (
                    <tr key={item.id} className="hover:bg-zinc-50/60">
                      <td className="px-4 py-3 font-mono text-xs">{item.code}</td>
                      <td className="px-4 py-3 font-mono text-xs font-medium">
                        {currencySymbol}{formatMicro(item.amount)}
                      </td>
                      <td className="px-4 py-3">
                        <Badge variant={item.status === 1 ? 'default' : 'secondary'}>
                          {item.status === 1 ? '未使用' : '已核销'}
                        </Badge>
                      </td>
                      <td className="px-4 py-3 text-xs text-zinc-500">
                        {item.used_by ? `用户 #${item.used_by} · ${formatTime(item.used_at)}` : '—'}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <Button variant="ghost" size="icon" onClick={() => copyCode(item)} title="复制">
                          {copiedId === item.id ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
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
// System Options & Global Stats Page
// ============================================================================

export function SystemOptionsPage({
  currencySymbol,
  onOptionsSaved,
}: {
  currencySymbol: string
  onOptionsSaved: () => void
}) {
  const [stats, setStats] = useState<any>(null)
  const [siteName, setSiteName] = useState('API Gateway')
  const [allowRegister, setAllowRegister] = useState('true')
  const [bonusYuan, setBonusYuan] = useState('0')
  const [symbol, setSymbol] = useState('¥')
  const [saving, setSaving] = useState(false)
  const [msg, setMsg] = useState('')

  useEffect(() => {
    Promise.all([
      apiRequest<any>('/admin/stats'),
      apiRequest<{ options: Record<string, string> }>('/admin/options'),
    ])
      .then(([sRes, oRes]) => {
        setStats(sRes)
        const opts = oRes.options || {}
        if (opts.site_name) setSiteName(opts.site_name)
        if (opts.allow_register) setAllowRegister(opts.allow_register)
        if (opts.register_bonus_micro) setBonusYuan(formatMicro(parseInt(opts.register_bonus_micro, 10) || 0))
        if (opts.currency_symbol) setSymbol(opts.currency_symbol)
      })
      .catch(() => {})
  }, [])

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    setMsg('')
    try {
      await apiRequest('/admin/options', {
        method: 'PUT',
        body: {
          site_name: siteName.trim() || 'API Gateway',
          allow_register: allowRegister,
          register_bonus_micro: String(toMicro(bonusYuan)),
          currency_symbol: symbol.trim() || '¥',
        },
      })
      setMsg('系统设置已保存')
      onOptionsSaved()
    } catch (err: any) {
      setMsg(err.message || '保存失败')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">系统设置与全局统计</h1>
        <p className="text-xs text-zinc-500 mt-0.5">站点基础配置、注册开关与全站运营指标</p>
      </div>

      {stats && (
        <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
          <Card>
            <CardHeader className="pb-1">
              <CardDescription>全站请求 / 计费次数</CardDescription>
              <CardTitle className="text-xl font-mono">
                {stats.total_requests} / {stats.charged_count}
              </CardTitle>
            </CardHeader>
          </Card>
          <Card>
            <CardHeader className="pb-1">
              <CardDescription>累计营收 / 成本</CardDescription>
              <CardTitle className="text-xl font-mono">
                {currencySymbol}{formatMicro(stats.total_revenue)}
              </CardTitle>
            </CardHeader>
            <CardContent className="pt-0 text-xs text-zinc-500">
              上游成本：{currencySymbol}{formatMicro(stats.total_cost)}
            </CardContent>
          </Card>
          <Card>
            <CardHeader className="pb-1">
              <CardDescription>注册用户数</CardDescription>
              <CardTitle className="text-xl font-mono">{stats.users_count}</CardTitle>
            </CardHeader>
          </Card>
          <Card>
            <CardHeader className="pb-1">
              <CardDescription>路由 / 上游数量</CardDescription>
              <CardTitle className="text-xl font-mono">
                {stats.routes_count} / {stats.upstreams_count}
              </CardTitle>
            </CardHeader>
          </Card>
        </div>
      )}

      <Card className="max-w-xl">
        <CardHeader>
          <CardTitle>站点参数</CardTitle>
          <CardDescription>即时生效，无需重启网关</CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSave} className="space-y-5">
            <div className="space-y-1">
              <Label>站点名称</Label>
              <Input value={siteName} onChange={(e) => setSiteName(e.target.value)} required />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-1">
                <Label>允许用户自助注册</Label>
                <Select value={allowRegister} onChange={(e) => setAllowRegister(e.target.value)}>
                  <option value="true">开启 (true)</option>
                  <option value="false">关闭 (false)</option>
                </Select>
              </div>
              <div className="space-y-1">
                <Label>货币符号</Label>
                <Input value={symbol} onChange={(e) => setSymbol(e.target.value)} />
              </div>
            </div>
            <div className="space-y-1">
              <Label>新用户注册赠送额度 ({symbol})</Label>
              <Input value={bonusYuan} onChange={(e) => setBonusYuan(e.target.value)} />
            </div>
            {msg && <p className="text-xs text-zinc-700 bg-zinc-100 rounded-md px-3 py-2">{msg}</p>}
            <Button type="submit" disabled={saving}>{saving ? '保存中...' : '保存设置'}</Button>
          </form>
        </CardContent>
      </Card>
    </div>
  )
}
