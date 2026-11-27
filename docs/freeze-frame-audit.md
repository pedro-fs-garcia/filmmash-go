# Freeze Frame layering audit

Scope: the `internal/freezeframe` package on branch `codex/backlog-specs`, compared with `main`.

## Origin

Every finding below comes from commit `f31748b` ("add daily Freeze Frame game with curation, play, and account flows"), about 2,000 lines added at once. The 16 earlier commits on the branch follow the project's layering: sqlc query, then repository, then service, then handler.

## Findings

### 1. SQL in handlers, bypassing sqlc (29 call sites)

| File | Call sites | Lines |
|---|---|---|
| `curation.go` | 20 | 43–327 |
| `play.go` | 5 | 121, 175–201 |
| `account.go` | 2 | 41, 91 |
| `handler.go` | 1 | 60 |
| `service.go` | 1 (raw advisory lock) | 42 |

- None of these queries are in `internal/database/queries/`, so their SQL and types are not checked at compile time.
- Handlers reach into `h.service.repo.pool`, a private field two layers down.
- Handlers also skip the service and call the repository directly: `play.go:152`, `play.go:159`.

### 2. Hand-rolled transactions in handlers (4)

`pool.Begin` is called at `curation.go:119`, `curation.go:170`, `curation.go:212` and `play.go:175`. The project provides `TxManager.ExecTx` for this, and `SeedGame` uses it.

### 3. Business logic in handlers

- Picking wrong answer options (closest release year, then shuffled): `curation.go:269–298`
- Streak calculation: `account.go` (`GetUserHistory`)
- Leaderboard ranking and aliasing: `account.go:91–113`
- Shuffling options when creating a game: `handler.go:73`
- Checking a game's shape when it is loaded: `play.go:163–167`

### 4. Logic implemented twice

- `ScheduleGame` repeats all of `SeedGame`'s inserts in raw SQL (`curation.go:309–327` vs `service.go:52–90`).
- Today's game loads two ways. `Service.GetTodaysGame` is cached and only serves `/api/game`. `Handler.dailyGame` is uncached and serves every player, so `GameCache` does nothing for real traffic.
- The TMDB image-path rule exists as a Go regex (`curation.go:38`) and again inside an SQL string (`curation.go:189`).
- The game's shape (5 reels, 4 frames or takes, 1000 points, scoring of 250 − 50 × takes) is hard-coded in 13 places outside `validation.go`.

### 5. Performance

- `CreateGame` runs one query per frame, 20 per game (`handler.go:58–60`). `ScheduleGame` runs 3 queries per film.
- `player()` runs the guest-play adoption `INSERT … SELECT … ON CONFLICT` on every Freeze Frame request and every history view by a signed-in user, not once per sign-in (`play.go:121`).

### 6. Error handling

- 55 hard-coded status numbers (`500`, `400`, `303`) instead of `http.Status*` constants.
- `curation.go` has 43 `http.Error` calls and 1 log line, so admin failures leave nothing in the logs.
- 9 parse errors are discarded (`id, _ := strconv…`). Bad input silently becomes `0` and surfaces as misleading messages such as "Unknown film".

### 7. Dead code from the previous cookie-based flow

- `Service.GetRound`, `Service.ProcessSubmission`
- `StateCookie`, `ScoreCookie`, `GetStateCookie`, `GetCookie`, `setStateCookie`, `SetScoreCookie`
- `Round`, `Submission`
- `Handler.GetRound`, `Handler.SubmitAnswer`
- `freeze_frame.html` and `freeze_frame_results.html`, registered in `TemplateCache` but never rendered

### 8. Wiring and templates

- The handler holds the TMDB client and is set up in two steps (`ConfigureDaily`, `handler.go:23`) instead of getting its dependencies from the constructor.
- Templates crammed onto single lines make diffs unreviewable:

  | Template | Longest line |
  |---|---|
  | `freeze_frame_admin.html` | 1,136 characters |
  | `freeze_frame_daily.html` | 397 characters |
  | `freeze_frame_account.html` | 340 characters |

### 9. Tests tied to the wrong layer

- `daily_integration_test.go` calls the handler's private `withPlay`, `applyTake` and `requireAccount`, so it tests database code that lives in the handler.
- The DB-backed tests need the test database on port 5433, so none of this code has been checked against a database.

### 10. Naming

- `frames.curated_order` needs renaming. It stores each approved frame's difficulty rank within its film (1 hardest to 4 easiest, NULL when not approved), and the name says nothing about difficulty.

## Uncommitted changes that extend the problem

- `GetUserHistory` is a method on `freezeframe.Handler` that takes `(w, r, userID)` and still runs raw SQL.
- `internal/history` depends on `*freezeframe.Handler`, so one handler depends on another.
- `daily_integration_test.go` has an inline handler for `/ui/history` that ties the test more closely to the handler.

## Remediation

1. Add about 20 sqlc queries to `internal/database/queries/freezeframe.sql` and wrap them in repository methods.
2. Move play, guest-play adoption, history, streak, leaderboard, curation and scheduling into the service, using `ExecTx` for transactions. `ScheduleGame` reuses `SeedGame`.
3. Reduce handlers to request parsing, cookies and rendering.
4. Delete the dead cookie-flow code and templates.
5. Make `internal/history` depend on the service instead of the handler.
6. Rewrite the integration test against the service, and run it against a Postgres on port 5433 to confirm behaviour is unchanged.
