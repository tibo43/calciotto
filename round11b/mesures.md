# PR #84, round 11b : corrections des 2 défauts desktop relevés par Design

## 1. Ombres latérales des panneaux desktop
- Le box-shadow des panneaux desktop (.story>section~section>.container) est retiré (box-shadow: none mesuré).
- Remplacé par un ::before au-dessus du bord haut uniquement : top -20px, left 0, right 0, height 20px, pointer-events none.
- Dégradé : linear-gradient(to top, rgba(0,0,0,.22), transparent) en sombre ; linear-gradient(to top, rgba(20,26,51,.07), transparent) en clair.
- Pixels relevés au mi-recouvrement 1440×900 sombre : côtés gauche et droit du panneau uniformes (20,26,51) sur toute la hauteur ; dégradé présent au-dessus de la bordure haute. Une fois le panneau calé à 65 px, l'ombre passe sous l'en-tête.
- L'ombre mobile (pleine largeur) est inchangée.

## 2. Barre orange fantôme dans la marge gauche
- Fond opaque du panneau desktop étendu de 24 px vers la gauche : margin-left -24px, padding-left 24px, width calc(100% + 24px). La marge (--gutter) fait 32 px en desktop.
- Texte non décalé : h2 à x = bord gauche de la section (1024 : 32, 1440 : 192).
- Panneau : bord gauche 8 à 1024, 168 à 1440, 296 à 1920. La barre active (left -16 px, largeur 3 px) est couverte avec 8 px de marge.
- Comparaison avant/après sur 1024×768 clair milieu Compétition : la barre fantôme du chapitre précédent a disparu.

## Contrôles
- build et build --check OK ; tests worker 27/27.
- review : 192 pages × 2 états, 0 problème.
- CLS 0 aux tailles testées, avec et sans reduced-motion, et sans JS.
- Défilement horizontal : 0 cas sur 6 langues × 11 tailles (320 à 1920) × 2 modes de mouvement.
- Vidéo mobile reprise du round 11 (mobile inchangé) ; vidéo desktop 1440×900 sombre régénérée.
