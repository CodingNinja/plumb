# fp-24a: sidebar badge and Briefing opening agree

Decision (2026-11-30): the Briefing's opening names both numbers when they differ.
Badge = everything waiting (items). Briefing opening = "Seven of the 12 things waiting in <place> need you first."
(one: "One of the 12 things waiting in <place> needs you first."). When everything waiting is shown, the old sentence stays.
Total = items in the shown cards + `waitingCount`. The menu bar keeps its own count (no total passed). The badge's VoiceOver label
("Today, N items need a look") already states the total. No tests changed or run (PO 2026-11-30).
