import { useEffect, useMemo, useState } from "react";
import { fetchDay, fetchDays, fetchPlants, type Day, type Plant } from "./api";
import Chart from "./Chart";

type SeriesKey = "pv" | "load" | "grid";

function shiftDay(date: string, delta: number) {
  const next = new Date(`${date}T00:00:00`);
  next.setDate(next.getDate() + delta);
  const year = next.getFullYear();
  const month = String(next.getMonth() + 1).padStart(2, "0");
  const day = String(next.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

export default function App() {
  const [plants, setPlants] = useState<Plant[]>([]);
  const [plantId, setPlantId] = useState("");
  const [days, setDays] = useState<string[]>([]);
  const [date, setDate] = useState("");
  const [day, setDay] = useState<Day | null>(null);
  const [error, setError] = useState("");
  const [enabled, setEnabled] = useState<Record<SeriesKey, boolean>>({
    pv: true,
    load: true,
    grid: true,
  });

  const plant = useMemo(() => plants.find((item) => item.id === plantId) ?? null, [plants, plantId]);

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
    fetchDays(plantId)
      .then((items) => {
        setDays(items);
        setDate((current) => current || items[items.length - 1] || "");
      })
      .catch((err: Error) => setError(err.message));
  }, [plantId]);

  useEffect(() => {
    if (!plantId || !date) return;
    fetchDay(plantId, date)
      .then(setDay)
      .catch((err: Error) => setError(err.message));
  }, [plantId, date]);

  const canPrev = days.includes(shiftDay(date, -1));
  const canNext = days.includes(shiftDay(date, 1));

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
          <div className="date-nav">
            <button disabled={!canPrev} onClick={() => setDate(shiftDay(date, -1))}>
              ‹
            </button>
            <input type="date" value={date} onChange={(event) => setDate(event.target.value)} />
            <button disabled={!canNext} onClick={() => setDate(shiftDay(date, 1))}>
              ›
            </button>
          </div>
        </div>

        {day && (
          <>
            <div className="metrics">
              <Metric label="Daily Yield" value={`${day.summary.yieldKWh.toFixed(2)} kWh`} />
              <Metric label="Consumption" value={`${day.summary.consumeKWh.toFixed(2)} kWh`} />
              <Metric label="Grid Import" value={`${day.summary.importKWh.toFixed(2)} kWh`} />
              <Metric label="Grid Export" value={`${day.summary.exportKWh.toFixed(2)} kWh`} />
            </div>

            <div className="legend">
              {(
                [
                  ["pv", "PV", "#f5c518"],
                  ["load", "Consumption", "#3b82f6"],
                  ["grid", "Grid", "#10b981"],
                ] as const
              ).map(([key, label, color]) => (
                <label key={key}>
                  <input
                    type="checkbox"
                    checked={enabled[key]}
                    onChange={() => setEnabled((current) => ({ ...current, [key]: !current[key] }))}
                  />
                  <i style={{ background: color }} />
                  {label}
                </label>
              ))}
              <span className="hint">Grid below zero is import</span>
            </div>

            {day.hasSeries ? (
              <Chart points={day.points} enabled={enabled} />
            ) : (
              <div className="empty">No chart points were stored for this day.</div>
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
