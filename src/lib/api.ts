import { App } from "../../bindings/mytranslator";
import type { ThemeMode } from "./theme";

export interface TranslateResponse {
  text: string;
  detectedSource: string | null;
  engine: string;
  usageWarning: string | null;
}

/** 本機估算的用量；週期以太平洋時間切分，與 Google 一致 */
export interface EngineUsage {
  month: string;
  monthChars: number;
  monthTokens: number;
  day: string;
  dayRequests: number;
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
  /** 0 表示不限制 */
  googleCloudMonthlyCharLimit: number;
  /** 0 表示不限制 */
  geminiDailyRequestLimit: number;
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

export const api = {
  translate: (engineId: string, text: string, target: string) =>
    App.Translate(engineId, text, target) as Promise<TranslateResponse>,
  listEngines: async () => (await App.ListEngines()) ?? ([] as EngineInfo[]),
  getSettings: () => App.GetSettings() as Promise<AppSettings>,
  updateSettings: (settings: AppSettings) => App.UpdateSettings(settings),
  setApiKey: (engineId: string, key: string) => App.SetAPIKey(engineId, key),
  hasApiKey: (engineId: string) => App.HasAPIKey(engineId),
  validateApiKey: (engineId: string, key: string) =>
    App.ValidateAPIKey(engineId, key),
  getUsage: (engineId: string) =>
    App.GetUsage(engineId) as Promise<EngineUsage>,
  resetUsage: (engineId: string) => App.ResetUsage(engineId),
  hotkeyStatus: () => App.HotkeyStatus() as Promise<HotkeyStatus>,
  copyText: (text: string) => App.CopyText(text),
  getAutostart: () => App.GetAutostart(),
  setAutostart: (enabled: boolean) => App.SetAutostart(enabled),
  appVersion: () => App.AppVersion(),
  checkForUpdate: () => App.CheckForUpdate() as Promise<UpdateInfo>,
  hidePopup: () => App.HidePopup(),
};
