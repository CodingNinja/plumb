# m6b-14: Latin Modern Math is GUST-licensed, not OFL

Context: APP_DESIGN §5.3.2 says "bundled Latin Modern Math (OFL)"; the task says to confirm the OFL file ships.
Finding: Latin Modern Math is under the GUST Font License (LPPL-based, free to bundle unmodified). The `OFL.txt` in SwiftMath's mathFonts.bundle is the STIX Font License (it belongs to the XITS font). SwiftMath's bundle ships latinmodern-math.otf and GUST-FONT-LICENSE.txt.
Decision: copy the GUST licence into PlumbRender's own bundle (Resources/Math/LICENSE-LatinModernMath-GUST.txt, with a note in LATIN-MODERN-MATH.txt); a test checks both bundles. The spec wording "OFL" is not edited (not ours); lead may amend it.
Revisit if: the legal review wants the app's credits page to list it (M12).
