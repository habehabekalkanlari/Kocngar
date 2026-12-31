# Request flow

```mermaid
flowchart LR
  Client --> Shield
  Shield -->|observe| Origin
  Shield -->|challenge| Retry[429]
  Shield -->|decoy or burn| Templates
  Shield --> Queue --> JSONL --> Dashboard
  Queue --> Alerts
```

The Go process separates the public listener, optional middleware decision listener and dashboard. Only the observe branch has a path to the configured origin. Templates take a deployment key and a restricted view of a decision. They never receive the inbound request, application configuration or upstream response. The optional [LLM worker](llm.md) prepares validated fictional notes on a bounded queue after diversion. Routing never waits for a provider. Authenticated owners can create temporary exceptions or disable model calls.
