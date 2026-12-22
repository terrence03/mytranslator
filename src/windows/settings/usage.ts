import { useCallback, useEffect, useRef, useState } from "react";
import {
  api,
  errorMessage,
  type EngineUsage,
  type ModelLimit,
} from "../../lib/api";

export const GOOGLE_CLOUD = "google-cloud";
export const GEMINI = "gemini";
const METERED = [GOOGLE_CLOUD, GEMINI];

export interface UsageStore {
  usage: Record<string, EngineUsage>;
  /** 上次同步實際用量失敗的原因，依引擎 ID */
  errors: Record<string, string>;
  /** 正在重新查詢的引擎 */
  syncing: string | null;
  /** 重新讀取用量，必要時與 Google 同步 */
  refresh: () => Promise<void>;
  /** 立即重新查詢，並以 Google 的數字為準 */
  resync: (engineId: string) => Promise<void>;
  reset: (engineId: string) => Promise<void>;
}

/**
 * 載入時與視窗取得焦點時更新用量：設定視窗關閉只是隱藏，重新開啟才看得到
 * 期間累積的用量。
 */
export function useUsage(): UsageStore {
  const [usage, setUsage] = useState<Record<string, EngineUsage>>({});
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [syncing, setSyncing] = useState<string | null>(null);
  const busy = useRef(false);

  const read = useCallback(async (id: string) => {
    try {
      const u = await api.getUsage(id);
      setUsage((all) => ({ ...all, [id]: u }));
    } catch (e) {
      console.error(e);
    }
  }, []);

  const query = useCallback(
    async (id: string, action: (id: string) => Promise<void>) => {
      let error = "";
      try {
        await action(id);
      } catch (e) {
        error = errorMessage(e);
      }
      setErrors((all) => ({ ...all, [id]: error }));
      await read(id);
    },
    [read],
  );

  const refresh = useCallback(async () => {
    // 先顯示已知的數字，不等網路
    await Promise.all(METERED.map(read));
    await Promise.all(METERED.map((id) => query(id, api.syncUsage)));
  }, [read, query]);

  const resync = async (id: string) => {
    if (busy.current) return;
    busy.current = true;
    setSyncing(id);
    await query(id, api.resyncUsage);
    setSyncing(null);
    busy.current = false;
  };

  const reset = async (id: string) => {
    await api.resetUsage(id).catch(console.error);
    await read(id);
  };

  useEffect(() => {
    void refresh();
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [refresh]);

  return { usage, errors, syncing, refresh, resync, reset };
}

export interface UsageView {
  used: number;
  /** 0 表示沒有上限 */
  max: number;
  /** 上次與 Google 同步的時間，0 表示目前週期尚未同步 */
  syncedAt: number;
  /** Google 的數字少於本機計數時，Google 的數字 */
  googleLess: number | null;
  autoLimit?: ModelLimit;
  otherModels: [string, number][];
}

/** 與後端判斷上限的方式一致：Google 與本機計數取較大者 */
export function viewUsage(
  engineId: string,
  u: EngineUsage,
  model: string,
  limit: number,
): UsageView {
  if (engineId !== GEMINI) {
    return {
      used: Math.max(u.monthChars, u.googleMonthChars),
      max: limit,
      syncedAt: u.syncedAt,
      googleLess:
        u.syncedAt > 0 && u.googleMonthChars < u.monthChars
          ? u.googleMonthChars
          : null,
      otherModels: [],
    };
  }
  const actual = u.modelAliases?.[model] ?? model;
  const local = u.dayModels?.[actual] ?? 0;
  const google = u.googleDayModels?.[actual] ?? 0;
  const autoLimit = u.modelLimits?.[actual];
  // 額度用完時本機計數會補到上限，此時較大是正常的
  const filled = autoLimit?.source === "error" && local === autoLimit.max;
  const limits = [limit, autoLimit?.max ?? 0].filter((n) => n > 0);
  return {
    used: Math.max(local, google),
    max: limits.length > 0 ? Math.min(...limits) : 0,
    syncedAt: u.daySyncedAt,
    googleLess: u.daySyncedAt > 0 && google < local && !filled ? google : null,
    autoLimit,
    otherModels:
      u.daySyncedAt > 0
        ? Object.entries(u.googleDayModels ?? {}).filter(
            ([m, n]) => n > 0 && m !== actual,
          )
        : [],
  };
}

const nf = new Intl.NumberFormat("en-US");
export const formatNumber = (n: number) => nf.format(n);

export const formatTime = (ms: number) =>
  new Date(ms).toLocaleString("zh-TW", {
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  });

/** 下一次太平洋時間零時，以使用者的時區顯示 */
export function nextPacificMidnight(): string {
  const now = new Date();
  const pacific = new Date(
    now.toLocaleString("en-US", { timeZone: "America/Los_Angeles" }),
  );
  const elapsed =
    (pacific.getHours() * 60 + pacific.getMinutes()) * 60 + pacific.getSeconds();
  return new Date(now.getTime() + (86400 - elapsed) * 1000).toLocaleTimeString(
    "zh-TW",
    { hour: "2-digit", minute: "2-digit", hourCycle: "h23" },
  );
}
