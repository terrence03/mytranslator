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

/** 下一次太平洋時間零時（Gemini 每日額度重新計算），以使用者的時區顯示 */
export function nextPacificMidnight(): string {
  return nextReset().toLocaleTimeString("zh-TW", TIME);
}

/** 同上，附上「今天」或「明天」 */
export function nextResetLabel(): string {
  const next = nextReset();
  const today = next.toDateString() === new Date().toDateString();
  return `${today ? "今天" : "明天"} ${next.toLocaleTimeString("zh-TW", TIME)}`;
}

const TIME = { hour: "2-digit", minute: "2-digit", hourCycle: "h23" } as const;

function nextReset(): Date {
  const now = new Date();
  const pacific = new Date(
    now.toLocaleString("en-US", { timeZone: "America/Los_Angeles" }),
  );
  const elapsed =
    (pacific.getHours() * 60 + pacific.getMinutes()) * 60 + pacific.getSeconds();
  return new Date(now.getTime() + (86400 - elapsed) * 1000);
}
