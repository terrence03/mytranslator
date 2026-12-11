import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { Service } from "../bindings/mytranslatorpoc";

export default function Popup() {
  const [source, setSource] = useState("");
  const [via, setVia] = useState("");
  const [result, setResult] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [copied, setCopied] = useState(false);
  // 只顯示最後一次請求的結果
  const seq = useRef(0);

  const run = useCallback(async (text: string) => {
    const id = ++seq.current;
    setLoading(true);
    setError(null);
    setCopied(false);
    try {
      const res = await Service.Translate(text);
      if (id === seq.current) setResult(res.text);
    } catch (e) {
      if (id === seq.current) {
        setResult("");
        setError(String(e));
      }
    } finally {
      if (id === seq.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    const off = Events.On("translate-request", (e) => {
      setSource(e.data.text);
      setVia(e.data.source);
      run(e.data.text);
    });
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") Service.HidePopup();
    };
    window.addEventListener("keydown", onKey);
    return () => {
      off();
      window.removeEventListener("keydown", onKey);
    };
  }, [run]);

  return (
    <div className="card">
      <header style={{ "--wails-draggable": "drag" } as React.CSSProperties}>
        <span className="muted">觸發：{via}</span>
        <button className="icon" onClick={() => Service.HidePopup()} title="關閉 (Esc)">
          ✕
        </button>
      </header>
      <div className="source">{source}</div>
      <div className="result">
        {loading ? <span className="muted">翻譯中…</span> : error ? <span className="bad">{error}</span> : result}
      </div>
      <footer>
        <button
          disabled={!result}
          onClick={async () => setCopied(await Service.CopyText(result))}
        >
          {copied ? "已複製" : "複製譯文"}
        </button>
      </footer>
    </div>
  );
}
