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
 * - 右下角低调角标明示「广告」：底色/字色跟随主题令牌，任何主题、任何素材上对比度都稳定；链接 rel=sponsored，新窗口打开、不带来源页
 * - 有 image_url_light 时按主题切换：两张图都渲染，由 index.css 按 data-theme 隐藏另一张
 *   （主题状态不在 React 里共享，走 CSS 才能跟随切换）；loading=lazy 让隐藏的那张不下载
 * - 主图加载失败时整块不渲染（不留破图）；浅色图失败、地址不合法或与主图相同时退回只用主图
 * - 失败记录绑定当前这组图片地址：轮询换了图就重新开始，不让上一期的失败隐藏新图
 */
export function HeaderAd({ ad, className = 'block' }: HeaderAdProps) {
  const { t } = useTranslation();
  const srcKey = `${ad.image_url}\n${ad.image_url_light ?? ''}`;
  const [failState, setFailState] = useState<{ key: string; srcs: string[] }>({ key: srcKey, srcs: [] });
  // 地址一变就清空失败记录（渲染期调整状态），A→B→A 轮换回来时 A 也会重新尝试
  if (failState.key !== srcKey) {
    setFailState({ key: srcKey, srcs: [] });
  }
  const failed = failState.srcs;

  if (!isSafeLink(ad.link_url) || !isSafeImage(ad.image_url) || failed.includes(ad.image_url)) {
    return null;
  }

  const lightSrc =
    ad.image_url_light &&
    ad.image_url_light !== ad.image_url &&
    isSafeImage(ad.image_url_light) &&
    !failed.includes(ad.image_url_light)
      ? ad.image_url_light
      : null;
  const label = t('header.adLabel');
  const markFailed = (src: string) => () =>
    // 只记到产生这次失败的那组地址上：上一期图片迟到的 onError 不污染新一期
    setFailState((prev) =>
      prev.key !== srcKey || prev.srcs.includes(src) ? prev : { key: srcKey, srcs: [...prev.srcs, src] },
    );
  const imgClass = 'h-auto w-auto max-h-12 max-w-full object-contain';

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
        className={`block ${imgClass}${lightSrc ? ' header-ad-dark' : ''}`}
        loading="lazy"
        decoding="async"
        onError={markFailed(ad.image_url)}
      />
      {lightSrc && (
        <img
          src={lightSrc}
          alt={ad.alt}
          className={`block ${imgClass} header-ad-light`}
          loading="lazy"
          decoding="async"
          onError={markFailed(lightSrc)}
        />
      )}
      <span className="absolute bottom-0 right-0 px-1 py-px text-[10px] leading-tight rounded-tl bg-surface/95 text-secondary pointer-events-none">
        {label}
      </span>
    </a>
  );
}
