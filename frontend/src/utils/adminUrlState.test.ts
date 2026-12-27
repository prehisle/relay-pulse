import { describe, it, expect } from 'vitest';
import { buildAdminUrl, parseAdminUrl } from './adminUrlState';

const roundTrip = (qs: string) =>
  buildAdminUrl(new URLSearchParams(qs), parseAdminUrl(new URLSearchParams(qs))).toString();

describe('adminUrlState', () => {
  it('合法网址读出再写回不变', () => {
    for (const qs of [
      '',
      'id=sub-1&q=abc&status=pending&page=3',
      'tab=monitors&id=a--cc--b&q=x&status=active&board=cold&health=abnormal&expiry=expired',
      'tab=changes&id=cr-1&status=applied&page=2',
    ]) {
      expect(roundTrip(qs)).toBe(qs);
    }
  });

  it('丢掉无效取值和不属于当前标签页的参数', () => {
    expect(roundTrip('tab=nope&status=applied&page=-2&board=cold')).toBe('');
    expect(roundTrip('tab=monitors&page=4&board=lava&expiry=soon')).toBe('tab=monitors');
    expect(roundTrip('tab=changes&q=x&page=1.5&health=abnormal')).toBe('tab=changes');
  });

  it('保留与后台无关的参数', () => {
    expect(roundTrip('utm=1&tab=monitors')).toBe('utm=1&tab=monitors');
  });
});
