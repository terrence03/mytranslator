/** 兩個相疊的 C（Ctrl+C+C），顏色取自文字色；幾何與 build/icongen 相同 */
export function Logo({
  className,
  strokeWidth = 9,
}: {
  className: string;
  strokeWidth?: number;
}) {
  return (
    <svg
      aria-hidden
      viewBox="0 0 64 64"
      className={className}
      fill="none"
      stroke="currentColor"
      strokeWidth={strokeWidth}
      strokeLinecap="round"
    >
      <path d="M35 17.5A17 17 0 1 0 35 46.5" opacity=".5" />
      <path d="M54 17.5A17 17 0 1 0 54 46.5" />
    </svg>
  );
}
