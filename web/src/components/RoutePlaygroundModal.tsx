import React, { useEffect, useState } from 'react'
import { Play } from 'lucide-react'
import { apiRequest, type RouteItem } from '../lib/api'
import { Badge, Button, Input, Label, Modal, Select, Textarea } from './ui/primitives'

interface TestResult {
  ok: boolean
  upstream_name?: string
  target_url?: string
  status_code?: number
  latency_ms?: number
  charged?: boolean
  response_body?: string
  error?: string
}

export function RoutePlaygroundModal({
  route,
  onClose,
}: {
  route: RouteItem | null
  onClose: () => void
}) {
  const [method, setMethod] = useState('GET')
  const [path, setPath] = useState('')
  const [query, setQuery] = useState('')
  const [headersJson, setHeadersJson] = useState('')
  const [body, setBody] = useState('')
  const [running, setRunning] = useState(false)
  const [result, setResult] = useState<TestResult | null>(null)
  const [err, setErr] = useState('')

  useEffect(() => {
    if (!route) return
    setMethod(route.methods && route.methods.length > 0 ? route.methods[0] : 'GET')
    setPath(route.path)
    setQuery('')
    setHeadersJson('')
    setBody('')
    setResult(null)
    setErr('')
  }, [route])

  const handleRun = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!route) return
    setErr('')
    setRunning(true)
    setResult(null)
    try {
      const headers = headersJson.trim() ? JSON.parse(headersJson) : {}
      const res = await apiRequest<TestResult>(`/admin/routes/${route.id}/test`, {
        method: 'POST',
        body: { method, path, query, headers, body },
      })
      setResult(res)
    } catch (e: any) {
      setErr(e.message || '调试请求失败')
    } finally {
      setRunning(false)
    }
  }

  return (
    <Modal
      open={!!route}
      onClose={onClose}
      title={route ? `路由在线调试 — ${route.name}` : ''}
      description="模拟发送一次经过改写规则的真实上游请求，不消耗账户余额"
      maxWidth="max-w-2xl"
    >
      <form onSubmit={handleRun} className="space-y-3">
        <div className="grid grid-cols-1 sm:grid-cols-4 gap-2">
          <div className="space-y-1">
            <Label>Method</Label>
            <Select value={method} onChange={(e) => setMethod(e.target.value)}>
              <option value="GET">GET</option>
              <option value="POST">POST</option>
              <option value="PUT">PUT</option>
              <option value="DELETE">DELETE</option>
              <option value="PATCH">PATCH</option>
            </Select>
          </div>
          <div className="sm:col-span-3 space-y-1">
            <Label>测试路径 (请将 :param 替换为实际值)</Label>
            <Input value={path} onChange={(e) => setPath(e.target.value)} required />
          </div>
        </div>

        <div className="space-y-1">
          <Label>Query 参数 (可选，如 a=1&b=2)</Label>
          <Input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="city=beijing" />
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
          <div className="space-y-1">
            <Label>附加 Headers JSON (可选)</Label>
            <Textarea rows={3} value={headersJson} onChange={(e) => setHeadersJson(e.target.value)} placeholder='{"X-Custom": "1"}' />
          </div>
          <div className="space-y-1">
            <Label>Request Body (可选)</Label>
            <Textarea rows={3} value={body} onChange={(e) => setBody(e.target.value)} placeholder='{"hello": "world"}' />
          </div>
        </div>

        {err && <div className="rounded-md bg-zinc-100 px-3 py-2 text-xs text-zinc-900">{err}</div>}

        <div className="flex justify-end">
          <Button type="submit" disabled={running}>
            <Play className="h-3.5 w-3.5" /> {running ? '请求中...' : '发送测试请求'}
          </Button>
        </div>
      </form>

      {result && (
        <div className="mt-4 space-y-3 border-t border-zinc-200 pt-4">
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <Badge variant={result.ok && (result.status_code || 500) < 400 ? 'default' : 'secondary'}>
              {result.status_code ? `HTTP ${result.status_code}` : '请求异常'}
            </Badge>
            {result.latency_ms !== undefined && (
              <Badge variant="outline" className="font-mono">{result.latency_ms} ms</Badge>
            )}
            {result.upstream_name && (
              <Badge variant="outline">上游: {result.upstream_name}</Badge>
            )}
            {result.ok && (
              <Badge variant={result.charged ? 'default' : 'secondary'}>
                {result.charged ? '命中计费规则' : '不计费 / 触发退款'}
              </Badge>
            )}
          </div>

          {result.target_url && (
            <div className="space-y-1">
              <div className="text-[11px] font-medium text-zinc-500">改写后目标 URL</div>
              <div className="rounded-md border border-zinc-200 bg-zinc-50 px-3 py-2 font-mono text-xs break-all">
                {result.target_url}
              </div>
            </div>
          )}

          {result.error && (
            <div className="rounded-md border border-zinc-300 bg-zinc-50 px-3 py-2 font-mono text-xs text-zinc-900">
              {result.error}
            </div>
          )}

          {result.response_body !== undefined && (
            <div className="space-y-1">
              <div className="text-[11px] font-medium text-zinc-500">上游响应体 (前 64KB)</div>
              <pre className="max-h-60 overflow-auto rounded-md bg-zinc-950 p-3 font-mono text-xs text-zinc-100 whitespace-pre-wrap break-all">
                {result.response_body || '(空响应)'}
              </pre>
            </div>
          )}
        </div>
      )}
    </Modal>
  )
}
