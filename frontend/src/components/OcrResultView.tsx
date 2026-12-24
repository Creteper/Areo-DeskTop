import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Button, Chip, ListBox, Select, Tabs } from '@heroui/react';
import {
  Check,
  Copy,
  Download,
  Image as ImageIcon,
  Languages,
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
  onCopyImage: (renderedDataUri?: string) => Promise<void>;
  onSaveImage: (renderedDataUri?: string) => Promise<void>;
  onTranslate: (targetLang: string) => Promise<void>;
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

interface PatchStyle {
  bg: string;
  fg: string;
}

const TARGET_LANGUAGES = ['简体中文', 'English', '日本語', '한국어', 'Français', 'Deutsch'] as const;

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

// Sample the background color around each OCR line's edges so the translated patch blends seamlessly in-place.
function sampleLinePatchStyles(
  img: HTMLImageElement,
  lines: main.OCRLine[],
  imgW: number,
  imgH: number
): PatchStyle[] {
  const canvas = document.createElement('canvas');
  canvas.width = imgW;
  canvas.height = imgH;
  const ctx = canvas.getContext('2d', { willReadFrequently: true });
  if (!ctx) {
    return lines.map(() => ({ bg: 'rgb(24,24,28)', fg: '#ffffff' }));
  }
  ctx.drawImage(img, 0, 0, imgW, imgH);
  const data = ctx.getImageData(0, 0, imgW, imgH).data;

  const getRGB = (x: number, y: number): [number, number, number] => {
    const cx = Math.max(0, Math.min(imgW - 1, Math.round(x)));
    const cy = Math.max(0, Math.min(imgH - 1, Math.round(y)));
    const off = (cy * imgW + cx) * 4;
    return [data[off], data[off + 1], data[off + 2]];
  };

  return lines.map((ln) => {
    const samples: [number, number, number][] = [];
    const x0 = Math.max(0, ln.x - 2);
    const y0 = Math.max(0, ln.y - 2);
    const x1 = Math.min(imgW - 1, ln.x + ln.width + 2);
    const y1 = Math.min(imgH - 1, ln.y + ln.height + 2);
    for (let i = 0; i <= 6; i++) {
      const t = i / 6;
      const sx = x0 + (x1 - x0) * t;
      samples.push(getRGB(sx, y0));
      samples.push(getRGB(sx, y1));
    }
    samples.push(getRGB(x0, (y0 + y1) / 2));
    samples.push(getRGB(x1, (y0 + y1) / 2));

    // Median-like average by sorting by luminance and taking middle band (avoids text stroke pixels)
    samples.sort((a, b) => (a[0] * 299 + a[1] * 587 + a[2] * 114) - (b[0] * 299 + b[1] * 587 + b[2] * 114));
    const mid = samples[Math.floor(samples.length / 2)] || [24, 24, 28];
    const [r, g, b] = mid;
    const luma = (r * 299 + g * 587 + b * 114) / 1000;
    return {
      bg: `rgb(${r}, ${g}, ${b})`,
      fg: luma > 140 ? '#111115' : '#f8fafc',
    };
  });
}

// Render original screenshot + in-place translated patches onto a crisp 1:1 PNG data URI for Copy/Save.
async function renderTranslatedImageDataURI(
  imageDataUri: string,
  imgW: number,
  imgH: number,
  lines: main.OCRLine[],
  patchStyles: PatchStyle[]
): Promise<string | undefined> {
  return new Promise((resolve) => {
    const img = new Image();
    img.onload = () => {
      const canvas = document.createElement('canvas');
      canvas.width = imgW;
      canvas.height = imgH;
      const ctx = canvas.getContext('2d');
      if (!ctx) {
        resolve(undefined);
        return;
      }
      ctx.drawImage(img, 0, 0, imgW, imgH);

      lines.forEach((ln, idx) => {
        const txt = (ln.translatedText || '').trim();
        if (!txt) return;
        const st = patchStyles[idx] || { bg: 'rgb(24,24,28)', fg: '#ffffff' };
        const padX = 3;
        const padY = 2;
        const rx = Math.max(0, ln.x - padX);
        const ry = Math.max(0, ln.y - padY);
        const rw = Math.min(imgW - rx, ln.width + padX * 2);
        const rh = Math.min(imgH - ry, ln.height + padY * 2);

        // Seamless background patch
        ctx.fillStyle = st.bg;
        ctx.fillRect(rx, ry, rw, rh);

        // Auto-fit font size so translated text fits cleanly inside original bounding box
        let fontSize = Math.max(10, Math.round(ln.height * 0.84));
        ctx.font = `600 ${fontSize}px "Microsoft YaHei UI", "Segoe UI", sans-serif`;
        let measured = ctx.measureText(txt).width;
        const availW = Math.max(16, rw - 2);
        if (measured > availW) {
          fontSize = Math.max(9, Math.floor(fontSize * (availW / measured)));
          ctx.font = `600 ${fontSize}px "Microsoft YaHei UI", "Segoe UI", sans-serif`;
        }
        ctx.fillStyle = st.fg;
        ctx.textBaseline = 'middle';
        ctx.fillText(txt, rx + 1, ry + rh / 2 + 0.5, availW);
      });

      resolve(canvas.toDataURL('image/png'));
    };
    img.onerror = () => resolve(undefined);
    img.src = imageDataUri;
  });
}

export const OcrResultView: React.FC<OcrResultViewProps> = ({
  result,
  onCopyText,
  onCopyImage,
  onSaveImage,
  onTranslate,
  onMinimize,
  onClose,
}) => {
  const [zoom, setZoom] = useState(1);
  const [rightTab, setRightTab] = useState<'layout' | 'plain'>('layout');
  const [showTranslatedOverlay, setShowTranslatedOverlay] = useState(result.mode === 'translate');
  const [targetLang, setTargetLang] = useState(result.targetLang || '简体中文');
  const [patchStyles, setPatchStyles] = useState<PatchStyle[]>([]);
  const [selectedIndices, setSelectedIndices] = useState<Set<number>>(new Set());
  const [nativeSelectedText, setNativeSelectedText] = useState('');
  const [hoveredIdx, setHoveredIdx] = useState<number | null>(null);
  const [copiedFlag, setCopiedFlag] = useState<'all' | 'sel' | 'img' | null>(null);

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
  const hasTranslation = useMemo(
    () => lines.some((l) => Boolean(l.translatedText?.trim())),
    [lines]
  );

  const visualRows = useMemo(() => groupLinesIntoVisualRows(lines), [lines]);

  // Sync overlay toggle when translation completes
  useEffect(() => {
    if (result.mode === 'translate') {
      setShowTranslatedOverlay(true);
    }
    if (result.targetLang) {
      setTargetLang(result.targetLang);
    }
  }, [result.mode, result.targetLang]);

  useEffect(() => {
    setSelectedIndices(new Set());
    setZoom(1);
  }, [result.imageDataUri]);

  // Sample per-line background colors from the screenshot whenever image/lines update
  useEffect(() => {
    if (!result.imageDataUri || lines.length === 0) {
      setPatchStyles([]);
      return;
    }
    const img = new Image();
    img.onload = () => {
      setPatchStyles(sampleLinePatchStyles(img, lines, imgW, imgH));
    };
    img.src = result.imageDataUri;
  }, [result.imageDataUri, lines, imgW, imgH]);

  const getLineDisplayText = (ln: main.OCRLine) =>
    showTranslatedOverlay && ln.translatedText?.trim() ? ln.translatedText : ln.text;

  const selectedText = useMemo(() => {
    if (selectedIndices.size === 0) return '';
    const rowTexts: string[] = [];
    for (const row of visualRows) {
      const picked = row.items
        .filter((it) => selectedIndices.has(it.idx))
        .map((it) => getLineDisplayText(it.line));
      if (picked.length > 0) {
        rowTexts.push(picked.join('    '));
      }
    }
    return rowTexts.join('\n');
  }, [selectedIndices, visualRows, showTranslatedOverlay]);

  const flashCopied = (kind: 'all' | 'sel' | 'img') => {
    setCopiedFlag(kind);
    window.setTimeout(() => {
      setCopiedFlag((prev) => (prev === kind ? null : prev));
    }, 1500);
  };

  useEffect(() => {
    const onSelectionChange = () => {
      const sel = (window.getSelection()?.toString() || '').trim();
      setNativeSelectedText(sel);
    };
    document.addEventListener('selectionchange', onSelectionChange);
    return () => document.removeEventListener('selectionchange', onSelectionChange);
  }, []);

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

  const handleExportImage = async (action: 'copy' | 'save') => {
    let dataUri: string | undefined;
    if (showTranslatedOverlay && hasTranslation) {
      dataUri = await renderTranslatedImageDataURI(
        result.imageDataUri,
        imgW,
        imgH,
        lines,
        patchStyles
      );
    }
    if (action === 'copy') {
      await onCopyImage(dataUri);
      flashCopied('img');
    } else {
      await onSaveImage(dataUri);
    }
  };

  const activeCopySelection = nativeSelectedText || selectedText;
  const activeFullText =
    showTranslatedOverlay && result.translatedFull ? result.translatedFull : result.fullText || '';
  const hasText = lines.length > 0;

  return (
    <div className="areo-acrylic-base flex h-full w-full flex-col overflow-hidden rounded-[22px] border border-white/[0.11] text-foreground">
      {/* Top Clean Draggable Bar */}
      <header className="drag-region flex h-12 shrink-0 items-center justify-between border-b border-border bg-surface/95 px-4 select-none">
        <div className="flex items-center gap-2.5">
          <span className="flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-500/15 text-emerald-400">
            {showTranslatedOverlay ? <Languages size={16} /> : <ScanText size={16} />}
          </span>
          <span className="text-sm font-semibold text-foreground">
            {showTranslatedOverlay ? '实时翻译' : '提取文字'}
          </span>
          {result.loading ? (
            <Chip size="sm" variant="soft" color="accent" className="h-5 text-[11px]">
              <span className="inline-flex items-center gap-1">
                <Loader2 size={11} className="animate-spin" />
                识别中
              </span>
            </Chip>
          ) : result.translating ? (
            <Chip size="sm" variant="soft" color="accent" className="h-5 text-[11px]">
              <span className="inline-flex items-center gap-1">
                <Loader2 size={11} className="animate-spin" />
                翻译中
              </span>
            </Chip>
          ) : result.language ? (
            <Chip size="sm" variant="soft" color="success" className="h-5 text-[11px]">
              {result.language} · {lines.length} 处
            </Chip>
          ) : null}
        </div>

        {/* Center Translate Controls + Window Controls */}
        <div className="no-drag flex items-center gap-2">
          <Select
            aria-label="目标语言"
            className="w-[108px]"
            value={targetLang}
            onChange={(v) => {
              if (!v) return;
              const nextLang = String(v);
              setTargetLang(nextLang);
              if (hasText && !result.loading) {
                setShowTranslatedOverlay(true);
                void onTranslate(nextLang);
              }
            }}
          >
            <Select.Trigger className="h-7 min-h-7 px-2 text-xs">
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <Select.Popover>
              <ListBox>
                {TARGET_LANGUAGES.map((lang) => (
                  <ListBox.Item key={lang} id={lang} textValue={lang}>
                    {lang}
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                ))}
              </ListBox>
            </Select.Popover>
          </Select>

          <Button
            size="sm"
            variant={showTranslatedOverlay && hasTranslation ? 'primary' : 'secondary'}
            className="h-7 px-2.5 text-xs"
            isDisabled={!hasText || result.loading || result.translating}
            onPress={() => {
              if (hasTranslation && showTranslatedOverlay) {
                setShowTranslatedOverlay(false);
              } else if (hasTranslation) {
                setShowTranslatedOverlay(true);
              } else {
                setShowTranslatedOverlay(true);
                void onTranslate(targetLang);
              }
            }}
          >
            <Languages size={13} />
            <span>{showTranslatedOverlay && hasTranslation ? '看原图' : 'AI 翻译'}</span>
          </Button>

          <div className="mx-1 h-4 w-[1px] bg-border" />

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
            aria-label="关闭"
            onPress={onClose}
          >
            <X size={15} />
          </Button>
        </div>
      </header>

      {/* Main Split Workspace */}
      <div className="flex min-h-0 flex-1 overflow-hidden">
        {/* Left Pane: Screenshot + In-Place Translated Patches + Bottom Zoom Bar */}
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

              {/* In-Place Translated Text Overlays (Pasted Back Directly Over Original Text!) */}
              {!result.loading &&
                showTranslatedOverlay &&
                lines.map((ln, idx) => {
                  const translated = (ln.translatedText || '').trim();
                  if (!translated) return null;
                  const st = patchStyles[idx] || { bg: 'rgb(24,24,28)', fg: '#ffffff' };
                  const isSel = selectedIndices.has(idx);
                  return (
                    <div
                      key={`tr-${idx}-${ln.x}-${ln.y}`}
                      onMouseDown={(e) => e.stopPropagation()}
                      onClick={(e) => toggleLineSelect(idx, e)}
                      onMouseEnter={() => setHoveredIdx(idx)}
                      onMouseLeave={() => setHoveredIdx((prev) => (prev === idx ? null : prev))}
                      title={`${ln.text}\n→ ${translated}`}
                      style={{
                        left: `${Math.max(0, ((ln.x - 2) / imgW) * 100)}%`,
                        top: `${Math.max(0, ((ln.y - 2) / imgH) * 100)}%`,
                        minWidth: `${Math.min(100, ((ln.width + 4) / imgW) * 100)}%`,
                        minHeight: `${Math.min(100, ((ln.height + 4) / imgH) * 100)}%`,
                        backgroundColor: st.bg,
                        color: st.fg,
                        fontSize: `${Math.max(10, Math.round(ln.height * 0.78 * zoom))}px`,
                        lineHeight: 1.15,
                      }}
                      className={`absolute flex cursor-pointer items-center whitespace-nowrap rounded-[3px] px-1 font-semibold shadow-xs ${
                        isSel ? 'ring-2 ring-accent' : ''
                      }`}
                    >
                      {translated}
                    </div>
                  );
                })}

              {/* Interactive Bounding-Box Overlays in Original OCR Mode */}
              {!result.loading &&
                (!showTranslatedOverlay || !hasTranslation) &&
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

        {/* Right Pane: Layout-Preserved Native Drag-Selectable Result */}
        <aside className="flex w-[43%] min-w-[330px] max-w-[490px] shrink-0 flex-col border-l border-border bg-surface">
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

          <div className="min-h-0 flex-1 overflow-auto p-4">
            {result.translateError && (
              <div className="mb-3 rounded-xl border border-warning/35 bg-warning/10 px-3.5 py-2.5 text-xs text-warning">
                {result.translateError}
              </div>
            )}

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
                            {getLineDisplayText(item.line)}
                          </span>
                        );
                      })}
                    </div>
                  );
                })}
              </div>
            ) : (
              <textarea
                readOnly
                value={activeFullText}
                className="h-full w-full resize-none select-text rounded-xl border border-border bg-surface-secondary p-3.5 font-sans text-[13.5px] leading-relaxed text-zinc-100 focus:outline-none"
              />
            )}
          </div>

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
                    await onCopyText(activeFullText);
                    flashCopied('all');
                  }}
                >
                  {copiedFlag === 'all' ? <Check size={14} /> : <Copy size={14} />}
                  <span>
                    {copiedFlag === 'all'
                      ? '已复制'
                      : showTranslatedOverlay && hasTranslation
                      ? '复制译文'
                      : '复制全文'}
                  </span>
                </Button>
              )}

              {activeCopySelection && (
                <Button
                  size="sm"
                  variant="secondary"
                  isDisabled={!hasText || result.loading}
                  onPress={async () => {
                    await onCopyText(activeFullText);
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
                onPress={() => handleExportImage('copy')}
              >
                {copiedFlag === 'img' ? <Check size={13.5} /> : <ImageIcon size={13.5} />}
                <span>
                  {copiedFlag === 'img'
                    ? '已复制'
                    : showTranslatedOverlay && hasTranslation
                    ? '复制译图'
                    : '复制图'}
                </span>
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onPress={() => handleExportImage('save')}
              >
                <Download size={13.5} />
                <span>{showTranslatedOverlay && hasTranslation ? '保存译图' : '保存'}</span>
              </Button>
            </div>
          </footer>
        </aside>
      </div>
    </div>
  );
};
