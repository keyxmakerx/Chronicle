#!/usr/bin/env bash
# Copies the Foundry module's effect code that the Hero stage's Effects tab
# also plays (the condition looks, the level 1 ability looks and the blade
# blows) into static/js/condition_looks/, and their pictures into
# static/img/fx/. The module owns this code; change it there and run this.
#
#   FOUNDRY_ROOT=../Chronicle-Foundry-Module tools/copy-foundry-looks.sh
set -euo pipefail
FOUNDRY_ROOT="${FOUNDRY_ROOT:-../Chronicle-Foundry-Module}"
src="$FOUNDRY_ROOT/scripts"
dst="static/js/condition_looks"
[ -d "$src" ] || { echo "error: no module at $FOUNDRY_ROOT" >&2; exit 1; }

FILES="_condition-looks _condition-variants _flag-removal _condition-looks-draw _restrained-looks
_hero-styles constants _spell-fx _spell-fx-textures _spell-fx-blow _spell-fx-level1
spell-fx-strike _spell-fx-strike-shader _spell-fx-painted-shader _spell-fx-blow-shader
_spell-fx-area-shader _spell-fx-lightning-shader _spell-fx-level1-shader"
for f in $FILES; do
  {
    echo "// Copied unchanged from the Chronicle Sync Foundry module (scripts/$f.mjs), only the"
    echo "// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh)."
    sed "s#\(from '\./[A-Za-z0-9_-]*\)\.mjs'#\1.js'#g" "$src/$f.mjs"
  } > "$dst/$f.js"
done

mkdir -p static/img/fx
for p in level-one hero-shapes marks-a marks-b; do cp "$FOUNDRY_ROOT/assets/fx/$p.png" "static/img/fx/$p.png"; done
echo "copied $(echo $FILES | wc -w) files and 4 pictures from $FOUNDRY_ROOT"
