# Helios

Download SolisCloud plant history to local JSON files before the cloud data is deleted.

Helios saves three kinds of plant history:

- minute charts from `/api/chart/station/day/v2`
- daily totals from `/api/chart/station/month`
- monthly totals from `/api/chart/station/year`

By default it downloads one request at a time.

## Run

```bash
cd helios
go run ./cmd/helios
```

1. In SolisCloud, open a plant day, month, or year chart and copy that request as cURL.
2. Paste the command into Helios and finish with an empty line.
3. Helios extracts the cookie, re-signs the request, and checks that the session still works.
4. It then walks backward from today and writes:

```text
data/
  {plant name}/
    plant.json
    minute/
      station_data.2026-12-22.json
      station_data.2026-12-21.json
    day/
      station_month.2026-12.json
    month/
      station_year.2026.json
```

If the process stops, run it again with a fresh curl. Successful minute files for past days are skipped, including days where SolisCloud returned an empty chart. Complete day and month files are skipped except for the current month and year. Truncated and leftover `.partial` files are downloaded again. Today is always refreshed.

Older downloads that stored minute files directly in the plant folder are moved into `minute/` on the next run.

If SolisCloud answers `B0751` (`We are querying your historical data...`), Helios waits and retries that request.

Optional flags:

```bash
go run ./cmd/helios -out data -start 2024-03-30 -end 2026-12-22
go run ./cmd/helios -curl-file ./request.curl
go run ./cmd/helios -workers 1
```

Do not commit curl files or cookies.

## Local viewer

The viewer is a local React app with a Go API. It reads the downloaded `data/` folder and does not need SolisCloud.

```bash
cd helios/web
npm install
npm run build
cd ..
go run ./cmd/viewer -data ./data
```

Open [http://127.0.0.1:8787](http://127.0.0.1:8787). The day chart shows PV, consumption, and grid power. Grid below zero is import. When a day totals file is present, Daily Yield, Consumption, Grid Import, and Grid Export use the SolisCloud daily values.

For frontend work:

```bash
go run ./cmd/viewer -data ./data
cd web && npm run dev
```
