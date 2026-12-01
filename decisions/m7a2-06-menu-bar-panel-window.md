# m7a2-06: the menu bar panel is tested in a window

**Context.** On this MacBook Pro the system placed Plumb's status item under the camera housing (x 897-921 on a
1728-pt screen): XCUITest's click fell back to the item's centre and the panel never opened. Clicking a status item by
coordinate depends on the user's menu bar, so it is not a reliable test.

**Decision (lead, 2026-11-25).** A test-only launch argument, `-PlumbOpenMenuBarPanel YES`, opens the panel's content
(`MenuBarPanel`, the same view and model the extra shows) in an ordinary `Window` scene (Scenes/MainWindowScenes.swift:
suppressed at launch, never restored, no Window menu item). testMenuBarExtra and the panel audit drive that window;
its close action is `dismissWindow`, so Esc closes it as it closes the extra. testMenuBarStatusItemExists checks the
status item exists and is hittable, and skips when its frame is under the camera housing
(`NSScreen.auxiliaryTopLeftArea`/`auxiliaryTopRightArea`).

**Why.** Tests must not depend on the PO's menu bar layout; the panel's behaviour is the view's, not the status item's.

**Revisit if** XCUITest gains a reliable way to open a status item without a coordinate click.
