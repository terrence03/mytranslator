import { GEMINI, GOOGLE_CLOUD } from "../../lib/engines";

export interface EngineDetails {
  /** 首次啟動引導中的介紹 */
  intro: string;
  desc: string;
  keyHelp: string;
  keyLink: string;
  keyUrl: string;
  tip: string;
}

/** 各引擎的說明；新引擎沒有列在這裡也能設定 API key */
export const ENGINE_DETAILS: Record<string, EngineDetails> = {
  [GOOGLE_CLOUD]: {
    intro: "每月前 50 萬字元免費，專案需要綁定帳單。",
    desc: "每月前 50 萬字元免費，專案需綁定帳單",
    keyHelp: "先在專案啟用 Cloud Translation API，再到「API 和服務 → 憑證」建立 API key。",
    keyLink: "開啟 Google Cloud",
    keyUrl: "https://console.cloud.google.com/apis/library/translate.googleapis.com",
    tip: "要確保不超額，請同時在 Google Cloud 的「配額」頁調低每日字元配額。",
  },
  [GEMINI]: {
    intro: "免費取得 API key，不需綁定帳單。回應約 1 秒內。",
    desc: "可在 Google AI Studio 免費取得 API key",
    keyHelp: "登入 Google 帳號，在 AI Studio 建立 API key。",
    keyLink: "開啟 AI Studio",
    keyUrl: "https://aistudio.google.com/apikey",
    tip: "專案若已綁定帳單，會屬於付費層並依 token 計費。",
  },
};
