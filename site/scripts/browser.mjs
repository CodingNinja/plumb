// Headless Chromium for the render and social-image scripts: the installed Google Chrome when there is one,
// otherwise Playwright's own Chromium (`npx playwright install chromium`).
import { chromium } from "playwright";

export async function launch() {
  try {
    return await chromium.launch({ channel: "chrome" });
  } catch {
    return await chromium.launch();
  }
}
