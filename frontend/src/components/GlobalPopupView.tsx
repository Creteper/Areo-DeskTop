import React from 'react';
import { Button, Card, Chip } from '@heroui/react';
import {
  BellRing,
  BookOpen,
  CheckCircle2,
  Clock,
  Coffee,
  LayoutDashboard,
  PenTool,
  RotateCcw,
  Sparkles,
} from 'lucide-react';
import { main } from '../../wailsjs/go/models';
import { categoryMeta } from '../utils/format';
import { BrandLogo } from './BrandLogo';

interface GlobalPopupViewProps {
  payload: main.PopupPayload;
  snoozeMinutes: number;
  onStartFocusPill: () => void;
  onDismissToTray: () => void;
  onSnooze: () => void;
  onOpenDashboard: () => void;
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
  onDismissToTray,
  onSnooze,
  onOpenDashboard,
}) => {
  const { block } = payload;
  const meta = categoryMeta(block?.category || 'learn');
  const accent = block?.accentColor || meta.hex;

  const statusTag = payload.isPreview
    ? '全局弹窗预览'
    : payload.kind === 'snooze'
    ? '稍后提醒已到'
    : payload.kind === 'wrapup'
    ? '今日结账提醒'
    : payload.kind === 'break'
    ? '休息时间到了'
    : '新时段已开始';

  return (
    <div className="flex h-full w-full bg-transparent text-foreground animate-popup-spring">
      <Card className="flex h-full w-full flex-col justify-between overflow-hidden rounded-[24px] border border-white/[0.12] bg-[#141419] p-0 shadow-none">
        <Card.Content className="flex h-full w-full flex-col justify-between px-6 py-5">
          {/* Top draggable header */}
          <div className="drag-region flex items-center justify-between gap-3">
            <div className="flex items-center gap-2.5">
              <BrandLogo size="sm" />
              <span className="h-3.5 w-px bg-white/15" />
              <span className="text-xs font-medium text-zinc-300">{statusTag}</span>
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
                  <span>
                    {block?.startTime === block?.endTime
                      ? `${block?.startTime} 收尾`
                      : `${block?.startTime} – ${block?.endTime}`}
                  </span>
                  {block?.durationLabel && <span className="opacity-75">· {block.durationLabel}</span>}
                </span>
              </Chip>
            </div>

            <h1 className="text-[24px] font-bold tracking-tight leading-tight text-white">
              {payload.title || block?.title}
            </h1>

            <p className="text-[13.5px] leading-relaxed text-zinc-300">
              {payload.message || block?.description}
            </p>

            {block?.tip && (
              <div className="flex items-start gap-2.5 rounded-lg border border-white/[0.08] bg-white/[0.04] px-3.5 py-2.5 text-xs leading-relaxed text-zinc-300">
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

              <Button variant="tertiary" size="md" fullWidth className="w-full" onPress={onDismissToTray}>
                <span>藏入托盘</span>
              </Button>
            </div>

            <div className="flex justify-center">
              <Button
                variant="ghost"
                size="sm"
                className="h-7 text-xs text-zinc-400 hover:text-zinc-100"
                onPress={onOpenDashboard}
              >
                <LayoutDashboard size={13} />
                <span>打开 Areo DeskTop 主面板</span>
              </Button>
            </div>
          </div>
        </Card.Content>
      </Card>
    </div>
  );
};
