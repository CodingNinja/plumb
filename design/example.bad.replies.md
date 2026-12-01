# This contains examples of times the AI totally made the wrong decision because of bad knowledge

    > User:
    Where did we get the S12X, how do we know it's our image for our helm?

    > AI reply:

    Traced it. There are actually **two separate claims** stacked here, and they're very different in strength — the user is right to poke at it.

    ## 1. Where "S12X" comes from — this part is solid (for the `uxdbwabr` image)

    "S12X" is **READ from the vendor image header**, not guessed. Every decrypted S-record image carries a `//` header with a `Project=` processor-class field and `MachineWordSize` (`reports/FIRMWARE_INVENTORY.md:24-36`):

    - `uxdbwabr`'s header says `Project = SECM-Far`, `MachineWordSize = 3` (24-bit addresses), main segment based at `0x3b8000`.
    - `SECM-Far` → **S12X (HCS12X)** with 24-bit "far" banked addressing. That mapping is corroborated by the `module_secm_sb_s12*` / `s12xe` **secure bootloaders** sitting in the same library (`FIRMWARE_INVENTORY.md:58`).

    So "the `uxdbwabr` image is an S12X image" is a clean READ fact. No problem there.

    ## 2. "It's our image for our helm" — this is the weak link, and it's hedged everywhere

    It is **not** our image. We do **not** have our binnacle's firmware. Notice the language in every file: *"the family **nearest** to our binnacle"* (`FIRMWARE_INVENTORY.md:49`), *"**nearest relative** of the owner's binnacle"* (`FOCUS.md`), *"our binnacle **family**"* (`cross-check.md:47`). Those are **type/family** words, not identity words. The inventory says it outright: *"none is for the head on our boat."*

    The chain that gets us to "our helm is S12X" is:

    1. Our boat is an **outboard V8 with a DBW binnacle** (owner-stated rig).
    2. `uxdbwabr` is the vendor library's **outboard DBW helm head** (topology name `UXDBWAB`, the "uX" node) — the closest type-match to our binnacle in the 186-image set.
    3. It shares one concept string with us: *"Helm configuration must be completed to make this module operational"* (`cross-check.md`), the same operational concept our binnacle has.

    That's a **plausible nearest-relative match by device type + a shared string** — not proof that our specific binnacle runs that image or even that exact silicon.

    ## The one hard identity we actually have is the *engine*, not the helm

    Worth being clear because it's easy to conflate: the rock-solid, two-ways-proven identity is **our engine = ProjectId 41** (`C0 00` read returns `0x29`=41; captured `FA 02 06` key byte-identical to the projlist.msk ProjectId-41 row, 94/94 — `FULL_REPORT/03` §2.3, `04` §6.1). But ProjectId 41 is the **engine's** project family ("MerCruiser Legacy" et al.), and even its ProductID (0/4/6) is still open (Q3). None of that establishes the **binnacle's** silicon. The S12X claim for the helm rides entirely on the `uxdbwabr` proxy, not on any identity read from our own binnacle node.

    ## So, honestly

    - **"The `uxdbwabr` image is S12X"** → READ, solid.
    - **"Our helm is S12X"** → **INFERRED from the nearest-relative image**, unproven for our actual hardware. Confidence is "reasonable, type-based," not "confirmed."

    What would actually close it (none of which these reports show as done for the binnacle):

    - A **project-id / device-class read addressed to our binnacle node** off the bus (the `C0 00`-style read, or the device-class seed-key challenge from the binnacle's own session — we've captured the binnacle at `0x91` doing `80 04`, so the material to check its class may already be in a capture).
    - The **loader our binnacle flashes with** — if it's `module_secm_sb_s12*`, that's a hard S12X confirmation.
    - Physically reading the MCU part number off the board.

    Want me to check whether the existing captures (`handshake.md`, the `0x91` binnacle session) already carry a binnacle device-class/project-id we could pin this on? That's the cheapest way to turn "nearest relative" into an actual confirmation — or confirm it's genuinely an open gap.