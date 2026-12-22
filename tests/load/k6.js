// k6 speed test. See tests/load/README.md.
//
//   k6 run tests/load/k6.js                       # smoke, public pages
//   k6 run -e PROFILE=load tests/load/k6.js       # load | stress | spike
//   k6 run -e SESSION=<cookie> -e PROFILE=load tests/load/k6.js
import http from 'k6/http';
import { check, group, sleep } from 'k6';

const BASE = (__ENV.BASE_URL || 'http://127.0.0.1:3100').replace(/\/$/, '');
const SESSION = __ENV.SESSION || '';           // member session cookie value
const COOKIE = __ENV.SESSION_COOKIE || 'goravel_dashboard_session';
const API_TOKEN = __ENV.API_TOKEN || '';       // 60 req/min per token: kept light
const THINK = Number(__ENV.THINK || 1);        // seconds between iterations

const profiles = {
  smoke: { executor: 'constant-vus', vus: 2, duration: '30s' },
  load: {
    executor: 'ramping-vus',
    stages: [
      { duration: '30s', target: 50 },
      { duration: '2m', target: 50 },
      { duration: '30s', target: 0 },
    ],
  },
  stress: {
    executor: 'ramping-vus',
    stages: [
      { duration: '1m', target: 100 },
      { duration: '2m', target: 200 },
      { duration: '2m', target: 400 },
      { duration: '1m', target: 0 },
    ],
  },
  spike: {
    executor: 'ramping-vus',
    stages: [
      { duration: '10s', target: 10 },
      { duration: '10s', target: 500 },
      { duration: '1m', target: 500 },
      { duration: '10s', target: 10 },
      { duration: '30s', target: 10 },
    ],
  },
};

const profile = __ENV.PROFILE || 'smoke';
if (!profiles[profile]) throw new Error(`unknown PROFILE ${profile}`);

export const options = {
  scenarios: { [profile]: profiles[profile] },
  // A VU is one returning visitor: it keeps its session cookie across
  // iterations. Without this every iteration mints a session file.
  noCookiesReset: true,
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<500'],
    'http_req_duration{kind:page}': ['p(95)<300'],
    'http_req_duration{kind:asset}': ['p(95)<200'],
    'http_req_duration{kind:health}': ['p(95)<50'],
    checks: ['rate>0.99'],
  },
  summaryTrendStats: ['avg', 'min', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
};

const ok = (res, name, status = 200) =>
  check(res, { [`${name} ${status}`]: (r) => r.status === status });

function get(path, kind, params = {}) {
  return http.get(BASE + path, {
    ...params,
    tags: { kind, name: path, ...(params.tags || {}) },
  });
}

export function setup() {
  const res = http.get(`${BASE}/up`);
  if (res.status !== 200) throw new Error(`${BASE}/up answered ${res.status}: is the server running?`);

  if (SESSION) {
    const dash = http.get(`${BASE}/dashboard`, {
      cookies: { [COOKIE]: SESSION },
      redirects: 0,
    });
    const to = dash.headers.Location || '';
    if (!to.startsWith('/teams/')) {
      throw new Error(`SESSION not signed in (/dashboard -> ${dash.status} ${to})`);
    }
    return { teamDashboard: to };
  }
  return {};
}

let memberJar; // per VU

export default function (data) {
  group('public', () => {
    ok(get('/up', 'health'), '/up');
    ok(get('/ready', 'health'), '/ready');
    ok(get('/login', 'page'), '/login');
    ok(get('/terms', 'page'), '/terms');
    ok(get('/privacy', 'page'), '/privacy');
  });

  group('assets', () => {
    const responses = http.batch(
      [
        '/ui/vendor/adminlte-2.0.0/adminlte.min.css',
        '/ui/app.css',
        '/ui/vendor/adminlte-2.0.0/adminlte.min.js',
        '/ui/vendor/htmx-2.0.11.min.js',
      ].map((p) => ['GET', BASE + p, null, { tags: { kind: 'asset', name: p } }]),
    );
    responses.forEach((r, i) => ok(r, `asset#${i}`));
  });

  if (SESSION) {
    // Own jar: the session must not leak into the public group, where
    // /login would then redirect a signed-in VU to its dashboard.
    if (!memberJar) {
      memberJar = new http.CookieJar();
      memberJar.set(BASE, COOKIE, SESSION);
    }
    const jar = memberJar;
    const team = data.teamDashboard.replace(/\/dashboard$/, '');
    const teamPage = (suffix) =>
      ok(get(team + suffix, 'page', { jar, tags: { name: `/teams/{id}${suffix}` } }), `team ${suffix}`);
    group('member', () => {
      teamPage('/dashboard');
      teamPage('/activity');
      teamPage('/settings/members');
      ok(get('/settings/profile', 'page', { jar }), '/settings/profile');
      ok(get('/notifications', 'page', { jar }), '/notifications');
      ok(get('/news', 'page', { jar }), '/news');
    });
  }

  // One API call per VU every ~minute stays under the 60/min token limit
  // only for a single VU; with more VUs expect 429s (counted separately).
  if (API_TOKEN && __ITER % 60 === 0) {
    group('api', () => {
      const r = get('/api/v1/me', 'api', {
        headers: { Authorization: `Bearer ${API_TOKEN}` },
        responseCallback: http.expectedStatuses(200, 429),
      });
      check(r, { '/api/v1/me 200|429': (x) => x.status === 200 || x.status === 429 });
    });
  }

  sleep(THINK);
}
