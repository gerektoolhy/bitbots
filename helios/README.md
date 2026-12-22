# Helios

Download SolisCloud plant history to local JSON files before the cloud data is deleted.

The first version saves the plant day chart (`/api/chart/station/day/v2`). By default it downloads one day at a time.

## Run

```bash
cd helios
go run ./cmd/helios
```

1. In SolisCloud, open the plant day chart and copy that request as cURL.
2. Paste the command into Helios and finish with an empty line.
3. Helios extracts the cookie, re-signs the request, and checks that the session still works.
4. It then walks backward from today and writes:

```text
data/
  {plant name}/
    plant.json
    station_data.2026-12-22.json
    station_data.2026-12-21.json
```

If the process stops, run it again with a fresh curl. Complete day files that already contain chart points are skipped. Empty, truncated, and leftover `.partial` files are downloaded again. Today is always refreshed.

If SolisCloud answers `B0751` (`We are querying your historical data...`), Helios waits and retries that day.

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

Open [http://127.0.0.1:8787](http://127.0.0.1:8787). The day chart shows PV, consumption, and grid power. Grid below zero is import.

For frontend work:

```bash
go run ./cmd/viewer -data ./data
cd web && npm run dev
```
