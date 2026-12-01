# Telemetry pipeline

Frames travel from the gateway through the decoder into the store that the dashboard reads.

## Stages

Each stage keeps its own queue, so a slow consumer never blocks the bus reader.

The stage budgets follow the [sampling rates](can-gateway.md#sampling-rates).

For the big picture see the [architecture overview](architecture-final-v2.md).
