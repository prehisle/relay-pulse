import { describe, expect, it } from 'vitest';
import { serviceBadgeClass } from './serviceBadge';
import { getServiceIconComponent } from '../components/ServiceIcon';

describe('serviceBadgeClass', () => {
  it.each(['cc', 'cx', 'gm', 'ag', 'gk'])('%s 有自己的配色和图标', (service) => {
    expect(serviceBadgeClass(service)).toContain(`text-service-${service}`);
    expect(getServiceIconComponent(service)).not.toBeNull();
  });

  it('未收录的服务用中性色', () => {
    expect(serviceBadgeClass('zz')).toBe(serviceBadgeClass('cx'));
  });
});
