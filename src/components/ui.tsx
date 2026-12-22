import { useState, type ComponentProps, type ReactNode } from "react";

export type Status =
  | { kind: "idle" }
  | { kind: "busy" | "ok" | "err"; msg: string };

export const IDLE: Status = { kind: "idle" };

const BUTTON_STYLES = {
  primary: "bg-accent font-medium text-on-accent hover:opacity-90",
  outline: "border border-ctl font-medium text-ink hover:bg-sunk/60",
};

export function Button({
  variant = "outline",
  className = "",
  ...props
}: ComponentProps<"button"> & { variant?: keyof typeof BUTTON_STYLES }) {
  return (
    <button
      type="button"
      className={`h-9 shrink-0 rounded-lg px-3.5 text-[13px] whitespace-nowrap disabled:pointer-events-none disabled:opacity-50 ${BUTTON_STYLES[variant]} ${className}`}
      {...props}
    />
  );
}

/** 文字樣式的次要動作 */
export function LinkButton({ className = "", ...props }: ComponentProps<"button">) {
  return (
    <button
      type="button"
      className={`rounded py-1 font-medium text-accent hover:underline disabled:pointer-events-none disabled:opacity-50 ${className}`}
      {...props}
    />
  );
}

/** 需再按一次才執行，用於無法復原的動作 */
export function ConfirmButton({
  label,
  confirmLabel,
  onConfirm,
  disabled,
}: {
  label: string;
  confirmLabel: string;
  onConfirm: () => void;
  disabled?: boolean;
}) {
  const [asking, setAsking] = useState(false);
  if (!asking) {
    return (
      <Button disabled={disabled} onClick={() => setAsking(true)}>
        {label}
      </Button>
    );
  }
  return (
    <>
      <Button autoFocus onClick={() => setAsking(false)}>
        取消
      </Button>
      <Button
        className="border-err text-err"
        disabled={disabled}
        onClick={() => {
          setAsking(false);
          onConfirm();
        }}
      >
        {confirmLabel}
      </Button>
    </>
  );
}

export const inputClass =
  "selectable h-9 min-w-0 rounded-lg border border-ctl bg-surface px-3 text-ink placeholder:text-muted disabled:opacity-50";

export function PageTitle({ children, note }: { children: ReactNode; note?: string }) {
  return (
    <div>
      <h1 className="text-2xl leading-[34px] font-bold">{children}</h1>
      {note && <p className="mt-1 text-muted">{note}</p>}
    </div>
  );
}

export function Card({ children }: { children: ReactNode }) {
  return (
    <section className="divide-y divide-line rounded-xl border border-line bg-surface">
      {children}
    </section>
  );
}

/** 卡片中的一列：左側標籤與說明，右側控制項 */
export function Row({
  label,
  htmlFor,
  note,
  children,
}: {
  label: string;
  htmlFor?: string;
  note?: string;
  children: ReactNode;
}) {
  const Label = htmlFor ? "label" : "span";
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-5 py-4">
      <div className="min-w-0 flex-[1_1_200px]">
        <Label htmlFor={htmlFor} className="font-medium">
          {label}
        </Label>
        {note && <Note>{note}</Note>}
      </div>
      {children}
    </div>
  );
}

export function Note({
  children,
  className = "text-muted",
}: {
  children: ReactNode;
  className?: string;
}) {
  return <p className={`text-[13px] leading-5 ${className}`}>{children}</p>;
}

/** 動作結果；idle 時顯示平時的說明 */
export function StatusNote({ status, idle }: { status: Status; idle?: string }) {
  const color =
    status.kind === "err"
      ? "text-err"
      : status.kind === "ok"
        ? "text-accent"
        : "text-muted";
  const text = status.kind === "idle" ? idle : status.msg;
  return (
    <p aria-live="polite" className={`selectable text-[13px] leading-5 empty:hidden ${color}`}>
      {text}
    </p>
  );
}

export function Switch({
  label,
  checked,
  onChange,
}: {
  label: string;
  checked: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={() => onChange(!checked)}
      className={`relative h-6 w-11 shrink-0 rounded-full transition-colors ${checked ? "bg-accent" : "bg-ctl"}`}
    >
      <span
        className={`absolute top-1 size-4 rounded-full transition-all ${checked ? "left-6 bg-on-accent" : "left-1 bg-surface"}`}
      />
    </button>
  );
}
