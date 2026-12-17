import React from 'react';
import { Button, Card, Chip } from '@heroui/react';
import {
  BellRing,
  BookOpen,
  CheckCircle2,
  Clock,
  Coffee,
  Moon,
  PenTool,
  RotateCcw,
  SkipForward,
  Sparkles,
} from 'lucide-react';
import { main } from '../../wailsjs/go/models';
import { categoryMeta } from '../utils/format';
import { BrandLogo } from './BrandLogo';

interface GlobalPopupViewProps {
  payload: main.PopupPayload;
  snoozeMinutes: number;
  onStartFocusPill: () => void;
  onSkipBlock: (blockId: string) => void;
  onSnooze: () => void;
  onRestToday: () => void;
}

function categoryIcon(category: string) {
  switch (category) {
    case 'learn':
      return <BookOpen size={14} />;
    case 'practice':
      return <PenTool size={14} />;
    case 'break':
      return <Coffee size={14} />;
    case 'review':
      return <RotateCcw size={14} />;
    default:
      return <BellRing size={14} />;
  }
}

export const GlobalPopupView: React.FC<GlobalPopupViewProps> = ({
  payload,
  snoozeMinutes,
  onStartFocusPill,
  onSkipBlock,
  onSnooze,
  onRestToday,
}) => {
  const { block } = payload;
  const meta = categoryMeta(block?.category || 'learn');
  const accent = block?.accentColor || meta.hex;
  const isToast = payload.style === 'toast';

  const statusTag = payload.isPreview
    ? isToast
      ? 'Toast 提醒预览'
      : '全局弹窗预览'
    : payload.kind === 'snooze'
    ? '稍后提醒已到'
    : payload.kind === 'wrapup'
    ? '今日结账提醒'
    : payload.kind === 'break'
    ? '休息时间到了'
    : '新时段已开始';

  const timeRangeLabel =
    block?.startTime === block?.endTime
      ? `${block?.startTime} 收尾`
      : `${block?.startTime} – ${block?.endTime}`;

  // Compact Desktop Toast Mode (416x176 positioned at top-center or any of 4 screen corners)
  if (isToast) {
    return (
      <div className="animate-popup-spring flex h-full w-full bg-transparent text-foreground">
        <Card className="flex h-full w-full flex-col justify-between overflow-hidden rounded-[20px] border border-border bg-surface p-0 shadow-none">
          <Card.Content className="flex h-full w-full flex-col justify-between px-4 py-3.5">
            <div className="drag-region flex items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-2">
                <Chip
                  size="sm"
                  variant="soft"
                  color={meta.chipColor}
                  className="tabular h-5 px-2 text-[10.5px] font-semibold"
                >
                  <span className="inline-flex items-center gap-1">
                    {categoryIcon(block?.category)}
                    <span>{timeRangeLabel}</span>
                  </span>
                </Chip>
                <span className="truncate text-[11px] font-medium text-muted">{statusTag}</span>
              </div>

              <span className="tabular shrink-0 text-[11px] font-medium text-muted">
                {payload.triggeredAt || '现在'}
              </span>
            </div>

            <div className="my-1 flex min-w-0 flex-col gap-0.5">
              <div className="truncate text-[15.5px] font-bold tracking-tight text-foreground">
                {payload.title || block?.title}
              </div>
              <div className="truncate text-xs text-muted">
                {payload.message || block?.description}
              </div>
            </div>

            <div className="no-drag flex w-full items-center justify-between gap-1.5">
              <div className="flex items-center gap-1.5">
                <Button size="sm" variant="primary" className="h-7 px-2.5 text-xs" onPress={onStartFocusPill}>
                  <CheckCircle2 size={12.5} />
                  <span>开始专注</span>
                </Button>
                <Button size="sm" variant="secondary" className="h-7 px-2.5 text-xs" onPress={onSnooze}>
                  <Clock size={12} />
                  <span>{snoozeMinutes}分后</span>
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  className="h-7 px-2.5 text-xs"
                  onPress={() => onSkipBlock(block?.id || '')}
                >
                  <SkipForward size={12} />
                  <span>跳过</span>
                </Button>
              </div>
              <Button
                size="sm"
                variant="ghost"
                className="h-7 px-2 text-[11.5px] text-muted hover:text-foreground"
                onPress={onRestToday}
              >
                <Moon size={12} />
                <span>今日休息</span>
              </Button>
            </div>
          </Card.Content>
        </Card>
      </div>
    );
  }

  // Standard Centered Modal Popup Mode (540x440)
  return (
    <div className="animate-popup-spring flex h-full w-full bg-transparent text-foreground">
      <Card className="flex h-full w-full flex-col justify-between overflow-hidden rounded-[24px] border border-border bg-surface p-0 shadow-none">
        <Card.Content className="flex h-full w-full flex-col justify-between px-6 py-5">
          {/* Top draggable header */}
          <div className="drag-region flex items-center justify-between gap-3">
            <div className="flex items-center gap-2.5">
              <BrandLogo size="sm" />
              <span className="h-3.5 w-px bg-white/15" />
              <span className="text-xs font-medium text-muted">{statusTag}</span>
            </div>

            <Chip size="sm" variant="soft" color="default" className="tabular">
              <Clock size={12} className="mr-1 inline" />
              {payload.triggeredAt || '现在'}
            </Chip>
          </div>

          {/* Center focus message */}
          <div className="my-2 flex flex-col gap-3">
            <div className="flex items-center gap-2">
              <Chip
                size="sm"
                variant="soft"
                color={meta.chipColor}
                className="tabular font-semibold"
              >
                <span className="inline-flex items-center gap-1.5">
                  {categoryIcon(block?.category)}
                  <span>{timeRangeLabel}</span>
                  {block?.durationLabel && <span className="opacity-75">· {block.durationLabel}</span>}
                </span>
              </Chip>
            </div>

            <h1 className="text-[24px] font-bold tracking-tight leading-tight text-foreground">
              {payload.title || block?.title}
            </h1>

            <p className="text-[13.5px] leading-relaxed text-muted">
              {payload.message || block?.description}
            </p>

            {block?.tip && (
              <div className="flex items-start gap-2.5 rounded-lg border border-border bg-surface-secondary px-3.5 py-2.5 text-xs leading-relaxed text-muted">
                <Sparkles size={15} className="mt-0.5 shrink-0" style={{ color: accent }} />
                <span>{block.tip}</span>
              </div>
            )}
          </div>

          {/* Bottom official HeroUI action buttons */}
          <div className="no-drag flex w-full flex-col gap-2">
            <div className="grid w-full grid-cols-[1.35fr_1fr_1fr] gap-2.5">
              <Button variant="primary" size="md" fullWidth className="w-full" onPress={onStartFocusPill}>
                <CheckCircle2 size={15} />
                <span>开始专注</span>
              </Button>

              <Button variant="secondary" size="md" fullWidth className="w-full" onPress={onSnooze}>
                <Clock size={14} />
                <span>{snoozeMinutes} 分钟后</span>
              </Button>

              <Button
                variant="secondary"
                size="md"
                fullWidth
                className="w-full"
                onPress={() => onSkipBlock(block?.id || '')}
              >
                <SkipForward size={14} />
                <span>跳过此阶段</span>
              </Button>
            </div>

            <div className="flex justify-center">
              <Button
                variant="ghost"
                size="sm"
                className="h-7 text-xs text-muted hover:text-foreground"
                onPress={onRestToday}
              >
                <Moon size={13} />
                <span>今日休息</span>
              </Button>
            </div>
          </div>
        </Card.Content>
      </Card>
    </div>
  );
};
