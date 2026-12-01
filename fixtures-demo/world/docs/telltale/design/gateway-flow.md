# Gateway data flow

The diagram shows how readings travel from the boat to the helm display.

```mermaid
flowchart LR
    Sensors --> Gateway
    Gateway --> TrimGovernor
    Gateway --> LinkSession
    TrimGovernor --> HelmDisplay
```
