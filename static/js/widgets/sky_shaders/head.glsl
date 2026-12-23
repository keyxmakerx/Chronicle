/* What every layer shares: the pane, the light, and the baked sky. Layers write linear light, premultiplied, into a
   half-float picture; an alpha of 0 adds light, 1 covers. */
precision highp float; precision highp int; precision highp sampler2D;
in vec2 vP;
out vec4 o;
uniform vec4 uP;        /* pane width, height, horizon y, zenith y (CSS px) */
uniform float uT;       /* seconds */
uniform float uPx;      /* CSS px per drawn pixel */
uniform vec4 uSunDir;   /* azimuth from the view's middle, height (rad), exposure, how far night has come */
uniform vec3 uSunL;     /* sunlight on the ground, exposed */
uniform vec3 uSunHi;    /* sunlight at cloud height: it lingers there after the ground has lost it */
uniform vec3 uSkyAmb;   /* light from the whole sky */
uniform vec3 uMoonL;    /* moonlight */
uniform vec4 uMoonD;    /* the brightest moon: x, y (CSS px), strength, how much it is a blood moon */
uniform vec4 uWx;       /* cloud, storm darkness, fog, wind */
uniform vec4 uSun;      /* x, y, radius (CSS px), height (degrees) */
uniform vec4 uFlash;    /* lightning: x, y, strength, 0 */
uniform vec4 uFire;     /* a fire on the land: x, y, strength, spread (CSS px) */
uniform vec3 uFireC;
uniform sampler2D uSky;   /* the baked sky: across the pane, and up from -.1 to 1.2 of the horizon-to-zenith height */
uniform sampler2D uNoise; /* a small tile: R rain, G snow, B hail, A smooth noise */
const float PI = 3.14159265;
const float TAU = 6.2831853;
float luma(vec3 c){ return dot(c, vec3(.2126, .7152, .0722)); }
float sat(float x){ return clamp(x, 0.0, 1.0); }
vec3 lin(vec3 c){ return c * (c * (c * .305306011 + .682171111) + .012522878); }
float skyV(float y){ return (uP.z - y) / (uP.z - uP.w); }
vec3 skyAt(vec2 p){ return texture(uSky, vec2(p.x / uP.x, clamp((skyV(p.y) + .1) / 1.3, .09, 1.0))).rgb; }
/* The horizon's colour toward x: what distance fades into. */
vec3 hazeAt(float x){ return texture(uSky, vec2(x / uP.x, .03)).rgb; }
float n2(vec2 q){ return texture(uNoise, q).a; }
