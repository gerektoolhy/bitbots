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

export type Day = {
  date: string;
  hasSeries: boolean;
  summary: {
    date: string;
    hasSeries: boolean;
    yieldKWh: number;
    consumeKWh: number;
    importKWh: number;
    exportKWh: number;
  };
  points: Point[];
};

async function getJSON<T>(url: string): Promise<T> {
  const response = await fetch(url);
  if (!response.ok) {
    throw new Error(`Request failed: ${response.status}`);
  }
  return response.json() as Promise<T>;
}

export function fetchPlants() {
  return getJSON<Plant[]>("/api/plants");
}

export function fetchDays(plantId: string) {
  return getJSON<string[]>(`/api/plants/${encodeURIComponent(plantId)}/days`);
}

export function fetchDay(plantId: string, date: string) {
  return getJSON<Day>(`/api/plants/${encodeURIComponent(plantId)}/days/${date}`);
}
