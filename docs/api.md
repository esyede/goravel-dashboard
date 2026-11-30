# Public API (`/api/v1`)

Team-scoped REST API with Bearer tokens. JSON in, JSON out. Every endpoint is
listed in the PRD §6 route map; this document is the reference.

## Authentication

```http
Authorization: Bearer sk_…
```

- A token is created in the web app: **Team → Settings → API tokens** (requires
  the team owner or an `admin` member).
- The raw value (`sk_` + 64 hex characters) is shown **once**; only a SHA-256
  hash is stored. Lost tokens cannot be recovered — revoke and create a new one.
- Tokens are scoped to **one team** and act with the creator's **current**
  effective permissions in that team (no scopes in v1). Changing a member's
  role immediately changes what their tokens can do.
- Removing a member from the team (or the member leaving) auto-revokes that
  member's tokens for the team. Deleting a team removes its tokens. A suspended
  user's tokens stop working.

## Rate limit

60 requests per minute per token. Exceeding it returns `429`:

```json
{ "error": { "message": "Too many requests.", "code": "rate_limited" } }
```

## Errors

All errors use one envelope:

```json
{
  "error": {
    "message": "human readable text",
    "code": "machine_key",
    "details": { "field": "validation message" }
  }
}
```

`details` is present only on `422` validation errors (one message per field).

| Status | Code | Meaning |
|---|---|---|
| 401 | `unauthorized` | missing, unknown, revoked or expired token |
| 403 | `forbidden` | token lacks the permission for this write |
| 404 | `not_found` | missing row **or** a team/project outside the token's team |
| 422 | `validation_failed` | invalid input (see `error.details`) |
| 422 | `project_limit_reached` | the team already has the maximum number of projects (admin setting) |
| 429 | `rate_limited` | more than 60 requests in one minute |
| 500 | `server_error` | unexpected failure |

## Pagination

List endpoints return:

```json
{ "data": [ … ], "meta": { "page": 1, "per_page": 20, "total": 57 } }
```

Pass `?page=N` to page through results (20 items per page). Single resources
return `{ "data": { … } }`. Deletes return `204` with an empty body.

## Endpoints

The `{team}` in every path must equal the token's team — anything else is a
`404`, even for teams that exist.

### GET /api/v1/me

The token owner and the token's team.

```bash
curl -H "Authorization: Bearer $TOKEN" https://example.test/api/v1/me
```

```json
{
  "data": {
    "id": 1,
    "name": "Budi",
    "email": "budi@example.com",
    "locale": "en",
    "team": { "id": 1, "name": "Acme Inc" }
  }
}
```

### GET /api/v1/teams/{team}

```bash
curl -H "Authorization: Bearer $TOKEN" https://example.test/api/v1/teams/1
```

```json
{
  "data": {
    "id": 1,
    "name": "Acme Inc",
    "owner_id": 1,
    "members_count": 3,
    "created_at": "2026-11-08T09:00:00Z"
  }
}
```

### GET /api/v1/teams/{team}/members

Members with their role (`owner` / `admin` / `editor` / `viewer`) and the
permission flags derived from it.

```bash
curl -H "Authorization: Bearer $TOKEN" https://example.test/api/v1/teams/1/members
```

```json
{
  "data": [
    {
      "id": 1,
      "name": "Budi",
      "email": "budi@example.com",
      "owner": true,
      "role": "owner",
      "permissions": { "manage_projects": true, "manage_members": true, "manage_settings": true },
      "joined_at": "2026-11-08T09:00:00Z"
    }
  ],
  "meta": { "page": 1, "per_page": 20, "total": 1 }
}
```

### GET /api/v1/teams/{team}/projects

```bash
curl -H "Authorization: Bearer $TOKEN" https://example.test/api/v1/teams/1/projects
```

```json
{
  "data": [
    {
      "id": 4,
      "name": "Website",
      "description": "Marketing site",
      "created_at": "2026-11-08T09:30:00Z",
      "updated_at": "2026-11-08T09:30:00Z"
    }
  ],
  "meta": { "page": 1, "per_page": 20, "total": 1 }
}
```

### POST /api/v1/teams/{team}/projects

Requires `manage_projects`. Returns `201` with the created project.

```bash
curl -X POST https://example.test/api/v1/teams/1/projects \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "App", "description": "Mobile app"}'
```

Validation (`name` required, max 120; `description` max 2000) returns `422`:

```json
{
  "error": {
    "message": "The given data was invalid.",
    "code": "validation_failed",
    "details": { "name": "The name field is required." }
  }
}
```

### GET /api/v1/teams/{team}/projects/{project}

```bash
curl -H "Authorization: Bearer $TOKEN" https://example.test/api/v1/teams/1/projects/4
```

Foreign or unknown ids return `404`.

### PATCH /api/v1/teams/{team}/projects/{project}

Requires `manage_projects`. Send `name` and/or `description`.

```bash
curl -X PATCH https://example.test/api/v1/teams/1/projects/4 \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "Website", "description": "Updated"}'
```

### DELETE /api/v1/teams/{team}/projects/{project}

Requires `manage_projects`. Returns `204` with an empty body.

```bash
curl -X DELETE https://example.test/api/v1/teams/1/projects/4 \
  -H "Authorization: Bearer $TOKEN"
```
