import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Button, Card, Input } from '@heroui/react';
import { Bell, Check, ChevronLeft, ChevronRight, Plus, X } from 'lucide-react';
import { main } from '../../wailsjs/go/models';

const LAYER_COLORS = [
  '#3B82F6', // Blue
  '#8B5CF6', // Violet
  '#10B981', // Emerald
  '#06B6D4', // Cyan
  '#F59E0B', // Amber
  '#EC4899', // Pink
  '#F97316', // Orange
  '#14B8A6', // Teal
];

const HOURS = Array.from({ length: 24 }, (_, i) => i);
const WEEKDAYS_CN = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];

type ZoomPreset = 'compact' | 'normal' | 'wide';
const ZOOM_WIDTH: Record<ZoomPreset, number> = {
  compact: 84,
  normal: 132,
  wide: 196,
};

interface DayTimelineViewProps {
  todayDate: string;
  currentTime: string; // HH:MM:SS
  blocks: main.ScheduleBlock[];
  logs: Record<string, main.DailyLog>;
  onToggleBlockDone: (date: string, blockId: string) => void;
  onPreviewPopup: (blockId: string) => void;
  onAddScheduleBlock: (block: main.ScheduleBlock) => Promise<void>;
}

function parseMinutes(hhmm: string): number {
  const parts = (hhmm || '').split(':');
  if (parts.length < 2) return 0;
  const h = Math.max(0, Math.min(24, Number(parts[0]) || 0));
  const m = Math.max(0, Math.min(59, Number(parts[1]) || 0));
  return Math.min(1440, h * 60 + m);
}

function formatDurationLabel(startMin: number, endMin: number): string {
  const diff = Math.max(1, endMin - startMin);
  const h = Math.floor(diff / 60);
  const m = diff % 60;
  if (h > 0 && m > 0) return `${h}h ${m}m`;
  if (h > 0) return `${h}h`;
  return `${m}m`;
}

function parseLocalDate(yyyyMMdd: string): Date {
  const [y, m, d] = yyyyMMdd.split('-').map(Number);
  return new Date(y, (m || 1) - 1, d || 1);
}

function formatLocalDate(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

function shiftDate(yyyyMMdd: string, deltaDays: number): string {
  const d = parseLocalDate(yyyyMMdd);
  d.setDate(d.getDate() + deltaDays);
  return formatLocalDate(d);
}

export const WeekTimelineView: React.FC<DayTimelineViewProps> = ({
  todayDate,
  currentTime,
  blocks,
  logs,
  onToggleBlockDone,
  onPreviewPopup,
  onAddScheduleBlock,
}) => {
  const [selectedDate, setSelectedDate] = useState<string>(todayDate);
  const [zoom, setZoom] = useState<ZoomPreset>('normal');
  const [adding, setAdding] = useState(false);
  const [draftTitle, setDraftTitle] = useState('');
  const [draftStart, setDraftStart] = useState('19:30');
  const [draftEnd, setDraftEnd] = useState('20:30');
  const [draftColor, setDraftColor] = useState(LAYER_COLORS[5]);

  const scrollRef = useRef<HTMLDivElement>(null);

  const hourWidth = ZOOM_WIDTH[zoom];
  const totalWidth = HOURS.length * hourWidth;

  const selectedDateObj = useMemo(
    () => parseLocalDate(selectedDate || todayDate),
    [selectedDate, todayDate]
  );
  const selectedWeekday = WEEKDAYS_CN[selectedDateObj.getDay()];
  const isToday = selectedDate === todayDate;

  const nowMinutes = useMemo(() => parseMinutes(currentTime), [currentTime]);
  const currentHour = Math.floor(nowMinutes / 60);
  const nowLeftPx = (nowMinutes / 60) * hourWidth;

  const completedSet = useMemo(() => {
    const log = logs?.[selectedDate];
    return new Set(log?.completedBlockIds || []);
  }, [logs, selectedDate]);

  const layers = useMemo(() => {
    return (blocks || [])
      .filter((b) => b.enabled)
      .slice()
      .sort((a, b) => a.startTime.localeCompare(b.startTime))
      .map((block, idx) => {
        const startMin = parseMinutes(block.startTime);
        const endMin = Math.max(startMin + 10, parseMinutes(block.endTime));
        const leftPx = (startMin / 60) * hourWidth;
        const widthPx = ((endMin - startMin) / 60) * hourWidth;
        const color = LAYER_COLORS[idx % LAYER_COLORS.length];
        return {
          block,
          startMin,
          endMin,
          leftPx,
          widthPx,
          color,
          done: completedSet.has(block.id),
        };
      });
  }, [blocks, completedSet, hourWidth]);

  // Auto-scroll smoothly so first scheduled block sits cleanly in view on load or zoom change
  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;
    const targetHour = layers.length > 0 ? Math.max(0, Math.floor(layers[0].startMin / 60) - 0.5) : 8;
    el.scrollLeft = Math.round(targetHour * hourWidth);
  }, [hourWidth]);

  const handleAddSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!draftTitle.trim()) return;
    const sMin = parseMinutes(draftStart);
    const eMin = parseMinutes(draftEnd);
    if (eMin <= sMin) return;

    const newBlock = main.ScheduleBlock.createFrom({
      id: `custom-${Date.now()}`,
      startTime: draftStart,
      endTime: draftEnd,
      title: draftTitle.trim(),
      subtitle: '自定义专注时段',
      description: `${draftStart} – ${draftEnd} · ${draftTitle.trim()}`,
      tip: '保持专注，完成后打卡记录。',
      category: 'learn',
      accentColor: draftColor,
      durationLabel: formatDurationLabel(sMin, eMin),
      enabled: true,
    });
    await onAddScheduleBlock(newBlock);
    setDraftTitle('');
    setAdding(false);
    setDraftColor(LAYER_COLORS[(blocks.length + 1) % LAYER_COLORS.length]);
  };

  return (
    <Card className="overflow-hidden rounded-xl border border-white/[0.08] bg-[#16161c] p-0 shadow-none">
      <Card.Content className="flex flex-col p-0">
        {/* Top Day & Zoom Bar */}
        <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-white/[0.07] bg-[#1a1a22] px-4 py-2.5">
          <div className="flex items-center gap-2.5">
            <span className="tabular text-sm font-semibold tracking-tight text-zinc-100">
              {selectedDate} · {selectedWeekday}
            </span>
            <div className="flex items-center gap-0.5 rounded-lg border border-white/[0.07] bg-[#131319] p-0.5">
              {(
                [
                  { id: 'compact', label: '紧凑' },
                  { id: 'normal', label: '标准' },
                  { id: 'wide', label: '展开' },
                ] as const
              ).map((z) => (
                <button
                  key={z.id}
                  type="button"
                  onClick={() => setZoom(z.id)}
                  className={`cursor-pointer rounded-md px-2 py-0.5 text-[11px] font-medium transition-colors ${
                    zoom === z.id
                      ? 'bg-white/[0.12] text-white'
                      : 'text-zinc-400 hover:text-zinc-200'
                  }`}
                >
                  {z.label}
                </button>
              ))}
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            <Button
              isIconOnly
              size="sm"
              variant="secondary"
              aria-label="前一天"
              onPress={() => setSelectedDate(shiftDate(selectedDate, -1))}
            >
              <ChevronLeft size={14} />
            </Button>

            <Button size="sm" variant="secondary" onPress={() => setSelectedDate(todayDate)}>
              今天
            </Button>

            <Button
              isIconOnly
              size="sm"
              variant="secondary"
              aria-label="后一天"
              onPress={() => setSelectedDate(shiftDate(selectedDate, 1))}
            >
              <ChevronRight size={14} />
            </Button>

            <Input
              type="date"
              className="tabular h-8 w-36 text-xs"
              value={selectedDate}
              onChange={(e) => {
                if (e.target.value) setSelectedDate(e.target.value);
              }}
            />

            <Button size="sm" variant="primary" onPress={() => setAdding((v) => !v)}>
              {adding ? <X size={13} /> : <Plus size={13} />}
              <span>{adding ? '取消' : '添加时段'}</span>
            </Button>
          </div>
        </div>

        {/* Inline Add Time-Slot Layer Form */}
        {adding && (
          <form
            onSubmit={handleAddSubmit}
            className="flex flex-wrap items-center gap-2 border-b border-white/[0.07] bg-[#131319] px-4 py-2.5"
          >
            <Input
              className="h-8 min-w-[160px] flex-1 text-xs"
              placeholder="时段标题（如：英语背词与阅读）"
              value={draftTitle}
              onChange={(e) => setDraftTitle(e.target.value)}
            />
            <div className="flex items-center gap-1.5 text-xs text-zinc-400">
              <Input
                type="time"
                className="tabular h-8 w-28 text-xs"
                value={draftStart}
                onChange={(e) => setDraftStart(e.target.value)}
              />
              <span>—</span>
              <Input
                type="time"
                className="tabular h-8 w-28 text-xs"
                value={draftEnd}
                onChange={(e) => setDraftEnd(e.target.value)}
              />
            </div>

            <div className="flex items-center gap-1 px-1">
              {LAYER_COLORS.map((c) => (
                <button
                  key={c}
                  type="button"
                  onClick={() => setDraftColor(c)}
                  className={`h-4 w-4 cursor-pointer rounded-full transition-transform ${
                    draftColor === c ? 'scale-125 ring-2 ring-white' : 'opacity-70 hover:opacity-100'
                  }`}
                  style={{ backgroundColor: c }}
                />
              ))}
            </div>

            <Button type="submit" size="sm" variant="primary">
              添加图层
            </Button>
          </form>
        )}

        {/* Split Layout: Pinned Left Layer List + Scrollable 24-Hour Ruler & Bars */}
        <div className="flex w-full overflow-hidden">
          {/* Pinned Left Layer Column (titles NEVER clipped or scrolled away) */}
          <div className="w-[172px] shrink-0 border-r border-white/[0.08] bg-[#15151b]">
            <div className="flex h-10 items-center border-b border-white/[0.07] bg-[#181820] px-3 text-[11.5px] font-medium text-zinc-400">
              时段图层（{layers.length}）
            </div>
            <div className="flex flex-col gap-2 py-3">
              {layers.map((layer) => (
                <div
                  key={layer.block.id}
                  onClick={() => onToggleBlockDone(selectedDate, layer.block.id)}
                  className="group flex h-10 cursor-pointer items-center justify-between gap-2 px-3 transition-colors hover:bg-white/[0.04]"
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <span
                      className="h-2.5 w-2.5 shrink-0 rounded-full"
                      style={{ backgroundColor: layer.color }}
                    />
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate text-xs font-medium text-zinc-100">
                        {layer.block.title}
                      </span>
                      <span className="tabular text-[10.5px] text-zinc-400">
                        {layer.block.startTime} – {layer.block.endTime}
                      </span>
                    </div>
                  </div>
                  {layer.done && (
                    <span className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-emerald-500/20 text-emerald-400">
                      <Check size={10} strokeWidth={3} />
                    </span>
                  )}
                </div>
              ))}
            </div>
          </div>

          {/* Right Horizontally Scrollable 24-Hour Grid */}
          <div ref={scrollRef} className="min-w-0 flex-1 overflow-x-auto">
            <div style={{ width: `${totalWidth}px` }} className="relative flex flex-col">
              {/* 24-Hour Column Headers (00:00 - 23:00) */}
              <div className="flex h-10 border-b border-white/[0.07]">
                {HOURS.map((hour) => {
                  const isCurHour = isToday && hour === currentHour;
                  return (
                    <div
                      key={hour}
                      style={{ width: `${hourWidth}px` }}
                      className={`tabular flex shrink-0 items-center border-r border-white/[0.06] px-2.5 text-xs font-medium last:border-r-0 ${
                        isCurHour
                          ? 'bg-[#2c2d49] font-semibold text-white'
                          : 'bg-[#181820] text-zinc-400'
                      }`}
                    >
                      {String(hour).padStart(2, '0')}:00
                    </div>
                  );
                })}
              </div>

              {/* 24-Hour Layered Track Canvas */}
              <div className="relative min-h-[260px] py-3">
                {/* Background vertical hour lines */}
                <div className="pointer-events-none absolute inset-0 flex">
                  {HOURS.map((hour) => {
                    const isCurHour = isToday && hour === currentHour;
                    return (
                      <div
                        key={hour}
                        style={{ width: `${hourWidth}px` }}
                        className={`shrink-0 border-r border-white/[0.05] last:border-r-0 ${
                          isCurHour ? 'bg-indigo-500/[0.04]' : ''
                        }`}
                      />
                    );
                  })}
                </div>

                {/* Live Current-Time Vertical Indicator Line */}
                {isToday && (
                  <div
                    style={{ left: `${nowLeftPx}px` }}
                    className="pointer-events-none absolute bottom-0 top-0 z-20 w-[1.5px] bg-sky-400/85"
                  >
                    <span className="tabular absolute -left-[22px] top-0 rounded bg-sky-500 px-1 py-[1px] text-[9.5px] font-bold text-zinc-950">
                      {currentTime.slice(0, 5)}
                    </span>
                  </div>
                )}

                {/* Stacked Horizontal Layers aligned 1:1 with Left Layer Column */}
                <div className="relative z-10 flex flex-col gap-2">
                  {layers.map((layer) => {
                    const showTitleInside = layer.widthPx >= 96;
                    const showBellInside = layer.widthPx >= 120;
                    return (
                      <div key={layer.block.id} className="relative flex h-10 w-full items-center">
                        <div
                          style={{
                            left: `${layer.leftPx}px`,
                            width: `${Math.max(layer.widthPx, 20)}px`,
                            backgroundColor: `${layer.color}30`,
                            borderColor: `${layer.color}70`,
                            borderLeftColor: layer.color,
                          }}
                          onClick={() => onToggleBlockDone(selectedDate, layer.block.id)}
                          title={`${layer.block.startTime}–${layer.block.endTime} ${layer.block.title}（点击打卡）`}
                          className="group absolute flex h-8 cursor-pointer items-center justify-between gap-1.5 overflow-hidden rounded-[7px] border border-l-[3px] px-2.5 text-xs transition-all hover:brightness-115"
                        >
                          {showTitleInside && (
                            <span className="truncate font-medium text-white">
                              {layer.block.title}
                            </span>
                          )}

                          {showBellInside && (
                            <button
                              type="button"
                              title="预览全局弹窗"
                              onClick={(e) => {
                                e.stopPropagation();
                                onPreviewPopup(layer.block.id);
                              }}
                              className="shrink-0 cursor-pointer rounded p-0.5 text-zinc-200 opacity-0 transition-opacity hover:bg-black/30 hover:text-white group-hover:opacity-100"
                            >
                              <Bell size={11.5} />
                            </button>
                          )}
                        </div>
                      </div>
                    );
                  })}
                </div>
              </div>
            </div>
          </div>
        </div>
      </Card.Content>
    </Card>
  );
};
