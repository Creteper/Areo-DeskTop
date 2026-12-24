import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Button, Chip, Tabs } from '@heroui/react';
import {
  Check,
  Copy,
  Download,
  Image as ImageIcon,
  Loader2,
  Minus,
  RotateCcw,
  ScanText,
  X,
  ZoomIn,
  ZoomOut,
} from 'lucide-react';
import { main } from '../../wailsjs/go/models';

interface OcrResultViewProps {
  result: main.OCRResult;
  onCopyText: (text: string) => Promise<void>;
  onCopyImage: () => Promise<void>;
  onSaveImage: () => Promise<void>;
  onMinimize: () => void;
  onClose: () => void;
}

interface VisualRow {
  topY: number;
  bottomY: number;
  avgH: number;
  gapBeforePx: number;
  items: { line: main.OCRLine; idx: number }[];
}

function groupLinesIntoVisualRows(lines: main.OCRLine[]): VisualRow[] {
  if (!lines || lines.length === 0) return [];
  const indexed = lines.map((line, idx) => ({ line, idx }));
  indexed.sort((a, b) => {
    if (Math.abs(a.line.y - b.line.y) <= 4) return a.line.x - b.line.x;
    return a.line.y - b.line.y;
  });

  const rows: {
    yMid: number;
    avgH: number;
    items: { line: main.OCRLine; idx: number }[];
  }[] = [];

  for (const item of indexed) {
    const mid = item.line.y + item.line.height / 2;
    let placed = false;
    for (const r of rows) {
      const tol = Math.max(10, r.avgH * 0.55);
      if (Math.abs(mid - r.yMid) <= tol) {
        r.items.push(item);
        const n = r.items.length;
        r.yMid = (r.yMid * (n - 1) + mid) / n;
        r.avgH = (r.avgH * (n - 1) + Math.max(12, item.line.height)) / n;
        placed = true;
        break;
      }
    }
    if (!placed) {
      rows.push({
        yMid: mid,
        avgH: Math.max(12, item.line.height),
        items: [item],
      });
    }
  }

  let prevBottom = 0;
  return rows.map((r, rIdx) => {
    r.items.sort((a, b) => a.line.x - b.line.x);
    let topY = r.items[0].line.y;
    let bottomY = r.items[0].line.y + r.items[0].line.height;
    for (const it of r.items) {
      if (it.line.y < topY) topY = it.line.y;
      if (it.line.y + it.line.height > bottomY) bottomY = it.line.y + it.line.height;
    }
    const gapBeforePx = rIdx === 0 ? topY : Math.max(0, topY - prevBottom);
    prevBottom = bottomY;
    return {
      topY,
      bottomY,
      avgH: r.avgH,
      gapBeforePx,
      items: r.items,
    };
  });
}

export const OcrResultView: React.FC<OcrResultViewProps> = ({
  result,
  onCopyText,
  onCopyImage,
  onSaveImage,
  onMinimize,
  onClose,
}) => {
  const [zoom, setZoom] = useState(1);
  const [rightTab, setRightTab] = useState<'layout' | 'plain'>('layout');
  const [selectedIndices, setSelectedIndices] = useState<Set<number>>(new Set());
  const [nativeSelectedText, setNativeSelectedText] = useState('');
  const [hoveredIdx, setHoveredIdx] = useState<number | null>(null);
  const [copiedFlag, setCopiedFlag] = useState<'all' | 'sel' | 'img' | null>(null);

  // Rubber-band drag selection on the left image (just like WeChat!)
  const imgBoxRef = useRef<HTMLDivElement>(null);
  const [dragBox, setDragBox] = useState<{
    startX: number;
    startY: number;
    curX: number;
    curY: number;
  } | null>(null);

  const lines = result.lines || [];
  const imgW = Math.max(1, result.imageWidth || 1);
  const imgH = Math.max(1, result.imageHeight || 1);

  const visualRows = useMemo(() => groupLinesIntoVisualRows(lines), [lines]);

  // Reset selection whenever a new screenshot arrives
  useEffect(() => {
    setSelectedIndices(new Set());
    setZoom(1);
  }, [result.imageDataUri]);

  const selectedText = useMemo(() => {
    if (selectedIndices.size === 0) return '';
    const rowTexts: string[] = [];
    for (const row of visualRows) {
      const picked = row.items
        .filter((it) => selectedIndices.has(it.idx))
        .map((it) => it.line.text);
      if (picked.length > 0) {
        rowTexts.push(picked.join('    '));
      }
    }
    return rowTexts.join('\n');
  }, [selectedIndices, visualRows]);

  const flashCopied = (kind: 'all' | 'sel' | 'img') => {
    setCopiedFlag(kind);
    window.setTimeout(() => {
      setCopiedFlag((prev) => (prev === kind ? null : prev));
    }, 1500);
  };

  // Track native mouse drag selection in the right pane
  useEffect(() => {
    const onSelectionChange = () => {
      const sel = (window.getSelection()?.toString() || '').trim();
      setNativeSelectedText(sel);
    };
    document.addEventListener('selectionchange', onSelectionChange);
    return () => document.removeEventListener('selectionchange', onSelectionChange);
  }, []);

  // Support Ctrl+C for image-selected lines and Esc to clear selection / close
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        if (selectedIndices.size > 0) {
          setSelectedIndices(new Set());
        } else {
          onClose();
        }
        return;
      }
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'c') {
        const nativeSel = window.getSelection()?.toString() || '';
        if (nativeSel.trim() === '' && selectedText) {
          e.preventDefault();
          void onCopyText(selectedText);
          flashCopied('sel');
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [selectedIndices, selectedText, onClose, onCopyText]);

  const handleImageMouseDown = (e: React.MouseEvent<HTMLDivElement>) => {
    if (e.button !== 0 || !imgBoxRef.current) return;
    const rect = imgBoxRef.current.getBoundingClientRect();
    const x = Math.max(0, Math.min(rect.width, e.clientX - rect.left));
    const y = Math.max(0, Math.min(rect.height, e.clientY - rect.top));
    setDragBox({ startX: x, startY: y, curX: x, curY: y });
  };

  const handleImageMouseMove = (e: React.MouseEvent<HTMLDivElement>) => {
    if (!dragBox || !imgBoxRef.current) return;
    const rect = imgBoxRef.current.getBoundingClientRect();
    const x = Math.max(0, Math.min(rect.width, e.clientX - rect.left));
    const y = Math.max(0, Math.min(rect.height, e.clientY - rect.top));
    const nextBox = { ...dragBox, curX: x, curY: y };
    setDragBox(nextBox);

    const minX = Math.min(nextBox.startX, nextBox.curX);
    const maxX = Math.max(nextBox.startX, nextBox.curX);
    const minY = Math.min(nextBox.startY, nextBox.curY);
    const maxY = Math.max(nextBox.startY, nextBox.curY);
    if (maxX - minX < 4 && maxY - minY < 4) return;

    const hit = new Set<number>();
    lines.forEach((ln, idx) => {
      const lx0 = (ln.x / imgW) * rect.width;
      const ly0 = (ln.y / imgH) * rect.height;
      const lx1 = ((ln.x + ln.width) / imgW) * rect.width;
      const ly1 = ((ln.y + ln.height) / imgH) * rect.height;
      if (lx1 >= minX && lx0 <= maxX && ly1 >= minY && ly0 <= maxY) {
        hit.add(idx);
      }
    });
    setSelectedIndices(hit);
  };

  const handleImageMouseUp = () => {
    if (!dragBox) return;
    const moved =
      Math.abs(dragBox.curX - dragBox.startX) >= 4 ||
      Math.abs(dragBox.curY - dragBox.startY) >= 4;
    setDragBox(null);
    if (!moved) {
      // Clicking empty area clears selection
      setSelectedIndices(new Set());
    }
  };

  const toggleLineSelect = (idx: number, e: React.MouseEvent) => {
    e.stopPropagation();
    setSelectedIndices((prev) => {
      const next = new Set(e.ctrlKey || e.metaKey || e.shiftKey ? prev : []);
      if (prev.has(idx) && prev.size === 1) {
        next.delete(idx);
      } else if (prev.has(idx) && (e.ctrlKey || e.metaKey)) {
        next.delete(idx);
      } else {
        next.add(idx);
      }
      return next;
    });
  };

  const activeCopySelection = nativeSelectedText || selectedText;
  const hasText = lines.length > 0;

  return (
    <div className="areo-acrylic-base flex h-full w-full flex-col overflow-hidden rounded-[22px] border border-white/[0.11] text-foreground">
      {/* Top Clean Draggable Bar */}
      <header className="drag-region flex h-12 shrink-0 items-center justify-between border-b border-border bg-surface/95 px-4 select-none">
        <div className="flex items-center gap-2.5">
          <span className="flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-500/15 text-emerald-400">
            <ScanText size={16} />
          </span>
          <span className="text-sm font-semibold text-foreground">提取文字</span>
          {result.loading ? (
            <Chip size="sm" variant="soft" color="accent" className="h-5 text-[11px]">
              <span className="inline-flex items-center gap-1">
                <Loader2 size={11} className="animate-spin" />
                识别中
              </span>
            </Chip>
          ) : result.language ? (
            <Chip size="sm" variant="soft" color="success" className="h-5 text-[11px]">
              {result.language} · {lines.length} 处
            </Chip>
          ) : null}
        </div>

        {/* Window Controls */}
        <div className="no-drag flex items-center gap-1.5">
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            className="h-7 w-7 min-w-7 text-muted hover:text-foreground"
            aria-label="最小化"
            onPress={onMinimize}
          >
            <Minus size={15} />
          </Button>
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            className="h-7 w-7 min-w-7 text-muted hover:bg-danger/20 hover:text-danger"
            aria-label="关闭文字识别"
            onPress={onClose}
          >
            <X size={15} />
          </Button>
        </div>
      </header>

      {/* Main Split Workspace: Left Interactive Image + Right Layout-Preserved Text */}
      <div className="flex min-h-0 flex-1 overflow-hidden">
        {/* Left Pane: Screenshot with Direct-Select Overlays + Bottom Zoom Bar */}
        <div className="flex flex-1 flex-col overflow-hidden bg-[#16161a]">
          <div
            className="relative flex min-h-0 flex-1 items-center justify-center overflow-auto p-5 select-none"
            onMouseUp={handleImageMouseUp}
          >
            <div
              ref={imgBoxRef}
              onMouseDown={handleImageMouseDown}
              onMouseMove={handleImageMouseMove}
              style={{
                width: `${Math.min(100, 100 * zoom)}%`,
                maxWidth: `${Math.round(imgW * zoom)}px`,
              }}
              className="relative inline-block cursor-crosshair overflow-hidden rounded-lg border border-white/[0.08] bg-black/40 shadow-xl"
            >
              <img
                src={result.imageDataUri}
                alt="Screenshot OCR"
                draggable={false}
                className="block h-auto w-full select-none"
              />

              {/* Interactive Bounding-Box Overlays (WeChat-style direct text selection on image) */}
              {!result.loading &&
                lines.map((ln, idx) => {
                  const isSel = selectedIndices.has(idx);
                  const isHov = hoveredIdx === idx;
                  return (
                    <div
                      key={`${idx}-${ln.x}-${ln.y}`}
                      onMouseDown={(e) => e.stopPropagation()}
                      onClick={(e) => toggleLineSelect(idx, e)}
                      onMouseEnter={() => setHoveredIdx(idx)}
                      onMouseLeave={() => setHoveredIdx((prev) => (prev === idx ? null : prev))}
                      title={ln.text}
                      style={{
                        left: `${(ln.x / imgW) * 100}%`,
                        top: `${(ln.y / imgH) * 100}%`,
                        width: `${Math.max(1.2, (ln.width / imgW) * 100)}%`,
                        height: `${Math.max(1.8, (ln.height / imgH) * 100)}%`,
                      }}
                      className={`absolute cursor-pointer rounded-[2px] transition-colors ${
                        isSel
                          ? 'bg-accent/40 ring-1 ring-accent'
                          : isHov
                          ? 'bg-accent/20 ring-1 ring-accent/60'
                          : 'bg-transparent hover:bg-accent/15'
                      }`}
                    />
                  );
                })}

              {/* Rubber-Band Drag Selection Rectangle */}
              {dragBox && (
                <div
                  style={{
                    left: Math.min(dragBox.startX, dragBox.curX),
                    top: Math.min(dragBox.startY, dragBox.curY),
                    width: Math.abs(dragBox.curX - dragBox.startX),
                    height: Math.abs(dragBox.curY - dragBox.startY),
                  }}
                  className="pointer-events-none absolute rounded-[2px] border border-accent bg-accent/20"
                />
              )}
            </div>
          </div>

          {/* Bottom Zoom Bar below Image */}
          <div className="flex shrink-0 items-center justify-center border-t border-white/[0.06] bg-surface/50 py-2">
            <div className="flex items-center gap-1 rounded-lg border border-border bg-background/80 px-1.5 py-0.5">
              <Button
                isIconOnly
                size="sm"
                variant="ghost"
                className="h-7 w-7 min-w-7"
                aria-label="缩小"
                onPress={() => setZoom((z) => Math.max(0.5, Number((z - 0.2).toFixed(2))))}
              >
                <ZoomOut size={14} />
              </Button>
              <span className="tabular w-11 text-center font-mono text-[11.5px] text-muted">
                {Math.round(zoom * 100)}%
              </span>
              <Button
                isIconOnly
                size="sm"
                variant="ghost"
                className="h-7 w-7 min-w-7"
                aria-label="放大"
                onPress={() => setZoom((z) => Math.min(2.5, Number((z + 0.2).toFixed(2))))}
              >
                <ZoomIn size={14} />
              </Button>
              <Button
                isIconOnly
                size="sm"
                variant="ghost"
                className="h-7 w-7 min-w-7"
                aria-label="重置缩放"
                onPress={() => setZoom(1)}
              >
                <RotateCcw size={13} />
              </Button>
            </div>
          </div>
        </div>

        {/* Right Pane: Layout-Preserved Native Drag-Selectable OCR Result */}
        <aside className="flex w-[43%] min-w-[330px] max-w-[490px] shrink-0 flex-col border-l border-border bg-surface">
          {/* Mode Switcher Header (HeroUI Tabs single-line) */}
          <div className="flex items-center justify-between gap-2 border-b border-border px-4 py-2.5">
            <Tabs
              selectedKey={rightTab}
              onSelectionChange={(k) => setRightTab(k as 'layout' | 'plain')}
              className="w-fit"
            >
              <Tabs.ListContainer className="w-fit shrink-0">
                <Tabs.List
                  aria-label="识别结果显示方式"
                  className="flex w-fit flex-nowrap items-center"
                >
                  <Tabs.Tab
                    id="layout"
                    className="!w-auto shrink-0 whitespace-nowrap px-3.5 text-xs"
                  >
                    按图排版
                    <Tabs.Indicator />
                  </Tabs.Tab>
                  <Tabs.Tab
                    id="plain"
                    className="!w-auto shrink-0 whitespace-nowrap px-3.5 text-xs"
                  >
                    纯文本
                    <Tabs.Indicator />
                  </Tabs.Tab>
                </Tabs.List>
              </Tabs.ListContainer>
            </Tabs>

            {selectedIndices.size > 0 && (
              <Button
                size="sm"
                variant="ghost"
                className="h-7 shrink-0 px-2 text-xs text-muted"
                onPress={() => setSelectedIndices(new Set())}
              >
                清除 ({selectedIndices.size})
              </Button>
            )}
          </div>

          {/* Recognized Content Area */}
          <div className="min-h-0 flex-1 overflow-auto p-4">
            {result.loading ? (
              <div className="flex h-full flex-col items-center justify-center gap-3 text-muted">
                <Loader2 size={24} className="animate-spin text-emerald-400" />
                <span className="text-xs">识别中...</span>
              </div>
            ) : result.error ? (
              <div className="rounded-xl border border-danger/30 bg-danger/10 p-4 text-xs text-danger">
                {result.error}
              </div>
            ) : !hasText ? (
              <div className="flex h-full flex-col items-center justify-center gap-2 text-center text-muted">
                <ScanText size={26} className="opacity-40" />
                <span className="text-xs">未检测到文字</span>
              </div>
            ) : rightTab === 'layout' ? (
              /* Layout-Preserving View: pure native mouse drag-selection, zero click-toggle */
              <div className="relative min-h-full w-full cursor-text select-text text-[13.5px] leading-relaxed text-zinc-100 [&_*]:select-text">
                {visualRows.map((row, rIdx) => {
                  const scaledGap =
                    rIdx === 0
                      ? Math.min(72, Math.round((row.topY / imgH) * 180))
                      : Math.min(
                          44,
                          Math.max(4, Math.round((row.gapBeforePx / Math.max(14, row.avgH)) * 10))
                        );

                  return (
                    <div
                      key={rIdx}
                      style={{ marginTop: `${scaledGap}px` }}
                      className="relative flex min-h-[24px] w-full flex-wrap items-baseline select-text"
                    >
                      {row.items.map((item, iIdx) => {
                        const isSel = selectedIndices.has(item.idx);
                        const isHov = hoveredIdx === item.idx;
                        const prevEndX =
                          iIdx === 0
                            ? 0
                            : row.items[iIdx - 1].line.x + row.items[iIdx - 1].line.width;
                        const deltaPct = Math.max(0, ((item.line.x - prevEndX) / imgW) * 100);
                        const marginLeftPct =
                          iIdx === 0
                            ? Math.min(68, deltaPct)
                            : Math.min(40, Math.max(2, deltaPct));

                        return (
                          <span
                            key={item.idx}
                            onMouseEnter={() => setHoveredIdx(item.idx)}
                            onMouseLeave={() =>
                              setHoveredIdx((prev) => (prev === item.idx ? null : prev))
                            }
                            style={{ marginLeft: `${marginLeftPct.toFixed(1)}%` }}
                            className={`inline-block cursor-text select-text rounded px-1 py-0.5 transition-colors selection:bg-accent/55 selection:text-white ${
                              isSel
                                ? 'bg-emerald-500/30 text-emerald-100 ring-1 ring-emerald-500/50'
                                : isHov
                                ? 'bg-white/[0.06] text-white'
                                : 'text-zinc-100'
                            }`}
                          >
                            {item.line.text}
                          </span>
                        );
                      })}
                    </div>
                  );
                })}
              </div>
            ) : (
              /* Clean Plain-Text View preserving rows, column gaps & paragraph breaks */
              <textarea
                readOnly
                value={result.fullText || ''}
                className="h-full w-full resize-none select-text rounded-xl border border-border bg-surface-secondary p-3.5 font-sans text-[13.5px] leading-relaxed text-zinc-100 focus:outline-none"
              />
            )}
          </div>

          {/* Bottom WeChat-style Action Bar */}
          <footer className="flex shrink-0 items-center justify-between gap-2 border-t border-border bg-surface-secondary/70 px-4 py-3">
            <div className="flex items-center gap-2">
              {activeCopySelection ? (
                <Button
                  size="sm"
                  variant="primary"
                  onPress={async () => {
                    await onCopyText(activeCopySelection);
                    flashCopied('sel');
                  }}
                >
                  {copiedFlag === 'sel' ? <Check size={14} /> : <Copy size={14} />}
                  <span>{copiedFlag === 'sel' ? '已复制选中' : '复制选中'}</span>
                </Button>
              ) : (
                <Button
                  size="sm"
                  variant="primary"
                  isDisabled={!hasText || result.loading}
                  onPress={async () => {
                    await onCopyText(result.fullText || '');
                    flashCopied('all');
                  }}
                >
                  {copiedFlag === 'all' ? <Check size={14} /> : <Copy size={14} />}
                  <span>{copiedFlag === 'all' ? '已复制全文' : '复制全文'}</span>
                </Button>
              )}

              {activeCopySelection && (
                <Button
                  size="sm"
                  variant="secondary"
                  isDisabled={!hasText || result.loading}
                  onPress={async () => {
                    await onCopyText(result.fullText || '');
                    flashCopied('all');
                  }}
                >
                  <Copy size={13.5} />
                  <span>{copiedFlag === 'all' ? '已复制' : '复制全文'}</span>
                </Button>
              )}
            </div>

            <div className="flex items-center gap-1.5">
              <Button
                size="sm"
                variant="secondary"
                onPress={async () => {
                  await onCopyImage();
                  flashCopied('img');
                }}
              >
                {copiedFlag === 'img' ? <Check size={13.5} /> : <ImageIcon size={13.5} />}
                <span>{copiedFlag === 'img' ? '已复制' : '复制图'}</span>
              </Button>
              <Button size="sm" variant="secondary" onPress={onSaveImage}>
                <Download size={13.5} />
                <span>保存</span>
              </Button>
            </div>
          </footer>
        </aside>
      </div>
    </div>
  );
};
