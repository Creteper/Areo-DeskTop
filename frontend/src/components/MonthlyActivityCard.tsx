import React, { useMemo, useState } from 'react';
import { Button, Card, Chip, Tooltip } from '@heroui/react';
import { CalendarDays, ChevronLeft, ChevronRight, Flame } from 'lucide-react';
import { main } from '../../wailsjs/go/models';

interface MonthlyActivityCardProps {
  logs: Record<string, main.DailyLog>;
  todayDate: string;
  totalStagesPerDay: number;
  totalStudyDays: number;
  currentStreakDays: number;
}

const WEEKDAYS = ['一', '二', '三', '四', '五', '六', '日'];

const LEVEL_COLORS = [
  'rgba(255, 255, 255, 0.06)', // 0 stages
  '#0e4429', // 1 stage
  '#006d32', // 2 stages
  '#26a641', // 3-4 stages
  '#39d353', // all stages (5+)
];

function pad2(n: number) {
  return n < 10 ? `0${n}` : `${n}`;
}

function getStageLevel(completed: number, totalStages: number): number {
  if (completed <= 0) return 0;
  const denom = Math.max(1, totalStages);
  if (completed >= denom) return 4;
  const ratio = completed / denom;
  if (ratio >= 0.6) return 3;
  if (ratio >= 0.35) return 2;
  return 1;
}

export const MonthlyActivityCard: React.FC<MonthlyActivityCardProps> = ({
  logs,
  todayDate,
  totalStagesPerDay,
  totalStudyDays,
  currentStreakDays,
}) => {
  const initialParts = (todayDate || '2026-12-17').split('-').map(Number);
  const [viewYear, setViewYear] = useState(initialParts[0] || new Date().getFullYear());
  const [viewMonth, setViewMonth] = useState((initialParts[1] || new Date().getMonth() + 1) - 1); // 0-indexed

  const monthData = useMemo(() => {
    const firstDay = new Date(viewYear, viewMonth, 1);
    const daysInMonth = new Date(viewYear, viewMonth + 1, 0).getDate();
    // Convert JS Sunday=0..Saturday=6 into Monday=0..Sunday=6
    const startOffset = (firstDay.getDay() + 6) % 7;

    const cells: Array<{
      key: string;
      day: number | null;
      dateStr: string;
      completed: number;
      skipped: number;
      rested: boolean;
      level: number;
      isToday: boolean;
    }> = [];

    for (let i = 0; i < startOffset; i++) {
      cells.push({
        key: `pad-${i}`,
        day: null,
        dateStr: '',
        completed: 0,
        skipped: 0,
        rested: false,
        level: 0,
        isToday: false,
      });
    }

    let activeDaysInMonth = 0;
    let totalStagesInMonth = 0;

    for (let d = 1; d <= daysInMonth; d++) {
      const dateStr = `${viewYear}-${pad2(viewMonth + 1)}-${pad2(d)}`;
      const log = logs?.[dateStr];
      const completed = log?.completedBlockIds?.length || 0;
      const skipped = log?.skippedBlockIds?.length || 0;
      const rested = Boolean(log?.rested);
      const level = getStageLevel(completed, totalStagesPerDay);

      if (completed > 0) {
        activeDaysInMonth++;
        totalStagesInMonth += completed;
      }

      cells.push({
        key: dateStr,
        day: d,
        dateStr,
        completed,
        skipped,
        rested,
        level,
        isToday: dateStr === todayDate,
      });
    }

    return {
      cells,
      daysInMonth,
      activeDaysInMonth,
      totalStagesInMonth,
    };
  }, [viewYear, viewMonth, logs, todayDate, totalStagesPerDay]);

  const shiftMonth = (delta: number) => {
    const next = new Date(viewYear, viewMonth + delta, 1);
    setViewYear(next.getFullYear());
    setViewMonth(next.getMonth());
  };

  return (
    <Card className="rounded-xl border border-border bg-surface p-0 shadow-none">
      <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-3 p-4 pb-2">
        <div className="flex items-center gap-2">
          <CalendarDays size={15} className="text-emerald-400" />
          <Card.Title className="text-sm font-semibold text-foreground">月度学习活跃</Card.Title>
          <Chip size="sm" variant="soft" color="success" className="tabular h-5 px-2 text-[10.5px]">
            累计学习 {totalStudyDays} 天
          </Chip>
          {currentStreakDays > 0 && (
            <Chip size="sm" variant="soft" color="warning" className="tabular h-5 px-2 text-[10.5px]">
              <Flame size={10.5} className="mr-0.5 inline" />
              连续 {currentStreakDays} 天
            </Chip>
          )}
        </div>

        <div className="flex items-center gap-1.5">
          <Button
            isIconOnly
            size="sm"
            variant="secondary"
            className="h-7 w-7 min-w-7"
            aria-label="上个月"
            onPress={() => shiftMonth(-1)}
          >
            <ChevronLeft size={14} />
          </Button>
          <span className="tabular min-w-[92px] text-center text-xs font-semibold text-foreground">
            {viewYear} 年 {viewMonth + 1} 月
          </span>
          <Button
            isIconOnly
            size="sm"
            variant="secondary"
            className="h-7 w-7 min-w-7"
            aria-label="下个月"
            onPress={() => shiftMonth(1)}
          >
            <ChevronRight size={14} />
          </Button>
        </div>
      </Card.Header>

      <Card.Content className="flex flex-col gap-3 p-4 pt-2">
        <div className="grid grid-cols-1 items-center gap-5 md:grid-cols-[1fr_210px]">
          {/* GitHub-style Monthly Contribution Grid */}
          <div className="flex flex-col gap-1.5">
            <div className="grid grid-cols-7 gap-1.5">
              {WEEKDAYS.map((w) => (
                <div key={w} className="text-center text-[10.5px] font-medium text-muted">
                  周{w}
                </div>
              ))}
            </div>

            <div className="grid grid-cols-7 gap-1.5">
              {monthData.cells.map((cell) => {
                if (cell.day === null) {
                  return <div key={cell.key} className="h-7 rounded-[6px]" />;
                }
                const tooltipText = cell.rested && cell.completed === 0
                  ? `${cell.dateStr} · 今日休息`
                  : cell.completed > 0
                  ? `${cell.dateStr} · 已完成 ${cell.completed}/${totalStagesPerDay} 个阶段${
                      cell.skipped > 0 ? `（跳过 ${cell.skipped} 个）` : ''
                    }`
                  : `${cell.dateStr} · 暂无完成阶段`;

                return (
                  <Tooltip key={cell.key} delay={0}>
                    <Tooltip.Trigger>
                      <div
                        className={`tabular flex h-7 cursor-default items-center justify-center rounded-[6px] border text-[11px] font-medium transition-transform hover:scale-[1.06] ${
                          cell.isToday
                            ? 'border-white/70 ring-1 ring-white/30'
                            : cell.rested && cell.completed === 0
                            ? 'border-amber-400/40'
                            : 'border-white/[0.06]'
                        } ${cell.level >= 3 ? 'text-zinc-950 font-semibold' : 'text-zinc-300/90'}`}
                        style={{ backgroundColor: LEVEL_COLORS[cell.level] }}
                      >
                        {cell.day}
                      </div>
                    </Tooltip.Trigger>
                    <Tooltip.Content showArrow placement="top">
                      <p className="tabular text-xs">{tooltipText}</p>
                      <Tooltip.Arrow />
                    </Tooltip.Content>
                  </Tooltip>
                );
              })}
            </div>
          </div>

          {/* Right Summary + GitHub Intensity Legend */}
          <div className="flex h-full flex-col justify-between gap-3 rounded-xl border border-border bg-surface-secondary p-3.5">
            <div className="flex flex-col gap-2.5">
              <div className="flex items-center justify-between text-xs">
                <span className="text-muted">本月学习天数</span>
                <span className="tabular font-semibold text-foreground">
                  {monthData.activeDaysInMonth} / {monthData.daysInMonth} 天
                </span>
              </div>
              <div className="flex items-center justify-between text-xs">
                <span className="text-muted">本月完成阶段</span>
                <span className="tabular font-semibold text-emerald-400">
                  {monthData.totalStagesInMonth} 个阶段
                </span>
              </div>
              <div className="flex items-center justify-between text-xs">
                <span className="text-muted">累计学习天数</span>
                <span className="tabular font-semibold text-foreground">{totalStudyDays} 天</span>
              </div>
            </div>

            <div className="flex flex-col gap-1.5 border-t border-border pt-2.5">
              <div className="flex items-center justify-between text-[11px] text-muted">
                <span>少</span>
                <div className="flex items-center gap-1">
                  {LEVEL_COLORS.map((color, idx) => (
                    <span
                      key={idx}
                      className="h-3 w-3 rounded-[3px] border border-white/[0.08]"
                      style={{ backgroundColor: color }}
                    />
                  ))}
                </div>
                <span>多</span>
              </div>
              <div className="text-[10.5px] leading-snug text-muted">
                按当日完成专注阶段数自动加深，数据本地持久化保存。
              </div>
            </div>
          </div>
        </div>
      </Card.Content>
    </Card>
  );
};
