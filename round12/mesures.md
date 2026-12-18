# PR #84, round 12 : fondu sur place en desktop, défilement naturel sur mobile (build local, base 76b176f, code non commité)

## Desktop (>= 1024×700, JS, sans reduced-motion)
- Les 5 chapitres sont empilés dans une scène texte sticky unique (.story-txt, ajoutée dans le HTML autour des sections ; top 65 px, hauteur 100vh − 113 px), en miroir du téléphone. Les sections sont en position absolute, inset 0, centrées verticalement.
- Haut des 5 sections : 65 px à chaque pas de 50 px de défilement, à 1440×900 et 1024×700. Aucun mouvement vertical, transform none.
- Fondu Simplicité → Compétition, relevé image par image à 1440×900 :
  - texte sortant : 0,82 à t+0, 0,02 à t+117, 0 à t+134 (150 ms, ease-out) ;
  - texte entrant : 0 jusqu'à t+100, 0,11 à t+117, 1 à t+300 (départ à 120 ms, 200 ms, ease-out) ;
  - écrans du téléphone : mêmes valeurs à chaque image que le texte. Même seuil de déclenchement.
  - Le texte reste à top 65 pendant tout le fondu.
- inert sur les 4 chapitres inactifs. Au clavier (Tab) depuis le haut : lien d'évitement, logo, langue, connexion, CTA du hero (seul chapitre actif), puis pied de page.
- Téléphone : 515 px à 1024×700, 583 px à 1024×768, 700 px à 1440×900 et 1920×1080. Haut du téléphone constant sur tout le défilement (101, 109 et 199 px). Pas de décollage.
- Fin de page : bas de la scène texte = bas de la story = haut du pied de page (à 1 px près), CTA actif.
- Supprimés : fonds opaques, bordures hautes, ombres (::before) et extension de 24 px des panneaux du recouvrement.
- Longueur de défilement : la story mesure une zone (100vh − 113 px) + les pistes (100vh hero + 2×70vh + 3×70vh + 2×70vh + 100vh CTA), soit 790vh − 113 px. C'est la géométrie d'avant le recouvrement (round 10b). Le round 11 ajoutait une zone par transition pour le glissement des panneaux.

## Mobile et fallback
- Sections en position static, bordures hautes 0. Bordure basse de Fun : 0.
- Pied de page fixe 73 px, padding-bottom de main 73 px. Le calcul JS du top sticky est retiré.

## Reduced-motion et sans JS
- Sans JS, 8 tailles × 2 modes : sections static, opacity 1, CLS 0. Les 3 éléments à opacity 0 sont dans les écrans du téléphone (états d'animation), aucun texte.
- Reduced-motion avec JS, 390×844 et 1440×900 : sections static, opacity 1, aucun inert.

## Contrôles
- build et build --check OK ; tests worker 27/27.
- review : 192 pages × 2 états, 0 problème.
- CLS 0 à 1440×900, 1024×768, 390×844, 412×915, avec et sans reduced-motion.
- Défilement horizontal : 0 cas sur 132 (6 langues × 11 tailles × 2 modes).
- live.js : source 7 769 octets ; minifié 5 012 octets ; gzip 2 185 octets.
