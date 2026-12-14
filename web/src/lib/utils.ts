import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

export function formatMicro(micro: number, symbol = ''): string {
  const val = (micro || 0) / 1_000_000
  const formatted = val.toFixed(6).replace(/\.?0+$/, '')
  return `${symbol}${formatted || '0'}`
}

export function toMicro(amountStr: string): number {
  const n = Number(amountStr)
  if (!Number.isFinite(n)) return 0
  return Math.round(n * 1_000_000)
}

export function formatTime(iso?: string | null): string {
  if (!iso) return '-'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString('zh-CN', { hour12: false })
}
