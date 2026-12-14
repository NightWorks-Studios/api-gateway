import React, { useEffect, useState } from 'react'
import { cn } from '../lib/utils'

export function BrandLogo({
  siteIcon,
  siteName,
  className,
}: {
  siteIcon?: string
  siteName?: string
  className?: string
}) {
  const [imgErr, setImgErr] = useState(false)

  useEffect(() => {
    setImgErr(false)
  }, [siteIcon])

  const trimmed = (siteIcon || '').trim()
  if (trimmed && !imgErr) {
    return (
      <img
        src={trimmed}
        alt={siteName || 'Logo'}
        onError={() => setImgErr(true)}
        className={cn(
          'h-7 w-7 shrink-0 rounded-md border border-zinc-200 bg-white object-contain p-0.5',
          className
        )}
      />
    )
  }

  return (
    <div
      className={cn(
        'flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-zinc-950 text-xs font-bold text-white',
        className
      )}
    >
      GW
    </div>
  )
}

export function useFavicon(siteIcon?: string) {
  useEffect(() => {
    const icon = (siteIcon || '').trim()
    if (!icon) return
    let link = document.querySelector<HTMLLinkElement>("link[rel~='icon']")
    if (!link) {
      link = document.createElement('link')
      link.rel = 'icon'
      document.head.appendChild(link)
    }
    link.href = icon
  }, [siteIcon])
}
