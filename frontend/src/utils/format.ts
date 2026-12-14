export function formatCountdown(totalSeconds: number): string {
  const safe = Math.max(0, Math.floor(totalSeconds));
  const h = Math.floor(safe / 3600);
  const m = Math.floor((safe % 3600) / 60);
  const s = safe % 60;
  const pad = (n: number) => String(n).padStart(2, '0');
  if (h > 0) {
    return `${pad(h)}:${pad(m)}:${pad(s)}`;
  }
  return `${pad(m)}:${pad(s)}`;
}

export function formatReadableDuration(totalSeconds: number): string {
  const safe = Math.max(0, Math.floor(totalSeconds));
  const h = Math.floor(safe / 3600);
  const m = Math.floor((safe % 3600) / 60);
  if (h > 0 && m > 0) return `${h} 小时 ${m} 分钟`;
  if (h > 0) return `${h} 小时`;
  if (m > 0) return `${m} 分钟`;
  return `${safe} 秒`;
}

export function formatDateCN(yyyyMMdd: string): string {
  if (!yyyyMMdd) return '';
  const parts = yyyyMMdd.split('-');
  if (parts.length !== 3) return yyyyMMdd;
  return `${parts[0]} 年 ${Number(parts[1])} 月 ${Number(parts[2])} 日`;
}

export function categoryMeta(category: string): {
  label: string;
  chipColor: 'accent' | 'success' | 'warning' | 'danger' | 'default';
  hex: string;
} {
  switch (category) {
    case 'learn':
      return {
        label: '新知推导',
        chipColor: 'accent',
        hex: '#007AFF',
      };
    case 'practice':
      return {
        label: '独立做题',
        chipColor: 'default',
        hex: '#818CF8',
      };
    case 'break':
      return {
        label: '中场休息',
        chipColor: 'success',
        hex: '#34C759',
      };
    case 'review':
      return {
        label: '复盘结账',
        chipColor: 'warning',
        hex: '#FF9F0A',
      };
    default:
      return {
        label: '专注时段',
        chipColor: 'accent',
        hex: '#007AFF',
      };
  }
}
