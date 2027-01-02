const SERVICE_BADGE_CLASS: Record<string, string> = {
  cc: 'border-service-cc text-service-cc bg-service-cc',
  cx: 'border-service-cx text-service-cx bg-service-cx',
  gm: 'border-service-gm text-service-gm bg-service-gm',
  ag: 'border-service-ag text-service-ag bg-service-ag',
  gk: 'border-service-gk text-service-gk bg-service-gk',
};

/** 服务徽章的配色类；未收录的服务沿用 cx 的中性色。 */
export function serviceBadgeClass(serviceType: string): string {
  return SERVICE_BADGE_CLASS[serviceType] ?? SERVICE_BADGE_CLASS.cx;
}
