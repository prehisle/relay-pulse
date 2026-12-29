// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';

const posts = vi.hoisted(() => [] as { path: string; body: Record<string, unknown> }[]);

vi.mock('../utils/apiClient', () => {
  const option = (id: string) => ({ key: id, label: id, vendor: 'openai', template: id, request_model: id });
  const testType = (id: string) => ({ id, name: id, description: '', default_variant: `${id}-default`, variants: [] });
  return {
    apiGet: vi.fn(() => Promise.resolve({
      test_types: [testType('cx'), testType('gm')],
      models_by_service: { cx: [option('cx-default'), option('cx-picked')] },
    })),
    apiPost: vi.fn((path: string, body: Record<string, unknown>) => {
      posts.push({ path, body });
      return Promise.resolve({ probe_id: 'pb-1', probe_status: 0, sub_status: 'auth_error', latency: 12 });
    }),
    ApiError: class ApiError extends Error {},
  };
});

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (k: string) => k, i18n: { language: 'zh-CN' } }),
}));

import { ConnectionTestStep } from '../components/onboarding/ConnectionTestStep';
import { useOnboarding } from './useOnboarding';

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

const DRAFT_KEY = 'relay-pulse-onboarding-draft';

let hook: ReturnType<typeof useOnboarding>;
function Harness() {
  // eslint-disable-next-line react-hooks/globals -- 测试 harness：把 hook 返回值暴露给用例断言
  hook = useOnboarding();
  return (
    <ConnectionTestStep
      formData={hook.formData}
      updateField={hook.updateField}
      applyModelSelection={hook.applyModelSelection}
      meta={hook.meta}
      testResult={hook.testResult}
      testProof={hook.testProof}
      proofExpiresAt={hook.proofExpiresAt}
      isTesting={hook.isTesting}
      onRunTest={hook.runTest}
      onBack={() => {}}
      onNext={() => {}}
    />
  );
}

describe('从草稿恢复后做连通性测试', () => {
  let root: Root;
  let container: HTMLDivElement;

  const mount = async (draft: Record<string, unknown>) => {
    localStorage.setItem(DRAFT_KEY, JSON.stringify(draft));
    container = document.createElement('div');
    document.body.appendChild(container);
    root = createRoot(container);
    await act(async () => { root.render(<Harness />); });
    // key 不进草稿，恢复后总要重填一次
    await act(async () => { hook.updateField('apiKey', 'sk-test-1234567890'); });
  };
  const testButton = () =>
    [...container.querySelectorAll('button')].find((b) => b.className.includes('w-full')) as HTMLButtonElement;

  beforeEach(() => { posts.length = 0; localStorage.clear(); });
  afterEach(async () => {
    await act(async () => { root.unmount(); });
    container.remove();
  });

  it.each([
    ['草稿里没有模板（2026-12-29 之前的草稿恢复后都是这样）', {}],
    ['草稿里的模板已经和目录对不上', { testVariant: 'cx-retired' }],
    ['草稿完整', { testVariant: 'cx-picked' }],
  ])('%s：按钮可点，测的是用户选的模型', async (_name, extra) => {
    await mount({ serviceType: 'cx', baseUrl: 'https://api.example.com', modelKey: 'cx-picked', ...extra });

    expect(testButton().disabled).toBe(false);
    await act(async () => { testButton().click(); });
    expect(posts.map((p) => [p.path, p.body.template_name])).toEqual([['/api/onboarding/test', 'cx-picked']]);
  });

  it('这个服务现在一个可选模型都没有：不能拿草稿里的旧模板去测', async () => {
    await mount({ serviceType: 'gm', baseUrl: 'https://api.example.com', modelKey: 'gm-old', testVariant: 'gm-old' });

    expect(testButton().disabled).toBe(true);
  });

  it('草稿里的模型已下线：回落到默认模型', async () => {
    await mount({ serviceType: 'cx', baseUrl: 'https://api.example.com', modelKey: 'cx-retired', testVariant: 'cx-retired' });

    expect(testButton().disabled).toBe(false);
    expect(hook.formData.modelKey).toBe('cx-default');
    expect(hook.formData.testVariant).toBe('cx-default');
  });
});
