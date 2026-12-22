import { useMemo, useState } from "react";
import type { Point } from "./api";

type SeriesKey = "pv" | "load" | "grid";

const SERIES: { key: SeriesKey; label: string; color: string }[] = [
  { key: "pv", label: "PV", color: "#f5c518" },
  { key: "load", label: "Consumption", color: "#3b82f6" },
  { key: "grid", label: "Grid", color: "#10b981" },
];

type Props = {
  points: Point[];
  enabled: Record<SeriesKey, boolean>;
};

export default function Chart({ points, enabled }: Props) {
  const [hover, setHover] = useState<number | null>(null);
  const width = 920;
  const height = 340;
  const pad = { top: 18, right: 18, bottom: 36, left: 48 };

  const { min, max } = useMemo(() => {
    let minValue = 0;
    let maxValue = 1;
    for (const point of points) {
      for (const series of SERIES) {
        if (!enabled[series.key]) continue;
        minValue = Math.min(minValue, point[series.key]);
        maxValue = Math.max(maxValue, point[series.key]);
      }
    }
    const span = Math.max(1, maxValue - minValue);
    return { min: minValue - span * 0.05, max: maxValue + span * 0.08 };
  }, [points, enabled]);

  const innerW = width - pad.left - pad.right;
  const innerH = height - pad.top - pad.bottom;

  const xAt = (index: number) =>
    pad.left + (points.length <= 1 ? innerW / 2 : (index / (points.length - 1)) * innerW);
  const yAt = (value: number) => pad.top + ((max - value) / (max - min)) * innerH;

  const pathFor = (key: SeriesKey) =>
    points
      .map((point, index) => `${index === 0 ? "M" : "L"} ${xAt(index).toFixed(1)} ${yAt(point[key]).toFixed(1)}`)
      .join(" ");

  const ticks = [0, 0.25, 0.5, 0.75, 1].map((part) => min + (max - min) * (1 - part));
  const hourMarks = points
    .map((point, index) => ({ point, index }))
    .filter(({ point }) => point.time.endsWith(":00:00") && Number(point.time.slice(0, 2)) % 2 === 0);

  const active = hover == null ? null : points[hover];

  return (
    <div className="chart-wrap">
      <svg
        viewBox={`0 0 ${width} ${height}`}
        className="chart"
        onMouseLeave={() => setHover(null)}
        onMouseMove={(event) => {
          const rect = event.currentTarget.getBoundingClientRect();
          const x = ((event.clientX - rect.left) / rect.width) * width;
          const ratio = (x - pad.left) / innerW;
          const index = Math.round(ratio * Math.max(points.length - 1, 0));
          setHover(Math.max(0, Math.min(points.length - 1, index)));
        }}
      >
        {ticks.map((tick) => (
          <g key={tick}>
            <line
              x1={pad.left}
              x2={width - pad.right}
              y1={yAt(tick)}
              y2={yAt(tick)}
              className="grid-line"
            />
            <text x={pad.left - 8} y={yAt(tick) + 4} className="axis-label" textAnchor="end">
              {tick.toFixed(1)}
            </text>
          </g>
        ))}
        {hourMarks.map(({ point, index }) => (
          <text key={point.time} x={xAt(index)} y={height - 12} className="axis-label" textAnchor="middle">
            {point.time.slice(0, 5)}
          </text>
        ))}
        {SERIES.filter((series) => enabled[series.key]).map((series) => (
          <path key={series.key} d={pathFor(series.key)} fill="none" stroke={series.color} strokeWidth="2.2" />
        ))}
        {active && hover != null && (
          <g>
            <line x1={xAt(hover)} x2={xAt(hover)} y1={pad.top} y2={height - pad.bottom} className="hover-line" />
            {SERIES.filter((series) => enabled[series.key]).map((series) => (
              <circle
                key={series.key}
                cx={xAt(hover)}
                cy={yAt(active[series.key])}
                r="4"
                fill={series.color}
              />
            ))}
          </g>
        )}
      </svg>
      {active && (
        <div className="tooltip">
          <strong>{active.time}</strong>
          {SERIES.filter((series) => enabled[series.key]).map((series) => (
            <div key={series.key}>
              <span style={{ color: series.color }}>{series.label}</span> {active[series.key].toFixed(2)} kW
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
