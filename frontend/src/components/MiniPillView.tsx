import React from 'react';
import { Button } from '@heroui/react';
import { BellRing, ChevronDown, Maximize2, X } from 'lucide-react';
import { main } from '../../wailsjs/go/models';
import logoIcon from '../assets/images/logo-icon.png';
import { formatCountdown } from '../utils/format';

interface MiniPillViewProps {
  status: main.RuntimeStatus | null;
  pillState: main.PillState;
  onHoverChange: (hovered: boolean) => void;
  onOpenPopup: () => void;
  onExpandDashboard: () => void;
  onHideToTray: () => void;
}

export const MiniPillView: React.FC<MiniPillViewProps> = ({
  status,
  pillState,
  onHoverChange,
  onOpenPopup,
  onExpandDashboard,
  onHideToTray,
}) => {
  const active = status?.activeBlock;
  const next = status?.nextBlock;

  const accent = active?.accentColor || next?.accentColor || '#0A84FF';
  const title = active
    ? active.title
    : next
    ? `下一时段：${next.title}`
    : '今日全部时段已完成';
  const sub = active
    ? `${active.startTime} – ${active.endTime} · 进行中`
    : next
    ? `${next.startTime} 开始`
    : status?.currentTime || '';

  const timerText = active
    ? formatCountdown(status?.remainingSeconds || 0)
    : next
    ? formatCountdown(status?.secondsToNext || 0)
    : status?.currentTime?.slice(0, 5) || '--:--';

  const dock = pillState?.dock || 'top-center';
  const collapsed = Boolean(pillState?.collapsed);
  const isSideDock = dock === 'left' || dock === 'right';

  return (
    <div
      className="flex h-full w-full bg-transparent text-foreground"
      onMouseLeave={() => onHoverChange(false)}
    >
      {collapsed && isSideDock ? (
        <div
          className={`flex h-full w-full items-center bg-transparent ${
            dock === 'left' ? 'justify-start' : 'justify-end'
          }`}
        >
          <div
            onMouseEnter={() => onHoverChange(true)}
            className={`flex h-13 w-3.5 cursor-pointer items-center justify-center border border-white/[0.16] bg-[#121218] shadow-lg transition-all duration-150 ${
              dock === 'left'
                ? 'rounded-r-full rounded-l-none border-l-0'
                : 'rounded-l-full rounded-r-none border-r-0'
            }`}
            title="移入鼠标展开 Areo DeskTop"
          >
            <span
              className="animate-pulse-soft h-6 w-1 rounded-full"
              style={{ backgroundColor: accent, boxShadow: `0 0 8px ${accent}` }}
            />
          </div>
        </div>
      ) : collapsed ? (
        <div
          onMouseEnter={() => onHoverChange(true)}
          className="flex h-full w-full cursor-pointer items-center justify-center gap-2 rounded-b-[14px] rounded-t-none border border-t-0 border-white/[0.14] bg-[#101015] px-3 transition-opacity duration-150"
          title="移入鼠标下滑展开 Areo DeskTop"
        >
          <span
            className="animate-pulse-soft h-2 w-2 shrink-0 rounded-full"
            style={{ backgroundColor: accent, boxShadow: `0 0 8px ${accent}` }}
          />
          <span className="tabular text-[11.5px] font-semibold tracking-tight text-zinc-100">
            {timerText}
          </span>
          <ChevronDown size={12} className="text-zinc-400" />
        </div>
      ) : (
        <div
          onMouseEnter={() => onHoverChange(true)}
          className="drag-region flex h-full w-full items-center justify-between gap-2.5 rounded-full border border-white/[0.14] bg-[#141419] px-3.5"
        >
          <div className="flex min-w-0 flex-1 items-center gap-2.5">
            <div className="relative shrink-0">
              <img
                src={logoIcon}
                alt="Areo DeskTop"
                className="h-7 w-7 rounded-[7px] object-contain"
              />
              <span
                className="animate-pulse-soft absolute -bottom-0.5 -right-0.5 h-2 w-2 rounded-full ring-2 ring-[#141419]"
                style={{ background: accent }}
              />
            </div>

            <div className="flex min-w-0 flex-col">
              <span className="truncate text-xs font-semibold text-white">{title}</span>
              <span className="tabular truncate text-[10.5px] text-zinc-400">{sub}</span>
            </div>
          </div>

          <span className="tabular shrink-0 text-[14.5px] font-bold tracking-tight text-white">
            {timerText}
          </span>

          <div className="no-drag flex shrink-0 items-center gap-1">
            <Button
              isIconOnly
              size="sm"
              variant="ghost"
              aria-label="平滑切换到提醒弹窗"
              onPress={onOpenPopup}
            >
              <BellRing size={12.5} />
            </Button>
            <Button
              isIconOnly
              size="sm"
              variant="ghost"
              aria-label="展开主面板"
              onPress={onExpandDashboard}
            >
              <Maximize2 size={12.5} />
            </Button>
            <Button
              isIconOnly
              size="sm"
              variant="ghost"
              aria-label="隐藏到系统托盘"
              onPress={onHideToTray}
            >
              <X size={13} />
            </Button>
          </div>
        </div>
      )}
    </div>
  );
};
