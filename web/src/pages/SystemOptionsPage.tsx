import React, { useEffect, useRef, useState } from 'react'
import { Upload, RotateCcw } from 'lucide-react'
import { apiRequest, type TrendPoint } from '../lib/api'
import { formatMicro, toMicro } from '../lib/utils'
import { TrendChart } from '../components/TrendChart'
import { BrandLogo } from '../components/BrandLogo'
import {
  Button,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  Input,
  Label,
  Select,
  Textarea,
} from '../components/ui/primitives'

export function SystemOptionsPage({
  currencySymbol,
  onOptionsSaved,
}: {
  currencySymbol: string
  onOptionsSaved: () => void
}) {
  const [stats, setStats] = useState<any>(null)
  const [trend, setTrend] = useState<TrendPoint[]>([])
  const [siteName, setSiteName] = useState('API Gateway')
  const [siteIcon, setSiteIcon] = useState('')
  const [allowRegister, setAllowRegister] = useState('true')
  const [bonusYuan, setBonusYuan] = useState('0')
  const [symbol, setSymbol] = useState('¥')
  const [notice, setNotice] = useState('')
  const [homeTitle, setHomeTitle] = useState('')
  const [homeSubtitle, setHomeSubtitle] = useState('')
  const [homeContent, setHomeContent] = useState('')
  const [footerText, setFooterText] = useState('')
  const [saving, setSaving] = useState(false)
  const [msg, setMsg] = useState('')
  const fileInputRef = useRef<HTMLInputElement | null>(null)

  useEffect(() => {
    Promise.all([
      apiRequest<any>('/admin/stats'),
      apiRequest<{ options: Record<string, string> }>('/admin/options'),
      apiRequest<{ series: TrendPoint[] }>('/admin/stats/trend?days=7'),
    ])
      .then(([sRes, oRes, tRes]) => {
        setStats(sRes)
        setTrend(tRes.series || [])
        const opts = oRes.options || {}
        if (opts.site_name !== undefined) setSiteName(opts.site_name)
        setSiteIcon(opts.site_icon || '')
        if (opts.allow_register !== undefined) setAllowRegister(opts.allow_register)
        if (opts.register_bonus_micro !== undefined) {
          setBonusYuan(formatMicro(parseInt(opts.register_bonus_micro, 10) || 0))
        }
        if (opts.currency_symbol !== undefined) setSymbol(opts.currency_symbol)
        setNotice(opts.notice || '')
        setHomeTitle(opts.home_title || '')
        setHomeSubtitle(opts.home_subtitle || '')
        setHomeContent(opts.home_content || '')
        setFooterText(opts.footer_text || '')
      })
      .catch(() => {})
  }, [])

  const handleIconUpload = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    if (file.size > 256 * 1024) {
      setMsg('图标文件不能超过 256 KB，建议使用压缩后的 PNG / SVG / ICO')
      return
    }
    const reader = new FileReader()
    reader.onload = () => {
      if (typeof reader.result === 'string') {
        setSiteIcon(reader.result)
        setMsg('图标已加载，请点击下方「保存设置」使其生效')
      }
    }
    reader.readAsDataURL(file)
    e.target.value = ''
  }

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    setMsg('')
    try {
      await apiRequest('/admin/options', {
        method: 'PUT',
        body: {
          site_name: siteName.trim() || 'API Gateway',
          site_icon: siteIcon.trim(),
          allow_register: allowRegister,
          register_bonus_micro: String(toMicro(bonusYuan)),
          currency_symbol: symbol.trim() || '¥',
          notice: notice.trim(),
          home_title: homeTitle.trim(),
          home_subtitle: homeSubtitle.trim(),
          home_content: homeContent.trim(),
          footer_text: footerText.trim(),
        },
      })
      setMsg('系统设置已保存并立即生效')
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
        <p className="text-xs text-zinc-500 mt-0.5">站点图标、公告、主页内容编辑与全站运营指标</p>
      </div>

      {stats && (
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-4">
          <Card>
            <CardHeader className="pb-1">
              <CardDescription>全站请求 / 计费次数</CardDescription>
              <CardTitle className="text-lg sm:text-xl font-mono tabular-nums">
                {stats.total_requests} / {stats.charged_count}
              </CardTitle>
            </CardHeader>
          </Card>
          <Card>
            <CardHeader className="pb-1">
              <CardDescription>累计营收 / 成本</CardDescription>
              <CardTitle className="text-lg sm:text-xl font-mono tabular-nums">
                {currencySymbol}{formatMicro(stats.total_revenue)}
              </CardTitle>
            </CardHeader>
            <CardContent className="pt-0 text-xs text-zinc-500 tabular-nums">
              上游成本：{currencySymbol}{formatMicro(stats.total_cost)}
            </CardContent>
          </Card>
          <Card>
            <CardHeader className="pb-1">
              <CardDescription>注册用户数</CardDescription>
              <CardTitle className="text-lg sm:text-xl font-mono tabular-nums">{stats.users_count}</CardTitle>
            </CardHeader>
          </Card>
          <Card>
            <CardHeader className="pb-1">
              <CardDescription>路由 / 上游数量</CardDescription>
              <CardTitle className="text-lg sm:text-xl font-mono tabular-nums">
                {stats.routes_count} / {stats.upstreams_count}
              </CardTitle>
            </CardHeader>
          </Card>
        </div>
      )}

      <TrendChart
        title="全站近 7 日调用与营收趋势"
        description="聚合所有用户的每日请求量与计费总额"
        series={trend}
        currency={currencySymbol}
      />

      <Card className="max-w-2xl">
        <CardHeader>
          <CardTitle>站点、图标、公告与首页内容配置</CardTitle>
          <CardDescription>修改后即时生效，公开主页、浏览器标签页图标与控制台同步更新</CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSave} className="space-y-5">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-1">
                <Label>站点名称</Label>
                <Input value={siteName} onChange={(e) => setSiteName(e.target.value)} required />
              </div>
              <div className="space-y-1">
                <Label>货币符号</Label>
                <Input value={symbol} onChange={(e) => setSymbol(e.target.value)} />
              </div>
            </div>

            {/* Site Logo & Favicon */}
            <div className="space-y-2 rounded-md border border-zinc-200 bg-zinc-50/50 p-3">
              <Label>网站图标（导航栏 Logo & 浏览器 Favicon）</Label>
              <div className="flex flex-wrap items-center gap-3">
                <BrandLogo siteIcon={siteIcon} siteName={siteName} className="h-10 w-10" />
                <div className="flex-1 min-w-[200px]">
                  <Input
                    value={siteIcon}
                    onChange={(e) => setSiteIcon(e.target.value)}
                    placeholder="输入图片 URL，或点击右侧上传本地 PNG / SVG / ICO"
                  />
                </div>
                <input
                  ref={fileInputRef}
                  type="file"
                  accept="image/png,image/jpeg,image/svg+xml,image/x-icon,image/webp"
                  className="hidden"
                  onChange={handleIconUpload}
                />
                <div className="flex items-center gap-1.5">
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => fileInputRef.current?.click()}
                  >
                    <Upload className="h-3.5 w-3.5" /> 上传图片
                  </Button>
                  {siteIcon && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => setSiteIcon('')}
                      title="恢复默认图标"
                    >
                      <RotateCcw className="h-3.5 w-3.5" />
                    </Button>
                  )}
                </div>
              </div>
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
                <Label>新用户注册赠送额度 ({symbol})</Label>
                <Input value={bonusYuan} onChange={(e) => setBonusYuan(e.target.value)} />
              </div>
            </div>

            <div className="space-y-1">
              <Label>站点公告（展示在公开主页和用户总览顶部，留空隐藏）</Label>
              <Textarea
                rows={2}
                value={notice}
                onChange={(e) => setNotice(e.target.value)}
                placeholder="例如：欢迎使用本 API 网关，新用户注册即送体验额度..."
              />
            </div>

            <div className="space-y-1">
              <Label>首页主标题</Label>
              <Input
                value={homeTitle}
                onChange={(e) => setHomeTitle(e.target.value)}
                placeholder="统一 HTTP API 聚合与商业化网关"
              />
            </div>

            <div className="space-y-1">
              <Label>首页副标题</Label>
              <Input
                value={homeSubtitle}
                onChange={(e) => setHomeSubtitle(e.target.value)}
                placeholder="一站式管理多源上游接口、动态路由改写、Key 鉴权限流与按次精准计费。"
              />
            </div>

            <div className="space-y-1">
              <Label>首页自定义介绍内容（可选，支持多行文本，展示在首页特性卡片下方）</Label>
              <Textarea
                rows={4}
                value={homeContent}
                onChange={(e) => setHomeContent(e.target.value)}
                placeholder="可填写服务说明、充值联系方式、文档地址、SLA 承诺等..."
              />
            </div>

            <div className="space-y-1">
              <Label>页脚自定义文案</Label>
              <Input
                value={footerText}
                onChange={(e) => setFooterText(e.target.value)}
                placeholder="Powered by API Gateway"
              />
            </div>

            {msg && <p className="text-xs text-zinc-700 bg-zinc-100 rounded-md px-3 py-2">{msg}</p>}
            <Button type="submit" disabled={saving}>{saving ? '保存中...' : '保存设置'}</Button>
          </form>
        </CardContent>
      </Card>
    </div>
  )
}
