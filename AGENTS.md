## What this is

Jury is a hackathon pairwise-judging app. Judges see projects one at a time, then rank the projects they've seen; per-judge rankings are aggregated into overall scores. Go/Gin backend in `server/`, React/Vite/Tailwind frontend in `client/`, MongoDB storage, Docusaurus docs in `docs/` (published at https://jury.mikz.dev). Contributor docs live in `docs/docs/contributing.md` and `docs/docs/details/` -- read those before larger changes.

## Commands

Setup: copy `.env.template` to `.env` and fill it in. Manual (non-Docker) frontend runs also need `client/.env` (from `client/.env.template`) with `VITE_JURY_URL` / `VITE_JURY_NAME`.

```bash
# Full dev stack (backend :8000 with air hot reload, frontend :3000), external MongoDB via MONGODB_URI
docker compose -f docker-compose.dev.yml up

# Same, with a local MongoDB replica set (set MONGODB_USER/MONGODB_PASS, do NOT set MONGODB_URI)
docker compose -f docker-compose-mongo.dev.yml up

# Manual
cd server && go run .            # backend, PORT defaults to 8080 (compose sets 8000)
cd client && yarn install && yarn start   # Vite dev server :3000
cd client && yarn build          # production build -> client/build
cd client && yarn lint           # ESLint

# Frontend only, against hosted staging API: set VITE_JURY_URL=https://jury-dev.mikz.dev/api in client/.env
```

### Tests

- **Integration tests (main suite)**: `./scripts/test-runner.sh` — what CI runs on PRs. It brings up `docker-compose.test.yml` (Mongo replica set + backend + test runner), waits for the `jury-testing` container to exit, and exits with its status, so a failed setup, a crash or any failing test fails the run. Each test group starts from a reset database and tests run in a fixed order. Output also goes to `tests/test-log.txt`. Set `LOG_LEVEL` (`error|warn|info|verbose`) for verbosity, `TEST_FILTER` (a Go regexp matched against test or group names) to run a subset, or `TEST_TIMEOUT` (seconds, default 900) to bound the wait.
- The test suite in `tests/` is a separate Go module (`module tests`), not `go test`. It is a custom runner: `tests/tests/all.go` `RunTests` holds a list of `TestGroup`s (name, optional `Setup`, ordered `[]Test` of funcs returning `util.Result`). To add a test, write the func in the relevant `tests/tests/*.go` file and register it in `all.go`. Run a subset with `TEST_FILTER` (a Go regexp matched against test or group names) instead of editing `all.go`. Tests hit the backend over HTTP (`API_URL`) and also read/write Mongo directly (`tests/util/db.go`).

Formatting: Prettier (`.prettierrc`: 4-space indent, single quotes, print width 100) for the client; `gofmt` for Go.

## Backend architecture

`server/main.go` → `config.CheckEnv()` → `database.InitDb()` → `logging.NewLogger(db)` → `router.NewRouter`.

- **`router/init.go`** defines every route and builds the shared `State` (`router/state.go`): DB handle, `SafeClock`, in-memory `judging.Comparisons`, `Logger`, login `Limiter`. Handlers get it via `GetState(ctx)`. On startup it loads the clock, comparisons matrix, and limiter from Mongo and recomputes all judges' aggregate rankings — the in-memory state is derived from the DB and must be kept in sync when you mutate projects/judges.
- **Three route groups, all under `/api`**: `judgeRouter` (Bearer judge token; middleware puts `*models.Judge` in context as `"judge"`, read with `ctx.MustGet("judge")`), `adminRouter` (Basic auth with `JURY_ADMIN_PASSWORD`), `defaultRouter` (unauthenticated). Handlers live in `router/{admin,judge,project}.go` by resource.
- **`database/`** holds all Mongo queries. Multi-document mutations use `database.WithTransaction` / `WithTransactionItem` (`database/util.go`), and many functions have a `...WithTx` variant taking a `mongo.SessionContext`. Transactions require MongoDB to run as a replica set — that's why the compose files run `init-mongo-rs.sh`.
- **`judging/`** is the core algorithm: `judging_flow.go` (picking the next project for a judge, skipping/flagging, hiding absent projects, moving judge groups), `comparisons.go` (mutex-guarded matrix of how often project pairs were compared; used to pick least-compared projects), `scoring.go` (Copeland aggregation of each judge's ranking, overall score aggregation). Concurrent `/judge/next` and `/judge/finish` requests are a known hazard (see commit ee5c787) — keep judge-state updates transactional and comparison updates under the mutex.
- **`logging/`**: audit log via `state.Logger.SystemLogf / JudgeLogf / AdminLogf`; written to memory and the DB, reloaded on restart.
- `models/` are Mongo/JSON structs (`bson` + `json` tags); `funcs/` has CSV import, email (SMTP or SendGrid, embedded template `server/funcs/email.html`), project table-number assignment.

## Frontend architecture

- `client/src/api.ts` wraps `fetch` (`getRequest`/`postRequest`/…) against `VITE_JURY_URL`, returning `{status, error, data}` rather than throwing. Auth tokens are stored in cookies (`universal-cookie`).
- Global state is Zustand stores in `client/src/store.tsx` (admin, clock, options, flags, admin table, group info).
- `pages/` are routes (admin, judge, expo/public), `components/` split into shared, `admin/`, `judge/`, `home/`. Judge ranking UI uses `@dnd-kit`.

## Deployment

`Dockerfile` is a multi-stage build: builds the client, copies it into the Go server's `public/`, compiles a static Go binary into a `scratch` image (GIN_MODE=release). `VITE_*` values are baked in at build time as build args. Pushes to `master` build and deploy the staging app (`.github/workflows/deploy.yml`) to https://jury-dev.mikz.dev.

## Creating a PR

Before you create any pull request (PR), make sure you read the `.github/PULL_REQUEST_TEMPLATE.md` and ensure all checklist items are done.
