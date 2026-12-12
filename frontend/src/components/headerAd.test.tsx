// @vitest-environment jsdom
//
// 页头广告位的四条性质：
//   ① 合法数据 → 渲染成新窗口打开、rel=sponsored 的链接，并带「广告」角标；
//   ② 非 https 链接（javascript:/http:）→ 整块不渲染（后端之外的第二道闸）；
//   ③ 协议相对或非 https 的图片地址 → 整块不渲染；
//   ④ 图片加载失败 → 整块消失，不留破图。
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { describe, it, expect, beforeAll } from 'vitest';
import { I18nextProvider } from 'react-i18next';
import i18n from '../i18n';
import { HeaderAd } from './HeaderAd';
import type { HeaderAd as HeaderAdData } from '../types';
import { parseHeaderAd } from '../hooks/useMonitorData';

beforeAll(async () => {
  if (!i18n.isInitialized) await i18n.init();
  await i18n.changeLanguage('zh-CN');
});

const valid: HeaderAdData = {
  image_url: '/ads/demo.png',
  link_url: 'https://example.com/?from=relaypulse',
  alt: 'Demo',
};

function render(ad: HeaderAdData): HTMLDivElement {
  const container = document.createElement('div');
  document.body.appendChild(container);
  act(() => {
    createRoot(container).render(
      <I18nextProvider i18n={i18n}>
        <HeaderAd ad={ad} />
      </I18nextProvider>,
    );
  });
  return container;
}

describe('HeaderAd', () => {
  it('renders a sponsored link with an ad label', () => {
    const el = render(valid);
    const a = el.querySelector('a');
    expect(a).not.toBeNull();
    expect(a!.getAttribute('href')).toBe(valid.link_url);
    expect(a!.getAttribute('target')).toBe('_blank');
    expect(a!.getAttribute('rel')).toBe('sponsored noopener noreferrer');
    expect(el.querySelector('img')!.getAttribute('src')).toBe(valid.image_url);
    expect(el.textContent).toContain('广告');
  });

  it.each(['javascript:alert(1)', 'http://example.com', 'https:example.com', ' https://example.com', 'https:///evil.example', 'https://@evil.example', 'https://exa\tmple.com', 'https://example.com/\n', 'https://example.com/\u0001', 'https://example.com/a\u3000b', 'https://x@y.example', 'https://:443', 'https://example.com:65536', 'https://example.com:abc', 'https://exa\u200bmple.com', 'https://example.com/\u0081', 'https://example.com/\ufeff', 'https://example.com\\@evil.example'])(
    'renders nothing for unsafe link %s',
    (link_url) => {
      expect(render({ ...valid, link_url }).innerHTML).toBe('');
    },
  );

  it.each(['//evil.example/a.png', 'http://cdn.example.com/a.png', 'ads/a.png', '/\\evil.example/a.png', '/\t/evil.example/a.png', '/\n/evil.example/a.png', '/ads/a b.png', '/ads/a\u0085b.png', '/ads/a\ufeffb.png', '/ads/a\u0081b.png', '/assets/a.png', '/a.png', '/ads/sub/a.png', '/ads/a.svg', '/ads/a.gif', '/ads/.a.png'])(
    'renders nothing for unsafe image %s',
    (image_url) => {
      expect(render({ ...valid, image_url }).innerHTML).toBe('');
    },
  );

  it('accepts an IDN https link', () => {
    expect(render({ ...valid, link_url: 'https://例子.测试/%E4%B8%AD' }).querySelector('a')).not.toBeNull();
  });

  it('accepts an https link with an explicit port', () => {
    expect(render({ ...valid, link_url: 'https://example.com:8443/x' }).querySelector('a')).not.toBeNull();
  });

  it('accepts an https image', () => {
    const el = render({ ...valid, image_url: 'https://cdn.example.com/a.webp' });
    expect(el.querySelector('img')).not.toBeNull();
  });

  it('disappears when the image fails to load', () => {
    const el = render(valid);
    act(() => {
      el.querySelector('img')!.dispatchEvent(new Event('error'));
    });
    expect(el.innerHTML).toBe('');
  });
});

describe('parseHeaderAd', () => {
  it('keeps a well-formed object', () => {
    expect(parseHeaderAd({ image_url: '/a.png', link_url: 'https://x.example', alt: 'A' }))
      .toEqual({ image_url: '/a.png', link_url: 'https://x.example', alt: 'A' });
  });

  it('defaults a missing alt to empty string', () => {
    expect(parseHeaderAd({ image_url: '/a.png', link_url: 'https://x.example' })?.alt).toBe('');
  });

  it.each([undefined, null, {}, 'x', { image_url: '/a.png' }, { image_url: 1, link_url: 'https://x.example' }])(
    'rejects malformed value %#',
    (raw) => {
      expect(parseHeaderAd(raw)).toBeNull();
    },
  );
});
