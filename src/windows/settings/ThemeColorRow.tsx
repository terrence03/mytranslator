import { useState, type CSSProperties } from "react";
import { hexToLch, lchToHex } from "../../lib/color";
import {
  CUSTOM,
  MAX_CHROMA,
  PRESETS,
  accentOf,
  presetOf,
  toneOf,
  type ThemeColor,
} from "../../lib/theme";
import { Button, Note, inputClass } from "../../components/ui";

const gradient = (colors: string[]) => `linear-gradient(90deg, ${colors.join(", ")})`;
const HUE_TRACK = gradient(
  Array.from({ length: 25 }, (_, i) => lchToHex(0.65, 0.13, i * 15)),
);

/** 主題顏色：預設色一鍵套用，也可展開自訂 */
export function ThemeColorRow({
  value,
  onChange,
}: {
  value: ThemeColor;
  /** settling 為 true 表示仍在拖曳或輸入，可稍後再儲存 */
  onChange: (value: ThemeColor, settling?: boolean) => void;
}) {
  const [open, setOpen] = useState(false);
  // 輸入中的色碼；null 表示顯示目前顏色
  const [draft, setDraft] = useState<string | null>(null);
  const preset = presetOf(value);
  const tone = toneOf(value);
  const accent = accentOf(tone, false).accent;
  const hue = Math.round(tone.h);
  const vividness = Math.round((tone.c / MAX_CHROMA) * 100);

  const customize = (patch: Partial<ThemeColor>) => {
    setDraft(null);
    onChange({ preset: CUSTOM, hue, vividness, ...patch }, true);
  };

  const editHex = (text: string) => {
    const digits = /^#?([0-9a-f]{6})$/i.exec(text.trim())?.[1];
    if (digits) {
      const { c, h } = hexToLch(`#${digits}`);
      customize({
        hue: Math.round(h) % 360,
        // 灰階換算後仍有極小的彩度，視為 0
        vividness: c < 0.004 ? 0 : Math.min(100, Math.round((c / MAX_CHROMA) * 100)),
      });
    }
    setDraft(text);
  };

  return (
    <div className="px-5 py-4">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <div className="min-w-0 flex-[1_1_120px]" aria-live="polite">
          <span className="font-medium">主題顏色</span>
          <Note>{preset?.name ?? `自訂 ${accent.toUpperCase()}`}</Note>
        </div>
        <div className="flex flex-wrap items-center">
          <div role="group" aria-label="主題顏色" className="flex flex-wrap">
            {PRESETS.map((p) => {
              const on = p.id === preset?.id;
              return (
                <button
                  key={p.id}
                  type="button"
                  aria-label={p.name}
                  title={p.name}
                  aria-pressed={on}
                  onClick={() => {
                    setDraft(null);
                    onChange({ ...value, preset: p.id });
                  }}
                  className="grid size-9 place-items-center rounded-full"
                  style={swatchVars(p)}
                >
                  <span
                    className={`grid size-[26px] place-items-center rounded-full bg-[var(--light)] text-white dark:bg-[var(--dark)] dark:text-[#1b1b1b] ${
                      on
                        ? "ring-2 ring-[var(--light)] ring-offset-2 ring-offset-surface dark:ring-[var(--dark)]"
                        : ""
                    }`}
                  >
                    {on && (
                      <svg
                        aria-hidden
                        viewBox="0 0 16 16"
                        className="size-3.5"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="2.2"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                      >
                        <path d="M3 8.5l3.2 3.2L13 5" />
                      </svg>
                    )}
                  </span>
                </button>
              );
            })}
          </div>
          <Button
            aria-expanded={open}
            onClick={() => setOpen(!open)}
            className={`ml-2 flex items-center gap-1.5 ${preset ? "" : "border-accent! bg-sunk/60"}`}
          >
            自訂
            <svg
              aria-hidden
              viewBox="0 0 16 16"
              className={`size-3 ${open ? "rotate-180" : ""}`}
              fill="none"
              stroke="currentColor"
              strokeWidth="1.8"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d="M3.5 6L8 10.5 12.5 6" />
            </svg>
          </Button>
        </div>
      </div>
      {open && (
        <div className="mt-3.5 space-y-3 rounded-[10px] bg-sunk/60 px-[18px] py-4">
          <Slider
            id="theme-hue"
            label="色相"
            max={359}
            value={hue}
            onChange={(v) =>
              // 灰階沒有色相可調，先給一點彩度才看得出變化
              customize({ hue: v, vividness: vividness || 50 })
            }
            track={HUE_TRACK}
            thumb={lchToHex(0.6, tone.c, tone.h)}
          />
          <Slider
            id="theme-vividness"
            label="鮮豔度"
            max={100}
            value={vividness}
            onChange={(v) => customize({ vividness: v })}
            track={gradient(
              [0, 0.25, 0.5, 0.75, 1].map((x) => lchToHex(0.6, x * MAX_CHROMA, tone.h)),
            )}
            thumb={lchToHex(0.6, tone.c, tone.h)}
          />
          <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 pt-1">
            <div className="flex items-center gap-3.5">
              <label htmlFor="theme-hex" className="w-11 shrink-0 text-[13px]">
                色碼
              </label>
              <input
                id="theme-hex"
                value={draft ?? accent.toUpperCase()}
                maxLength={7}
                spellCheck={false}
                autoComplete="off"
                onChange={(e) => editHex(e.target.value)}
                onBlur={() => setDraft(null)}
                className={`${inputClass} w-28 text-[13px] tabular-nums`}
              />
            </div>
            <div className="flex gap-2">
              <Preview name="淺色" surface="bg-white" {...accentOf(tone, false)} />
              <Preview name="深色" surface="bg-[#1c2220]" {...accentOf(tone, true)} />
            </div>
          </div>
          <Note>深淺會自動調整，任何顏色都能看清楚文字。</Note>
        </div>
      )}
    </div>
  );
}

/** 色塊在淺色與深色主題各有一個顏色，由 CSS 依主題取用 */
function swatchVars(p: (typeof PRESETS)[number]) {
  return {
    "--light": accentOf(p, false).accent,
    "--dark": accentOf(p, true).accent,
  } as CSSProperties;
}

function Slider({
  id,
  label,
  max,
  value,
  onChange,
  track,
  thumb,
}: {
  id: string;
  label: string;
  max: number;
  value: number;
  onChange: (value: number) => void;
  track: string;
  thumb: string;
}) {
  return (
    <div className="flex items-center gap-3.5">
      <label htmlFor={id} className="w-11 shrink-0 text-[13px]">
        {label}
      </label>
      <input
        id={id}
        type="range"
        min={0}
        max={max}
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
        className="color-slider min-w-0 flex-1"
        style={{ "--track": track, "--thumb": thumb } as CSSProperties}
      />
    </div>
  );
}

function Preview({
  name,
  surface,
  accent,
  onAccent,
}: {
  name: string;
  surface: string;
  accent: string;
  onAccent: string;
}) {
  return (
    <div
      className={`flex h-11 items-center gap-2.5 rounded-lg border border-line pr-2 pl-3.5 text-[13px] font-medium ${surface}`}
    >
      <span style={{ color: accent }}>{name}</span>
      <span
        aria-hidden
        className="rounded-md px-3 py-[3px]"
        style={{ background: accent, color: onAccent }}
      >
        複製
      </span>
    </div>
  );
}
