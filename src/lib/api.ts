import { App } from "../../bindings/mytranslator";
import type { ThemeColor, ThemeMode } from "./theme";

export interface TranslateResponse {
  text: string;
  detectedSource: string | null;
  engine: string;
  usageWarning: UsageAlert | null;
  /** 引擎提早結束，譯文不完整 */
  truncated: boolean;
}

/** 接近用量上限（80% 以上）的提醒 */
export interface UsageAlert {
  /** true：今日請求數；false：本月字元數 */
  daily: boolean;
  used: number;
  max: number;
}

/** 翻譯失敗的種類與數字，欄位與後端 TranslateError 相同 */
export interface TranslateFailure {
  kind:
    | "missingKey"
    | "invalidKey"
    | "network"
    | "rateLimited"
    | "quota"
    | "modelUnavailable"
    | "monthlyLimit"
    | "dailyLimit"
    | "tooLong"
    | "other";
  used: number;
  max: number;
  need: number;
  model: string;
  message: string;
}

/** 用量；週期以太平洋時間切分，與 Google 一致 */
export interface EngineUsage {
  month: string;
  monthChars: number;
  monthTokens: number;
  day: string;
  dayRequests: number;
  /** Google 端的本月字元數（實際值＋尚未涵蓋的本機增量） */
  googleMonthChars: number;
  /** 上次與 Google 同步的時間（Unix 毫秒），0 表示本月尚未同步 */
  syncedAt: number;
  /** 今日各模型的請求數：本機計數／Google 端 */
  dayModels: Record<string, number> | null;
  googleDayModels: Record<string, number> | null;
  /** 上次與 Google 同步今日請求數的時間（Unix 毫秒），0 表示今日尚未同步 */
  daySyncedAt: number;
  /** Google 端整個專案的本月 token 數（輸入＋輸出） */
  googleMonthTokens: number;
  /** 模型別名對應的實際模型 */
  modelAliases: Record<string, string> | null;
  /** 自動取得的各模型每日請求上限，只用於顯示與提醒 */
  modelLimits: Record<string, ModelLimit> | null;
}

export interface ModelLimit {
  max: number;
  /** Google 提供這個數字的時間（Unix 毫秒） */
  at: number;
  /** error：額度用完時的錯誤回應；google：以服務帳號查詢 */
  source: string;
}

/** 查詢實際用量的服務帳號；未匯入時欄位為空字串 */
export interface UsageAccount {
  projectId: string;
  clientEmail: string;
}

export interface EngineInfo {
  id: string;
  name: string;
  requiresKey: boolean;
}

export interface AppSettings {
  defaultEngine: string;
  targetLang: string;
  hotkeyEnabled: boolean;
  geminiModel: string;
  theme: ThemeMode;
  themeColor: ThemeColor;
  /** 0 表示不限制 */
  googleCloudMonthlyCharLimit: number;
  /** 0 表示不限制 */
  geminiDailyRequestLimit: number;
  /** 查詢 Gemini 實際用量的專案，空字串表示不查詢 */
  geminiProjectId: string;
  /** 翻譯彈窗的譯文字體大小（px） */
  popupFontSize: number;
  /** 已完成或略過首次啟動引導 */
  onboarded: boolean;
}

export interface HotkeyStatus {
  /** 複製兩次偵測是否正常 */
  ok: boolean;
  message: string | null;
  /** 備用快捷鍵（翻譯目前剪貼簿內容） */
  fallbackLabel: string;
  fallbackOk: boolean;
}

export interface UpdateInfo {
  current: string;
  latest: string;
  hasUpdate: boolean;
  url: string;
}

/** Go 回傳的 error 在前端是 RuntimeError，取出訊息本身 */
export function errorMessage(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

/** 後端把失敗的種類放在例外的 cause；其他例外一律視為 other */
export function translateFailure(e: unknown): TranslateFailure {
  const cause = (e instanceof Error ? e.cause : null) as Partial<TranslateFailure> | null;
  return {
    kind: cause?.kind ?? "other",
    used: cause?.used ?? 0,
    max: cause?.max ?? 0,
    need: cause?.need ?? 0,
    model: cause?.model ?? "",
    message: errorMessage(e),
  };
}

export const api = {
  translate: (engineId: string, text: string, target: string) =>
    App.Translate(engineId, text, target) as Promise<TranslateResponse>,
  listEngines: async () => (await App.ListEngines()) ?? ([] as EngineInfo[]),
  getSettings: () => App.GetSettings() as Promise<AppSettings>,
  updateSettings: (settings: AppSettings) => App.UpdateSettings(settings),
  setHotkeyEnabled: (enabled: boolean) => App.SetHotkeyEnabled(enabled),
  setApiKey: (engineId: string, key: string) => App.SetAPIKey(engineId, key),
  hasApiKey: (engineId: string) => App.HasAPIKey(engineId),
  validateApiKey: (engineId: string, key: string) =>
    App.ValidateAPIKey(engineId, key),
  getUsage: (engineId: string) =>
    App.GetUsage(engineId) as Promise<unknown> as Promise<EngineUsage>,
  resetUsage: (engineId: string) => App.ResetUsage(engineId),
  syncUsage: (engineId: string) => App.SyncUsage(engineId),
  /** 立即重新查詢，成功後本機計數以查到的數字為準 */
  resyncUsage: (engineId: string) => App.ResyncUsage(engineId),
  getUsageAccount: () => App.GetUsageAccount() as Promise<UsageAccount>,
  setUsageAccount: (keyJson: string) => App.SetUsageAccount(keyJson),
  setGeminiProject: (projectId: string) => App.SetGeminiProject(projectId),
  removeUsageAccount: () => App.RemoveUsageAccount(),
  hotkeyStatus: () => App.HotkeyStatus() as Promise<HotkeyStatus>,
  copyText: (text: string) => App.CopyText(text),
  getAutostart: () => App.GetAutostart(),
  setAutostart: (enabled: boolean) => App.SetAutostart(enabled),
  appVersion: () => App.AppVersion(),
  checkForUpdate: () => App.CheckForUpdate() as Promise<UpdateInfo>,
  /** 下載並換上最新版；成功時程式會重新啟動 */
  installUpdate: () => App.InstallUpdate(),
  needsOnboarding: () => App.NeedsOnboarding(),
  finishOnboarding: () => App.FinishOnboarding(),
  /** 在游標旁顯示彈窗並翻譯 text */
  previewPopup: (text: string) => App.PreviewPopup(text),
  hidePopup: () => App.HidePopup(),
  popupPinned: () => App.PopupPinned(),
  setPopupPinned: (pinned: boolean) => App.SetPopupPinned(pinned),
  setPopupFontSize: (px: number) => App.SetPopupFontSize(px),
  /** 收起彈窗並開啟設定視窗的翻譯引擎頁 */
  openEngineSettings: (engineId: string) => App.OpenEngineSettings(engineId),
};
