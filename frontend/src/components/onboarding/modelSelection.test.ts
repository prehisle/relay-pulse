import { describe, it, expect } from 'vitest';
import type { ModelOption, OnboardingMeta } from '../../types/onboarding';
import {
  describeModelSelection,
  reconcileSelection,
  resolveDefaultSelection,
  selectionFromOption,
} from './modelSelection';

const haiku: ModelOption = {
  key: 'cc-haiku-arith',
  label: 'Claude Haiku 4.5',
  vendor: 'anthropic',
  template: 'cc-haiku-arith',
  request_model: 'claude-haiku-4-5-20251001',
};

const opus: ModelOption = {
  key: 'cc-opus-arith',
  label: 'Claude Opus 4.7',
  vendor: 'anthropic',
  template: 'cc-opus-arith',
  request_model: 'claude-opus-4-7',
};

// 第一方厂商模型现在也是一个专属模板条目，与原厂模型同形状——
// 没有行级模型、没有可编辑标记，模型 ID 只作只读展示。
// 夹具照着真实模板写：模板名仍是 cc-glm52-arith（配置业务键，不改名），
// 而模型已抬到 glm-5.3——名字与版本脱节是有意的，别「顺手对齐」成 glm53。
const glm: ModelOption = {
  key: 'cc-glm52-arith',
  label: 'GLM-5.3',
  vendor: 'zhipu',
  template: 'cc-glm52-arith',
  request_model: 'glm-5.3',
};

const meta = {
  test_types: [{ id: 'cc', name: 'cc', description: '', default_variant: 'cc-haiku-arith', variants: [] }],
  models_by_service: { cc: [opus, haiku, glm] },
} as unknown as OnboardingMeta;

describe('resolveDefaultSelection', () => {
  it('优先选中该 service 的自助默认模板对应的条目，而不是目录首项', () => {
    // 目录首项是 opus，但后端声明的默认是 haiku（最便宜、上游覆盖最广）
    expect(resolveDefaultSelection(meta, 'cc')).toEqual({
      modelKey: 'cc-haiku-arith',
      testVariant: 'cc-haiku-arith',
    });
  });

  it('默认模板不在目录里时退回首项', () => {
    const shifted = {
      ...meta,
      test_types: [{ ...meta.test_types[0], default_variant: 'cc-nosuch' }],
    } as OnboardingMeta;
    expect(resolveDefaultSelection(shifted, 'cc')?.modelKey).toBe('cc-opus-arith');
  });

  it('该 service 没有任何可选模型时返回 null（部署异常，不硬选）', () => {
    expect(resolveDefaultSelection(meta, 'gm')).toBeNull();
    expect(resolveDefaultSelection(null, 'cc')).toBeNull();
  });
});

describe('reconcileSelection', () => {
  const picked = { modelKey: 'cc-opus-arith', testVariant: 'cc-opus-arith' };
  const fallback = { modelKey: 'cc-haiku-arith', testVariant: 'cc-haiku-arith' };

  it('与目录一致时不用动', () => {
    expect(reconcileSelection(meta, 'cc', picked)).toBeNull();
  });

  it('模型还在、模板缺了或变了：留住用户选的模型，模板以目录为准', () => {
    // 模板空着就是从旧草稿恢复的样子。回落到默认也能让按钮亮起来，但那会悄悄换掉用户选的模型。
    expect(reconcileSelection(meta, 'cc', { ...picked, testVariant: '' })).toEqual(picked);
    expect(reconcileSelection(meta, 'cc', { ...picked, testVariant: 'cc-retired' })).toEqual(picked);
  });

  it('没选过、或选的模型已下线：回落默认', () => {
    expect(reconcileSelection(meta, 'cc', { modelKey: '', testVariant: '' })).toEqual(fallback);
    expect(reconcileSelection(meta, 'cc', { modelKey: 'cc-retired', testVariant: 'cc-retired' })).toEqual(fallback);
  });

  it('目录还没到、或这条 service 没有可选模型：不动', () => {
    expect(reconcileSelection(null, 'cc', picked)).toBeNull();
    expect(reconcileSelection(meta, 'gm', picked)).toBeNull();
  });
});

describe('selectionFromOption', () => {
  it('选中一个模型只产生「选项键 + 模板」两项', () => {
    // 模型 ID、厂商、请求形态都由模板在服务端决定，表单不再持有它们——
    // 这条断言就是「提交方无从指定模型元数据」这条不变量在前端的落点。
    expect(selectionFromOption(glm)).toEqual({
      modelKey: 'cc-glm52-arith',
      testVariant: 'cc-glm52-arith',
    });
    expect(Object.keys(selectionFromOption(glm))).toEqual(['modelKey', 'testVariant']);
  });
});

describe('describeModelSelection', () => {
  it('显示人话名，不显示模板名', () => {
    expect(describeModelSelection(meta, 'cc', haiku.key)).toBe('Claude Haiku 4.5');
    expect(describeModelSelection(meta, 'cc', glm.key)).toBe('GLM-5.3');
  });

  it('目录取不到时回落到 key，不返回空串', () => {
    expect(describeModelSelection(null, 'cc', 'cc-haiku-arith')).toBe('cc-haiku-arith');
  });
});
