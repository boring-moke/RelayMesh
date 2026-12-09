import React, { useId } from 'react';

interface SparklineProps {
  rxData?: number[];
  txData?: number[];
  width?: number;
  height?: number;
  showGrid?: boolean;
  className?: string;
}

function buildSmoothPath(values: number[], width: number, height: number, maxVal: number): string {
  if (values.length === 0) return '';
  const padY = 6;
  const usableH = Math.max(8, height - padY * 2);
  const stepX = values.length > 1 ? width / (values.length - 1) : width;

  const points = values.map((val, i) => {
    const x = i * stepX;
    const ratio = maxVal > 0 ? Math.min(1, Math.max(0, val / maxVal)) : 0;
    const y = height - padY - ratio * usableH;
    return { x, y };
  });

  if (points.length === 1) {
    return `M0,${points[0].y.toFixed(1)} L${width},${points[0].y.toFixed(1)}`;
  }

  let d = `M${points[0].x.toFixed(1)},${points[0].y.toFixed(1)}`;
  for (let i = 1; i < points.length; i++) {
    const prev = points[i - 1];
    const curr = points[i];
    const midX = ((prev.x + curr.x) / 2).toFixed(1);
    d += ` C${midX},${prev.y.toFixed(1)} ${midX},${curr.y.toFixed(1)} ${curr.x.toFixed(1)},${curr.y.toFixed(1)}`;
  }
  return d;
}

export const Sparkline: React.FC<SparklineProps> = React.memo(
  ({ rxData = [], txData = [], width = 560, height = 112, showGrid = true, className = '' }) => {
    const uid = useId().replace(/:/g, '');
    const rx = rxData.length >= 2 ? rxData : [0, ...rxData, 0];
    const tx = txData.length >= 2 ? txData : [0, ...txData, 0];

    let maxVal = 1024;
    for (const v of rx) if (v > maxVal) maxVal = v;
    for (const v of tx) if (v > maxVal) maxVal = v;

    const rxLine = buildSmoothPath(rx, width, height, maxVal);
    const rxArea = rxLine ? `${rxLine} L${width},${height} L0,${height} Z` : '';
    const txLine = buildSmoothPath(tx, width, height, maxVal);
    const txArea = txLine ? `${txLine} L${width},${height} L0,${height} Z` : '';

    return (
      <svg
        viewBox={`0 0 ${width} ${height}`}
        preserveAspectRatio="none"
        className={`w-full overflow-visible ${className}`}
        style={{ height }}
        aria-label="实时 Rx/Tx 吞吐趋势图"
      >
        <defs>
          <linearGradient id={`rx-grad-${uid}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#38bdf8" stopOpacity="0.28" />
            <stop offset="100%" stopColor="#38bdf8" stopOpacity="0.01" />
          </linearGradient>
          <linearGradient id={`tx-grad-${uid}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#10b981" stopOpacity="0.18" />
            <stop offset="100%" stopColor="#10b981" stopOpacity="0.01" />
          </linearGradient>
        </defs>

        {showGrid && (
          <g stroke="currentColor" className="text-line" strokeDasharray="3 4" strokeWidth="1">
            <line x1="0" y1={height * 0.22} x2={width} y2={height * 0.22} />
            <line x1="0" y1={height * 0.52} x2={width} y2={height * 0.52} />
            <line x1="0" y1={height * 0.82} x2={width} y2={height * 0.82} />
          </g>
        )}

        {rxArea && <path d={rxArea} fill={`url(#rx-grad-${uid})`} />}
        {txArea && <path d={txArea} fill={`url(#tx-grad-${uid})`} />}

        {rxLine && (
          <path
            d={rxLine}
            fill="none"
            stroke="#38bdf8"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        )}
        {txLine && (
          <path
            d={txLine}
            fill="none"
            stroke="#10b981"
            strokeWidth="1.75"
            strokeLinecap="round"
            strokeLinejoin="round"
            strokeOpacity="0.92"
          />
        )}
      </svg>
    );
  },
);

Sparkline.displayName = 'Sparkline';
