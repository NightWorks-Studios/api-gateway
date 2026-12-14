import React, { useCallback, useEffect, useState } from 'react'
import {
  LayoutDashboard,
  KeyRound,
  BookOpen,
  ScrollText,
  Receipt,
  Server,
  Route,
  Users,
  Ticket,
  Settings,
  LogOut,
  Menu,
  X,
  FileSearch,
  ShieldAlert,
  KeySquare,
  Home,
  PanelLeftClose,
  PanelLeftOpen,
} from 'lucide-react'
import {
  apiRequest,
  getConsoleBase,
  getToken,
  setToken,
  type PublicStatus,
  type User,
  type UserGroup,
} from './lib/api'
import { cn, formatMicro } from './lib/utils'
import { BrandLogo, useFavicon } from './components/BrandLogo'
import { HomePage } from './pages/HomePage'
import { AuthPage } from './pages/AuthPage'
import {
  DashboardPage,
  KeysPage,
  CatalogPage,
  LogsPage,
  TransactionsPage,
} from './pages/UserPages'
import { UpstreamsPage, RoutesPage } from './pages/AdminGatewayPages'
import { UsersGroupsPage, RedemptionsPage } from './pages/AdminOpsPages'
import { SystemOptionsPage } from './pages/SystemOptionsPage'
import { AdminKeysPage, AuditLogsPage } from './pages/AdminExtraPages'
import { Badge, Button } from './components/ui/primitives'

type ViewMode = 'home' | 'login' | 'register' | 'app'

type TabId =
  | 'dashboard'
  | 'keys'
  | 'catalog'
  | 'logs'
  | 'transactions'
  | 'admin-upstreams'
  | 'admin-routes'
  | 'admin-users'
  | 'admin-keys'
  | 'admin-redemptions'
  | 'admin-logs'
  | 'admin-audit'
  | 'admin-options'

interface NavItem {
  id: TabId
  label: string
  icon: React.ComponentType<{ className?: string }>
}

const USER_NAV: NavItem[] = [
  { id: 'dashboard', label: '个人总览', icon: LayoutDashboard },
  { id: 'keys', label: 'API 密钥', icon: KeyRound },
  { id: 'catalog', label: 'API 目录', icon: BookOpen },
  { id: 'logs', label: '调用日志', icon: ScrollText },
  { id: 'transactions', label: '账单流水', icon: Receipt },
]

const ADMIN_NAV: NavItem[] = [
  { id: 'admin-upstreams', label: '上游服务', icon: Server },
  { id: 'admin-routes', label: '路由映射', icon: Route },
  { id: 'admin-users', label: '用户与分组', icon: Users },
  { id: 'admin-keys', label: '全局密钥', icon: KeySquare },
  { id: 'admin-redemptions', label: '兑换码', icon: Ticket },
  { id: 'admin-logs', label: '全站日志', icon: FileSearch },
  { id: 'admin-audit', label: '审计日志', icon: ShieldAlert },
  { id: 'admin-options', label: '系统设置', icon: Settings },
]

function parseViewFromPath(): ViewMode {
  if (typeof window === 'undefined') return 'home'
  const base = getConsoleBase()
  let rel = window.location.pathname
  if (rel.startsWith(base)) {
    rel = rel.slice(base.length)
  }
  rel = rel.replace(/^\/+|\/+$/g, '')
  if (rel === 'login') return 'login'
  if (rel === 'register') return 'register'
  if (rel === 'app' || rel.startsWith('app/') || rel === 'dashboard') return 'app'
  return 'home'
}

export default function App() {
  const [status, setStatus] = useState<PublicStatus>({
    site_name: 'API Gateway',
    allow_register: true,
    currency_symbol: '¥',
  })
  const [user, setUser] = useState<User | null>(null)
  const [group, setGroup] = useState<UserGroup>({
    id: 1,
    name: 'default',
    discount_rate: 10000,
    default_rpm: 60,
  })
  const [booting, setBooting] = useState(true)
  const [view, setView] = useState<ViewMode>(parseViewFromPath)
  const [tab, setTab] = useState<TabId>('dashboard')
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false)

  useFavicon(status.site_icon)

  const navigate = useCallback((next: ViewMode) => {
    const base = getConsoleBase()
    const targetUrl =
      next === 'home'
        ? `${base}/`
        : next === 'login'
        ? `${base}/login`
        : next === 'register'
        ? `${base}/register`
        : `${base}/app`
    if (window.location.pathname !== targetUrl) {
      window.history.pushState(null, '', targetUrl)
    }
    setView(next)
  }, [])

  useEffect(() => {
    const onPop = () => setView(parseViewFromPath())
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  // Lock body scroll & support Escape when mobile drawer is open
  useEffect(() => {
    if (!mobileMenuOpen) return
    const prev = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMobileMenuOpen(false)
    }
    window.addEventListener('keydown', onKey)
    return () => {
      document.body.style.overflow = prev
      window.removeEventListener('keydown', onKey)
    }
  }, [mobileMenuOpen])

  const loadStatus = useCallback(async () => {
    try {
      const s = await apiRequest<PublicStatus>('/public/status')
      setStatus(s)
      document.title = s.site_name || 'API Gateway'
    } catch {
      // ignore
    }
  }, [])

  const loadMe = useCallback(async () => {
    if (!getToken()) {
      setUser(null)
      return
    }
    try {
      const res = await apiRequest<{ user: User; group: UserGroup }>('/auth/me')
      setUser(res.user)
      if (res.group) setGroup(res.group)
    } catch {
      setUser(null)
    }
  }, [])

  useEffect(() => {
    Promise.all([loadStatus(), loadMe()]).finally(() => setBooting(false))
  }, [loadStatus, loadMe])

  const handleLogout = () => {
    setToken('')
    setUser(null)
    setTab('dashboard')
    setMobileMenuOpen(false)
    navigate('home')
  }

  if (booting) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-white text-xs text-zinc-400">
        正在加载...
      </div>
    )
  }

  if (view === 'home') {
    return (
      <HomePage
        status={status}
        user={user}
        onNavigate={(target) => navigate(target)}
      />
    )
  }

  if (view === 'login' || view === 'register' || !user) {
    const mode = view === 'register' ? 'register' : 'login'
    return (
      <AuthPage
        status={status}
        initialMode={mode}
        onBackHome={() => navigate('home')}
        onSwitchMode={(m) => navigate(m)}
        onSuccess={() => {
          loadMe()
          setTab('dashboard')
          navigate('app')
        }}
      />
    )
  }

  const isAdmin = user.role === 'admin'
  const currency = status.currency_symbol || '¥'

  const renderNavSection = (title: string, items: NavItem[], collapsed: boolean) => (
    <div className="space-y-1">
      {!collapsed ? (
        <div className="px-2.5 pb-1 text-[11px] font-medium uppercase tracking-wider text-zinc-400">
          {title}
        </div>
      ) : (
        <div className="mx-auto my-2 h-px w-6 bg-zinc-200" />
      )}
      {items.map((item) => {
        const Icon = item.icon
        const active = tab === item.id
        return (
          <button
            key={item.id}
            title={collapsed ? item.label : undefined}
            onClick={() => {
              setTab(item.id)
              setMobileMenuOpen(false)
            }}
            className={cn(
              'group relative flex w-full items-center rounded-md text-sm font-medium transition-all duration-150 cursor-pointer',
              collapsed ? 'justify-center px-0 py-2.5' : 'gap-2.5 px-2.5 py-2',
              active
                ? 'bg-zinc-900 text-white shadow-xs'
                : 'text-zinc-600 hover:bg-zinc-100 hover:text-zinc-950'
            )}
          >
            <Icon className="h-4 w-4 shrink-0 transition-transform duration-150 group-hover:scale-105" />
            {!collapsed && <span className="truncate">{item.label}</span>}
          </button>
        )
      })}
    </div>
  )

  const renderSidebarContent = (collapsed: boolean, isMobile: boolean) => (
    <div className="flex h-full flex-col">
      <div
        className={cn(
          'flex h-14 items-center border-b border-zinc-200',
          collapsed ? 'justify-center px-2' : 'justify-between px-4'
        )}
      >
        <button
          type="button"
          onClick={() => {
            setMobileMenuOpen(false)
            navigate('home')
          }}
          className="flex items-center gap-2.5 text-left min-w-0 cursor-pointer"
          title="返回公开主页"
        >
          <BrandLogo siteIcon={status.site_icon} siteName={status.site_name} />
          {!collapsed && (
            <span className="text-sm font-semibold tracking-tight text-zinc-950 truncate">
              {status.site_name}
            </span>
          )}
        </button>

        {isMobile ? (
          <button
            className="rounded-md p-1.5 text-zinc-500 hover:bg-zinc-100 hover:text-zinc-900 cursor-pointer"
            onClick={() => setMobileMenuOpen(false)}
            aria-label="关闭菜单"
          >
            <X className="h-4 w-4" />
          </button>
        ) : !collapsed ? (
          <button
            className="rounded-md p-1 text-zinc-400 hover:bg-zinc-100 hover:text-zinc-900 transition-colors cursor-pointer"
            onClick={() => setSidebarCollapsed(true)}
            title="收起侧边栏"
          >
            <PanelLeftClose className="h-4 w-4" />
          </button>
        ) : null}
      </div>

      <nav className={cn('flex-1 space-y-5 overflow-y-auto py-4', collapsed ? 'px-2' : 'px-3')}>
        {renderNavSection('个人中心', USER_NAV, collapsed)}
        {isAdmin && renderNavSection('管理后台', ADMIN_NAV, collapsed)}
      </nav>

      <div className={cn('border-t border-zinc-200 space-y-2', collapsed ? 'p-2' : 'p-3')}>
        {!isMobile && collapsed && (
          <button
            type="button"
            onClick={() => setSidebarCollapsed(false)}
            className="flex w-full items-center justify-center rounded-md py-2 text-zinc-500 hover:bg-zinc-100 hover:text-zinc-950 cursor-pointer"
            title="展开侧边栏"
          >
            <PanelLeftOpen className="h-4 w-4" />
          </button>
        )}
        <button
          type="button"
          onClick={() => {
            setMobileMenuOpen(false)
            navigate('home')
          }}
          title={collapsed ? '返回公开主页' : undefined}
          className={cn(
            'flex w-full items-center rounded-md text-xs text-zinc-500 hover:bg-zinc-100 hover:text-zinc-950 transition-colors cursor-pointer',
            collapsed ? 'justify-center py-2' : 'gap-2 px-2.5 py-1.5'
          )}
        >
          <Home className="h-3.5 w-3.5 shrink-0" />
          {!collapsed && <span>返回公开主页</span>}
        </button>

        {collapsed ? (
          <Button
            variant="ghost"
            size="icon"
            className="w-full"
            onClick={handleLogout}
            title={`退出登录 (${user.username})`}
          >
            <LogOut className="h-4 w-4" />
          </Button>
        ) : (
          <div className="flex items-center justify-between gap-2 rounded-md bg-zinc-50 px-3 py-2">
            <div className="min-w-0">
              <div className="flex items-center gap-1.5">
                <span className="truncate text-xs font-semibold text-zinc-900">{user.username}</span>
                <Badge variant={isAdmin ? 'default' : 'outline'} className="h-5 px-1.5 py-0 text-[10px]">
                  {user.role}
                </Badge>
              </div>
              <div className="mt-0.5 font-mono text-[11px] text-zinc-500 tabular-nums">
                余额 {currency}{formatMicro(user.balance)}
              </div>
            </div>
            <Button variant="ghost" size="icon" onClick={handleLogout} title="退出登录">
              <LogOut className="h-4 w-4" />
            </Button>
          </div>
        )}
      </div>
    </div>
  )

  return (
    <div className="flex min-h-screen bg-zinc-50/50 text-zinc-950 overflow-x-hidden">
      {/* Desktop Sidebar with smooth collapse transition */}
      <aside
        className={cn(
          'hidden md:flex md:flex-col md:fixed md:inset-y-0 border-r border-zinc-200 bg-white transition-all duration-300 ease-in-out z-30',
          sidebarCollapsed ? 'md:w-[68px]' : 'md:w-60'
        )}
      >
        {renderSidebarContent(sidebarCollapsed, false)}
      </aside>

      {/* Mobile Animated Drawer & Backdrop */}
      <div
        className={cn(
          'fixed inset-0 z-50 md:hidden transition-opacity duration-300',
          mobileMenuOpen ? 'opacity-100 pointer-events-auto' : 'opacity-0 pointer-events-none'
        )}
        aria-hidden={!mobileMenuOpen}
      >
        <div
          className="fixed inset-0 bg-black/40 backdrop-blur-[2px]"
          onClick={() => setMobileMenuOpen(false)}
        />
        <aside
          className={cn(
            'fixed inset-y-0 left-0 z-10 flex w-68 max-w-[82vw] flex-col bg-white shadow-2xl transition-transform duration-300 ease-[cubic-bezier(0.16,1,0.3,1)]',
            mobileMenuOpen ? 'translate-x-0' : '-translate-x-full'
          )}
        >
          {renderSidebarContent(false, true)}
        </aside>
      </div>

      {/* Main Column (min-w-0 is critical so wide tables scroll horizontally instead of overflowing viewport) */}
      <div
        className={cn(
          'flex min-w-0 flex-1 flex-col transition-all duration-300 ease-in-out',
          sidebarCollapsed ? 'md:pl-[68px]' : 'md:pl-60'
        )}
      >
        <header className="sticky top-0 z-30 flex h-14 items-center justify-between border-b border-zinc-200 bg-white/90 px-3 sm:px-4 backdrop-blur-sm md:hidden">
          <button
            className="rounded-md p-2 text-zinc-700 hover:bg-zinc-100 active:scale-95 transition-transform cursor-pointer"
            onClick={() => setMobileMenuOpen(true)}
            aria-label="打开菜单"
          >
            <Menu className="h-5 w-5" />
          </button>
          <div className="flex items-center gap-2 min-w-0">
            <BrandLogo siteIcon={status.site_icon} siteName={status.site_name} className="h-6 w-6" />
            <span className="text-sm font-semibold truncate">{status.site_name}</span>
          </div>
          <div className="w-9" />
        </header>

        <main key={tab} className="animate-fade-in mx-auto w-full max-w-7xl min-w-0 flex-1 px-4 py-5 sm:px-6 sm:py-6 lg:px-8 lg:py-8">
          {tab === 'dashboard' && (
            <DashboardPage
              user={user}
              group={group}
              currency={currency}
              notice={status.notice}
              onRefreshMe={loadMe}
            />
          )}
          {tab === 'keys' && <KeysPage currency={currency} />}
          {tab === 'catalog' && <CatalogPage currency={currency} />}
          {tab === 'logs' && <LogsPage currency={currency} />}
          {tab === 'transactions' && <TransactionsPage currency={currency} />}

          {isAdmin && tab === 'admin-upstreams' && <UpstreamsPage />}
          {isAdmin && tab === 'admin-routes' && <RoutesPage currencySymbol={currency} />}
          {isAdmin && tab === 'admin-users' && <UsersGroupsPage currencySymbol={currency} />}
          {isAdmin && tab === 'admin-keys' && <AdminKeysPage currency={currency} />}
          {isAdmin && tab === 'admin-redemptions' && <RedemptionsPage currencySymbol={currency} />}
          {isAdmin && tab === 'admin-logs' && <LogsPage adminScope currency={currency} />}
          {isAdmin && tab === 'admin-audit' && <AuditLogsPage />}
          {isAdmin && tab === 'admin-options' && (
            <SystemOptionsPage currencySymbol={currency} onOptionsSaved={loadStatus} />
          )}
        </main>
      </div>
    </div>
  )
}
