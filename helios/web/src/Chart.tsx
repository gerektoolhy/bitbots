import { useMemo, useState } from "react";

export type ChartSeries = {
  key: string;
  label: string;
  color: string;
};

export type ChartPoint = {
  label: string;
  values: Record<string, number>;
};

type Props = {
  points: ChartPoint[];
  series: ChartSeries[];
  enabled: Record<string, boolean>;
  unit: string;
  kind: "line" | "bar";
};

export default function Chart({ points, series, enabled, unit, kind }: Props) {
  const [hover, setHover] = useState<number | null>(null);
  const width = 920;
  const height = 340;
  const pad = { top: 18, right: 18, bottom: 36, left: 52 };
  const visible = series.filter((item) => enabled[item.key]);

  const { min, max } = useMemo(() => {
    let minValue = 0;
    let maxValue = 1;
    for (const point of points) {
      for (const item of visible) {
        const value = point.values[item.key] ?? 0;
        minValue = Math.min(minValue, value);
        maxValue = Math.max(maxValue, value);
      }
    }
    const span = Math.max(1, maxValue - minValue);
    return { min: minValue - span * 0.05, max: maxValue + span * 0.08 };
  }, [points, visible]);

  const innerW = width - pad.left - pad.right;
  const innerH = height - pad.top - pad.bottom;
  const xAt = (index: number) =>
    pad.left + (points.length <= 1 ? innerW / 2 : (index / (points.length - 1)) * innerW);
  const yAt = (value: number) => pad.top + ((max - value) / (max - min)) * innerH;
  const pathFor = (key: string) =>
    points
      .map((point, index) => `${index === 0 ? "M" : "L"} ${xAt(index).toFixed(1)} ${yAt(point.values[key] ?? 0).toFixed(1)}`)
      .join(" ");

  const ticks = [0, 0.25, 0.5, 0.75, 1].map((part) => min + (max - min) * (1 - part));
  const labelStep = Math.max(1, Math.ceil(points.length / 8));
  const active = hover == null ? null : points[hover];
  const groupWidth = points.length === 0 ? 0 : innerW / points.length;
  const barWidth = Math.max(2, (groupWidth * 0.7) / Math.max(visible.length, 1));

  return (
    <div className="chart-wrap">
      <svg
        viewBox={`0 0 ${width} ${height}`}
        className="chart"
        onMouseLeave={() => setHover(null)}
        onMouseMove={(event) => {
          const rect = event.currentTarget.getBoundingClientRect();
          const x = ((event.clientX - rect.left) / rect.width) * width;
          if (kind === "bar") {
            const index = Math.floor((x - pad.left) / Math.max(groupWidth, 1));
            setHover(Math.max(0, Math.min(points.length - 1, index)));
            return;
          }
          const ratio = (x - pad.left) / innerW;
          const index = Math.round(ratio * Math.max(points.length - 1, 0));
          setHover(Math.max(0, Math.min(points.length - 1, index)));
        }}
      >
        {ticks.map((tick) => (
          <g key={tick}>
            <line x1={pad.left} x2={width - pad.right} y1={yAt(tick)} y2={yAt(tick)} className="grid-line" />
            <text x={pad.left - 8} y={yAt(tick) + 4} className="axis-label" textAnchor="end">
              {tick.toFixed(1)}
            </text>
          </g>
        ))}
        {points.map((point, index) =>
          index % labelStep === 0 || index === points.length - 1 ? (
            <text
              key={`${point.label}-${index}`}
              x={kind === "bar" ? pad.left + groupWidth * index + groupWidth / 2 : xAt(index)}
              y={height - 12}
              className="axis-label"
              textAnchor="middle"
            >
              {shortLabel(point.label)}
            </text>
          ) : null,
        )}
        {kind === "line" &&
          visible.map((item) => (
            <path key={item.key} d={pathFor(item.key)} fill="none" stroke={item.color} strokeWidth="2.2" />
          ))}
        {kind === "bar" &&
          points.map((point, index) =>
            visible.map((item, seriesIndex) => {
              const value = point.values[item.key] ?? 0;
              const x = pad.left + groupWidth * index + groupWidth * 0.15 + seriesIndex * barWidth;
              const y = yAt(Math.max(value, 0));
              const zero = yAt(0);
              return (
                <rect
                  key={`${point.label}-${item.key}`}
                  x={x}
                  y={Math.min(y, zero)}
                  width={barWidth}
                  height={Math.max(1, Math.abs(zero - y))}
                  fill={item.color}
                />
              );
            }),
          )}
        {active && hover != null && kind === "line" && (
          <g>
            <line x1={xAt(hover)} x2={xAt(hover)} y1={pad.top} y2={height - pad.bottom} className="hover-line" />
            {visible.map((item) => (
              <circle
                key={item.key}
                cx={xAt(hover)}
                cy={yAt(active.values[item.key] ?? 0)}
                r="4"
                fill={item.color}
              />
            ))}
          </g>
        )}
      </svg>
      {active && (
        <div className="tooltip">
          <strong>{active.label}</strong>
          {visible.map((item) => (
            <div key={item.key}>
              <span style={{ color: item.color }}>{item.label}</span> {(active.values[item.key] ?? 0).toFixed(2)} {unit}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

function shortLabel(label: string) {
  if (/^\d{2}:\d{2}/.test(label)) return label.slice(0, 5);
  if (/^\d{4}-\d{2}-\d{2}$/.test(label)) return label.slice(8);
  if (/^\d{4}-\d{2}$/.test(label)) return label.slice(5);
  return label;
}
