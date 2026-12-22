# Speed test (k6)

`k6.js` measures response times and throughput of a running server.

```sh
brew install k6

k6 run tests/load/k6.js                     # smoke: 2 VUs, 30s
k6 run -e PROFILE=load   tests/load/k6.js   # 0→50 VUs, 3 min
k6 run -e PROFILE=stress tests/load/k6.js   # up to 400 VUs, 6 min
k6 run -e PROFILE=spike  tests/load/k6.js   # sudden jump to 500 VUs

# maximum throughput: no pause between iterations
k6 run -e THINK=0 --vus 100 --duration 30s tests/load/k6.js
```

## What it requests

| Group  | Paths | Needs |
|--------|-------|-------|
| public | `/up`, `/ready`, `/login`, `/terms`, `/privacy` | nothing |
| assets | AdminLTE css/js, `app.css`, htmx | nothing |
| member | team dashboard, activity, members; `/settings/profile`, `/notifications`, `/news` | `SESSION` |
| api    | `/api/v1/me`, about once a minute per VU | `API_TOKEN` |

Member pages are the ones that query the database. To include them, sign
in as a member in the browser and copy the value of the
`goravel_dashboard_session` cookie (DevTools → Application → Cookies):

```sh
k6 run -e SESSION=<cookie value> -e PROFILE=load tests/load/k6.js
```

The API allows 60 requests per minute per token, so with several VUs
some calls answer 429; those are counted as expected, not as failures.

## Options

| Variable | Default | |
|----------|---------|-|
| `BASE_URL` | `http://127.0.0.1:3100` | server to test |
| `PROFILE` | `smoke` | `smoke`, `load`, `stress`, `spike` |
| `THINK` | `1` | seconds each VU waits between iterations |
| `SESSION` | | member session cookie value |
| `SESSION_COOKIE` | `goravel_dashboard_session` | cookie name, if `SESSION_COOKIE` is set in `.env` |
| `API_TOKEN` | | bearer token for the API group |

## Thresholds

The run fails (exit code 99) when any of these is missed: under 1% failed
requests, p95 under 500 ms overall, pages under 300 ms, assets under
200 ms, health probes under 50 ms.

## Notes

- Test a build close to production (`go build`, `APP_DEBUG=false`, the
  real database driver), not `artisan serve` in debug with SQLite.
- k6 and the server on the same machine share its CPUs; a separate load
  machine gives truer numbers for the higher profiles.
- Each VU that loads a public page gets a session file in
  `storage/framework/sessions`; the file driver's cleanup removes them
  after `SESSION_LIFETIME`.
