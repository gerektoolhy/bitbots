import { useEffect, useMemo, useState } from "react";
import {
  fetchDay,
  fetchLifetime,
  fetchMonthDays,
  fetchPeriods,
  fetchPlants,
  fetchYearMonths,
  fetchYears,
  type Day,
  type Plant,
  type RangeView,
  type ViewKind,
} from "./api";
import Chart, { type ChartPoint, type ChartSeries } from "./Chart";

const VIEWS: { id: ViewKind; label: string }[] = [
  { id: "minute", label: "Minute" },
  { id: "day", label: "Day" },
  { id: "month", label: "Month" },
  { id: "year", label: "Year" },
  { id: "lifetime", label: "Lifetime" },
];

const MINUTE_SERIES: ChartSeries[] = [
  { key: "pv", label: "PV", color: "#f5c518" },
  { key: "load", label: "Consumption", color: "#3b82f6" },
  { key: "grid", label: "Grid", color: "#10b981" },
];

const ENERGY_SERIES: ChartSeries[] = [
  { key: "yield", label: "Yield", color: "#f5c518" },
  { key: "consume", label: "Consumption", color: "#3b82f6" },
  { key: "import", label: "Grid Import", color: "#10b981" },
  { key: "export", label: "Grid Export", color: "#f97316" },
];

function shiftDay(date: string, delta: number) {
  const next = new Date(`${date}T00:00:00`);
  next.setDate(next.getDate() + delta);
  return formatDay(next);
}

function shiftMonth(month: string, delta: number) {
  const next = new Date(`${month}-01T00:00:00`);
  next.setMonth(next.getMonth() + delta);
  return formatDay(next).slice(0, 7);
}

function formatDay(date: Date) {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

export default function App() {
  const [plants, setPlants] = useState<Plant[]>([]);
  const [plantId, setPlantId] = useState("");
  const [view, setView] = useState<ViewKind>("minute");
  const [days, setDays] = useState<string[]>([]);
  const [months, setMonths] = useState<string[]>([]);
  const [years, setYears] = useState<string[]>([]);
  const [date, setDate] = useState("");
  const [month, setMonth] = useState("");
  const [year, setYear] = useState("");
  const [day, setDay] = useState<Day | null>(null);
  const [range, setRange] = useState<RangeView | null>(null);
  const [error, setError] = useState("");
  const [enabled, setEnabled] = useState<Record<string, boolean>>({
    pv: true,
    load: true,
    grid: true,
    yield: true,
    consume: true,
    import: true,
    export: true,
  });

  const plant = useMemo(() => plants.find((item) => item.id === plantId) ?? null, [plants, plantId]);
  const series = view === "minute" ? MINUTE_SERIES : ENERGY_SERIES;

  useEffect(() => {
    fetchPlants()
      .then((items) => {
        setPlants(items);
        if (items[0]) setPlantId(items[0].id);
      })
      .catch((err: Error) => setError(err.message));
  }, []);

  useEffect(() => {
    if (!plantId) return;
    fetchPeriods(plantId)
      .then((periods) => {
        setDays(periods.days);
        setMonths(periods.months);
        setYears(periods.years);
        setDate((current) => current || periods.days[periods.days.length - 1] || "");
        setMonth((current) => current || periods.months[periods.months.length - 1] || "");
        setYear((current) => current || periods.years[periods.years.length - 1] || "");
      })
      .catch((err: Error) => setError(err.message));
  }, [plantId]);

  useEffect(() => {
    if (!plantId) return;
    setError("");
    if (view === "minute") {
      if (!date) return;
      fetchDay(plantId, date)
        .then(setDay)
        .catch((err: Error) => setError(err.message));
      return;
    }
    const load =
      view === "day"
        ? month
          ? fetchMonthDays(plantId, month)
          : null
        : view === "month"
          ? year
            ? fetchYearMonths(plantId, year)
            : null
          : view === "year"
            ? fetchYears(plantId)
            : fetchLifetime(plantId);
    if (!load) return;
    load.then(setRange).catch((err: Error) => setError(err.message));
  }, [plantId, view, date, month, year]);

  const summary = view === "minute" ? day?.summary : range?.summary;
  const hasSeries = view === "minute" ? Boolean(day?.hasSeries) : Boolean(range?.hasSeries);
  const chartPoints: ChartPoint[] =
    view === "minute"
      ? (day?.points ?? []).map((point) => ({
          label: point.time,
          values: { pv: point.pv, load: point.load, grid: point.grid },
        }))
      : (range?.points ?? []).map((point) => ({
          label: point.label,
          values: {
            yield: point.yieldKWh,
            consume: point.consumeKWh,
            import: point.importKWh,
            export: point.exportKWh,
          },
        }));

  const yieldLabel =
    view === "minute" ? "Daily Yield" : view === "lifetime" ? "Lifetime Yield" : view === "year" ? "Yearly Yield" : "Yield";
  const periodCaption =
    view === "day"
      ? month
      : view === "month"
        ? year
        : view === "year"
          ? "Yearly totals"
          : view === "lifetime"
            ? "Lifetime totals"
            : date;

  return (
    <div className="page">
      <header className="topbar">
        <div>
          <div className="brand">Helios</div>
          <div className="subtitle">Local SolisCloud history</div>
        </div>
        {plants.length > 1 && (
          <select value={plantId} onChange={(event) => setPlantId(event.target.value)}>
            {plants.map((item) => (
              <option key={item.id} value={item.id}>
                {item.name}
              </option>
            ))}
          </select>
        )}
      </header>

      {error && <div className="error">{error}</div>}

      {plant && (
        <section className="hero card">
          <div>
            <h1>{plant.name}</h1>
            <p>
              ID: {plant.sno || plant.stationId} · {plant.capacity} {plant.capacityUnit} · {plant.dayCount} days
            </p>
            <p>
              {plant.address}
              {plant.city ? `, ${plant.city}` : ""}
            </p>
          </div>
          <div className="hero-stats">
            <div>
              <strong>{plant.firstDay}</strong>
              <span>First day</span>
            </div>
            <div>
              <strong>{plant.lastDay}</strong>
              <span>Last day</span>
            </div>
          </div>
        </section>
      )}

      <section className="card">
        <div className="toolbar">
          <h2>Operating Data</h2>
          <div className="view-tabs">
            {VIEWS.map((item) => (
              <button
                key={item.id}
                className={view === item.id ? "active" : ""}
                onClick={() => setView(item.id)}
              >
                {item.label}
              </button>
            ))}
          </div>
        </div>

        <div className="period-bar">
          <span className="period-caption">{periodCaption}</span>
          {view === "minute" && (
            <div className="date-nav">
              <button disabled={!days.includes(shiftDay(date, -1))} onClick={() => setDate(shiftDay(date, -1))}>
                ‹
              </button>
              <input type="date" value={date} onChange={(event) => setDate(event.target.value)} />
              <button disabled={!days.includes(shiftDay(date, 1))} onClick={() => setDate(shiftDay(date, 1))}>
                ›
              </button>
            </div>
          )}
          {view === "day" && (
            <div className="date-nav">
              <button disabled={!months.includes(shiftMonth(month, -1))} onClick={() => setMonth(shiftMonth(month, -1))}>
                ‹
              </button>
              <input type="month" value={month} onChange={(event) => setMonth(event.target.value)} />
              <button disabled={!months.includes(shiftMonth(month, 1))} onClick={() => setMonth(shiftMonth(month, 1))}>
                ›
              </button>
            </div>
          )}
          {view === "month" && (
            <div className="date-nav">
              <button disabled={!years.includes(String(Number(year) - 1))} onClick={() => setYear(String(Number(year) - 1))}>
                ‹
              </button>
              <select value={year} onChange={(event) => setYear(event.target.value)}>
                {years.map((item) => (
                  <option key={item} value={item}>
                    {item}
                  </option>
                ))}
              </select>
              <button disabled={!years.includes(String(Number(year) + 1))} onClick={() => setYear(String(Number(year) + 1))}>
                ›
              </button>
            </div>
          )}
        </div>

        {summary && (
          <>
            <div className="metrics">
              <Metric label={yieldLabel} value={`${summary.yieldKWh.toFixed(2)} kWh`} />
              <Metric label="Consumption" value={`${summary.consumeKWh.toFixed(2)} kWh`} />
              <Metric label="Grid Import" value={`${summary.importKWh.toFixed(2)} kWh`} />
              <Metric label="Grid Export" value={`${summary.exportKWh.toFixed(2)} kWh`} />
            </div>

            <div className="legend">
              {series.map((item) => (
                <label key={item.key}>
                  <input
                    type="checkbox"
                    checked={enabled[item.key]}
                    onChange={() => setEnabled((current) => ({ ...current, [item.key]: !current[item.key] }))}
                  />
                  <i style={{ background: item.color }} />
                  {item.label}
                </label>
              ))}
              {view === "minute" && <span className="hint">Grid below zero is import</span>}
            </div>

            {hasSeries ? (
              <Chart points={chartPoints} series={series} enabled={enabled} unit={view === "minute" ? "kW" : "kWh"} kind={view === "minute" ? "line" : "bar"} />
            ) : (
              <div className="empty">No chart points were stored for this period.</div>
            )}
          </>
        )}
      </section>
    </div>
  );
}

function Metric({ label, value }: { label: string; value: string }) {
  return (
    <div className="metric">
      <strong>{value}</strong>
      <span>{label}</span>
    </div>
  );
}
