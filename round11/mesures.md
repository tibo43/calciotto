# PR #84, round 11 : mesures (build local, base 4ac130b, code non commité)

## Pied de page fixe
- position fixed, z-index 20 (comme l'en-tête), fond var(--bg) (#141a33 sombre, #eef0f7 clair), bordure haute 1 px var(--rule), identique à la bordure basse de l'en-tête.
- ≥ 768 px : une ligne, hauteur 49 px mesurée (48 px + bordure 1 px), logo 20 px, slogan 18 px, lien 13 px souligné sur toute la hauteur (48 px).
- < 768 px : deux lignes centrées, hauteur 73 px mesurée (bordure 1 + 4 + 24 + lien 44), logo 16 px, slogan 16 px (14 px sous 360 px), lien 44 px de haut.
- 6 langues à 320, 360, 390, 767, 768, 1024, 1440 : aucune troncature, aucun défilement horizontal, aucun contenu sous le pied de page en fin de page.
- Lien logo du pied de page : cible 44 × 44 px (marges négatives, logo toujours 16/20 px).

## Scène sticky desktop
| taille | pied de page | téléphone | marge haut | marge bas | téléphone fixe jusqu'à la fin |
|---|---|---|---|---|---|
| 1024×700 | 49 | 515 | 36 | 35 | oui |
| 1024×768 | 49 | 583 | 36 | 35 | oui |
| 1440×900 | 49 | 700 | 44 | 43 | oui |
| 1920×1080 | 49 | 700 | 134 | 133 | oui |
Fin de page : CTA centré face au téléphone (centres alignés), liste des matchs à l'état final, pas de décollage.

## Recouvrement
- Desktop : les panneaux restent fixes à 65 px pendant que le suivant monte par-dessus ; le téléphone change d'écran quand le nouveau panneau atteint le milieu de la zone visible.
- Mobile : top sticky = min(65, bas du pied de page − hauteur de la section). 390×844 : sections de 893, 901, 1290, 862 px calées à −122, −130, −519, −91 ; leur bas arrive à 771, juste au-dessus du pied de page.
- Reduced-motion et sans JS : sections en flux normal (static), bordure haute conservée.

## Contrôles
- build --check OK ; tests worker 27/27 ; review : 192 pages × 2 états, 0 problème.
- CLS 0 aux 8 tailles, avec et sans reduced-motion, et sans JS.
- Lighthouse FR : mobile 99/100/100/100 ; desktop 100/95/100/100 (contraste des cartes inactives à 50 % d'opacité, règle déjà présente avant ce round ; nom accessible du sélecteur de langue).

## live.js
- Source lisible : landing/live.src.js, 8 393 octets.
- Servi : landing/assets/live.js minifié par build.mjs, 5 257 octets, 2 251 octets gzip. (terser -c -m donnerait 4 557 / 2 038.)

## Suppressions board
- landing/assets/shots/board-dark.webp et board-light.webp supprimés ; clés card.board et alt.board retirées des 6 locales ; entrée board retirée de SHOTS dans build.mjs. Aucune autre référence dans landing/.
