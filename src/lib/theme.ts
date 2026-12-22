import { hexToLch, lchToHex } from "./color";

export type ThemeMode = "light" | "dark" | "system";

/** 儲存在設定中的主題色；hue 與 vividness 只在 preset 為 custom 時使用 */
export interface ThemeColor {
  preset: string;
  /** 色相，0–359 */
  hue: number;
  /** 鮮豔度，0–100 */
  vividness: number;
}

interface Accent {
  accent: string;
  onAccent: string;
}

/** 色相 h 與 OKLCH 彩度 c */
export interface Tone {
  h: number;
  c: number;
  /** 不經換算的固定顏色，只有翡翠使用 */
  fixed?: { light: Accent; dark: Accent };
}

export const DEFAULT_PRESET = "jade";
export const CUSTOM = "custom";

export const PRESETS: (Tone & { id: string; name: string })[] = [
  {
    id: DEFAULT_PRESET,
    name: "翡翠",
    h: 183,
    c: 0.085,
    // 與 index.css 的色票相同
    fixed: {
      light: { accent: "#0b6e63", onAccent: "#ffffff" },
      dark: { accent: "#74d6c4", onAccent: "#06231f" },
    },
  },
  { id: "lake", name: "湖藍", h: 235, c: 0.1 },
  { id: "indigo", name: "靛藍", h: 268, c: 0.16 },
  { id: "violet", name: "紫藤", h: 302, c: 0.16 },
  { id: "berry", name: "莓紅", h: 352, c: 0.16 },
  { id: "brick", name: "磚紅", h: 38, c: 0.12 },
  { id: "olive", name: "橄欖", h: 118, c: 0.09 },
  { id: "graphite", name: "石墨", h: 183, c: 0 },
];

/** 鮮豔度 100 對應的彩度 */
export const MAX_CHROMA = 0.2;

/** 目前的預設色；自訂時為 undefined，不認得的名稱視為翡翠 */
export function presetOf(color: ThemeColor) {
  if (color.preset === CUSTOM) return undefined;
  return PRESETS.find((p) => p.id === color.preset) ?? PRESETS[0];
}

export function toneOf(color: ThemeColor): Tone {
  return (
    presetOf(color) ?? { h: color.hue, c: (color.vividness / 100) * MAX_CHROMA }
  );
}

/** 按鈕、開關等的主色與其上的文字色 */
export function accentOf(tone: Tone, dark: boolean): Accent {
  if (tone.fixed) return dark ? tone.fixed.dark : tone.fixed.light;
  return dark
    ? {
        accent: lchToHex(0.81, tone.c * 0.75, tone.h),
        onAccent: lchToHex(0.23, Math.min(tone.c, 0.035), tone.h),
      }
    : { accent: lchToHex(0.47, tone.c, tone.h), onAccent: "#ffffff" };
}

const NEUTRALS = ["bg", "surface", "sunk", "line", "ctl", "ink", "muted"];
const root = document.documentElement;
const media = window.matchMedia("(prefers-color-scheme: dark)");
let mode: ThemeMode = "system";
let color: ThemeColor = { preset: DEFAULT_PRESET, hue: 0, vividness: 0 };
let listening = false;

function sync() {
  const dark = mode === "system" ? media.matches : mode === "dark";
  root.classList.toggle("dark", dark);
  root.style.cssText = ""; // 先回到 index.css 的色票（翡翠），再從它換算
  if (presetOf(color)?.id === DEFAULT_PRESET) return;

  const tone = toneOf(color);
  const css = getComputedStyle(root);
  // 中性色保持明度，只改成同一個色相；主色越灰，中性色也越灰
  const vars = NEUTRALS.map((name) => {
    const { l, c } = hexToLch(css.getPropertyValue(`--c-${name}`).trim());
    return [name, lchToHex(l, c * Math.min(1, tone.c / 0.05), tone.h)];
  });
  const { accent, onAccent } = accentOf(tone, dark);
  const tint = dark
    ? lchToHex(0.34, Math.min(tone.c * 0.4, 0.05), tone.h)
    : lchToHex(0.925, Math.min(tone.c * 0.3, 0.035), tone.h);
  vars.push(["accent", accent], ["on-accent", onAccent], ["tint", tint]);
  for (const [name, value] of vars) root.style.setProperty(`--c-${name}`, value);
}

/** 套用深淺色與主題色；"system" 時跟隨系統偏好變化即時更新 */
export function applyTheme(nextMode: ThemeMode, nextColor: ThemeColor) {
  mode = nextMode;
  color = nextColor;
  sync();
  if (!listening) {
    listening = true;
    media.addEventListener("change", () => {
      if (mode === "system") sync();
    });
  }
}
