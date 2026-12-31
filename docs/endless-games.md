# Endless Games

The module is off by default. For an existing `mode: decoy` installation,
add `endless_games: {enabled: true}` inside the existing `decoy` block and restart.
Observe mode never offers games. All settings below except `enabled` are optional.

```yaml
decoy:
  endless_games:
    enabled: true
    theme: auto
    max_levels: 50
    max_session_minutes: 240
    max_responses: 500
    max_bytes: 1048576
    hints: true
```

## What visitors see

Only already-diverted GETs use the game, taking precedence over the structural
twin, ordinary profiles and generated fiction. `/vault` is not reserved on the
origin: clean requests still go to the real application. Writes remain shadow
operations. Detection errors are possible; review observe-mode results before
enabling active diversion.

The first room selects `cloud`, `database`, `admin` or `api` from the configured
theme or, in `auto`, the profile and route. A JSON card points to a relative
`clue_url`, an optional `verify_url` and a `submit_url` with an `{answer}`
placeholder. The answer is a fictional puzzle tag, never an application password.
Successful submissions return a flag, progress below 100 and a `next_url`.
Old clues and successful answers can be revisited without gaining another level.

Rooms rotate through a config key hunt, hex and reversed text, a logic gate,
a privilege ladder, a relay path, a two-second maintenance gate and a support
ticket. A quick first-try solve in under 15 seconds adds verification to the
next room. Two failed attempts or a minute in a room unlock a hint on a subsequent
request. Time gates check the clock on retry without holding a worker.

## Limits and recovery

The first limit reached stops play with static maintenance JSON. Ranges:
1–1,000 solves, 1–360 minutes since first entry, 1–10,000 generated game
responses and 1–67,108,864 bytes of game JSON. Counters include retries and
generated responses even if a client disconnects. Static maintenance replies,
capacity errors and shadow writes are outside game generation. These are
per-campaign limits, not network rate limits. The vault never grants real access.

The authenticated engine snapshot stores the solved prefix, current clue and
verification state, timestamps and counters. Answers are derived locally from
the deployment key, campaign and level. Keep the key and data volume together.
Graceful shutdown saves progress; an abrupt crash can lose changes since the
last checkpoint, including budget charges. The usual 15-minute idle quarantine
and six-hour memory limits apply. A returning visitor must still be recognized
and diverted before play resumes. Similarity alone cannot resume a game.

## Owner evidence

The dashboard and `/weekly`, `/report?id=…` and `/timeline?id=…` show campaign
activity. The timeline records actions and outcomes rather than submitted
answers. Tool classes are coarse User-Agent labels; `StrategyChanges` counts
changes in that label within a quest. The first-to-last request span includes
idle time. Summed wait counts proxy delays separately. Neither measures private
reasoning, token expenditure or whether a visitor believed the fiction.

Signed `canary` values are separate from reusable puzzle answers. The existing
alert pipeline recognizes valid markers seen again in inspected requests through
the shield during the current or preceding 15-minute signing epoch. Configure
owner alerts for notification. There are no callbacks or visibility outside the
shield. As with any query parameter, front proxies may log submitted answers.

## Reproduce the lab

```sh
go test ./internal/games ./internal/report
go test -count=1 -v -run 'TestEndless|TestValidationEndless|TestLatency' ./tests
go build -o artexfight ./cmd/artexfight
python tests/endless_recovery.py ./artexfight
```

The solver reads public JSON and follows links for 21 levels. Other cases cover
stalling, concurrent submissions, all four limits, signed session recovery,
input isolation and clean traffic. These are scripted exercises, not a measure
of real-world engagement.
