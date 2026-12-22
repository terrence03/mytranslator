import { useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { IDLE, type Status } from "../../components/ui";

/** API key 輸入欄的狀態：先驗證，成功才儲存 */
export function useApiKey(
  engineId: string,
  onSaved: (hasKey: boolean) => void,
  /** 驗證後呼叫（不論成敗）；驗證也會消耗額度 */
  onValidated?: () => void,
) {
  const [draft, setDraft] = useState("");
  const [status, setStatus] = useState<Status>(IDLE);
  // 驗證失敗可能只是斷線或額度用完，仍允許儲存
  const [canForce, setCanForce] = useState(false);
  const key = draft.trim();

  const store = async (value: string, msg: string): Promise<boolean> => {
    try {
      await api.setApiKey(engineId, value);
      onSaved(value !== "");
      setDraft("");
      setCanForce(false);
      setStatus({ kind: "ok", msg });
      return true;
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
      return false;
    }
  };

  /** 沒有輸入時驗證已儲存的 key。回傳是否成功 */
  const submit = async (): Promise<boolean> => {
    setCanForce(false);
    setStatus({ kind: "busy", msg: "驗證中…" });
    try {
      await api.validateApiKey(engineId, key);
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
      setCanForce(key !== "");
      return false;
    } finally {
      onValidated?.();
    }
    if (key) return store(key, "驗證成功，已儲存");
    setStatus({ kind: "ok", msg: "驗證成功，目前的 key 可用" });
    return true;
  };

  return {
    draft,
    key,
    status,
    busy: status.kind === "busy",
    canForce,
    edit: (text: string) => {
      setDraft(text);
      setCanForce(false);
      setStatus(IDLE);
    },
    store,
    submit,
    force: () => store(key, "已儲存，但尚未驗證成功"),
  };
}
