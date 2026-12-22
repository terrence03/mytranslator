import { useId } from "react";

const FRONT = "M54 17.5A17 17 0 1 0 54 46.5";

/**
 * 兩個相疊的 C（Ctrl+C+C），前面的 C 外圍留一圈間隙。顏色取自文字色；
 * 幾何與 build/icongen 相同。
 */
export function Logo({
  className,
  strokeWidth = 9,
}: {
  className: string;
  strokeWidth?: number;
}) {
  const mask = useId();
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
      <mask id={mask} maskUnits="userSpaceOnUse" x="0" y="0" width="64" height="64">
        <rect width="64" height="64" fill="#fff" stroke="none" />
        <path d={FRONT} stroke="#000" strokeWidth="19" />
      </mask>
      <path d="M35 17.5A17 17 0 1 0 35 46.5" opacity=".5" mask={`url(#${mask})`} />
      <path d={FRONT} />
    </svg>
  );
}
