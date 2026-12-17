# PR #84, round 10b: measures (FR, landing 4ac130b)

Phone screen fades, 1440x900, per frame (16.7 ms), same at every change (hero->Simplicity, ->Competition, ->Fun, Fun Matches->Leaderboard, Fun->match list):
old 1.00, 0.89, 0.78, 0.67, 0.56, 0.44, 0.33, 0.22, 0.11, 0 (150 ms linear); new 0 until ~125-140 ms, then 0.07, 0.15, 0.23, 0.32, 0.40, 0.48, 0.57, 0.65, 0.73, 0.82, 0.90, 0.98, 1.00 (200 ms from 120 ms). Overlap ~30 ms, same as the texts.

Toi row (Agoranking) while the screen comes in: opacity 1, highlighted, at row 5 (before it rises to 4), screen at 0.57.
Phone to footer 160 px at 1024x700, 1024x768, 1440x900, 1920x1080. CLS 0 at 8 sizes x 2. Review 192 pages x 2 states, 0 problems. Lighthouse FR mobile 99/100/100/100, desktop 100/100/100/100.
live.js 7,156 bytes source, 4,164 minified, 1,897 gzip. No overflow in the 6 languages.
