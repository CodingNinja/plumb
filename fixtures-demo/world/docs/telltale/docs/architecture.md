# Architecture

The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard.

## Gateway

The gateway runs in `src/gateway/engine_gateway.cpp` and forwards every accepted frame to the pipeline.

## Pipeline

The pipeline decodes frames and stores them for the dashboard.
