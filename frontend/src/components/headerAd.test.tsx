// @vitest-environment jsdom
//
// 页头广告位的四条性质：
//   ① 合法数据 → 渲染成新窗口打开、rel=sponsored 的链接，并带「广告」角标；
//   ② 非 https 链接（javascript:/http:）→ 整块不渲染（后端之外的第二道闸）；
//   ③ 协议相对或非 https 的图片地址 → 整块不渲染；
//   ④ 主图加载失败 → 整块消失，不留破图；
//   ⑤ 有浅色图时两张都渲染并各带主题类（显隐由 index.css 按 data-theme 决定），
//      浅色图不合法或加载失败 → 退回只用主图，主图不带主题类。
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

function mount(ad: HeaderAdData): { el: HTMLDivElement; update: (next: HeaderAdData) => void } {
  const container = document.createElement('div');
  document.body.appendChild(container);
  const root = createRoot(container);
  const draw = (a: HeaderAdData) =>
    act(() => {
      root.render(
        <I18nextProvider i18n={i18n}>
          <HeaderAd ad={a} />
        </I18nextProvider>,
      );
    });
  draw(ad);
  return { el: container, update: draw };
}

function render(ad: HeaderAdData): HTMLDivElement {
  return mount(ad).el;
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

describe('HeaderAd light variant', () => {
  const withLight = { ...valid, image_url_light: '/ads/demo-light.png' };

  it('renders both images with theme classes', () => {
    const imgs = render(withLight).querySelectorAll('img');
    expect(imgs).toHaveLength(2);
    expect(imgs[0].getAttribute('src')).toBe('/ads/demo.png');
    expect(imgs[0].classList.contains('header-ad-dark')).toBe(true);
    expect(imgs[1].getAttribute('src')).toBe('/ads/demo-light.png');
    expect(imgs[1].classList.contains('header-ad-light')).toBe(true);
  });

  it.each(['//evil.example/l.png', 'http://cdn.example.com/l.png', '/ads/l.svg', '/ads/l\u0085.png'])(
    'ignores unsafe light image %s and keeps the main image',
    (image_url_light) => {
      const imgs = render({ ...valid, image_url_light }).querySelectorAll('img');
      expect(imgs).toHaveLength(1);
      expect(imgs[0].getAttribute('src')).toBe('/ads/demo.png');
      expect(imgs[0].classList.contains('header-ad-dark')).toBe(false);
    },
  );

  it('falls back to the main image when the light image fails', () => {
    const el = render(withLight);
    act(() => {
      el.querySelectorAll('img')[1].dispatchEvent(new Event('error'));
    });
    const imgs = el.querySelectorAll('img');
    expect(imgs).toHaveLength(1);
    expect(imgs[0].getAttribute('src')).toBe('/ads/demo.png');
    expect(imgs[0].classList.contains('header-ad-dark')).toBe(false);
  });

  it('disappears when the main image fails even with a light image', () => {
    const el = render(withLight);
    act(() => {
      el.querySelectorAll('img')[0].dispatchEvent(new Event('error'));
    });
    expect(el.innerHTML).toBe('');
  });

  it('treats a light image equal to the main image as no light variant', () => {
    const imgs = render({ ...valid, image_url_light: valid.image_url }).querySelectorAll('img');
    expect(imgs).toHaveLength(1);
    expect(imgs[0].classList.contains('header-ad-dark')).toBe(false);
  });

  it('forgets earlier failures when polling swaps the images', () => {
    const { el, update } = mount(withLight);
    act(() => {
      el.querySelectorAll('img')[1].dispatchEvent(new Event('error'));
    });
    expect(el.querySelectorAll('img')).toHaveLength(1);
    // 下一期把上一期失败过的浅色图当主图：应重新尝试，而不是直接隐藏
    update({ ...valid, image_url: '/ads/demo-light.png', image_url_light: '/ads/next-light.png' });
    const imgs = el.querySelectorAll('img');
    expect(imgs).toHaveLength(2);
    expect(imgs[0].getAttribute('src')).toBe('/ads/demo-light.png');
  });

  it('retries an image that failed two rotations ago (A -> B -> A)', () => {
    const a = valid;
    const b = { ...valid, image_url: '/ads/other.png' };
    const { el, update } = mount(a);
    act(() => {
      el.querySelector('img')!.dispatchEvent(new Event('error'));
    });
    expect(el.innerHTML).toBe('');
    update(b);
    expect(el.querySelector('img')!.getAttribute('src')).toBe('/ads/other.png');
    update({ ...a });
    expect(el.querySelector('img')!.getAttribute('src')).toBe('/ads/demo.png');
  });

  it('keeps a main image failure while the images stay the same', () => {
    const { el, update } = mount(valid);
    act(() => {
      el.querySelector('img')!.dispatchEvent(new Event('error'));
    });
    update({ ...valid });
    expect(el.innerHTML).toBe('');
  });

  it('places the ad label at the bottom right', () => {
    const label = render(valid).querySelector('span')!;
    expect(label.textContent).toBe('广告');
    expect(label.classList.contains('bottom-0')).toBe(true);
    expect(label.classList.contains('right-0')).toBe(true);
  });
});

describe('parseHeaderAd', () => {
  it('keeps a well-formed object', () => {
    expect(parseHeaderAd({ image_url: '/a.png', link_url: 'https://x.example', alt: 'A' }))
      .toEqual({ image_url: '/a.png', link_url: 'https://x.example', alt: 'A' });
  });

  it('keeps a string light image and drops a non-string one', () => {
    expect(parseHeaderAd({ image_url: '/a.png', image_url_light: '/l.png', link_url: 'https://x.example' })?.image_url_light).toBe('/l.png');
    const bad = parseHeaderAd({ image_url: '/a.png', image_url_light: 1, link_url: 'https://x.example' });
    expect(bad).not.toBeNull();
    expect(bad).not.toHaveProperty('image_url_light');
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
