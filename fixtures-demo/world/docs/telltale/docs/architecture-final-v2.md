# Architecture

The system has three parts: the CAN gateway, the telemetry pipeline and the dashboard. This version
supersedes [the final revision](architecture-final.md) and describes the code as it is today.

## Gateway

The gateway forwards accepted frames to the pipeline through a bounded ring and reports link health to the
operator guide.

## Pipeline

The pipeline keeps one queue per stage, stores decoded frames for the dashboard and exposes replay.
