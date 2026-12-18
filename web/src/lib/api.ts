const TOKEN_KEY = 'apigw_token'

export function getConsoleBase(): string {
  if (typeof window === 'undefined') return '/console'
  const seg = window.location.pathname.split('/').filter(Boolean)[0]
  return seg ? `/${seg}` : '/console'
}

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || ''
}

export function setToken(t: string) {
  if (t) localStorage.setItem(TOKEN_KEY, t)
  else localStorage.removeItem(TOKEN_KEY)
}

export async function apiRequest<T = any>(
  path: string,
  opts: { method?: string; body?: any } = {}
): Promise<T> {
  const base = `${getConsoleBase()}/api`
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  const tok = getToken()
  if (tok) headers['Authorization'] = `Bearer ${tok}`

  const res = await fetch(`${base}${path}`, {
    method: opts.method || 'GET',
    headers,
    body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
  })

  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    if (res.status === 401 && path !== '/auth/login') {
      setToken('')
    }
    throw new Error(data.error || `Request failed (${res.status})`)
  }
  return data as T
}

export async function downloadCsv(path: string, filename: string): Promise<void> {
  const base = `${getConsoleBase()}/api`
  const headers: Record<string, string> = {}
  const tok = getToken()
  if (tok) headers['Authorization'] = `Bearer ${tok}`

  const res = await fetch(`${base}${path}`, { headers })
  if (!res.ok) {
    throw new Error(`Export failed (${res.status})`)
  }
  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

export interface PublicStatus {
  site_name: string
  site_icon?: string
  allow_register: boolean
  currency_symbol: string
  notice?: string
  home_title?: string
  home_subtitle?: string
  home_content?: string
  footer_text?: string
}

export interface ChargeCondition {
  http_status?: number[]
  json_match?: { path: string; operator: string; value?: any } | null
}

export interface CatalogGroupLimit {
  group_id: number
  group_name: string
  qps: number
  rpm: number
  rpd: number
  is_current?: boolean
}

export interface PublicCatalogItem {
  id: number
  name: string
  path: string
  methods: string[] | null
  require_auth: boolean
  description: string
  billing_mode: string
  price_micro: number
  base_price_micro?: number
  effective_price_micro?: number
  charge_condition?: ChargeCondition
  rate_limit_rpm: number
  rate_limit_qps: number
  rate_limit_rpd?: number
  default_rate_limit?: RateLimitRule
  group_rate_limit_applied?: boolean
  group_rate_limits?: CatalogGroupLimit[]
  openapi_spec?: Record<string, any> | null
}

export interface TrendPoint {
  date: string
  requests: number
  charged: number
  revenue: number
  cost: number
  errors: number
}

export interface AuditLogItem {
  id: number
  user_id: number
  username: string
  action: string
  target_type: string
  target_id: string
  detail: string
  client_ip: string
  created_at: string
}

export interface UserGroup {
  id: number
  name: string
  discount_rate: number
  default_rpm: number
}

export interface User {
  id: number
  username: string
  email: string
  role: 'admin' | 'user'
  group_id: number
  balance: number
  used_quota: number
  status: number
  created_at: string
}

export interface APIKeyItem {
  id: number
  user_id: number
  name: string
  key_prefix: string
  quota_limit: number
  quota_used: number
  allowed_routes: number[] | null
  ip_whitelist: string[] | null
  rate_limit_rpm: number
  rate_limit_qps: number
  rate_limit_rpd?: number
  expires_at: string | null
  status: number
  created_at: string
}

export interface UpstreamItem {
  id: number
  name: string
  base_url: string
  auth_type: string
  auth_config: {
    token?: string
    header_name?: string
    query_name?: string
    username?: string
    password?: string
    vars?: Record<string, string>
  }
  default_headers: Record<string, string> | null
  default_query: Record<string, string> | null
  timeout_ms: number
  max_retries: number
  max_concurrency: number
  cb_fail_threshold: number
  rate_limit_qps?: number
  rate_limit_rpm?: number
  rate_limit_rpd?: number
  status: number
}

export interface RateLimitRule {
  qps?: number
  rpm?: number
  rpd?: number
}

export interface RouteItem {
  id: number
  name: string
  path: string
  methods: string[] | null
  require_auth: boolean
  billing_spec: {
    mode: string
    price_micro: number
    max_inspect_bytes?: number
    charge_condition: {
      http_status?: number[]
      json_match?: { path: string; operator: string; value?: any } | null
    }
  }
  rate_limit_rpm: number
  rate_limit_qps: number
  rate_limit_rpd?: number
  group_limits?: Record<string, RateLimitRule> | null
  openapi_spec?: Record<string, any> | null
  description: string
  status: number
}

export interface BindingItem {
  id: number
  route_id: number
  upstream_id: number
  priority: number
  weight: number
  transform_spec: {
    path_rewrite: { mode: string; target: string; strip_prefix?: string }
    headers: {
      passthrough_all: boolean
      passthrough?: string[]
      drop?: string[]
      set?: Record<string, string>
      rename?: Record<string, string>
    }
    query: {
      passthrough_all: boolean
      passthrough?: string[]
      drop?: string[]
      set?: Record<string, string>
      rename?: Record<string, string>
    }
  }
  cost_price: number
  status: number
}
