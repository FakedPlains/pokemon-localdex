/**
 * SafeImage — 带图片代理和错误处理的 Image 组件
 *
 * 微信小程序对外部图片域名有白名单限制，且 52Poké 图床开启了严格 Referer 防盗链，
 * 通过自身 Go 后端的 `/api/image-proxy` 转发并缓存第三方图片，
 * 只需将自有 API 域名配置到微信后台的「downloadFile 合法域名」即可。
 */

import { useState, useMemo, useEffect } from 'react'
import { View, Text, Image } from '@tarojs/components'
import { apiBaseUrl } from '../../utils/config'

// 需要走后端图片代理的域名列表
const PROXY_DOMAINS = [
  's1.52poke.com',
  's2.52poke.com',
  'media.52poke.com',
  'wiki.52poke.com',
  'raw.githubusercontent.com'
]

/**
 * 判断 URL 是否需要代理
 */
function needsProxy(url) {
  if (!url) return false
  try {
    const hostname = new URL(url).hostname.toLowerCase()
    return PROXY_DOMAINS.some(d => hostname === d || hostname.endsWith('.' + d))
  } catch {
    return false
  }
}

/**
 * 生成代理后的 URL
 */
function getProxiedUrl(url) {
  if (!url) return ''
  if (!needsProxy(url)) return url
  const base = (apiBaseUrl || '').replace(/\/+$/, '')
  return `${base}/api/image-proxy?url=${encodeURIComponent(url)}`
}

export default function SafeImage({ src, mode = 'aspectFit', className = '', style = {}, lazyLoad = false }) {
  const [errored, setErrored] = useState(false)

  const finalSrc = useMemo(() => getProxiedUrl(src), [src])

  useEffect(() => {
    setErrored(false)
  }, [finalSrc])

  if (!src || errored) {
    return (
      <View
        className={className}
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          background: '#f5f5f5',
          ...style
        }}
      >
        <Text style={{ fontSize: '48rpx', color: '#ccc' }}>?</Text>
      </View>
    )
  }

  return (
    <Image
      className={className}
      style={style}
      src={finalSrc}
      mode={mode}
      lazyLoad={lazyLoad}
      onError={() => setErrored(true)}
    />
  )
}
