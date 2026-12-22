export type Plant = {
  id: string;
  name: string;
  stationId: string;
  sno: string;
  capacity: number;
  capacityUnit: string;
  timeZone: number;
  timeZoneStr: string;
  address: string;
  city: string;
  country: string;
  firstDay: string;
  lastDay: string;
  dayCount: number;
};

export type Point = {
  time: string;
  pv: number;
  load: number;
  grid: number;
  battery: number;
  soc: number;
};

export type Summary = {
  date: string;
  hasSeries: boolean;
  yieldKWh: number;
  consumeKWh: number;
  importKWh: number;
  exportKWh: number;
};

export type Day = {
  date: string;
  hasSeries: boolean;
  summary: Summary;
  points: Point[];
};

export type EnergyPoint = {
  label: string;
  yieldKWh: number;
  consumeKWh: number;
  importKWh: number;
  exportKWh: number;
};

export type RangeView = {
  kind: string;
  period: string;
  hasSeries: boolean;
  summary: Summary;
  points: EnergyPoint[];
};

export type Periods = {
  days: string[];
  months: string[];
  years: string[];
};

export type ViewKind = "minute" | "day" | "month" | "year" | "lifetime";

async function getJSON<T>(url: string): Promise<T> {
  const response = await fetch(url);
  if (!response.ok) {
    throw new Error(`Request failed: ${response.status}`);
  }
  return response.json() as Promise<T>;
}

function plantPath(plantId: string) {
  return `/api/plants/${encodeURIComponent(plantId)}`;
}

export function fetchPlants() {
  return getJSON<Plant[]>("/api/plants");
}

export function fetchDays(plantId: string) {
  return getJSON<string[]>(`${plantPath(plantId)}/days`);
}

export function fetchPeriods(plantId: string) {
  return getJSON<Periods>(`${plantPath(plantId)}/periods`);
}

export function fetchDay(plantId: string, date: string) {
  return getJSON<Day>(`${plantPath(plantId)}/days/${date}`);
}

export function fetchMonthDays(plantId: string, month: string) {
  return getJSON<RangeView>(`${plantPath(plantId)}/months/${month}`);
}

export function fetchYearMonths(plantId: string, year: string) {
  return getJSON<RangeView>(`${plantPath(plantId)}/years/${year}`);
}

export function fetchYears(plantId: string) {
  return getJSON<RangeView>(`${plantPath(plantId)}/years`);
}

export function fetchLifetime(plantId: string) {
  return getJSON<RangeView>(`${plantPath(plantId)}/lifetime`);
}
