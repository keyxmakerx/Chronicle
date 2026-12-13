// Draws the stand-in pictures: one original silhouette bust per role or
// creature kind, on its kind's colour and rim-lit from the top left, as signed
// on the "Stand-in pictures" mockup (look A). A page with no picture and no
// tag picture shows one of these; the Go side picks which by its id.
//
// Run `node tools/standin_art.mjs` after changing a figure; it rewrites
// static/img/standins/*.svg. All shapes are drawn here, no outside art.
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const KIND = {
  folk: ['#b98a4e', 'People'], law: ['#5d7894', 'Law and war'], trade: ['#5f8a5a', 'Trade'],
  faith: ['#7a68a8', 'Faith'], learn: ['#4f8d93', 'Learning'], animal: ['#8a6a45', 'Animal'],
  beast: ['#93603a', 'Beast'], undead: ['#6f8a7c', 'Undead'], elemental: ['#c0643a', 'Elemental'],
  construct: ['#8c7a5a', 'Construct'], fey: ['#b06a92', 'Fey'], devil: ['#9c3b3b', 'Devil'],
  insect: ['#6e7440', 'Insect'], goblin: ['#6f8a3a', 'Goblin'], monstrous: ['#5e5a86', 'Monstrous']
};
const BODY = 'M70 512 C78 420 150 372 256 366 C362 372 434 420 442 512 Z';
const NECK = 'M222 296 L290 296 L298 384 L214 384 Z';
function head(rx, ry, cy) { return '<ellipse cx="256" cy="' + (cy || 240) + '" rx="' + (rx || 66) + '" ry="' + (ry || 80) + '"/>'; }
// Each figure: sil (dark shapes), cut (shapes in shadow-dark), glow (light details), kind.
const F = {
  townsfolk: { kind: 'folk', name: 'Townsfolk', sil: '<path d="' + BODY + '"/><path d="' + NECK + '"/>' + head() +
    '<path d="M182 236 C182 160 220 146 256 146 C292 146 330 160 330 236 L338 284 C322 272 314 258 312 246 L200 246 C198 258 190 272 174 284 Z"/><ellipse cx="334" cy="196" rx="20" ry="16"/><path d="M340 204 L372 236 L352 240 Z"/>',
    glow: '<path d="M150 470 Q256 430 362 470" fill="none" stroke-width="7"/>' },
  guard: { kind: 'law', name: 'Guard', sil: '<path d="' + BODY + '"/><path d="' + NECK + '"/>' + head() +
    '<ellipse cx="150" cy="412" rx="74" ry="40"/><ellipse cx="362" cy="412" rx="74" ry="40"/>' +
    '<path d="M178 250 C178 156 218 132 256 132 C294 132 334 156 334 250 L334 300 L306 300 L306 262 L206 262 L206 300 L178 300 Z"/><path d="M248 96 C262 110 270 126 266 140 L246 140 C242 126 240 110 248 96Z"/>' +
    '<rect x="404" y="70" width="12" height="442"/><path d="M410 22 L430 84 L410 100 L390 84 Z"/>',
    cut: '<rect x="206" y="262" width="100" height="40"/>', glow: '<rect x="214" y="246" width="84" height="7" rx="3"/>' },
  soldier: { kind: 'law', name: 'Soldier', sil: '<path d="' + BODY + '"/><path d="' + NECK + '"/>' + head(64, 78, 248) +
    '<path d="M140 206 Q256 168 372 206 Q256 230 140 206 Z"/><path d="M198 204 C198 140 226 124 256 124 C286 124 314 140 314 204 Z"/>' +
    '<circle cx="126" cy="452" r="94"/>', glow: '<circle cx="126" cy="452" r="78" fill="none" stroke-width="5"/><circle cx="126" cy="452" r="14"/>' },
  merchant: { kind: 'trade', name: 'Merchant', sil: '<path d="' + BODY + '"/><path d="' + NECK + '"/>' + head(68, 82, 250) +
    '<ellipse cx="256" cy="184" rx="126" ry="24"/><path d="M194 186 C194 118 220 100 256 100 C292 100 318 118 318 186 Z"/>' +
    '<path d="M176 340 L256 392 L336 340 L352 380 L256 420 L160 380 Z"/>',
    glow: '<path d="M318 150 C360 120 392 128 410 96" fill="none" stroke-width="8" stroke-linecap="round"/><circle cx="392" cy="468" r="24"/><circle cx="430" cy="486" r="18"/>' },
  priest: { kind: 'faith', name: 'Priest', sil: '<path d="' + BODY + '"/>' +
    '<path d="M256 128 C322 128 356 196 356 262 C356 322 344 356 336 386 L176 386 C168 356 156 322 156 262 C156 196 190 128 256 128 Z"/>',
    cut: '<ellipse cx="256" cy="262" rx="46" ry="62"/>',
    glow: '<circle cx="256" cy="452" r="17"/><path d="M256 418 V428 M256 476 V486 M222 452 H232 M280 452 H290 M232 428 L238 434 M280 428 L274 434 M232 476 L238 470 M280 476 L274 470" fill="none" stroke-width="5" stroke-linecap="round"/>' },
  clerk: { kind: 'learn', name: 'Clerk', sil: '<path d="' + BODY + '"/><path d="' + NECK + '"/>' + head() +
    '<path d="M190 222 C188 168 220 152 256 152 C300 152 326 172 324 222 C312 196 286 184 256 184 C228 184 204 196 190 222Z"/><circle cx="256" cy="148" r="26"/>',
    glow: '<circle cx="230" cy="250" r="17" fill="none" stroke-width="5"/><circle cx="284" cy="250" r="17" fill="none" stroke-width="5"/><path d="M247 250 H267" stroke-width="5"/><path d="M318 214 C340 160 372 120 404 104 C388 140 360 184 326 222 Z"/>' },
  keeper: { kind: 'folk', name: 'Tavern keeper', sil: '<path d="M60 512 C66 410 150 360 256 354 C362 360 446 410 452 512 Z"/><path d="' + NECK + '"/>' + head(72, 82, 236) +
    '<path d="M200 296 C220 284 240 290 256 300 C272 290 292 284 312 296 C300 312 280 314 256 308 C232 314 212 312 200 296Z"/>',
    cut: '<path d="M190 380 L208 512 M322 380 L304 512" stroke-width="12" fill="none"/>',
    glow: '<rect x="368" y="404" width="58" height="74" rx="6"/><path d="M426 420 h16 a12 12 0 0 1 0 40 h-16" fill="none" stroke-width="8"/><path d="M366 404 q14 -16 30 -4 q14 -14 32 4 z"/>' },
  veteran: { kind: 'law', name: 'Veteran', sil: '<path d="' + BODY + '"/><path d="' + NECK + '"/>' + head(64, 78, 236) +
    '<path d="M196 262 C204 344 236 366 256 368 C276 366 308 344 316 262 Z"/><path d="M110 512 L366 120 L380 130 L126 512 Z"/><path d="M360 96 C412 92 438 140 426 196 L376 150 Z"/>',
    glow: '<path d="M196 214 L318 266" stroke-width="6"/><ellipse cx="282" cy="242" rx="18" ry="13"/>' },
  driver: { kind: 'folk', name: 'Driver', sil: '<path d="' + BODY + '"/><path d="' + NECK + '"/>' + head(64, 78, 244) +
    '<path d="M186 212 C186 158 222 142 262 142 C306 142 332 162 332 200 L368 214 L186 220 Z"/><path d="M200 340 C230 360 282 360 312 340 L320 380 C290 396 222 396 192 380 Z"/><path d="M290 380 L318 470 L290 476 L272 386 Z"/>',
    glow: '<path d="M196 222 L360 216" stroke-width="5"/>' },
  noble: { kind: 'trade', name: 'Noble', sil: '<path d="' + BODY + '"/><path d="' + NECK + '"/>' + head(64, 80, 244) +
    '<path d="M174 356 C174 330 200 312 214 336 C222 312 246 312 256 334 C266 312 290 312 298 336 C312 312 338 330 338 356 C320 380 192 380 174 356Z"/>',
    glow: '<path d="M194 184 L206 148 L222 176 L240 136 L256 170 L272 136 L290 176 L306 148 L318 184 Z"/>' },
  animal: { kind: 'animal', name: 'Animal', sil: '<path d="M112 512 C122 430 176 384 256 384 C336 384 390 430 400 512 Z"/>' +
    '<path d="M150 108 L214 214 L162 248 Z"/><path d="M362 108 L298 214 L350 248 Z"/>' +
    '<path d="M162 236 C162 172 210 150 256 150 C302 150 350 172 350 236 C350 300 318 330 300 362 L288 420 C278 450 234 450 224 420 L212 362 C194 330 162 300 162 236 Z"/>',
    cut: '<ellipse cx="256" cy="420" rx="22" ry="14"/>', glow: '<path d="M198 270 Q218 256 238 272 Q218 280 198 270Z M314 270 Q294 256 274 272 Q294 280 314 270Z"/>' },
  beast: { kind: 'beast', name: 'Beast', sil: '<path d="M40 512 C50 400 140 340 256 340 C372 340 462 400 472 512 Z"/>' +
    '<path d="M130 262 C130 182 190 152 256 152 C322 152 382 182 382 262 C382 342 330 404 256 404 C182 404 130 342 130 262Z"/>' +
    '<path d="M156 206 C100 184 78 120 110 72 C120 128 156 160 196 170Z"/><path d="M356 206 C412 184 434 120 402 72 C392 128 356 160 316 170Z"/>',
    glow: '<circle cx="210" cy="258" r="9"/><circle cx="302" cy="258" r="9"/><path d="M210 272 C206 300 214 330 206 360 M302 272 C306 300 298 330 306 360" fill="none" stroke-width="5" stroke-linecap="round" style="stroke:#7fc6e8"/>' },
  undead: { kind: 'undead', name: 'Undead', sil: '<path d="M80 512 C96 430 150 388 200 380 L256 400 L312 380 C362 388 416 430 432 512 Z"/>' +
    '<path d="M256 110 C340 110 380 170 380 240 C380 290 356 320 340 330 L334 384 L178 384 L172 330 C156 320 132 290 132 240 C132 170 172 110 256 110Z"/>',
    cut: '<path d="M246 280 L256 258 L266 280 Z"/><path d="M200 340 V378 M224 340 V384 M248 340 V384 M272 340 V384 M296 340 V384 M318 340 V378" stroke-width="7"/>',
    glow: '<ellipse cx="208" cy="236" rx="30" ry="26"/><ellipse cx="304" cy="236" rx="30" ry="26"/>' },
  elemental: { kind: 'elemental', name: 'Elemental', sil: '<path d="M256 60 C292 136 362 168 352 258 C348 298 380 296 384 252 C414 318 396 420 336 462 C306 484 206 484 176 462 C116 420 98 318 128 252 C132 296 164 298 160 258 C150 168 220 136 256 60Z"/><path d="M120 512 C140 456 200 440 256 440 C312 440 372 456 392 512Z"/>',
    glow: '<path d="M206 300 Q226 284 244 302 Q224 312 206 300Z M306 300 Q286 284 268 302 Q288 312 306 300Z"/>' },
  construct: { kind: 'construct', name: 'Construct', sil: '<path d="M60 512 L84 400 L180 380 L332 380 L428 400 L452 512 Z"/>' +
    '<path d="M178 140 H334 L356 182 V318 L334 360 H178 L156 318 V182 Z"/><rect x="236" y="96" width="40" height="44"/>',
    cut: '<path d="M178 300 H334" stroke-width="6"/>', glow: '<rect x="188" y="226" width="136" height="16" rx="8"/><circle cx="176" cy="160" r="6"/><circle cx="336" cy="160" r="6"/><circle cx="256" cy="440" r="16"/>' },
  fey: { kind: 'fey', name: 'Fey', sil: '<path d="M140 512 C150 440 200 404 256 404 C312 404 362 440 372 512 Z"/><path d="' + NECK + '"/>' + head(54, 70, 250) +
    '<path d="M220 186 C200 130 170 100 140 92 M292 186 C312 130 342 100 372 92" fill="none" stroke-width="7" style="stroke:currentColor"/>' +
    '<path d="M206 300 L176 268 L200 280 Z M306 300 L336 268 L312 280 Z"/>',
    wings: '<path d="M240 330 C170 220 60 210 40 280 C30 340 120 380 236 360 Z"/><path d="M272 330 C342 220 452 210 472 280 C482 340 392 380 276 360 Z"/>',
    glow: '<circle cx="140" cy="92" r="9"/><circle cx="372" cy="92" r="9"/><circle cx="236" cy="252" r="7"/><circle cx="276" cy="252" r="7"/>' },
  devil: { kind: 'devil', name: 'Devil', sil: '<path d="' + BODY + '"/><path d="' + NECK + '"/>' + head(66, 82, 246) +
    '<path d="M200 186 C170 140 168 92 198 52 C196 104 214 146 236 168Z"/><path d="M312 186 C342 140 344 92 314 52 C316 104 298 146 276 168Z"/>' +
    '<path d="M192 248 L146 218 L192 280 Z M320 248 L366 218 L320 280 Z"/><path d="M226 318 L256 360 L286 318 Z"/>',
    glow: '<path d="M210 248 L240 256 L212 262Z M302 248 L272 256 L300 262Z"/>' },
  insect: { kind: 'insect', name: 'Insect', sil: '<ellipse cx="256" cy="330" rx="84" ry="74"/><circle cx="256" cy="220" r="50"/>' +
    '<path d="M190 300 L110 220 L60 260 M184 330 L90 300 L44 360 M190 362 L100 380 L66 456 M206 390 L150 450 L140 510 M322 300 L402 220 L452 260 M328 330 L422 300 L468 360 M322 362 L412 380 L446 456 M306 390 L362 450 L372 510" fill="none" stroke-width="13" stroke-linejoin="round" style="stroke:currentColor"/>',
    glow: '<circle cx="236" cy="210" r="9"/><circle cx="276" cy="210" r="9"/><circle cx="222" cy="232" r="5"/><circle cx="290" cy="232" r="5"/>' },
  goblin: { kind: 'goblin', name: 'Goblin', sil: '<path d="M110 512 C120 436 180 400 256 398 C332 400 392 436 402 512 Z"/><path d="M226 330 H286 L290 404 H222Z"/>' + head(70, 74, 270) +
    '<path d="M194 250 L48 196 L180 304 Z M318 250 L464 196 L332 304 Z"/><path d="M196 230 C196 190 224 178 256 178 C288 178 316 190 316 230 L322 206 C318 160 286 148 256 148 C226 148 194 160 190 206Z"/>',
    glow: '<ellipse cx="226" cy="268" rx="15" ry="11"/><ellipse cx="286" cy="268" rx="15" ry="11"/><path d="M228 316 L238 330 L246 316 Z M266 316 L274 330 L284 316 Z"/>' },
  monstrous: { kind: 'monstrous', name: 'Monstrous', sil: '<path d="M256 110 C350 110 400 180 400 260 C400 330 360 370 340 380 L170 380 C152 370 112 330 112 260 C112 180 162 110 256 110Z"/>' +
    '<path d="M180 370 C170 430 120 450 96 500 M222 376 C220 440 200 470 210 512 M290 376 C292 440 312 470 302 512 M332 370 C342 430 392 450 416 500" fill="none" stroke-width="22" stroke-linecap="round" style="stroke:currentColor"/>',
    cut: '<ellipse cx="256" cy="250" rx="66" ry="54"/>', glow: '<circle cx="256" cy="250" r="34"/>', pupil: '<ellipse cx="256" cy="250" rx="9" ry="26"/>' }
};

function mix(hex, to, t) {
  var a = parseInt(hex.slice(1), 16), b = parseInt(to.slice(1), 16);
  var r = Math.round(((a >> 16) & 255) * (1 - t) + ((b >> 16) & 255) * t), g = Math.round(((a >> 8) & 255) * (1 - t) + ((b >> 8) & 255) * t), bl = Math.round((a & 255) * (1 - t) + (b & 255) * t);
  return '#' + ((1 << 24) + (r << 16) + (g << 8) + bl).toString(16).slice(1);
}
function wrap(inner) { return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">' + inner + '</svg>\n'; }

function silhouette(id) {
  var f = F[id], c = KIND[f.kind][0], dark = mix(c, '#000000', 0.82), deep = mix(c, '#000000', 0.94), rim = mix(c, '#ffffff', 0.55), glow = mix(c, '#ffffff', 0.78);
  var g = '<defs><radialGradient id="bg-' + id + '" cx="50%" cy="38%" r="70%"><stop offset="0" stop-color="' + mix(c, '#ffffff', 0.32) + '"/><stop offset=".55" stop-color="' + c + '"/><stop offset="1" stop-color="' + mix(c, '#000000', 0.55) + '"/></radialGradient></defs>';
  var shapes = (f.wings ? '<g fill="' + mix(c, '#000000', 0.6) + '" opacity=".85">' + f.wings + '</g>' : '') + f.sil;
  return wrap(g + '<rect width="512" height="512" fill="url(#bg-' + id + ')"/>' +
    '<g fill="' + rim + '" color="' + rim + '" transform="translate(-5 -4)">' + shapes + '</g>' +
    '<g fill="' + dark + '" color="' + dark + '">' + shapes + '</g>' +
    (f.cut ? '<g fill="' + deep + '" stroke="' + deep + '">' + f.cut + '</g>' : '') +
    (f.glow ? '<g fill="' + glow + '" stroke="' + glow + '">' + f.glow + '</g>' : '') +
    (f.pupil ? '<g fill="' + deep + '">' + f.pupil + '</g>' : ''));
}

const out = join(dirname(fileURLToPath(import.meta.url)), '..', 'static', 'img', 'standins');
mkdirSync(out, { recursive: true });
for (const id of Object.keys(F)) writeFileSync(join(out, id + '.svg'), silhouette(id));
console.log('wrote ' + Object.keys(F).length + ' stand-ins to ' + out);
