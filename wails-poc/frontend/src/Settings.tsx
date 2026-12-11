import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { Service } from "../bindings/mytranslatorpoc";
import type { Status } from "../bindings/mytranslatorpoc/models";
import type { Change } from "../bindings/mytranslatorpoc/trigger/models";

function formatTime(iso: string) {
  const d = new Date(iso);
  const pad = (n: number, w = 2) => String(n).padStart(w, "0");
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}.${pad(d.getMilliseconds(), 3)}`;
}

function Check({ ok, label, detail }: { ok: boolean; label: string; detail?: string }) {
  return (
    <div className="check">
      <span className={ok ? "ok" : "bad"}>{ok ? "✓" : "✗"}</span>
      <div>
        <div>{label}</div>
        {detail && <div className="muted">{detail}</div>}
      </div>
    </div>
  );
}

export default function Settings() {
  const [status, setStatus] = useState<Status | null>(null);
  const [changes, setChanges] = useState<Change[]>([]);
  const [testText, setTestText] = useState("Hello, world! This is a translation test.");

  useEffect(() => {
    Service.GetStatus().then(setStatus);
    Service.GetChanges().then((c) => setChanges((c ?? []).reverse()));
    const offStatus = Events.On("status", (e) => setStatus(e.data));
    const offChange = Events.On("clipboard-change", (e) =>
      setChanges((prev) => [e.data, ...prev].slice(0, 50)),
    );
    return () => {
      offStatus();
      offChange();
    };
  }, []);

  if (!status) return <main>載入中…</main>;

  return (
    <main>
      <h1>MyTranslator · Wails POC</h1>
      <p className="muted">
        在任何程式選取文字後快速按兩次 Ctrl+C，或按 {status.hotkeyLabel} 翻譯目前剪貼簿內容。
      </p>

      <label className="toggle">
        <input
          type="checkbox"
          checked={status.enabled}
          onChange={(e) => Service.SetEnabled(e.target.checked)}
        />
        啟用複製兩次翻譯
      </label>

      <section>
        <h2>驗證項目</h2>
        <Check ok={status.triggerOk} label="剪貼簿監看（不使用鍵盤 hook）" detail={status.triggerMsg} />
        <Check ok={status.hotkeyOk} label={`備用快捷鍵 ${status.hotkeyLabel}`} detail={status.hotkeyMsg} />
        <Check
          ok={status.googleCloudKey.startsWith("已找到")}
          label="沿用 Tauri 版的 Google Cloud API key"
          detail={status.googleCloudKey}
        />
        <Check
          ok={status.legacySettingsFound}
          label={`沿用 Tauri 版設定（目標語言 ${status.targetLang}）`}
          detail={status.legacySettingsPath || "找不到設定檔，使用預設值"}
        />
        <Check
          ok={status.stoleFocus === 0}
          label="彈窗不搶焦點（原本的程式保有焦點）"
          detail={`觸發 ${status.triggers} 次；保有原焦點 ${status.keptOriginFocus} 次、被搶 ${status.stoleFocus} 次；上次收起原因：${status.lastDismiss || "—"}`}
        />
      </section>

      <section>
        <h2>直接測試彈窗</h2>
        <div className="row">
          <input value={testText} onChange={(e) => setTestText(e.target.value)} />
          <button onClick={() => Service.TestPopup(testText)}>開啟彈窗</button>
        </div>
      </section>

      <section>
        <h2>剪貼簿變化記錄（最新在上）</h2>
        <p className="muted">
          每次剪貼簿被寫入都會列出。用來檢查誤觸：一般複製應該只有一列且不觸發；
          程式自己寫入剪貼簿時「Ctrl」應為否。
        </p>
        <table>
          <thead>
            <tr>
              <th>時間</th>
              <th>流水號增加</th>
              <th>Ctrl</th>
              <th>觸發</th>
            </tr>
          </thead>
          <tbody>
            {changes.map((c, i) => (
              <tr key={i} className={c.triggered ? "hit" : ""}>
                <td>{formatTime(c.at)}</td>
                <td>{c.delta}</td>
                <td>{c.modifierHeld ? "是" : "否"}</td>
                <td>{c.triggered ? "✓" : ""}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </main>
  );
}
