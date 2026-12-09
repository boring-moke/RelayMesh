import React, { useId } from 'react';

interface SparklineProps {
  rxData?: number[];
  txData?: number[];
  width?: number;
  height?: number;
  showGrid?: boolean;
  className?: string;
}

function buildLinePath(values: number[], width: number, height: number, maxVal: number): string {
  if (values.length === 0) return '';
  const padY = 4;
  const usableH = Math.max(4, height - padY * 2);
  const stepX = values.length > 1 ? width / (values.length - 1) : width;

  return values
    .map((val, i) => {
      const x = Number((i * stepX).toFixed(1));
      const ratio = maxVal > 0 ? Math.min(1, Math.max(0, val / maxVal)) : 0;
      const y = Number((height - padY - ratio * usableH).toFixed(1));
      return `${i === 0 ? 'M' : 'L'}${x},${y}`;
    })
    .join(' ');
}

export const Sparkline: React.FC<SparklineProps> = React.memo(
  ({ rxData = [], txData = [], width = 220, height = 44, showGrid = false, className = '' }) => {
    const uid = useId().replace(/:/g, '');
    const rx = rxData.length >= 2 ? rxData : [0, ...rxData, 0];
    const tx = txData.length >= 2 ? txData : [];

    let maxVal = 1024;
    for (const v of rx) if (v > maxVal) maxVal = v;
    for (const v of tx) if (v > maxVal) maxVal = v;

    const rxLine = buildLinePath(rx, width, height, maxVal);
    const rxArea = rxLine ? `${rxLine} L${width},${height} L0,${height} Z` : '';
    const txLine = tx.length >= 2 ? buildLinePath(tx, width, height, maxVal) : '';

    return (
      <svg
        viewBox={`0 0 ${width} ${height}`}
        preserveAspectRatio="none"
        className={`w-full overflow-visible ${className}`}
        style={{ height }}
      >
        <defs>
          <linearGradient id={`rx-grad-${uid}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#38bdf8" stopOpacity="0.34" />
            <stop offset="100%" stopColor="#38bdf8" stopOpacity="0.01" />
          </linearGradient>
        </defs>

        {showGrid && (
          <g stroke="currentColor" className="text-line" strokeDasharray="2 3" strokeWidth="1">
            <line x1="0" y1={height * 0.25} x2={width} y2={height * 0.25} />
            <line x1="0" y1={height * 0.55} x2={width} y2={height * 0.55} />
            <line x1="0" y1={height * 0.85} x2={width} y2={height * 0.85} />
          </g>
        )}

        {rxArea && <path d={rxArea} fill={`url(#rx-grad-${uid})`} />}
        {rxLine && (
          <path
            d={rxLine}
            fill="none"
            stroke="#38bdf8"
            strokeWidth="1.75"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        )}
        {txLine && (
          <path
            d={txLine}
            fill="none"
            stroke="#10b981"
            strokeWidth="1.5"
            strokeLinecap="round"
            strokeLinejoin="round"
            strokeOpacity="0.88"
          />
        )}
      </svg>
    );
  },
);

Sparkline.displayName = 'Sparkline';
