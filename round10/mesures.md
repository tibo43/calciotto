# PR #84, round 10: measures (local build, FR)

- Phone bottom to footer once unstuck: 160 px at 1024x700, 1024x768, 1440x900, 1920x1080 (dark and light).
- The phone comes unstuck with the CTA text (same scroll step), at the end of the CTA chapter (100vh).
- CTA title = hero H1: 67.58 px / 59.47 px line at 1024; 92 px / 80.96 px at 1440 and 1920.
- Fun: one card, 2 x 70vh. Matches screen (dots final), then Leaderboard after 70vh (1440x900: chapter at y 4060, Leaderboard at y 4700).
- Tab line: slides in 300 ms between labels measured in each language (fr Matchs 20+52 px -> Classement 88+84 px).
- Chapter text fade (1440x900, per 16.7 ms frame): old 1.00 -> 0 between ~17 and ~167 ms (150 ms linear); new 0 -> 1 from ~137 to ~337 ms (200 ms, delay 120 ms); overlap ~30 ms; translation 24 px.
- CLS 0 at 8 sizes x 2 motion settings; review 192 pages x 2 states, 0 problems; Lighthouse FR mobile 98/100/100/100, desktop 100/100/100/100, CLS 0.
- live.js: 7,156 bytes source, 4,164 bytes minified, 1,897 bytes gzip.
- Captures: transition frozen at 141 ms (real speed, only the text transitions paused for the shot): old 0.11 / -24 px, new 0.07 / +18 px.
