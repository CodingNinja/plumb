---
title: Reader elements
demo_fixture: true
demo_note: Authored for Plumb's demo. This is not a document of the telltale repository.
type: other
tags: [demo, reader, fixture]
status: active
---

# Reader elements (demo fixture)

This document exists to show every element the reader renders. It is a demo fixture written for Plumb's demo
in the telltale domain; it is not part of the telltale repository. See [the trim reference](../TRIM_CONTROL.md)
and [the CAN gateway notes](../docs/can-gateway.md#sampling-rate) for real documents.

## Headings {#headings-section}

### Level three

#### Level four

##### Level five

###### Level six

Back to body text with **bold**, *italic*, ***both***, ~~strikethrough~~, `inline code` and an autolink
<https://example.com/telltale>.

## Lists

- The first level
  - A nested item
    - A third level with `code`
  - Another nested item
- A second top-level item
  1. An ordered child
  2. Another ordered child

1. Calibrate the sensor
2. Record the zero position
3. Run the bench test

### Task lists

- [x] Decode the engine speed frame
- [x] Wire the watchdog
- [ ] Verify the 10 Hz rate against the capture
- [ ] Write the release notes

## Tables

| Signal            | Unit | Rate (Hz) |  Range | Note              |
| :---------------- | :--: | --------: | -----: | ----------------- |
| Engine speed      |  rpm |        20 |   0-6000 | Left aligned text |
| Trim angle        |  deg |        10 |  -5-15 | Centred unit      |
| Pump limit        |    % |         2 |   0-80 | Numeric columns right-align |
| Battery           |    V |       0.5 | 9-15.5 | Decimals line up  |

## Callouts

> [!NOTE]
> A GitHub note. The gateway forwards accepted frames through a bounded ring.

> [!WARNING]
> A GitHub warning. `kRateHz` in `src/trim/trim_rate.h` is 20, not 10.

> [!tip]- An Obsidian callout, folded
> Obsidian callouts carry a title after the type and can start collapsed.

> [!question] Obsidian callout, open by default
> Which document is the source of truth for the CAN rates?

## Code

```swift
struct TrimGovernor {
    var rateHz = 20
    mutating func tick(sensor: Double) -> Double {
        return min(max(sensor, -5), 15)
    }
}
```

```c
#define kRateHz 20
static int clamp_angle(int a) { return a < -5 ? -5 : (a > 15 ? 15 : a); }
```

```typescript
export function decode(frame: Uint8Array): { rpm: number } {
  return { rpm: (frame[0] << 8) | frame[1] };
}
```

```python
def parse_packet(buf: bytes) -> dict:
    return {"id": buf[0], "len": len(buf) - 1}
```

```bash
make build && swift test --filter CanDecoderTests
```

```json
{ "rate_hz": 20, "watchdog_ms": 300 }
```

```
A fenced block with no language stays plain.
```

## Diagram

```mermaid
flowchart LR
  Helm[Helm display] --> Controller[Trim controller]
  Controller --> Gateway[CAN gateway]
  Gateway --> CAN[(CAN bus)]
```

## Math

Inline math such as $f = 1 / T$ sits in a sentence, and a block follows.

$$
u(t) = K_p e(t) + K_i \int_0^t e(\tau)\, d\tau + K_d \frac{de(t)}{dt}
$$

```math
\text{slew} = \frac{\Delta \theta}{\Delta t} \le 3\ \text{deg/s}
```

## Footnotes

The watchdog trips after 300 ms[^watchdog]. The rate is configurable[^rate].

[^watchdog]: Measured on the bench rig, see the field notes.
[^rate]: The default is 20 Hz; older documents say 10 Hz.

## Disclosure and inline HTML

<details>
<summary>Why does the rate differ between documents?</summary>

One document was verified before the decoder constant moved. The other was written after.

</details>

Press <kbd>Cmd</kbd> + <kbd>K</kbd> to search. Water is H<sub>2</sub>O and the area is 12 m<sup>2</sup>.<br>
This line follows a line break.

### Unsafe HTML (shown as dimmed source, never executed)

<script>alert("not executed")</script>
<iframe src="https://example.com/embed"></iframe>
<div style="position:fixed;top:0" onclick="steal()">styled block</div>

## Images

A repo-relative image:

![Sensor, controller and actuator](assets/trim-diagram.svg)

A remote image (not loaded without consent):

![Remote chart](https://example.com/telltale/trim-chart.png)

## Links and mentions

- A wikilink to [[TRIM_CONTROL]] and one with a heading and alias: [[TRIM#Behaviour notes|the trim notes]].
- A repo path mention: `Sources/EngineTrim/TrimGovernor.swift`.
- A symbol mention: `TrimController.tick()`.
- A command mention: `make build`, and in a block:

```sh
pnpm --dir tools/dashboard install
```

- A reference-style link to [the architecture][arch].

[arch]: ../docs/architecture-final-v2.md

## A section with a custom id {#custom-id}

Linked from [the headings section](#headings-section) and [this section](#custom-id).
