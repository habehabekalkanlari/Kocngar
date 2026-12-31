# Optional Defender Brain

The Go proxy and offline templates are complete without a model. Model calls never block an origin request. Only the decoy and burn branches can enqueue a task. The first visit returns the template; later visits can display a validated note. Neither the prompt nor the response can adjust a score, route a request, set a credential, change a delay, or operate a tool.

## Enable

Copy `config.example.yaml` to `config.yaml`. Keep `decoy.llm` false. Use the separate top-level block:

```yaml
llm:
  enabled: true
  provider: openai
  api_key_env: ARTEXFIGHT_LLM_API_KEY
  model: gpt-4o-mini
  base_url: ""
  daily_budget_usd: 5
  campaign_budget_usd: 1
  timeout_seconds: 10
  max_tokens_per_call: 1500
  input_usd_per_million: 10
  output_usd_per_million: 40
```

Supply the key through the service's environment, preferably from a secret manager. For an interactive Bash session, `read -rs ARTEXFIGHT_LLM_API_KEY` followed by `export ARTEXFIGHT_LLM_API_KEY` avoids placing the value in shell history. Never put a key in YAML or in `base_url`. Run `./artexfight -config config.yaml`. For Compose, put `AF_CONFIG=./config.yaml` in `.env`, export the key in the shell and run `docker compose up -d --force-recreate`. Compose forwards the default variable; custom names require a matching environment mapping.

| Provider | Endpoint and model |
|---|---|
| `openai` | Chat Completions, `https://api.openai.com/v1/chat/completions`; choose a small model accepting `max_tokens`. |
| `anthropic` | Messages, `https://api.anthropic.com/v1/messages`; set an available model ID and its price ceilings. |
| `compatible` | Set `base_url` to a trusted HTTPS API root such as `https://models.example.invalid/v1` and choose a chat model. |
| `local` or `ollama` | Defaults to `http://127.0.0.1:11434/v1/chat/completions`. Specify an installed model and set the environment variable to an explicit local-only placeholder if the server needs no authentication. |

Plain HTTP is allowed only on loopback. For a host-local model, run the binary on that host or use a trusted HTTPS gateway. Docker's loopback is inside the container. URLs with embedded credentials and redirects are rejected. Never reuse a cloud key as a placeholder. The configured provider receives the selected authentication header and model name.

## Data flow and limits

The prompt includes predefined synthetic vocabulary, the selected theme, recent theme order and counts of allowlisted base signals across up to twelve decoy decisions. Paths, query values, headers, IP addresses, user IDs, session IDs, submitted data, origin responses and raw canaries are excluded. Cloud providers will still see the defender's network connection and request timing. Use offline templates or a trusted local provider when network disclosure is unacceptable.

One request batches a fictional draft-versus-release note, a predicted next topic and an owner recommendation. Example: “The draft lists two backups. The release lists three backups.” The response must match a restricted grammar. Invalid text, code, extra fields, links and unexpected values are discarded. The model selects harmless display content, not arbitrary markup, credentials or instructions. The owner report labels the recommendation separately from measured events. The summary is advisory and may be wrong.

Two workers serve a bounded 64-item queue and up to 2,048 recent campaigns. Cache entries expire after 15 minutes of inactivity. Each theme gets one generation job per cached campaign, with at most one additional predicted theme per campaign. A transient transport failure can cause one retry after 250 ms inside the same deadline. Each attempt requires its own reservation. Output is capped at 4,096 tokens, timeout at 60 seconds. Busy workers, missing keys, invalid configuration, failures or budgets that cannot fund another call leave templates available. A cached note is recorded with the decoy event to enable replay; in-memory advisories are not available after a restart.

## Cost accounting

`input_usd_per_million` and `output_usd_per_million` are **operator-supplied upper prices**, not a live provider price list. Check your plan and set both at or above its highest applicable rates. At the example rates, 500 input and 100 output tokens cost $0.009 in local accounting. This is an illustration, not a quote. Local providers use the same accounting to bound work.

Before contacting a provider, each attempt reserves the prompt byte count plus 1,024 framing tokens and the maximum output. Accounting rounds charges up in nanodollars. Missing or ambiguous usage retains the full reservation. Valid reported usage releases the difference. The counter includes pending reservations. The UTC day rolls over at midnight; per-campaign totals persist across midnight with inactive ledger entries pruned after 48 hours. A request is skipped if its full reservation cannot fit under **both** caps. A warning is logged and sent to configured alert channels at 80% of daily budget. A corrupt or unwritable ledger disables additional calls.

Keep `data/llm-budget.json` on persistent storage, private to **one running process**. Replicas have independent budgets. Deleting the ledger resets local spending history. No local estimate guarantees a third-party invoice if prices, provider tokenization, usage reporting, hidden charges or shared API-key use differ. Set a provider-side limit as an independent control.

## Inspect or disable

The dashboard and `/llm` show provider, model, status, calls and reserved/settled USD today. For the standalone binary set `AF_DASHBOARD_KEY` to a separate random password of at least 32 characters to enable management. On an authenticated dashboard, **Disable LLM** cancels pending work, clears cached responses and creates `data/llm.disabled`. Re-enable by removing that file and restarting with valid settings. To switch back permanently, set `enabled: false`, remove the key from the service environment and restart/recreate. An already running process cannot see changes to its parent shell's environment.

## Reproduce without sending any data externally

```sh
go build -o artexfight ./cmd/artexfight
python tests/brain_demo.py ./artexfight
go test ./internal/llm ./tests
```

The demo runs twice against a loopback fixture, never using a real account. On one local run the template and fixture scenarios took 3.03 s and 3.05 s respectively; both made three scripted follow-ups and reused one canary. Only the fixture run displayed the additional note. The script fixes the journey, so the difference is not evidence of greater engagement or belief. Evaluating those claims requires independently observed journeys.
