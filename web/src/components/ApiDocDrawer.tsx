import React, { useMemo, useState } from 'react'
import { Check, Copy, ExternalLink, FileCode2, Gauge, X } from 'lucide-react'
import { getConsoleBase, type PublicCatalogItem } from '../lib/api'
import { Badge, Button } from './ui/primitives'

interface ApiDocDrawerProps {
  item: PublicCatalogItem | null
  currencySymbol: string
  onClose: () => void
}

function fmtPrice(micro: number, sym: string) {
  if (!micro) return '免费'
  const yuan = micro / 1_000_000
  return `${sym}${yuan < 0.01 ? yuan.toFixed(6).replace(/0+$/, '') : yuan.toFixed(4).replace(/0+$/, '').replace(/\.$/, '')} / 次`
}

function formatSchemaType(schema: any): string {
  if (!schema || typeof schema !== 'object') return 'any'
  if (Array.isArray(schema.oneOf) || Array.isArray(schema.anyOf)) {
    const arr = schema.oneOf || schema.anyOf
    const names = arr.map((s: any) => formatSchemaType(s)).filter(Boolean)
    return names.length > 0 ? `union (${names.join(' | ')})` : 'union'
  }
  if (schema.type === 'array') {
    return `array<${formatSchemaType(schema.items)}>`
  }
  if (schema.format) return `${schema.type || 'string'} (${schema.format})`
  return schema.type || 'object'
}

function buildSampleFromSchema(schema: any): any {
  if (!schema || typeof schema !== 'object') return undefined
  if (schema.example !== undefined) return schema.example
  if (schema.default !== undefined) return schema.default
  if (Array.isArray(schema.enum) ? schema.enum.length > 0 : false) return schema.enum[0]
  if (Array.isArray(schema.oneOf) ? schema.oneOf.length > 0 : false) return buildSampleFromSchema(schema.oneOf[0])
  if (Array.isArray(schema.anyOf) ? schema.anyOf.length > 0 : false) return buildSampleFromSchema(schema.anyOf[0])
  if (schema.type === 'object' || schema.properties) {
    const obj: Record<string, any> = {}
    const props = schema.properties || {}
    for (const [k, v] of Object.entries(props)) {
      const val = buildSampleFromSchema(v)
      if (val !== undefined) obj[k] = val
    }
    return obj
  }
  if (schema.type === 'array') {
    const itemVal = buildSampleFromSchema(schema.items)
    return itemVal !== undefined ? [itemVal] : []
  }
  if (schema.type === 'integer' || schema.type === 'number') return 1
  if (schema.type === 'boolean') return true
  if (schema.type === 'string') return 'string'
  return undefined
}

function extractBodyContent(spec: Record<string, any> | null | undefined) {
  const rb = spec?.requestBody
  if (!rb || typeof rb !== 'object' || !rb.content) return null
  const contentTypes = Object.keys(rb.content)
  if (contentTypes.length === 0) return null
  const ct = contentTypes.includes('application/json') ? 'application/json' : contentTypes[0]
  const media = rb.content[ct] || {}
  return {
    contentType: ct,
    description: rb.description || '',
    required: Boolean(rb.required),
    schema: media.schema || null,
    example: media.example !== undefined ? media.example : buildSampleFromSchema(media.schema),
  }
}

function formatSchemaConstraints(schema: any): string[] {
  if (!schema || typeof schema !== 'object') return []
  const tags: string[] = []

  const hasMin = typeof schema.minimum === 'number'
  const hasMax = typeof schema.maximum === 'number'
  const hasExMin = typeof schema.exclusiveMinimum === 'number'
  const hasExMax = typeof schema.exclusiveMaximum === 'number'
  if (hasMin || hasMax || hasExMin || hasExMax) {
    const low = hasExMin ? `${schema.exclusiveMinimum} < ` : (hasMin ? `${schema.minimum} ≤ ` : '')
    const high = hasExMax ? ` < ${schema.exclusiveMaximum}` : (hasMax ? ` ≤ ${schema.maximum}` : '')
    if (low ? Boolean(high) : false) {
      tags.push(`范围 ${low}x${high}`)
    } else if (hasExMin) {
      tags.push(`> ${schema.exclusiveMinimum}`)
    } else if (hasMin) {
      tags.push(`≥ ${schema.minimum}`)
    } else if (hasExMax) {
      tags.push(`< ${schema.exclusiveMaximum}`)
    } else if (hasMax) {
      tags.push(`≤ ${schema.maximum}`)
    }
  }

  const hasMinItems = typeof schema.minItems === 'number'
  const hasMaxItems = typeof schema.maxItems === 'number'
  if (hasMinItems ? hasMaxItems : false) {
    tags.push(`数量 ${schema.minItems}~${schema.maxItems} 项`)
  } else if (hasMinItems) {
    tags.push(`最少 ${schema.minItems} 项`)
  } else if (hasMaxItems) {
    tags.push(`最多 ${schema.maxItems} 项`)
  }

  const hasMinLen = typeof schema.minLength === 'number'
  const hasMaxLen = typeof schema.maxLength === 'number'
  if (hasMinLen ? hasMaxLen : false) {
    tags.push(`长度 ${schema.minLength}~${schema.maxLength}`)
  } else if (hasMinLen) {
    tags.push(`最短 ${schema.minLength}`)
  } else if (hasMaxLen) {
    tags.push(`最长 ${schema.maxLength}`)
  }

  if (typeof schema.pattern === 'string' ? schema.pattern.length > 0 : false) {
    tags.push(`正则 ${schema.pattern}`)
  }

  return tags
}

function SchemaFields({
  schema,
  depth = 0,
}: {
  schema: any
  depth?: number
}) {
  if (!schema || typeof schema !== 'object') return null
  const props = schema.properties || (schema.type === 'array' ? schema.items?.properties : null)
  if (!props || typeof props !== 'object') return null
  const reqSet = new Set<string>(Array.isArray(schema.required) ? schema.required : [])
  const entries = Object.entries(props)
  if (entries.length === 0) return null

  return (
    <div className={depth > 0 ? 'mt-2 pl-4 border-l border-zinc-200 space-y-2' : 'divide-y divide-zinc-100 rounded-xl border border-zinc-200 bg-white overflow-hidden'}>
      {entries.map(([name, prop]: [string, any]) => {
        const isReq = reqSet.has(name)
        const typeStr = formatSchemaType(prop)
        const constraints = formatSchemaConstraints(prop)
        const hasChildren = Boolean(prop?.properties || (prop?.type === 'array' ? prop?.items?.properties : false))
        return (
          <div key={name} className={depth > 0 ? 'py-1.5' : 'px-4 py-3'}>
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="flex items-center gap-1.5 flex-wrap">
                  <code className="text-[13px] font-semibold text-zinc-900">{name}</code>
                  {isReq ? <span className="text-red-500 text-xs font-bold" title="必填">*</span> : null}
                  {prop?.default !== undefined ? (
                    <span className="text-[11px] px-1.5 py-0.5 rounded bg-zinc-100 text-zinc-600 font-mono">
                      默认 {JSON.stringify(prop.default)}
                    </span>
                  ) : null}
                  {constraints.map((c, ci) => (
                    <span key={ci} className="text-[11px] px-1.5 py-0.5 rounded bg-zinc-100 text-zinc-600 font-mono">
                      {c}
                    </span>
                  ))}
                </div>
                {prop?.description ? (
                  <p className="text-xs text-zinc-500 mt-1 leading-relaxed">{prop.description}</p>
                ) : null}
                {Array.isArray(prop?.enum) ? (
                  <div className="flex flex-wrap gap-1 mt-1.5">
                    {prop.enum.map((ev: any, idx: number) => (
                      <span key={idx} className="text-[11px] font-mono px-1.5 py-0.5 rounded border border-zinc-200 bg-zinc-50 text-zinc-700">
                        {JSON.stringify(ev)}
                      </span>
                    ))}
                  </div>
                ) : null}
                {prop?.example !== undefined ? (
                  <div className="text-[11px] text-zinc-400 mt-1 font-mono">
                    示例: {JSON.stringify(prop.example)}
                  </div>
                ) : null}
              </div>
              <span className="shrink-0 text-xs font-mono text-zinc-500 bg-zinc-50 border border-zinc-200 px-2 py-0.5 rounded-md">
                {typeStr}
              </span>
            </div>
            {hasChildren ? <SchemaFields schema={prop.type === 'array' ? prop.items : prop} depth={depth + 1} /> : null}
          </div>
        )
      })}
    </div>
  )
}

export function ApiDocDrawer({ item, currencySymbol, onClose }: ApiDocDrawerProps) {
  const [lang, setLang] = useState<'curl' | 'js' | 'python'>('curl')
  const [copiedKey, setCopiedKey] = useState('')

  const copyText = (key: string, text: string) => {
    navigator.clipboard.writeText(text)
    setCopiedKey(key)
    setTimeout(() => setCopiedKey(''), 1500)
  }

  const origin = typeof window !== 'undefined' ? window.location.origin : 'http://localhost:8080'
  const method = (item?.methods?.[0] || 'GET').toUpperCase()
  const spec = item?.openapi_spec || null
  const bodyInfo = useMemo(() => extractBodyContent(spec), [spec])

  const groupedParams = useMemo(() => {
    const out: Record<string, any[]> = { path: [], query: [], header: [] }
    const params = Array.isArray(spec?.parameters) ? spec.parameters : []
    for (const p of params) {
      if (p?.in === 'path' || p?.in === 'query' || p?.in === 'header') {
        out[p.in].push(p)
      }
    }
    return out
  }, [spec])

  const codeSnippets = useMemo(() => {
    if (!item) return { curl: '', js: '', python: '' }
    let fullPath = item.path
    for (const p of groupedParams.path) {
      const val = p.example ?? p.schema?.default ?? `{${p.name}}`
      fullPath = fullPath.replace(`:${p.name}`, String(val)).replace(`{${p.name}}`, String(val))
    }
    const qs = groupedParams.query
      .map((p) => `${encodeURIComponent(p.name)}=${encodeURIComponent(String(p.example ?? p.schema?.default ?? 'value'))}`)
      .join('&')
    const url = `${origin}${fullPath}${qs ? '?' + qs : ''}`
    const bodyStr = bodyInfo?.example !== undefined ? JSON.stringify(bodyInfo.example, null, 2) : ''
    const hasBody = method !== 'GET' ? Boolean(bodyStr) : false

    // cURL
    const curlLines = [`curl -X ${method} "${url}"`]
    if (item.require_auth) curlLines.push(`  -H "Authorization: Bearer <YOUR_API_KEY>"`)
    if (hasBody) curlLines.push(`  -H "Content-Type: ${bodyInfo?.contentType || 'application/json'}"`)
    for (const h of groupedParams.header) {
      curlLines.push(`  -H "${h.name}: ${h.example ?? h.schema?.default ?? 'value'}"`)
    }
    if (hasBody) curlLines.push(`  -d '${JSON.stringify(bodyInfo?.example)}'`)

    // JavaScript fetch
    const jsHeaders: Record<string, string> = {}
    if (item.require_auth) jsHeaders['Authorization'] = 'Bearer <YOUR_API_KEY>'
    if (hasBody) jsHeaders['Content-Type'] = bodyInfo?.contentType || 'application/json'
    for (const h of groupedParams.header) {
      jsHeaders[h.name] = String(h.example ?? h.schema?.default ?? 'value')
    }
    const jsOpts: string[] = [`  method: '${method}'`]
    if (Object.keys(jsHeaders).length > 0) {
      jsOpts.push(`  headers: ${JSON.stringify(jsHeaders, null, 4).replace(/\n/g, '\n  ')}`)
    }
    if (hasBody) {
      jsOpts.push(`  body: JSON.stringify(${bodyStr.replace(/\n/g, '\n  ')})`)
    }
    const js = `const res = await fetch('${url}', {\n${jsOpts.join(',\n')}\n});\nconst data = await res.json();\nconsole.log(data);`

    // Python requests
    const pyLines = [`import requests`, ``, `url = "${url}"`]
    const pyHeaders: Record<string, string> = {}
    if (item.require_auth) pyHeaders['Authorization'] = 'Bearer <YOUR_API_KEY>'
    for (const h of groupedParams.header) {
      pyHeaders[h.name] = String(h.example ?? h.schema?.default ?? 'value')
    }
    if (Object.keys(pyHeaders).length > 0) {
      pyLines.push(`headers = ${JSON.stringify(pyHeaders, null, 2)}`)
    }
    if (hasBody) {
      pyLines.push(`payload = ${bodyStr}`)
      pyLines.push(`resp = requests.${method.toLowerCase()}(url, ${Object.keys(pyHeaders).length > 0 ? 'headers=headers, ' : ''}json=payload)`)
    } else {
      pyLines.push(`resp = requests.${method.toLowerCase()}(url${Object.keys(pyHeaders).length > 0 ? ', headers=headers' : ''})`)
    }
    pyLines.push(`print(resp.json())`)

    return {
      curl: curlLines.join(' \\\n'),
      js,
      python: pyLines.join('\n'),
    }
  }, [item, origin, method, groupedParams, bodyInfo])

  if (!item) return null

  const effectivePrice = item.effective_price_micro !== undefined ? item.effective_price_micro : item.price_micro
  const responses = spec?.responses && typeof spec.responses === 'object' ? Object.entries(spec.responses) : []
  const notes = typeof spec?.['x-notes'] === 'string' ? spec['x-notes'] : ''
  const hasAnyParam = groupedParams.path.length > 0 || groupedParams.query.length > 0 || groupedParams.header.length > 0 || Boolean(bodyInfo)

  return (
    <div className="fixed inset-0 z-50 flex justify-end bg-black/40 backdrop-blur-[1px]" onClick={onClose}>
      <div
        className="w-full max-w-2xl bg-zinc-50 h-full shadow-2xl border-l border-zinc-200 flex flex-col overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="px-6 py-4 bg-white border-b border-zinc-200 flex items-start justify-between gap-4 shrink-0">
          <div className="min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <h2 className="text-base font-semibold text-zinc-900 truncate">{item.name}</h2>
              {(item.methods || ['GET']).map((m: string) => (
                <Badge key={m} variant="default" className="font-mono text-[11px]">{m}</Badge>
              ))}
              <Badge variant={item.require_auth ? 'outline' : 'secondary'} className="text-[11px]">
                {item.require_auth ? '需要 API Key' : '免鉴权'}
              </Badge>
            </div>
            {item.description ? <p className="text-xs text-zinc-500 mt-1">{item.description}</p> : null}
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <a
              href={`${getConsoleBase()}/api/public/openapi.json`}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 text-xs text-zinc-600 hover:text-zinc-900 px-2.5 h-7 rounded-md border border-zinc-200 bg-white"
              title="查看完整 OpenAPI 3.0.3 JSON"
            >
              <FileCode2 className="h-3.5 w-3.5" />
              OpenAPI
              <ExternalLink className="h-3 w-3" />
            </a>
            <button onClick={onClose} className="p-1.5 rounded-md text-zinc-500 hover:bg-zinc-100 hover:text-zinc-900">
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>

        {/* Scrollable Body */}
        <div className="flex-1 overflow-y-auto p-6 space-y-6">
          {/* Endpoint URL & Billing */}
          <div className="rounded-xl border border-zinc-200 bg-white p-4 space-y-3">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-zinc-500">请求地址</span>
              <span className="text-xs font-medium text-zinc-900">
                {item.billing_mode === 'free' ? '免费' : fmtPrice(effectivePrice, currencySymbol)}
              </span>
            </div>
            <div className="flex items-center gap-2 rounded-lg bg-zinc-50 border border-zinc-200 px-3 py-2">
              <code className="text-xs font-mono text-zinc-900 flex-1 break-all">{origin}{item.path}</code>
              <Button
                variant="outline"
                size="sm"
                className="h-7 px-2 text-xs shrink-0"
                onClick={() => copyText('url', `${origin}${item.path}`)}
              >
                {copiedKey === 'url' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              </Button>
            </div>
            <div className="flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-zinc-500">
              {item.require_auth ? <span>鉴权请求头：<code className="text-zinc-800">Authorization: Bearer gw-...</code></span> : null}
              {item.billing_mode === 'per_success' ? (
                <span>
                  计费条件：按成功计费
                  {item.charge_condition?.http_status?.length ? ` (HTTP ${item.charge_condition.http_status.join('/')})` : ' (HTTP 200)'}
                  {item.charge_condition?.json_match?.path ? ` 且 ${item.charge_condition.json_match.path} ${item.charge_condition.json_match.operator || 'eq'} ${JSON.stringify(item.charge_condition.json_match.value)}` : ''}
                </span>
              ) : null}
              {item.billing_mode === 'per_call' ? <span>计费条件：按次计费</span> : null}
            </div>

            {/* Rate Limit Info */}
            {(() => {
              const groups = item.group_rate_limits || []
              const hasGroups = groups.length > 0
              const defQps = item.default_rate_limit?.qps ?? item.rate_limit_qps ?? 0
              const defRpm = item.default_rate_limit?.rpm ?? item.rate_limit_rpm ?? 0
              const defRpd = item.default_rate_limit?.rpd ?? item.rate_limit_rpd ?? 0
              const fmtLimit = (qps: number, rpm: number, rpd: number) => {
                const parts: string[] = []
                if (qps > 0) parts.push(`${qps} 次/秒`)
                if (rpm > 0) parts.push(`${rpm} 次/分`)
                if (rpd > 0) parts.push(`${rpd} 次/天`)
                return parts.length > 0 ? parts.join(' · ') : '不限速'
              }
              const defaultLabel = item.require_auth
                ? (hasGroups ? '默认（其他未配置分组）' : '默认（所有分组）')
                : (hasGroups ? '无 Key（按 IP） / 其他分组' : '无 Key（按 IP） / 默认')
              return (
                <div className="pt-2.5 border-t border-zinc-100">
                  <div className="rounded-lg border border-zinc-200/80 bg-zinc-50/70 overflow-hidden">
                    <div className="px-3 py-1.5 border-b border-zinc-200/70 text-[11px] font-medium text-zinc-500 flex items-center justify-between gap-2">
                      <span className="inline-flex items-center gap-1 text-zinc-600">
                        <Gauge className="h-3.5 w-3.5 text-zinc-400" />
                        限速策略
                      </span>
                      <span className="font-normal text-zinc-400">
                        {item.require_auth ? '需 API Key · 按用户统计' : '无 Key 按 IP · 携带 Key 按分组'}
                      </span>
                    </div>
                    <div className="divide-y divide-zinc-200/60 text-xs">
                      <div className="px-3 py-2 flex items-center justify-between gap-2">
                        <span className="text-zinc-600">{defaultLabel}</span>
                        <span className="font-mono text-[11px] text-zinc-800">
                          {fmtLimit(defQps, defRpm, defRpd)}
                        </span>
                      </div>
                      {groups.map((gl) => (
                        <div
                          key={gl.group_id}
                          className={`px-3 py-2 flex items-center justify-between gap-2 ${
                            gl.is_current ? 'bg-zinc-900/[0.04] font-medium' : ''
                          }`}
                        >
                          <span className="flex items-center gap-1.5 text-zinc-800">
                            <span>{gl.group_name}</span>
                            {gl.is_current ? (
                              <Badge variant="default" className="text-[10px] px-1.5 py-0">当前分组</Badge>
                            ) : null}
                          </span>
                          <span className="font-mono text-[11px] text-zinc-800">
                            {fmtLimit(gl.qps, gl.rpm, gl.rpd)}
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>
                </div>
              )
            })()}
          </div>

          {/* Parameters (Path / Query / Header) */}
          {(['path', 'query', 'header'] as const).map((loc) => {
            const list = groupedParams[loc]
            if (list.length === 0) return null
            const titleMap = { path: '路径参数 (Path)', query: '查询参数 (Query)', header: '请求头参数 (Header)' }
            return (
              <div key={loc} className="space-y-2">
                <h3 className="text-sm font-semibold text-zinc-900">{titleMap[loc]}</h3>
                <div className="divide-y divide-zinc-100 rounded-xl border border-zinc-200 bg-white overflow-hidden">
                  {list.map((p: any, idx: number) => {
                    const pConstraints = formatSchemaConstraints(p.schema)
                    return (
                    <div key={idx} className="px-4 py-3 flex items-start justify-between gap-3">
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5 flex-wrap">
                          <code className="text-[13px] font-semibold text-zinc-900">{p.name}</code>
                          {p.required ? <span className="text-red-500 text-xs font-bold" title="必填">*</span> : null}
                          {p.schema?.default !== undefined ? (
                            <span className="text-[11px] px-1.5 py-0.5 rounded bg-zinc-100 text-zinc-600 font-mono">
                              默认 {JSON.stringify(p.schema.default)}
                            </span>
                          ) : null}
                          {pConstraints.map((c, ci) => (
                            <span key={ci} className="text-[11px] px-1.5 py-0.5 rounded bg-zinc-100 text-zinc-600 font-mono">
                              {c}
                            </span>
                          ))}
                        </div>
                        {p.description ? <p className="text-xs text-zinc-500 mt-1">{p.description}</p> : null}
                        {Array.isArray(p.schema?.enum) ? (
                          <div className="flex flex-wrap gap-1 mt-1.5">
                            {p.schema.enum.map((ev: any, ei: number) => (
                              <span key={ei} className="text-[11px] font-mono px-1.5 py-0.5 rounded border border-zinc-200 bg-zinc-50 text-zinc-700">
                                {JSON.stringify(ev)}
                              </span>
                            ))}
                          </div>
                        ) : null}
                        {p.example !== undefined ? (
                          <div className="text-[11px] text-zinc-400 mt-1 font-mono">示例: {JSON.stringify(p.example)}</div>
                        ) : null}
                      </div>
                      <span className="shrink-0 text-xs font-mono text-zinc-500 bg-zinc-50 border border-zinc-200 px-2 py-0.5 rounded-md">
                        {formatSchemaType(p.schema)}
                      </span>
                    </div>
                    )
                  })}
                </div>
              </div>
            )
          })}

          {/* Request Body */}
          {bodyInfo ? (
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-semibold text-zinc-900">请求参数 (Body)</h3>
                <span className="text-[11px] font-mono text-zinc-500">{bodyInfo.contentType}</span>
              </div>
              {bodyInfo.description ? <p className="text-xs text-zinc-500">{bodyInfo.description}</p> : null}
              <SchemaFields schema={bodyInfo.schema} />
            </div>
          ) : null}

          {!hasAnyParam ? (
            <div className="rounded-xl border border-dashed border-zinc-300 bg-white p-5 text-center text-xs text-zinc-500">
              该接口暂未配置 OpenAPI 传入参数说明，可直接参考下方调用示例或联系管理员补充。
            </div>
          ) : null}

          {/* Code Snippets */}
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold text-zinc-900">调用示例</h3>
              <div className="flex items-center gap-1">
                {(['curl', 'js', 'python'] as const).map((k) => (
                  <button
                    key={k}
                    onClick={() => setLang(k)}
                    className={`px-2.5 py-1 text-xs rounded-md font-medium transition-colors ${
                      lang === k ? 'bg-zinc-900 text-white' : 'text-zinc-600 hover:bg-zinc-200/70'
                    }`}
                  >
                    {k === 'curl' ? 'cURL' : k === 'js' ? 'JavaScript' : 'Python'}
                  </button>
                ))}
              </div>
            </div>
            <div className="relative rounded-xl bg-zinc-950 text-zinc-100 p-4 font-mono text-xs overflow-x-auto">
              <button
                onClick={() => copyText('code', codeSnippets[lang])}
                className="absolute top-2.5 right-2.5 inline-flex items-center gap-1 px-2 py-1 rounded bg-zinc-800 hover:bg-zinc-700 text-zinc-200 text-[11px]"
              >
                {copiedKey === 'code' ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                {copiedKey === 'code' ? '已复制' : '复制'}
              </button>
              <pre className="pr-14 leading-relaxed whitespace-pre-wrap break-all">{codeSnippets[lang]}</pre>
            </div>
          </div>

          {/* Responses */}
          {responses.length > 0 ? (
            <div className="space-y-2">
              <h3 className="text-sm font-semibold text-zinc-900">响应示例</h3>
              <div className="space-y-3">
                {responses.map(([code, resp]: [string, any]) => {
                  const jsonMedia = resp?.content?.['application/json']
                  const sample = jsonMedia?.example !== undefined ? jsonMedia.example : buildSampleFromSchema(jsonMedia?.schema)
                  return (
                    <div key={code} className="rounded-xl border border-zinc-200 bg-white overflow-hidden">
                      <div className="px-4 py-2.5 bg-zinc-50 border-b border-zinc-200 flex items-center gap-2">
                        <Badge variant={code.startsWith('2') ? 'default' : 'outline'} className="font-mono text-[11px]">
                          HTTP {code}
                        </Badge>
                        <span className="text-xs text-zinc-600">{resp?.description || '响应'}</span>
                      </div>
                      {sample !== undefined ? (
                        <pre className="p-4 text-xs font-mono text-zinc-800 overflow-x-auto leading-relaxed">
                          {JSON.stringify(sample, null, 2)}
                        </pre>
                      ) : null}
                    </div>
                  )
                })}
              </div>
            </div>
          ) : null}

          {/* Extra Notes */}
          {notes ? (
            <div className="space-y-2">
              <h3 className="text-sm font-semibold text-zinc-900">注意事项</h3>
              <div className="rounded-xl border border-zinc-200 bg-white p-4 text-xs text-zinc-600 whitespace-pre-wrap leading-relaxed">
                {notes}
              </div>
            </div>
          ) : null}
        </div>
      </div>
    </div>
  )
}
