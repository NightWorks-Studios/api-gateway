import React, { useEffect, useState } from 'react'
import { ArrowLeft } from 'lucide-react'
import { BrandLogo } from '../components/BrandLogo'
import { apiRequest, setToken, type PublicStatus } from '../lib/api'
import { Button, Card, CardContent, CardDescription, CardHeader, CardTitle, Input, Label } from '../components/ui/primitives'

export function AuthPage({
  status,
  initialMode = 'login',
  onSuccess,
  onBackHome,
  onSwitchMode,
}: {
  status: PublicStatus
  initialMode?: 'login' | 'register'
  onSuccess: () => void
  onBackHome: () => void
  onSwitchMode?: (m: 'login' | 'register') => void
}) {
  const [mode, setMode] = useState<'login' | 'register'>(
    initialMode === 'register' && status.allow_register ? 'register' : 'login'
  )
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [email, setEmail] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    setMode(initialMode === 'register' && status.allow_register ? 'register' : 'login')
    setError('')
  }, [initialMode, status.allow_register])

  const switchTo = (m: 'login' | 'register') => {
    setMode(m)
    setError('')
    onSwitchMode?.(m)
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      const endpoint = mode === 'login' ? '/auth/login' : '/auth/register'
      const body = mode === 'login' ? { username, password } : { username, password, email }
      const res = await apiRequest<{ token: string }>(endpoint, { method: 'POST', body })
      setToken(res.token)
      onSuccess()
    } catch (err: any) {
      setError(err.message || '操作失败')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-zinc-50 px-4">
      <div className="mb-4 w-full max-w-sm">
        <button
          type="button"
          onClick={onBackHome}
          className="inline-flex items-center gap-1.5 text-xs text-zinc-500 hover:text-zinc-950 cursor-pointer"
        >
          <ArrowLeft className="h-3.5 w-3.5" /> 返回首页
        </button>
      </div>
      <Card className="w-full max-w-sm border-zinc-200 bg-white">
        <CardHeader className="space-y-1 pb-4">
          <div className="mb-1 flex items-center gap-2">
            <BrandLogo siteIcon={status.site_icon} siteName={status.site_name} />
            <span className="text-sm font-semibold tracking-tight text-zinc-950">
              {status.site_name}
            </span>
          </div>
          <CardTitle className="text-xl">{mode === 'login' ? '登录控制台' : '注册新账号'}</CardTitle>
          <CardDescription>
            {mode === 'login' ? '输入用户名和密码以管理您的 API 密钥与额度' : '创建普通用户账号并获取 API 访问权限'}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSubmit} className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="username">用户名</Label>
              <Input
                id="username"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="请输入用户名"
                required
              />
            </div>
            {mode === 'register' && (
              <div className="space-y-1.5">
                <Label htmlFor="email">邮箱（可选）</Label>
                <Input
                  id="email"
                  type="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="you@example.com"
                />
              </div>
            )}
            <div className="space-y-1.5">
              <Label htmlFor="password">密码</Label>
              <Input
                id="password"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="至少 6 位密码"
                required
              />
            </div>

            {error && (
              <div className="rounded-md border border-zinc-300 bg-zinc-100 px-3 py-2 text-xs text-zinc-900">
                {error}
              </div>
            )}

            <Button type="submit" className="w-full" disabled={loading}>
              {loading ? '处理中...' : mode === 'login' ? '登录' : '注册并登录'}
            </Button>
          </form>

          {status.allow_register && (
            <div className="mt-4 text-center text-xs text-zinc-500">
              {mode === 'login' ? (
                <>
                  还没有账号？{' '}
                  <button
                    type="button"
                    className="font-medium text-zinc-950 underline underline-offset-4 cursor-pointer"
                    onClick={() => switchTo('register')}
                  >
                    立即注册
                  </button>
                </>
              ) : (
                <>
                  已有账号？{' '}
                  <button
                    type="button"
                    className="font-medium text-zinc-950 underline underline-offset-4 cursor-pointer"
                    onClick={() => switchTo('login')}
                  >
                    返回登录
                  </button>
                </>
              )}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
