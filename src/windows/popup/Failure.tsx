import type { EngineInfo, TranslateFailure } from "../../lib/api";
import { Button } from "../../components/ui";
import { formatNumber, nextResetLabel } from "../../lib/format";

type Action = "retry" | "settings";

interface View {
  title: string;
  desc: string;
  /** 省略時不顯示按鈕：重試或換引擎都沒有幫助 */
  action?: Action;
  label?: string;
  /** 真正的失敗用錯誤色；額度與設定問題不用 */
  isError?: boolean;
}

function describe(f: TranslateFailure, engineName: string): View {
  const keyName = `${engineName.replace(/ API$/, "")} API key`;
  switch (f.kind) {
    case "missingKey":
      return {
        title: `尚未設定 ${keyName}`,
        desc: "設定好之後，再翻譯一次即可。",
        action: "settings",
        label: "前往設定 API key",
      };
    case "invalidKey":
      return {
        title: `${keyName} 無效`,
        desc: "key 可能打錯、被刪除，或沒有使用權限。",
        action: "settings",
        label: "檢查 API key",
        isError: true,
      };
    case "network":
      return {
        title: `連不上 ${engineName}`,
        desc: "檢查網路後重試。",
        action: "retry",
        label: "重試",
        isError: true,
      };
    case "rateLimited":
      return {
        title: "請求過於頻繁",
        desc: "稍等一下再重試。",
        action: "retry",
        label: "重試",
      };
    case "quota":
      return {
        title: "Gemini 今日額度已用完",
        desc:
          (f.max > 0 ? `這個模型每日 ${formatNumber(f.max)} 次，` : "") +
          `${nextResetLabel()} 重新計算。`,
        action: "settings",
        label: "更換模型",
      };
    case "modelUnavailable":
      return {
        title: "目前的方案不能用這個模型",
        desc: `Google 給 ${f.model || "這個模型"} 的額度是 0。`,
        action: "settings",
        label: "更換模型",
      };
    case "monthlyLimit":
      return {
        title: "再翻譯就會超過每月上限",
        desc: `已用 ${formatNumber(f.used)} / ${formatNumber(f.max)} 字元，這段需要 ${formatNumber(f.need)} 字元。`,
        action: "settings",
        label: "調整上限",
      };
    case "dailyLimit":
      return {
        title: "已達自訂的每日上限",
        desc: `已用 ${formatNumber(f.used)} / ${formatNumber(f.max)} 次，${nextResetLabel()} 重新計算。`,
        action: "settings",
        label: "調整上限",
      };
    case "tooLong":
      return {
        title: "文字太長，沒有翻譯",
        desc: `共 ${formatNumber(f.used)} 字元，一次最多 ${formatNumber(f.max)} 字元。請分段翻譯。`,
      };
    default:
      return {
        title: "翻譯失敗",
        desc: f.message,
        action: "retry",
        label: "重試",
        isError: true,
      };
  }
}

export function Failure({
  failure,
  engineName,
  alternative,
  onSwitch,
  onRetry,
  onSettings,
}: {
  failure: TranslateFailure;
  engineName: string;
  /** 另一個可用的引擎 */
  alternative?: EngineInfo;
  onSwitch: (id: string) => void;
  onRetry: () => void;
  onSettings: () => void;
}) {
  const v = describe(failure, engineName);
  // 額度用完時換引擎最快；其他情況先處理問題本身
  const switchFirst =
    !!alternative &&
    ["quota", "modelUnavailable", "monthlyLimit", "dailyLimit"].includes(failure.kind);
  const main = (
    <Button
      key="main"
      className="h-8!"
      variant={switchFirst ? "outline" : "primary"}
      onClick={v.action === "retry" ? onRetry : onSettings}
    >
      {v.label}
    </Button>
  );
  const swap = alternative && (
    <Button
      key="switch"
      className="h-8!"
      variant={switchFirst ? "primary" : "outline"}
      onClick={() => onSwitch(alternative.id)}
    >
      改用 {alternative.name}
    </Button>
  );
  return (
    <div role="alert" className="space-y-3">
      <div>
        <p className={`text-base leading-[26px] font-medium ${v.isError ? "text-err" : ""}`}>
          {v.title}
        </p>
        <p className="selectable mt-0.5 text-[13px] leading-5 break-words text-muted">
          {v.desc}
        </p>
      </div>
      {v.action && (
        <div className="flex flex-wrap gap-2">
          {switchFirst ? [swap, main] : [main, swap]}
        </div>
      )}
    </div>
  );
}
