import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { HeaderAd as HeaderAdData } from '../types';

interface HeaderAdProps {
  ad: HeaderAdData;
  // 显隐/布局类由调用方传入（默认 block）；Header 用它挂容器查询
  className?: string;
}

// 后端已校验 link_url 只能是 https、image_url 只能是站内素材 /ads/<文件名> 或 https；
// 这里再挡一道，避免旧后端/异常数据把 javascript: 等地址渲染成可点击链接。
// 拒绝空白、控制字符（含 C1）、格式字符（零宽空格、BOM 等）与反斜杠，与后端
// internal/config/header_ad.go 的 containsControlOrSpace 按同一组 Unicode 类别判定。
// 浏览器解析 URL 时会删掉 tab/换行，"/\t/evil" 会变成协议相对的 "//evil"，所以这一步不能省。
const UNSAFE_CHARS = /[\p{Cc}\p{Cf}\p{Z}\s\\]/u;

const AD_ASSET_PATH = /^\/ads\/[A-Za-z0-9][A-Za-z0-9._-]*\.(png|jpe?g|webp)$/i;

function hasUnsafeChars(url: string): boolean {
  return UNSAFE_CHARS.test(url);
}

function isSafeLink(url: string): boolean {
  // https:// 之后必须紧跟主机名（排除 https:///x、https://@x 这类），再用浏览器解析器核对
  if (hasUnsafeChars(url) || !/^https:\/\/[^/@?#:]/i.test(url)) return false;
  try {
    const u = new URL(url);
    return u.protocol === 'https:' && u.hostname !== '' && u.username === '' && u.password === '';
  } catch {
    return false; // 非法端口（:abc、:65536）等浏览器打不开的地址
  }
}

function isSafeImage(url: string): boolean {
  // 站内素材：与后端 adAssetNamePattern 同一规则（单层文件名、静态位图扩展名）；其余只接受 https
  return AD_ASSET_PATH.test(url) || isSafeLink(url);
}

/**
 * 页头广告位（meta.header_ad）。
 * - 高度上限 48px、宽度随图片比例自适应；空间不够时等比缩小，不挤压两侧按钮
 * - 不加常驻边框（素材通常自带边框，叠加会成双框），仅悬停时描边
 * - 角标明示「广告」；链接 rel=sponsored，新窗口打开、不带来源页
 * - 图片加载失败时整块不渲染（不留破图）
 * - loading=lazy：窄屏下容器被 CSS 隐藏时浏览器不会下载素材
 */
export function HeaderAd({ ad, className = 'block' }: HeaderAdProps) {
  const { t } = useTranslation();
  const [failedSrc, setFailedSrc] = useState<string | null>(null);

  if (!isSafeLink(ad.link_url) || !isSafeImage(ad.image_url) || failedSrc === ad.image_url) {
    return null;
  }

  const label = t('header.adLabel');

  return (
    <a
      href={ad.link_url}
      target="_blank"
      rel="sponsored noopener noreferrer"
      title={ad.alt}
      aria-label={`${label}: ${ad.alt}`}
      className={`relative min-w-0 max-w-full overflow-hidden rounded-lg hover:ring-1 hover:ring-accent/50 transition-shadow focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:outline-none ${className}`}
    >
      <img
        src={ad.image_url}
        alt={ad.alt}
        className="block h-auto w-auto max-h-12 max-w-full object-contain"
        loading="lazy"
        decoding="async"
        onError={() => setFailedSrc(ad.image_url)}
      />
      <span className="absolute top-0 right-0 px-1 py-px text-[10px] leading-tight rounded-bl bg-black/55 text-white/85 pointer-events-none">
        {label}
      </span>
    </a>
  );
}
