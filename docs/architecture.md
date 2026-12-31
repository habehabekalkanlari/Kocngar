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

The Go process separates the public listener, optional middleware decision listener and read-only dashboard. Only the observe branch has a path to the configured origin. Templates take a deployment key and a restricted view of a decision. They never receive the inbound request, application configuration or upstream response. Offline generation is mandatory in this build.
