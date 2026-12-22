/**
 * map_hex_art.js -- the Detailed and Realistic terrain art of the hex layer.
 *
 * map_hexes.js draws the layer; this file only knows how one hex of a terrain
 * looks. The drawing code is the approved design's own, kept shape for shape
 * and colour for colour, so the hexes look the way they were signed off.
 *
 * Detailed is vector art: a shaded hex and a few trees, peaks, dunes or reeds
 * scattered from a seed (detailedArt returns SVG markup). Realistic turns each
 * hex into a small raised model: a height map of tree canopies, peaks, roofs and
 * water, lit by a low sun with cast shadows and soft occlusion, cut into a tile
 * whose front edges show earth (iso3 paints it on a canvas). Each terrain has
 * twelve pieces that Mix draws from, plus a few picked by hand only (PIECES,
 * grouped into PFOLD folders for the picker); a hex with no piece ("Mix") gets
 * a stable one from its position (pieceOf), so a painted area never repeats
 * and never changes on a redraw.
 *
 * A Realistic tile is drawn from (terrain, piece, which lower edges show), not
 * from the hex's position, so the viewer can paint it once per zoom bucket and
 * stamp it on every hex that matches (see TileCache). The pure parts are exported
 * for test/js/map_hexes.test.mjs.
 */
(function () {
  'use strict';

  // The palette colours, the same as the Simple art's (map_hexes.js TERRAINS).
  var TER_COLOR = {
    plains: '#c9d58a', forest: '#5f8f4a', hills: '#b8a46a', mountain: '#8d8478', water: '#6f9fc0',
    swamp: '#6f7d55', desert: '#e3cc8c', snow: '#e8eef2', town: '#c4a27a', road: '#a0805a',
    jungle: '#3f8f6a', farmland: '#d6c463', scrub: '#b3a771', badlands: '#cf8f63', waste: '#7a6f6a',
    volcanic: '#8c4638', coast: '#bfe0cf', deep: '#3d5f92', ice: '#bfe1ee', cavern: '#5a5470'
  };

  // Each hex's art is seeded from a string: the same scatter every time it is
  // drawn, but no two seeds alike.
  function rng(s){var h=2166136261;for(var i=0;i<s.length;i++){h^=s.charCodeAt(i);h=Math.imul(h,16777619)}return function(){h^=h<<13;h^=h>>>17;h^=h<<5;return ((h>>>0)%10007)/10007}}
  function T(x,y,s){return ' transform="translate('+x.toFixed(1)+' '+y.toFixed(1)+') scale('+s.toFixed(3)+')"'}
  function hexPath(cx,cy,r){var d='';for(var i=0;i<6;i++){var a=Math.PI/3*i-Math.PI/2;d+=(i?'L':'M')+(cx+r*Math.cos(a)).toFixed(1)+' '+(cy+r*Math.sin(a)).toFixed(1)}return d+'Z'}

  // ---- Detailed: vector sprites ----

  var ART={
    conifer:function(x,y,s,snow){return '<g'+T(x,y,s)+'><ellipse cx="1.5" cy=".6" rx="6.5" ry="2" fill="#000" opacity=".2"/><rect x="-1" y="-3" width="2" height="3.6" fill="#5b3f24"/><path d="M0-17L-6-7h3L-7 0h14L3-7h3z" fill="#2c5527"/><path d="M0-17L-6-7h3L-7 0h7z" fill="#4c8739"/>'
      +(snow?'<path d="M0-17L-3-12l1.6-.4L0-10.2l1.4-1.4 1.6.4z" fill="#fff"/><path d="M-6.4-.4l2-1.6 2 1 2-1.2 2 1.2 2-1 2.4 1.6z" fill="#f4f8fb"/>':'')+'</g>'},
    oak:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse cx="1.5" cy=".6" rx="7" ry="2.2" fill="#000" opacity=".2"/><rect x="-1" y="-5" width="2" height="5.6" fill="#5b3f24"/><circle cx="-3.2" cy="-8" r="4.6" fill="#3a6a2f"/><circle cx="3.2" cy="-8" r="4.6" fill="#2c5527"/><circle cx="0" cy="-12" r="5.2" fill="#4c8739"/><circle cx="-1.9" cy="-13.6" r="2.3" fill="#80b45f" opacity=".9"/></g>'},
    peak:function(x,y,s,snow){return '<g'+T(x,y,s)+'><ellipse cx="3" cy=".6" rx="14" ry="2.6" fill="#000" opacity=".16"/><path d="M-12 0L-2-20L2 0z" fill="#a69d8f"/><path d="M-2-20L12 0H2z" fill="#6b6359"/>'
      +(snow!==false?'<path d="M-2-20L-6.2-12.5-4-13.3-2.6-11.4-.6-13.2.4-12z" fill="#fff"/><path d="M-2-20L.4-12 2-13 4-11.3z" fill="#d6e0e6"/>':'')
      +'<path d="M-12 0L-2-20L12 0" fill="none" stroke="#3f3a33" stroke-width=".8" stroke-linejoin="round"/></g>'},
    hill:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse cx="1" cy=".6" rx="12.5" ry="2.4" fill="#000" opacity=".15"/><path d="M-12 0Q-6-13 0-11Q7-9 12 0z" fill="#ad9758"/><path d="M-12 0Q-6-13 0-11Q-3-6-2 0z" fill="#cfba7a"/><path d="M-12 0Q-6-13 0-11Q7-9 12 0" fill="none" stroke="#6e5f35" stroke-width=".8"/><path d="M-6-4l-1-2M-3-6v-2M3-5l1-2M6-3l1-2" stroke="#5f7030" stroke-width=".8" stroke-linecap="round"/></g>'},
    wave:function(x,y,s){return '<g'+T(x,y,s)+'><path d="M-7 1.2q1.75-2.5 3.5 0t3.5 0t3.5 0t3.5 0" fill="none" stroke="#2f5f82" stroke-width="1.1" stroke-linecap="round" opacity=".45"/><path d="M-7 0q1.75-2.5 3.5 0t3.5 0t3.5 0t3.5 0" fill="none" stroke="#eef7fc" stroke-width="1.2" stroke-linecap="round" opacity=".9"/></g>'},
    reed:function(x,y,s){return '<g'+T(x,y,s)+'><path d="M0 0L-1-10M0 0L2-8M0 0L-3-6M0 0L3.5-4" stroke="#44532d" stroke-width=".9" stroke-linecap="round" fill="none"/><ellipse cx="-1.1" cy="-11" rx="1.1" ry="2.3" fill="#6b4a2a"/><ellipse cx="2.1" cy="-8.8" rx=".9" ry="1.9" fill="#7a5632"/></g>'},
    puddle:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse rx="7.5" ry="3.1" fill="#58777e"/><ellipse rx="7.5" ry="3.1" fill="none" stroke="#3a5544" stroke-width=".7"/><path d="M-4.5-.8h3.4M1.5.6h2" stroke="#d4e7ea" stroke-width=".8" stroke-linecap="round"/></g>'},
    dune:function(x,y,s){return '<g'+T(x,y,s)+'><path d="M-12 0Q-4-9 4-6Q9-4 12 0z" fill="#ecd69b"/><path d="M4-6Q9-4 12 0H2Q4.5-3 4-6z" fill="#c8a862"/><path d="M-12 0Q-4-9 4-6" fill="none" stroke="#a5874a" stroke-width=".7"/><path d="M-7-2.5q3-1.6 6-1.2" stroke="#fff4d2" stroke-width=".7" fill="none" stroke-linecap="round"/></g>'},
    tuft:function(x,y,s){return '<path'+T(x,y,s)+' d="M-2 0L-3.2-4M0 0V-5.2M2 0L3.2-4" stroke="#5a7530" stroke-width="1" stroke-linecap="round" fill="none"/>'},
    flower:function(x,y,s,c){return '<g'+T(x,y,s)+'><circle r="1.3" fill="'+c+'"/><circle r=".5" fill="#a0702a"/></g>'},
    drift:function(x,y,s){return '<g'+T(x,y,s)+'><path d="M-10 0Q-4-6 2-3Q7-5 10 0z" fill="#fff"/><path d="M-10 0Q-4-6 2-3Q7-5 10 0" fill="none" stroke="#9db4c5" stroke-width=".8"/><path d="M-1-1.5q3-1.5 6-.6" stroke="#c6d6e1" stroke-width=".7" fill="none"/></g>'},
    rock:function(x,y,s){return '<g'+T(x,y,s)+'><path d="M-4.5 0L-3.2-3.4L0-4.4L3.4-2.4L4.5 0z" fill="#857b6d"/><path d="M-4.5 0L-3.2-3.4L0-4.4L-.8 0z" fill="#aea494"/></g>'},
    palm:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse cx="1.5" cy=".6" rx="6" ry="1.9" fill="#000" opacity=".2"/><path d="M0 0Q1.6-7-.6-13.5" fill="none" stroke="#6b4a2a" stroke-width="1.8" stroke-linecap="round"/><path d="M-.6-13.5q-5-3.4-8.6.8M-.6-13.5q5-3.4 8.6.8M-.6-13.5q-3.4-5-7-4.4M-.6-13.5q3.4-5 7.4-4" fill="none" stroke="#1f6b3a" stroke-width="2.1" stroke-linecap="round"/><path d="M-.6-13.5q-4.4-2-7 1.4M-.6-13.5q.6-4.6 2.4-6" fill="none" stroke="#4ea85a" stroke-width="1.5" stroke-linecap="round"/></g>'},
    jtree:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse cx="1.5" cy=".6" rx="8" ry="2.3" fill="#000" opacity=".22"/><rect x="-1.1" y="-6" width="2.2" height="6.6" fill="#4d3520"/><circle cx="-4.4" cy="-8.4" r="5" fill="#1f6b46"/><circle cx="4.2" cy="-8" r="5.2" fill="#175a3c"/><circle cx="0" cy="-13" r="6" fill="#2f8f55"/><circle cx="-2.2" cy="-15" r="2.6" fill="#6cc27a" opacity=".9"/><path d="M4.4-4.6v3.4M-5-4.6v2.6" stroke="#175a3c" stroke-width=".9" stroke-linecap="round"/></g>'},
    plot:function(x,y,s,c,d){return '<g'+T(x,y,s)+'><path d="M-10 2L-3-5L10-2L3 5z" fill="'+c+'" stroke="'+d+'" stroke-width=".8" stroke-linejoin="round"/><path d="M-6.5 3.2L.5-3.8M-3 4.1L4-2.9M.4 4.7L7.2-2.4" stroke="'+d+'" stroke-width=".7" opacity=".7"/></g>'},
    barn:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse cx="1" cy=".6" rx="6.5" ry="1.8" fill="#000" opacity=".18"/><path d="M-5 0V-5l5-4 5 4V0z" fill="#b9523c" stroke="#5e241a" stroke-width=".8" stroke-linejoin="round"/><path d="M-6-4.6L0-9.6L6-4.6" fill="none" stroke="#5e241a" stroke-width="1.6" stroke-linejoin="round"/><rect x="-1.5" y="-3.4" width="3" height="3.4" fill="#5e241a"/></g>'},
    bush:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse cx="1" cy=".5" rx="5.6" ry="1.6" fill="#000" opacity=".16"/><circle cx="-2.4" cy="-2.6" r="3.2" fill="#6c783b"/><circle cx="2.2" cy="-3" r="3.6" fill="#7f8a45"/><circle cx="-.2" cy="-4.6" r="2.3" fill="#a3ab63"/></g>'},
    acacia:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse cx="1.5" cy=".6" rx="8" ry="2" fill="#000" opacity=".18"/><path d="M0 0V-6M0-5L-4.5-9M0-5.6L4.5-9.4" fill="none" stroke="#6b4a2a" stroke-width="1.4" stroke-linecap="round"/><ellipse cx="0" cy="-11" rx="9" ry="3.4" fill="#6f8140"/><ellipse cx="-2" cy="-12" rx="5.4" ry="1.7" fill="#9fb062"/></g>'},
    mesa:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse cx="2" cy=".6" rx="13" ry="2.4" fill="#000" opacity=".16"/><path d="M-12 0L-8-11H8L12 0z" fill="#b06a47"/><path d="M-12 0L-8-11H-1L-3 0z" fill="#dc9a6c"/><path d="M-9.8-6H9.8M-10.9-3H10.9" stroke="#7a4129" stroke-width=".7" opacity=".7"/><path d="M-12 0L-8-11H8L12 0" fill="none" stroke="#5e3220" stroke-width=".8" stroke-linejoin="round"/></g>'},
    hoodoo:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse cx="1" cy=".5" rx="4.6" ry="1.4" fill="#000" opacity=".18"/><path d="M-2.6 0L-1.8-9L-3-11.5Q0-15.5 3-11.5L1.8-9L2.6 0z" fill="#b06a47"/><path d="M-2.6 0L-1.8-9L-3-11.5Q-1.4-14 0-14.4L-.4 0z" fill="#dc9a6c"/><path d="M-2.2-4.6H2.2" stroke="#7a4129" stroke-width=".7"/></g>'},
    snag:function(x,y,s,c){return '<g'+T(x,y,s)+'><ellipse cx="1.5" cy=".5" rx="5" ry="1.5" fill="#000" opacity=".16"/><path d="M0 0V-13M0-6L-4.6-10.4M0-8.4L4.4-12.6M0-3.6L3.6-6.2" fill="none" stroke="'+(c||'#4a403a')+'" stroke-width="1.5" stroke-linecap="round"/></g>'},
    rubble:function(x,y,s){return '<g'+T(x,y,s)+'><path d="M-5 0V-3h4V0zM0 0V-4.6h3.4V0z" fill="#8f8880"/><path d="M-5-3h4L-.2-3.8H-4.2zM0-4.6h3.4l.8-.8H.8z" fill="#bdb6ac"/><path d="M3.8 0l1.6-2 1.8 2z" fill="#746d66"/></g>'},
    crack:function(x,y,s,c){return '<path'+T(x,y,s)+' d="M-8 1L-4-1.4L-1.6 1L2-1.8L4.6.4L8-1.2M-1.6 1L-2.6 3.6M2-1.8L3-4" fill="none" stroke="'+c+'" stroke-width="1" stroke-linecap="round" stroke-linejoin="round"/>'},
    cone:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse cx="3" cy=".6" rx="14" ry="2.6" fill="#000" opacity=".2"/><path d="M-13 0L-4-16H4L13 0z" fill="#3c3131"/><path d="M-13 0L-4-16H0L-2 0z" fill="#6a5957"/><path d="M-4-16H4L2.6-12.6L1-14.2L-.6-11L-2.2-14z" fill="#ff8a2a"/><path d="M-.6-11Q-1.4-7-.2-3.6" fill="none" stroke="#ff8a2a" stroke-width="1.3" stroke-linecap="round"/><path d="M-13 0L-4-16H4L13 0" fill="none" stroke="#231a1a" stroke-width=".8" stroke-linejoin="round"/></g>'},
    lava:function(x,y,s){return '<g'+T(x,y,s)+'><path d="M-8 1L-4-1.4L-1.6 1L2-1.8L4.6.4L8-1.2" fill="none" stroke="#3a1a10" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/><path d="M-8 1L-4-1.4L-1.6 1L2-1.8L4.6.4L8-1.2" fill="none" stroke="#ff9a3a" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round"/></g>'},
    sand:function(x,y,s){return '<g'+T(x,y,s)+'><path d="M-12 0Q-5-8 3-5.4Q9-3.4 12 0z" fill="#f3e4b6"/><path d="M3-5.4Q9-3.4 12 0H1Q3.6-2.8 3-5.4z" fill="#d9c48c"/><path d="M-12 0Q-5-8 3-5.4" fill="none" stroke="#a5874a" stroke-width=".7"/><path d="M-12 1.6q2-1.9 4 0t4 0t4 0t4 0t4 0t4 0" fill="none" stroke="#fff" stroke-width="1.2" stroke-linecap="round" opacity=".95"/></g>'},
    swell:function(x,y,s){return '<g'+T(x,y,s)+'><path d="M-9 1.4q3-4.4 6 0t6 0t6 0" fill="none" stroke="#12294a" stroke-width="1.5" stroke-linecap="round" opacity=".55"/><path d="M-9 0q3-4.4 6 0t6 0t6 0" fill="none" stroke="#a9c8ea" stroke-width="1.2" stroke-linecap="round" opacity=".85"/></g>'},
    fluke:function(x,y,s){return '<g'+T(x,y,s)+'><path d="M0 2Q0-3-5.4-7.4Q-1.2-6.4 0-3.4Q1.2-6.4 5.4-7.4Q0-3 0 2z" fill="#1d3558"/><path d="M-4 2.6q2-1.8 4 0t4 0" fill="none" stroke="#dbe9f7" stroke-width="1.1" stroke-linecap="round"/></g>'},
    shard:function(x,y,s,a,b){return '<g'+T(x,y,s)+'><ellipse cx="1.5" cy=".5" rx="5" ry="1.4" fill="#000" opacity=".13"/><path d="M-4 0L-1-14L3.6 0z" fill="'+(b||'#7fb6d6')+'"/><path d="M-4 0L-1-14L-.2 0z" fill="'+(a||'#d3eefa')+'"/><path d="M-4 0L-1-14L3.6 0" fill="none" stroke="#3f6f8c" stroke-width=".7" stroke-linejoin="round" opacity=".7"/></g>'},
    spike:function(x,y,s){return '<g'+T(x,y,s)+'><ellipse cx="1.5" cy=".5" rx="5" ry="1.4" fill="#000" opacity=".25"/><path d="M-3.6 0Q-1.6-6-.6-13Q1.2-6 3.6 0z" fill="#4d4660"/><path d="M-3.6 0Q-1.6-6-.6-13L-.2 0z" fill="#8a829c"/></g>'},
    shroom:function(x,y,s,c){return '<g'+T(x,y,s)+'><circle cx="0" cy="-5" r="6" fill="'+c+'" opacity=".22"/><rect x="-1" y="-5" width="2" height="5" fill="#d8d0e0"/><path d="M-4.6-4.4Q0-11 4.6-4.4z" fill="'+c+'"/><circle cx="-1.4" cy="-6.4" r=".8" fill="#fff" opacity=".8"/></g>'}
  };
  // A place in Detailed art is the Simple icon, a little larger.
  var TOWN_ICON='<path d="M-9 6V0l4-4 4 4v6z" fill="#d8c7a2" stroke="#6b5233" stroke-width="1"/><path d="M-10 0.5l5-5.5 5 5.5" fill="none" stroke="#9b4a32" stroke-width="2" stroke-linejoin="round"/><path d="M1 6V-2l4-4.5 4 4.5v8z" fill="#e6d8b8" stroke="#6b5233" stroke-width="1"/><path d="M0-1.5l5-5.5 5 5.5" fill="none" stroke="#7a3f2c" stroke-width="2" stroke-linejoin="round"/>';
  function mix(hex,w,amt){var a=parseInt(hex.slice(1),16),b=parseInt(w.slice(1),16);function c(sh){return Math.round(((a>>sh)&255)*(1-amt)+((b>>sh)&255)*amt)}return 'rgb('+c(16)+','+c(8)+','+c(0)+')'}

  // detailedDefs is the shading every Detailed hex is filled with, one
  // gradient per terrain; detailedArt refers to them by uid.
  function detailedDefs(uid){var d='';Object.keys(TER_COLOR).forEach(function(t){var c=TER_COLOR[t];d+='<radialGradient id="'+uid+'g'+t+'" cx="50%" cy="38%" r="70%"><stop offset="0" stop-color="'+mix(c,'#ffffff',.25)+'" stop-opacity=".5"/><stop offset="1" stop-color="'+mix(c,'#000000',.08)+'" stop-opacity=".66"/></radialGradient>'});return d}

  // DETAILED_VARIANTS is how many seeds a terrain's Detailed art is drawn from;
  // each hex takes one by its position, so neighbours differ and a seed can be
  // painted once and reused for every hex that has it.
  var DETAILED_VARIANTS = 12;
  function detailedSeed(t,v){return 'd'+t+v}

  /* Scatter points inside a hex, keeping them apart so trees and reeds don't pile on top of each other. */
  function scatter(R,cx,cy,r,n,gap){var out=[],tries=0;while(out.length<n&&tries<n*30){tries++;var a=R()*Math.PI*2,d=Math.sqrt(R())*r*.56;var x=cx+Math.cos(a)*d,y=cy+Math.sin(a)*d*.86+r*.14;
      if(out.every(function(p){return Math.hypot(p[0]-x,p[1]-y)>r*gap}))out.push([x,y])}return out.sort(function(a,b){return a[1]-b[1]})}
  function detailedArt(t,cx,cy,r,seed,uid){var s=r/26,R=rng(seed),o='',path=hexPath(cx,cy,r);
    o+='<path d="'+path+'" fill="url(#'+uid+'g'+t+')"/><path d="'+hexPath(cx,cy,r-1.2*s)+'" fill="none" stroke="'+mix(TER_COLOR[t],'#000000',.35)+'" stroke-opacity=".35" stroke-width="'+(1.4*s)+'"/>';
    var P;
    if(t==='forest'){P=scatter(R,cx,cy,r,7,.27);P.forEach(function(p){o+=R()<.6?ART.conifer(p[0],p[1],s*(.8+R()*.35)):ART.oak(p[0],p[1],s*(.78+R()*.3))})}
    else if(t==='mountain'){var j=(R()-.5)*.16*r;o+=ART.peak(cx-.4*r,cy+.2*r,s*.8,R()<.5)+ART.peak(cx+.4*r,cy+.28*r,s*.74,false)+ART.peak(cx+j,cy+.46*r,s*1.38)}
    else if(t==='hills'){P=scatter(R,cx,cy,r,3,.45);P.forEach(function(p){o+=ART.hill(p[0],p[1],s*(.75+R()*.3))})}
    else if(t==='water'){P=scatter(R,cx,cy,r,4,.3);P.forEach(function(p){o+=ART.wave(p[0],p[1]-r*.12,s*(.85+R()*.3))})}
    else if(t==='swamp'){scatter(R,cx,cy,r,2,.45).forEach(function(p){o+=ART.puddle(p[0],p[1]-r*.08,s*(.8+R()*.3))});scatter(R,cx,cy,r,5,.18).forEach(function(p){o+=ART.reed(p[0],p[1],s*(.8+R()*.35))})}
    else if(t==='desert'){scatter(R,cx,cy,r,3,.4).forEach(function(p,i){o+=i===2&&R()<.6?ART.rock(p[0],p[1],s):ART.dune(p[0],p[1],s*(.75+R()*.3))})}
    else if(t==='snow'){scatter(R,cx,cy,r,3,.36).forEach(function(p,i){o+=i===1?ART.conifer(p[0],p[1],s*.9,true):ART.drift(p[0],p[1],s*(.75+R()*.3))})}
    else if(t==='town')o+='<g'+T(cx,cy+r*.08,s*1.25)+'>'+TOWN_ICON+'</g>';
    else if(t==='plains'){scatter(R,cx,cy,r,7,.2).forEach(function(p,i){o+=i%3===2?ART.flower(p[0],p[1]-r*.05,s,R()<.5?'#f6e27a':'#fbfbf4'):ART.tuft(p[0],p[1],s*(.85+R()*.3))})}
    else if(t==='jungle'){scatter(R,cx,cy,r,7,.27).forEach(function(p){o+=R()<.62?ART.jtree(p[0],p[1],s*(.82+R()*.3)):ART.palm(p[0],p[1],s*(.85+R()*.3))})}
    else if(t==='farmland'){var FP=[['#d8c05a','#8a7526'],['#9db552','#566b26'],['#b98f5a','#6e4d2a'],['#e3d27c','#93802f']];scatter(R,cx,cy,r,4,.42).forEach(function(p,i){o+=i===3?ART.barn(p[0],p[1],s*.95):ART.plot(p[0],p[1]-r*.06,s*(1+R()*.15),FP[(i+Math.floor(R()*4))%4][0],FP[(i+Math.floor(R()*4))%4][1])})}
    else if(t==='scrub'){scatter(R,cx,cy,r,7,.21).forEach(function(p,i){o+=i===3||i===6?ART.acacia(p[0],p[1],s*(.8+R()*.25)):i%3===1?ART.tuft(p[0],p[1],s*(.85+R()*.3)):ART.bush(p[0],p[1],s*(.8+R()*.35))})}
    else if(t==='badlands'){o+=ART.mesa(cx-.12*r,cy+.02*r,s*1.05);scatter(R,cx,cy+.3*r,r*.9,3,.34).forEach(function(p,i){o+=i===2?ART.rock(p[0],p[1],s):ART.hoodoo(p[0],p[1],s*(.8+R()*.35))})}
    else if(t==='waste'){scatter(R,cx,cy,r,2,.5).forEach(function(p){o+=ART.crack(p[0],p[1]-r*.1,s*(1+R()*.3),'#3b3532')});scatter(R,cx,cy,r,5,.26).forEach(function(p,i){o+=i%2?ART.rubble(p[0],p[1],s*(.8+R()*.3)):ART.snag(p[0],p[1],s*(.8+R()*.35))})}
    else if(t==='volcanic'){o+=ART.cone(cx+(R()-.5)*.14*r,cy+.12*r,s*1.12);scatter(R,cx,cy+.42*r,r*.8,3,.3).forEach(function(p,i){o+=i===2?ART.snag(p[0],p[1],s*.7,'#2b2222'):ART.lava(p[0],p[1],s*(.8+R()*.3))})}
    else if(t==='coast'){var cs2=scatter(R,cx,cy-.2*r,r*.8,2,.5);cs2.forEach(function(p,i){o+=ART.sand(p[0],p[1],s*(1+R()*.2));if(i===0)o+=R()<.6?ART.palm(p[0]-r*.1,p[1]-r*.06,s*.8):ART.rock(p[0]+r*.1,p[1]-r*.08,s)});scatter(R,cx,cy+.42*r,r*.8,2,.4).forEach(function(p){o+=ART.wave(p[0],p[1],s*(.85+R()*.3))})}
    else if(t==='deep'){scatter(R,cx,cy,r,4,.34).forEach(function(p,i){o+=i===1&&R()<.4?ART.fluke(p[0],p[1],s):ART.swell(p[0],p[1]-r*.1,s*(.9+R()*.3))})}
    else if(t==='ice'){scatter(R,cx,cy,r,2,.5).forEach(function(p){o+=ART.crack(p[0],p[1]-r*.1,s*(1+R()*.3),'#6f9fbd')});scatter(R,cx,cy,r,4,.3).forEach(function(p){o+=ART.shard(p[0],p[1],s*(.7+R()*.5))})}
    else if(t==='cavern'){scatter(R,cx,cy,r,6,.24).forEach(function(p,i){o+=i%3===1?ART.shroom(p[0],p[1],s*(.8+R()*.4),R()<.5?'#7fe0d0':'#b58cf0'):i===5?ART.shard(p[0],p[1],s*.75,'#e0c8ff','#9a6fe0'):ART.spike(p[0],p[1],s*(.8+R()*.5))})}
    return o}

  // ---- Realistic: noise, height and colour per terrain ----

  function hsh(x,y,s){var h=(Math.imul(x,374761393)+Math.imul(y,668265263)+Math.imul(s,1442695041))|0;h=Math.imul(h^(h>>>13),1274126177);return ((h^(h>>>16))>>>0)/4294967296}
  function vnoise(x,y,s){var xi=Math.floor(x),yi=Math.floor(y),xf=x-xi,yf=y-yi,u=xf*xf*(3-2*xf),v=yf*yf*(3-2*yf),a=hsh(xi,yi,s),b=hsh(xi+1,yi,s),c=hsh(xi,yi+1,s),d=hsh(xi+1,yi+1,s);return a+(b-a)*u+(c-a)*v+(a-b-c+d)*u*v}
  function fbm(x,y,o,s){var t=0,a=.5,f=1,n=0;for(var i=0;i<o;i++){t+=a*vnoise(x*f,y*f,s+i*7);n+=a;a*=.5;f*=2.03}return t/n}
  function ridged(x,y,o,s){var t=0,a=.5,f=1,n=0;for(var i=0;i<o;i++){var v=1-Math.abs(vnoise(x*f,y*f,s+i*11)*2-1);t+=a*v*v;n+=a;a*=.5;f*=2.1}return t/n}
  function lerpC(a,b,t){return [a[0]+(b[0]-a[0])*t,a[1]+(b[1]-a[1])*t,a[2]+(b[2]-a[2])*t]}
  function ramp(st,t){t=Math.max(0,Math.min(1,t));for(var i=1;i<st.length;i++)if(t<=st[i][0]){var p=st[i-1],q=st[i];return lerpC(p[1],q[1],(t-p[0])/(q[0]-p[0]))}return st[st.length-1][1]}
  /* Worley (cell) noise: distance to the nearest scattered point. Used as packed domes for tree canopies and moss clumps. Returns [distance, cell id]. */
  function worley(x,y,s){var xi=Math.floor(x),yi=Math.floor(y),best=9,id=0;for(var j=-1;j<=1;j++)for(var i=-1;i<=1;i++){var cx=xi+i,cy=yi+j,px=cx+hsh(cx,cy,s),py=cy+hsh(cx,cy,s+1),d=(px-x)*(px-x)+(py-y)*(py-y);if(d<best){best=d;id=hsh(cx,cy,s+2)}}return [Math.sqrt(best),id]}
  function warp(x,y,s,a){return [x+(fbm(x/22,y/22,3,s)-.5)*a,y+(fbm(x/22+9,y/22+4,3,s+5)-.5)*a]}
  /* A dune field: crests of uneven height that wander and pinch out, each a long windward ramp ending in a sharp brink over a short slip face, with small dunes riding the ramps. The brink faces away from the sun, so the light breaks on it. Fills o with the height, how far up a slip face the point is, and how close it is to a brink. */
  var DUNE=[0,0,0];
  function dune(x,y,o){var w=fbm(x/36,y/36,3,31),q=fbm(x/15,y/15,2,32),amp=.2+.8*sstep(.3,.6,fbm(x/26+7,y/26,2,39)),u=(x*.8+y*.6)/15+w*2.4+(q-.5)*1.3,f=u-Math.floor(u),p,prof,slip=0,crest=0;
    if(f<.74){p=f/.74;prof=p*p*(1.5-.5*p);crest=sstep(.86,1,p)}else{p=(1-f)/.26;prof=Math.pow(p,1.35);slip=sstep(0,.3,p)}
    var u2=(x*.93+y*.37)/5.2+q*2.5+w*3,f2=u2-Math.floor(u2),p2=f2<.7?f2/.7:(1-f2)/.3;
    o[0]=prof*amp*.44+w*.42+p2*p2*.07*(1-slip)*(1.2-amp);o[1]=slip*amp;o[2]=crest*amp;return o}
  /* Each terrain gives a height (lit from the top left) and a colour. Heights use map coordinates, so the same terrain on neighbouring hexes is one continuous surface. */
  var RT={
    forest:{relief:9,h:function(x,y){var w=worley(x/2.6,y/2.6,81),c=Math.max(0,1-w[0]*1.25);return Math.sqrt(c)*.8+fbm(x/14,y/14,2,83)*.2},
      c:function(h,x,y){var w=worley(x/2.6,y/2.6,81),v=w[1],base=v<.33?[68,112,54]:v<.66?[90,126,58]:[58,100,64],gap=Math.min(1,w[0]*1.25);var c=lerpC(base,[30,50,28],gap*gap*.7);return lerpC(c,[98,118,58],fbm(x/30,y/30,2,85)*.25)}},
    mountain:{relief:15,h:function(x,y,d){var p=warp(x,y,11,10),c=Math.max(0,1-d*1.02);return ridged(p[0]/34,p[1]/34,5,11)*.34+fbm(x/8,y/8,3,5)*.06+c*c*(3-2*c)*.72},
      c:function(h,x,y){var sn=.8+fbm(x/6,y/6,2,3)*.08;if(h>sn)return lerpC([196,204,216],[226,230,236],Math.min(1,(h-sn)*6));return ramp([[0,[96,112,64]],[.18,[110,112,76]],[.36,[118,106,88]],[.58,[138,130,120]],[.72,[166,160,152]]],h)}},
    hills:{relief:20,h:function(x,y,d){var c=Math.max(0,1-d);return fbm(x/20,y/20,4,21)*.5+c*c*.45},
      c:function(h,x,y){var g=vnoise(x*1.2,y*.25,23)*.12;return ramp([[0,[92,118,52]],[.45,[126,140,64]],[.8,[160,152,84]],[1,[176,160,100]]],h+g-.06)}},
    plains:{relief:3,h:function(x,y){return fbm(x/12,y/12,4,61)*.7+vnoise(x*1.4,y*.3,62)*.3},
      c:function(h,x,y){var c=ramp([[0,[110,138,56]],[.55,[146,166,78]],[1,[182,186,104]]],h),sp=hsh(Math.floor(x*2),Math.floor(y*2),3);return sp>.985?[236,226,140]:sp>.975?[244,244,236]:c}},
    swamp:{relief:4,h:function(x,y){var p=warp(x,y,71,14),m=fbm(p[0]/16,p[1]/16,4,77);return m>.53?.2:.4+worley(x/1.8,y/1.8,79)[0]*-.25+fbm(x/6,y/6,2,73)*.2},
      c:function(h,x,y){var p=warp(x,y,71,14),m=fbm(p[0]/16,p[1]/16,4,77);if(m>.53){var c=ramp([[.53,[64,84,70]],[.62,[44,66,62]],[1,[36,56,58]]],m);var gl=fbm(x/5,y/9,2,75);return gl>.62?lerpC(c,[150,170,160],(gl-.62)*1.6):c}
        var e=Math.min(1,(.53-m)*10);return lerpC([58,66,40],ramp([[0,[76,86,46]],[1,[104,104,60]]],h),e)}},
    desert:{relief:2.5,h:function(x,y){return dune(x,y,DUNE)[0]},
      c:function(h,x,y){return ramp([[0,[204,158,98]],[.5,[222,180,116]],[1,[238,206,148]]],h+fbm(x/2,y/2,2,13)*.05)}},
    snow:{relief:10,h:function(x,y,d){var p=warp(x,y,41,8);return fbm(p[0]/20,p[1]/20,4,41)*.8+Math.max(0,1-d)*.2},c:function(h){return ramp([[0,[176,196,216]],[.5,[218,230,240]],[1,[250,252,254]]],h)}},
    water:{relief:1.2,h:function(x,y){return fbm(x/16,y/16,4,51)},
      c:function(h,x,y){var c=ramp([[0,[30,70,108]],[1,[70,122,160]]],h),rip=Math.sin((y+fbm(x/12,y/12,2,57)*20)/2.2);return rip>.95?lerpC(c,[214,232,244],(rip-.95)*9):c}}
  };

  // ---- Realistic (diorama tiles) ----

  var SUN=(function(){var l=[-.62,-.5,.6],n=Math.hypot(l[0],l[1],l[2]);return [l[0]/n,l[1]/n,l[2]/n]})();
  function sstep(a,b,x){var t=Math.max(0,Math.min(1,(x-a)/(b-a)));return t*t*(3-2*t)}
  var PIECES={
    forest:['Mixed woods','Pine forest','Oak grove','Birch wood','Autumn wood','Clearing','Old growth','Woodcutter’s camp','Forest stream','Fey wood','Blighted wood','Jungle','Forest shrine','Hunting lodge','Elf village','Forest ruins','Fey ring'],
    mountain:['Peaks','Great peak','Ridge','Volcano','Snowy massif','Red mesa','Mountain pass','Crags','Mountain lake','Mine','Glacier','Foothills','Mountain monastery','Dwarf gate','Eagle’s eyrie','Mountain fortress'],
    hills:['Rolling hills','Rocky hills','Terraced farms','Wooded hills','Standing stones','Barrow','Heather moor','Lone knoll','Sheep pasture','Quarry','Watchtower','Cliffs','Hill fort','Ruined keep','Hill village','Windmills','Rune circle'],
    plains:['Meadow','Wildflowers','Farmland','Wheat','Lone tree','Scattered trees','Boulders','Pond','Savanna','Crossroads','Farmstead','Camp','River bend','Stone bridge','Lakeside village','Caravan','Tournament field'],
    swamp:['Fen','Mangroves','Reed bed','Dead marsh','Lily ponds','Peat bog','Cypress swamp','Stilt hut','Sunken ruins','Toadstool mire','Wisp marsh','Island','Witch’s hut','Boardwalk','Bog village','Ferry crossing'],
    desert:['Dunes','Great dunes','Rocky desert','Oasis','Mesas','Salt flat','Cactus field','Canyon','Bones','Pyramid','Ruins','Nomad camp','Dry flats','Dry riverbed','Road and cairn','Mud-brick hamlet','City gate','Caravanserai','Oasis town','Fallen colossus','Rock-cut tomb','Salt mine','Stone arch','Date palm grove','Desert watchtower','Small village','Beacon tower','Wadi','Rock outcrop','Old well','Palm stand'],
    snow:['Snowfield','Snowy pines','Ice spikes','Frozen lake','Crevasses','Snowy hills','Tundra','Frost rocks','Snowed ruins','Igloo camp','Ice cave','Hot spring','Snowed village','Frozen river','Reindeer herd','Snow fort'],
    water:['Open water','Calm lake','Rough sea','Shallows','Reef','Sea rocks','Islet','Kelp','Whirlpool','Ice floes','Shipwreck','Sea stacks','Fishing boats','Island chapel','Merchant ship','Lighthouse islet'],
    town:['Hamlet','Village','Town','Walled city','Capital','Castle','Watchtower','Temple','Ruins','Port','Fort','Wizard’s tower','Market town','River town','Cathedral town','Mining town'],
    jungle:['Rainforest','Palm jungle','Bamboo grove','Giant trees','Jungle river','Vine thicket','Jungle clearing','Waterfall pool','Overgrown temple','Tree village','Flowering jungle','Jungle hills','Jungle gorge','River village','Ziggurat','Rope bridge'],
    farmland:['Patchwork fields','Wheat fields','Orchard','Vineyard','Pasture','Rice paddies','Ploughed fields','Mill','Farm village','Barns','Hedgerows','Harvest','Manor house','Lavender fields','Walled garden'],
    scrub:['Dry grass','Thornbrush','Savanna trees','Rocky scrub','Dry riverbed','Waterhole','Termite mounds','Tall grass','Red earth','Herders’ camp','Lone baobab','Burnt scrub','Trading post','Kopjes','Cattle drive'],
    badlands:['Broken ground','Hoodoos','Mesa','Deep canyon','Buttes','Striped hills','Dry gulch','Boulder field','Petrified forest','Cliff dwellings','Bone yard','Bandit hideout','Ghost town','Mine entrance','Canyon bridge'],
    waste:['Ash plain','Cracked earth','Dead trees','Rubble field','Tar pits','Battlefield','Bone field','Poison pools','Fallen city','Crater','Cursed ground','Scavenger camp','Ruined tower','Burned village','Necropolis','Arcane rift'],
    volcanic:['Lava field','Cinder cones','Lava river','Lava lake','Obsidian spires','Ash dunes','Steam vents','Caldera','Basalt columns','Sulphur springs','Burnt forest','Fire temple','Forge town','Dragon’s lair','Obsidian quarry','Fire giant fort'],
    coast:['Sandy beach','Rocky shore','Dunes','Sea cliffs','Tidal flats','Cove','Palm beach','Lagoon','Fishing village','Lighthouse','Wreck on the sand','River mouth','Smugglers’ cove','Sea fort','Harbour','Shipyard'],
    deep:['Deep water','Swells','Abyss','Maelstrom','Sea serpent','Icebergs','Kraken','Weed sea','Drowned spires','Ghost ship','Storm','Lonely rock','Pirate ship','Sea-beast bones','Sea battle'],
    ice:['Ice sheet','Pack ice','Ice ridges','Blue ice','Ice spires','Crevasses','Meltwater lakes','Ice cliffs','Frozen ship','Ice tower','Hunters’ camp','Giant’s bones','Ice-fishing camp','Mammoth herd','Ice palace'],
    cavern:['Cave floor','Stalagmites','Mushroom grove','Underground lake','Crystal cave','Chasm','Lava vein','Glowworm cave','Dwarven hall','Underground river','Bone pit','Dark city','Mine tracks','Spider lair','Fungus village','Treasure hoard','Crystal heart']};
  /* Mix: a stable piece per hex, so repainting the same hex keeps its look. */
  function pieceOf(t,seed,v){if(v!=null&&v>=0)return v;var h=2166136261;for(var i=0;i<seed.length;i++){h^=seed.charCodeAt(i);h=Math.imul(h,16777619)}return ((h>>>0)%997)%12}
  /* The gathered layout. MIX is what it draws from: for each terrain its everyday pieces, then the ones seen now and then; the rest of the first twelve are landmarks, and rare. */
  var MIX={forest:[[0,1,2,6],[3,4,5,8]],mountain:[[0,1,2,7],[11,4,6,8]],hills:[[0,1,3],[6,7,11]],plains:[[0,1,5],[4,6,7,8]],swamp:[[0,1,2,6],[3,4,5,11]],desert:[[0,1,2],[4,5,6]],snow:[[0,1,5,6],[3,7]],water:[[0,1],[3]],
    jungle:[[0,1,3,5],[2,4,6,10,11]],farmland:[[0,1,6,11],[2,3,4,5,10]],scrub:[[0,1,2,7],[3,8]],badlands:[[0,1,4,7],[2,5,6]],waste:[[0,1,2],[3,10]],volcanic:[[0,5,8],[1,4,6,10]],coast:[[0,1,2],[4,5,6]],deep:[[0,1],[2]],ice:[[0,1,3],[2,5,6]],cavern:[[0,1],[2,4,7]]};
  /* A take is the same piece with its trees and rocks set out another way, so few pieces do not look stamped. It travels in the piece number: take 1 of piece 3 is 103. */
  var TAKE=100,TAKES=2,LANDMARKS=.045;
  /* landPiece gives a hex of the gathered layout its piece from where it sits: each piece has its own slow noise over the map and the strongest wins, so neighbours tend to match. A terrain without a MIX keeps pieceOf's. */
  function landPiece(t,col,row){var M=MIX[t];if(!M)return pieceOf(t,col+','+row);
    var take=TAKE*Math.floor(hsh(col,row,903)*TAKES),i;
    if(hsh(col,row,901)<LANDMARKS){var L=[];for(i=0;i<12;i++)if(M[0].indexOf(i)<0&&M[1].indexOf(i)<0)L.push(i);if(L.length)return L[Math.floor(hsh(col,row,902)*L.length)]+take}
    var x=col+((row&1)?.5:0),y=row*.87,best=-9,out=0;
    M[0].concat(M[1]).forEach(function(q,k){var n=vnoise(x/3.4+q*17.3,y/3.4+q*5.1,911+q)*.8+.2*hsh(col*7+q,row,910)-(k<M[0].length?0:.2);if(n>best){best=n;out=q}});
    return out+take}
  /* Where two kinds of land meet, the later one here creeps over the earlier; water, beaches, rock and towns keep their straight edge. LAND_GROUND is the terrain whose first piece is the ground that creeps, where it is not the terrain's own (woods creep as grass, not as trees). */
  var LAND_ORDER=['desert','farmland','badlands','scrub','waste','plains','hills','swamp','forest','jungle','snow'],LAND_GROUND={forest:'plains',hills:'plains',jungle:'plains'};
  /* landOver says which of two terrains creeps over the other: 1 the first, -1 the second, 0 neither. */
  function landOver(a,b){var i=LAND_ORDER.indexOf(a),j=LAND_ORDER.indexOf(b);return i<0||j<0||i===j?0:i>j?1:-1}
  function landGround(t){return LAND_GROUND[t]||t}
  /* Scene for one piece: ground kind, landforms, water and roads, then objects. Everything is in hex units (centre 0,0, corner distance 1). */
  /* The centre line of a canyon piece's gorge. */
  var CANYON=[[-1,-.3],[-.3,.05],[.3,-.1],[1,.25]];
  function scene(t,v,R,ln){
    var G={gb:t==='town'?'plains':t,peaks:[],mounds:[],obs:[],water:[],roads:[],fields:[],wl:.012,wcol:[40,86,120],snowline:.52,rock:'grey',snowy:t==='snow',bank:t==='water'||t==='deep',up:.7,dirt:0,tint:null},O=G.obs;
    function P(n,gap,inset,ok){var o=[],tries=0;while(o.length<n&&tries<n*80){tries++;var a=R()*Math.PI*2,d=Math.sqrt(R())*inset,px=Math.cos(a)*d*.86,py=Math.sin(a)*d;if((!ok||ok(px,py))&&o.every(function(q){return Math.hypot(q[0]-px,q[1]-py)>gap}))o.push([px,py])}return o}
    function pick(a){return a[Math.floor(R()*a.length)]}
    var GREEN=[[80,122,50],[98,132,56],[66,108,44],[112,128,58]],PINE=[[38,78,46],[46,88,50],[34,70,52]];
    function con(p,s,col){O.push({k:'c',x:p[0],y:p[1],r:(.085+R()*.035)*s,b:.05*s,t:(.34+R()*.14)*s,c:col||pick(PINE)})}
    function oak(p,s,col,flat){var t2=(.26+R()*.08)*s;O.push({k:'o',x:p[0],y:p[1],r:(.11+R()*.045)*s,b:t2*(flat?.75:.42),t:t2,c:col||pick(GREEN)})}
    function rock(p,s,col){O.push({k:'r',x:p[0],y:p[1],r:(.045+R()*.03)*s,t:(.05+R()*.03)*s,c:col||[150,142,128]})}
    function stem(p,rad,top,col){O.push({k:'s',x:p[0],y:p[1],r:rad,t:top,c:col})}
    function house(p,w,d,hg,roof,ang,rc,wc){O.push({k:'h',x:p[0],y:p[1],w:w,d:d,t:hg,rf:roof,a:ang,ca:Math.cos(ang),sa:Math.sin(ang),r:Math.hypot(w,d)/2,c:rc,wc:wc||[214,200,170]})}
    function blk(p,w,d,hg,ang,col,wc){house(p,w,d,hg,0,ang,col,wc||col)}
    function tower(p,rad,hg,roof,rc,wc){O.push({k:'tw',x:p[0],y:p[1],r:rad,t:hg,rf:roof,c:roof?rc:wc,wc:wc})}
    function wall(a,b,th,hg,wc){O.push({k:'w',x:(a[0]+b[0])/2,y:(a[1]+b[1])/2,ax:a[0],ay:a[1],bx:b[0],by:b[1],th:th,t:hg,r:Math.hypot(b[0]-a[0],b[1]-a[1])/2+th,c:wc,wc:wc})}
    function ring(n,rad,th,hg,wc,tw,gap){var pts=[];for(var i=0;i<n;i++){var a=Math.PI*2*i/n+Math.PI/n;pts.push([Math.cos(a)*rad,Math.sin(a)*rad*.95])}for(i=0;i<n;i++){if(gap===i)continue;wall(pts[i],pts[(i+1)%n],th,hg,wc)}if(tw)pts.forEach(function(q){tower(q,th*1.5,hg*1.5,tw.rf||0,tw.rc,wc)})}
    function tent(p,rad,top,col){O.push({k:'tn',x:p[0],y:p[1],r:rad,t:top,c:col})}
    function pyr(p,s,hg,col){O.push({k:'py',x:p[0],y:p[1],w:s,t:hg,r:s*.72,c:col})}
    function mush(p,rad,top,col){O.push({k:'m',x:p[0],y:p[1],r:rad,t:top,c:col,wc:[224,214,190]})}
    function glow(p,rad,col){O.push({k:'g',x:p[0],y:p[1],r:rad,t:.02,c:col})}
    function pond(p,rad,wob){G.water.push({x:p[0],y:p[1],r:rad,wob:wob==null?.25:wob})}
    function river(pts,wd){G.water.push({line:pts,w:wd})}
    function road(pts,wd,col){G.roads.push({line:pts,w:wd,c:col||[150,124,88]})}
    function field(p,w,d,ang,cols,wet){G.fields.push({x:p[0],y:p[1],w:w,d:d,ca:Math.cos(ang),sa:Math.sin(ang),cols:cols,wet:wet})}
    function peak(x,y,rad,a){G.peaks.push({x:x,y:y,r:rad,a:a})}
    function mound(x,y,a,s,sy){G.mounds.push({x:x,y:y,a:a,s:s,sy:sy||s})}
    /* A smooth cone of rock or, glossy, of ice or crystal; a tree with a bare trunk; a low bush. */
    function spire(p,rad,top,col){O.push({k:'c',x:p[0],y:p[1],r:rad,b:0,t:top,c:col,sp:1})}
    function shard(p,rad,top,col){O.push({k:'c',x:p[0],y:p[1],r:rad,b:0,t:top,c:col||[150,200,230],ice:1})}
    function palm(p,s,col){O.push({k:'pm',x:p[0],y:p[1],r:.1*s,t:(.2+R()*.1)*s,c:col||pick([[70,150,60],[90,160,60],[50,130,70]]),wc:[44,92,48]})}
    function bush(p,s,col){O.push({k:'o',x:p[0],y:p[1],r:(.04+R()*.02)*s,b:.01,t:(.05+R()*.02)*s,c:col})}
    /* A faceted boulder: a few flat sides under a tilted top, so the sun picks out planes and it reads as stone, not a dome. z lifts it onto whatever it is stacked on. */
    function boulder(p,s,col,z){var n=5+Math.floor(R()*3),f=[],a0=R()*6.28,rad=(.05+R()*.03)*s;for(var i=0;i<n;i++){var a=a0+(i+R()*.6)/n*6.28;f.push([Math.cos(a),Math.sin(a),.72+R()*.28])}
      O.push({k:'bd',x:p[0],y:p[1],r:rad,t:rad*(.75+R()*.5),f:f,tx:(R()-.5)*.5,ty:(R()-.5)*.5,z:z||0,c:col||pick(STONE)})}
    var STONE=[[160,136,108],[176,150,116],[138,114,92],[186,162,128],[150,112,84]];
    /* A flat-roofed mud-brick house: a parapet round the roof, and a door, windows and hangings on the wall that faces the viewer. o: z, cren, door [along, width, height, arched], win [along...], ban [along, half width, low, high, colour], rock (bare stone with no courses or parapet, for a cave mouth). */
    function mud(p,w,d,hg,ang,col,o){o=o||{};var wc=col||pick(MUDC);O.push({k:'mb',x:p[0],y:p[1],w:w,d:d,t:hg,a:ang,ca:Math.cos(ang),sa:Math.sin(ang),r:Math.hypot(w,d)/2,c:[wc[0]*1.07,wc[1]*1.07,wc[2]*1.06],wc:wc,z:o.z||0,cren:o.cren||0,door:o.door,win:o.win,ban:o.ban,rk:o.rock})}
    var MUDC=[[204,166,118],[214,180,134],[190,150,104],[222,194,150],[198,158,122]];
    function dome(p,rad,z,col,under){O.push({k:'dm',x:p[0],y:p[1],r:rad,t:rad*.8,z:z,c:col,wc:under||col})}
    /* A cloth shade on poles, striped across; the dark underside reads as the shade it throws. */
    function awning(p,w,d,hg,ang,c1,c2,z){O.push({k:'aw',x:p[0],y:p[1],w:w,d:d,t:hg,ca:Math.cos(ang),sa:Math.sin(ang),r:Math.hypot(w,d)/2,c:c1,c2:c2||c1,z:z||0,wc:z?c1:[58,42,32]})}
    var CLOTH=[[[176,56,44],[232,214,180]],[[52,84,132],[226,214,188]],[[196,136,48],[236,222,190]],[[124,58,96],[226,206,176]],[[46,120,112],[232,220,190]]];
    function palm2(p,s){O.push({k:'pm',x:p[0],y:p[1],r:.12*s,t:(.2+R()*.08)*s,c:pick([[84,142,62],[104,150,60],[70,128,66]]),wc:[112,88,60],fr:1})}
    function acacia(p,s){O.push({k:'pm',x:p[0],y:p[1],r:.125*s,t:.2*s,c:pick([[118,128,70],[130,134,76],[106,120,68]]),wc:[104,82,60],fr:2})}
    function pole(p,hg,band,z){O.push({k:'s',x:p[0],y:p[1],r:.012,t:hg,c:[96,72,50],wc:[96,72,50],z:z||0,bn:band})}
    function track(pts,wd,col){G.roads.push({line:pts,w:wd,c:col||[188,152,108],tr:1})}
    function cactus(p,s){var hg=(.15+R()*.07)*s,sd=R()<.5?1:-1,col=pick([[86,128,64],[98,138,70],[74,116,62]]);stem(p,.026*s,hg,col);stem([p[0]+sd*.045*s,p[1]+.004],.018*s,hg*(.55+R()*.2),col);if(R()<.6)stem([p[0]-sd*.042*s,p[1]+.004],.016*s,hg*(.4+R()*.2),col)}
    function ribs(x0,y0,n,gap,span,hi,col){for(var i=0;i<n;i++){var a=Math.sin(i/(n-1)*Math.PI);stem([x0+i*gap,y0-span],.022,hi*(.5+.5*a),col);stem([x0+i*gap,y0+span],.022,hi*(.5+.5*a),col)}}
    var ROOF=[[150,72,52],[120,64,48],[92,86,84],[164,96,58],[70,74,92]],PLASTER=[[222,208,178],[206,190,160],[196,176,146],[230,222,204]];
    function town(n,inset,gap,s,avoid){P(n,gap,inset,avoid).forEach(function(p){var ang=pick([0,Math.PI/2,.3,-.3,Math.PI/2+.3]);house(p,(.16+R()*.07)*s,(.11+R()*.04)*s,(.06+R()*.03)*s,(.05+R()*.02)*s,ang,pick(ROOF),pick(PLASTER))})}
    /* A floating slab: a deck, a bridge, a lintel, a sail. top is over the ground under it, or an absolute height with ab; n stripes it across in planks or courses; sl shades its face as cloth. */
    function slab(p,w,d,top,thk,ang,c1,c2,n,ab,sl){O.push({k:'fl',x:p[0],y:p[1],w:w,d:d,t:top,th:thk,ca:Math.cos(ang),sa:Math.sin(ang),r:Math.hypot(w,d)/2,c:c1,c2:c2||c1,n:n||0,ab:ab,sl:sl})}
    function disc(p,rad,top,thk,col){O.push({k:'fl',x:p[0],y:p[1],r:rad,t:top,th:thk,rd:1,ca:1,sa:0,c:col,c2:col,n:0})}
    /* A domed cap on a stem, as on a giant mushroom: floating, so the stem shows under it; spot speckles the top. */
    function cap(p,rad,top,dome,thk,sr,col,stc,spot){O.push({k:'fl',x:p[0],y:p[1],r:rad,t:top,th:thk,rd:1,ca:1,sa:0,dh:dome,sr:sr,c:col,c2:col,wc:stc,spot:spot,n:0})}
    /* A beast: a rounded body of two humps, a head held forward and a little higher; ant gives it antlers, horn horns, rider a rider on its back. */
    function beast(p,a,s,col,o){o=o||{};var ca=Math.cos(a),sa=Math.sin(a),at=function(u){return [p[0]+ca*u*s,p[1]+sa*u*s]},dk=[col[0]*.72,col[1]*.72,col[2]*.72];
      [[-.017,.052],[.016,.056]].forEach(function(b){var q=at(b[0]);O.push({k:'dm',x:q[0],y:q[1],r:.025*s,t:b[1]*s,c:col,wc:dk})});
      var hp=at(.047);O.push({k:'dm',x:hp[0],y:hp[1],r:.014*s,t:.02*s,z:.042*s,c:o.head||[col[0]*.85,col[1]*.85,col[2]*.85],wc:dk});
      if(o.ant)[-1,1].forEach(function(sd){var q=at(.045);stem([q[0]-sa*sd*.01*s,q[1]+ca*sd*.01*s],.0035*s,.12*s,o.ant);slab([q[0]-sa*sd*.022*s,q[1]+ca*sd*.022*s],.02*s,.012*s,.115*s,.008*s,a+sd*.6,o.ant)});
      if(o.horn)slab(at(.05),.008*s,.05*s,.07*s,.008*s,a,o.horn);
      if(o.rider){var rp=at(-.004);stem(rp,.011*s,.1*s,o.rider);O.push({k:'dm',x:rp[0],y:rp[1],r:.012*s,t:.012*s,z:.1*s,c:o.hat||[96,74,52]})}}
    /* Raises the object just added, to stand on a deck, a terrace or a crag. */
    function lift(z){O[O.length-1].z=z}
    /* Light that does not depend on the sun (a fire, a glowing crystal): the last object is painted in its own colour. */
    function emit(){O[O.length-1].em=1}
    /* Magic the overlay animates. mg marks the last object: kind (MAGIC_*), how bright it glows (0-255), when in the cycle it peaks (0-1) and where it shows (0 its top, 1 its whole face, 2 runes cut in its face). aura marks the ground round a point or along a line where motes may drift, fading to its edge, with a glow of str at its heart. */
    function mg(kind,s,ph,face){var ob=O[O.length-1];ob.mg=[kind,s,ph,face||0];ob.ix=O.length-1;G.magic=1}
    function aura(p,rad,kind,str,line){(G.aura=G.aura||[]).push({x:p&&p[0],y:p&&p[1],r:rad,k:kind,s:str||0,line:line});G.magic=1}
    /* A camel along angle a: a long body floating on four thin legs, one hump, a neck rising forward to a small head. o: kneel folds the legs under it; load hangs a bundle on each flank; rider sits on the hump. */
    function camel(p,a,s,col,o){o=o||{};var ca=Math.cos(a),sa=Math.sin(a),at=function(u,f){f=f||0;return [p[0]+(ca*u-sa*f)*s,p[1]+(sa*u+ca*f)*s]},dk=[col[0]*.72,col[1]*.72,col[2]*.72],kn=o.kneel?.6:1,q;
      if(!o.kneel)[[-.024,-.009],[-.024,.009],[.021,-.009],[.021,.009]].forEach(function(l){stem(at(l[0],l[1]),.0045*s,.05*s,dk)});
      q=at(0);O.push({k:'fl',x:q[0],y:q[1],w:.064*s,d:.03*s,t:.052*s*kn,th:(o.kneel?.032:.022)*s,ca:ca,sa:sa,r:.034*s,c:col,c2:col,n:0,dh:.01*s});
      cap(at(-.004),.015*s,.066*s*kn,.016*s,.016*s,0,col,dk);
      for(var u=.03;u<.052;u+=.006){disc(at(u),.0075*s,(.05+(u-.03)*1.5)*s*kn+.006*s,.022*s,col)}
      slab(at(.058),.024*s,.013*s,.088*s*kn,.016*s,a,[col[0]*.9,col[1]*.9,col[2]*.9]);
      if(o.load)[-1,1].forEach(function(sd){slab(at(-.004,sd*.022),.034*s,.013*s,.06*s*kn,.032*s,a,o.load,[o.load[0]*.8,o.load[1]*.8,o.load[2]*.8],120)});
      if(o.rider)cap(at(-.006),.009*s,.11*s*kn,.008*s,.04*s,0,o.rider,o.rider)}
    /* Goods piled where a caravan unloads: bales and sacks of several sizes, some stacked on others, so a pile reads as one heap. */
    var SACK=[[188,162,122],[154,122,86],[204,188,152],[124,98,72],[170,140,100]];
    function bales(p,n,sp){for(var i=0;i<n;i++){var bp=[p[0]+(R()-.5)*sp,p[1]+(R()-.5)*sp*.7],bw=.035+R()*.02,bd=.03+R()*.015;blk(bp,bw,bd,.022+R()*.01,(R()-.5)*.6,pick(SACK));if(i>1&&R()<.45){blk([bp[0]+(R()-.5)*.01,bp[1]],bw*.8,bd*.8,.02,(R()-.5)*.6,pick(SACK));lift(.026)}}}
    /* Windmill sails: four blades, each a spar and a lattice of cloth, in a plane that leans back from the hub so no two blades share a column. */
    function sails(p,hub,len,rot,col,col2){for(var k=0;k<4;k++){var a=rot+k*Math.PI/2,ca=Math.cos(a),sa=Math.sin(a);for(var s=.03;s<len;s+=.014){var z=hub+s*sa;slab([p[0]+s*ca,p[1]-(z-hub)*.6],.02,.02,z,.022,0,col2);if(s>len*.25){var z2=z+ca*.03;slab([p[0]+s*ca-sa*.03,p[1]-(z2-hub)*.6],.022,.022,z2,.02,0,col)}}}disc([p[0],p[1]+.012],.022,hub+.012,.03,[70,56,44])}
    /* A sailing ship along angle a: a hull that narrows to the bow, raised decks fore and aft, masts and square sails that face the way the ship looks. o: hull, deck, sail colours and masts [[along, height]]. */
    function ship(p,a,L,B,o){var ca=Math.cos(a),sa=Math.sin(a),at=function(s,f){return [p[0]+ca*s-sa*f,p[1]+sa*s+ca*f]},hc=o.hull||[84,60,40],dc=o.deck||[150,118,80],H=o.h||.06,st=L/11;
      for(var s=-L/2;s<=L/2+.001;s+=st){var f=(s+L/2)/L,wd=B*Math.min(1,Math.pow(Math.max(0,(1-f)/.3),.55))*(f<.12?.84+f*1.3:1);if(wd>.02)blk(at(s,0),st*1.3,wd,H,a,dc,hc)}
      blk(at(-L*.38,0),L*.2,B*.86,H+.045,a,[dc[0]*.92,dc[1]*.92,dc[2]*.92],hc);blk(at(L*.27,0),L*.12,B*.66,H+.025,a,dc,hc);
      (o.masts||[[-.08,.44],[.14,.38]]).forEach(function(m,i){var mp=at(m[0]*L/.7,0);stem(mp,.011,m[1],[80,60,42]);if(!o.furled)slab(at(m[0]*L/.7+.012,0),B*1.55,.024,m[1]*.86,m[1]*.5,a+Math.PI/2,o.sail||[236,226,200],null,0,0,1);
        else slab(at(m[0]*L/.7,0),B*1.3,.022,m[1]*.6,.022,a+Math.PI/2,[208,196,170]);if(o.flag)slab([mp[0],mp[1]],.012,.05,m[1]+.02,.03,a,o.flag)})}
    function inHex(x,y,m){var ax=Math.abs(x);return ax<.866-m&&Math.abs(y)+ax*.57735<1-m}
    if(t==='forest'){G.gb='forest';
      if(v===14){G.gb='forest';var EW=[176,138,92],EW2=[120,90,60],ELT=[255,206,120];
        /* Great trees each carry a plank deck round the trunk below the crown, with a hut on it, lanterns and posts; rope walks join the decks. */
        var ET=[[-.3,-.3,1.7,.17],[.32,-.36,1.55,.15],[.02,.1,1.95,.2],[-.44,.4,1.5,.14],[.46,.32,1.6,.15]];
        ET.forEach(function(e,i){var x=e[0],y=e[1],s=e[2],dk=e[3],cr=.13*s;
          disc([x,y+.03],cr+.07,dk,.022,EW);
          oak([x,y],s,pick([[70,112,50],[84,122,54],[62,104,52],[96,128,60]]));
          var ha=.9+i*.5,hx=x+Math.cos(ha)*(cr+.03),hy=y+.03+Math.sin(ha)*(cr+.03);house([hx,hy],.11,.08,.05,.045,ha+1.57,[86,104,64],[206,184,140]);lift(dk);
          for(var k=0;k<4;k++){var pa=.1+k*.9;stem([x+Math.cos(pa)*(cr+.065),y+.03+Math.sin(pa)*(cr+.065)],.01,dk,EW2)}
          for(k=0;k<3;k++){var la=.4+k*1.1;glow([x+Math.cos(la)*(cr+.045),y+.03+Math.sin(la)*(cr+.045)],.017,ELT)}});
        [[0,2],[1,2],[2,3],[2,4]].forEach(function(l){var a=ET[l[0]],b=ET[l[1]],ax=a[0],ay=a[1]+.03,bx=b[0],by=b[1]+.03,h=(a[3]+b[3])/2,an=Math.atan2(by-ay,bx-ax),ln=Math.hypot(bx-ax,by-ay);slab([(ax+bx)/2,(ay+by)/2],ln-.3,.035,h,.012,an,EW,EW2,90)});
        P(14,.13,.95,function(x,y){return ET.every(function(e){return Math.hypot(x-e[0],y-e[1])>.16*e[2]+.1})}).forEach(function(p){R()<.6?con(p,.9):oak(p,.8)});
        P(4,.2,.6,function(x,y){return ET.every(function(e){return Math.hypot(x-e[0],y-e[1])>.3})}).forEach(function(p){for(var k=0;k<3;k++)glow([p[0]+(R()-.5)*.06,p[1]+(R()-.5)*.05],.01,[190,255,210])})}
      else if(v===15){G.gb='forest';var FS=[164,158,144],FS2=[138,134,124],MOSS=[[78,110,50],[92,122,56],[66,96,46]];
        /* An arcade of broken arches across a court, moss on its tops, a ruined wall round the court, toppled and standing columns, and the wood that took it back crowding round. */
        var AR=[[-.38,.24,.1],[-.19,.36,.06],[0,.3,.02],[.19,0,-.02],[.36,.15,-.06]];AR.forEach(function(a,i){var p=[a[0],-.12+a[2]];if(!a[1]){for(var k=0;k<6;k++)boulder([p[0]+(R()-.5)*.2,p[1]+(R()-.5)*.12],.8+R()*.6,pick([[150,144,132],[128,124,116]]));return}mud(p,.19,.07,a[1],.2,pick([FS,FS2]),{door:[0,.12,Math.min(a[1]-.07,.21),1]});slab([p[0]+(R()-.5)*.06,p[1]],.09,.05,a[1]+.018,.01,.2,pick(MOSS))});
        wall([-.52,.08],[-.52,.42],.05,.1,FS2);wall([-.52,.42],[-.1,.52],.05,.06,FS2);wall([.3,.36],[.5,.2],.05,.12,FS2);
        [[-.28,.2,.28],[-.06,.26,.14],[.16,.28,.24],[.38,.12,.1]].forEach(function(c){tower([c[0],c[1]],.038,c[2],0,null,FS);slab([c[0],c[1]],.04,.04,c[2]+.02,.008,0,pick(MOSS))});
        blk([.04,.44],.28,.06,.055,.4,FS2);blk([-.3,.54],.2,.055,.05,-.3,FS2);
        [[.42,-.42],[-.12,.4],[.02,-.52]].forEach(function(p){for(var k=0;k<4;k++)boulder([p[0]+(R()-.5)*.14,p[1]+(R()-.5)*.1],.8+R()*.5,pick([[150,144,132],[128,124,116]]))});
        oak([.12,-.36],1.3);oak([-.42,-.36],1.1);
        P(18,.14,.95,function(x,y){return Math.hypot(x,y-.05)>.64}).forEach(function(p){R()<.5?con(p,1):oak(p,1)});P(7,.1,.6,function(x,y){return y>.12}).forEach(function(p){bush(p,1.2,pick(MOSS))})}
      else if(v===16){G.gb='forest';var FR=[[228,224,206],[238,234,218],[216,214,198]];
        /* A fey ring: pale toadstools grown in a ring in a dim clearing, moss inside it, old dark trees crowding round, and fireflies drifting over it. The toadstools glow faintly, each on its own slow beat. */
        P(30,.12,.95,function(x,y){return Math.hypot(x,(y-.04)*1.1)>.56}).forEach(function(p){R()<.55?con(p,1.05,pick([[38,70,50],[46,80,56],[34,62,48]])):oak(p,1.05,pick([[46,84,48],[56,92,50],[40,74,46]]))});
        P(16,.08,.5,function(x,y){return Math.hypot(x,y-.04)<.46}).forEach(function(p){bush(p,1.3+R()*.5,pick([[62,104,52],[74,116,56],[56,94,50]]))});
        for(var f16=0;f16<17;f16++){var a16=f16/17*6.283+(R()-.5)*.2,rr16=.3+(R()-.5)*.03,fp=[Math.cos(a16)*rr16,.04+Math.sin(a16)*rr16*.86];var r0=.032+R()*.018;glow(fp,.05,[76,104,78]);cap(fp,r0,r0*1.7+R()*.03,r0*.55,r0*.5,r0*.3,pick(FR),[214,210,192]);mg(MAGIC_FEY,120+R()*70,R())}
        blk([-.18,.5],.3,.045,.04,.3,[86,70,54]);blk([.44,-.12],.22,.04,.035,-.6,[78,64,50]);
        P(16,.07,.62).forEach(function(p){glow(p,.01,[214,250,150]);mg(MAGIC_FEY,255,R())});
        aura([0,.04],.66,MAGIC_FEY,0)}
      else if(v===13){G.gb='meadow';pond([.28,.3],.2,.3);P(24,.13,.93,function(x,y){return Math.hypot(x+.05,y+.02)>.42&&Math.hypot(x-.28,y-.3)>.28}).forEach(function(p){R()<.6?con(p,1.05):oak(p,1)});house([-.12,-.06],.3,.18,.1,.09,.15,[92,72,52],[122,90,58]);blk([.12,-.2],.14,.08,.05,.15,[120,92,62]);glow([.06,.08],.022,[255,170,60]);road([[-.9,.5],[-.4,.25],[-.14,.06]],.06,[140,118,84]);P(4,.07,.25,function(x,y){return y>.05}).forEach(function(p){O.push({k:'o',x:p[0]+.05,y:p[1]+.1,r:.022,b:.03,t:.05,c:[150,108,70]})})}else if(v===0)P(30,.13,.9).forEach(function(p){R()<.58?con(p,1):oak(p,1)});
      else if(v===1)P(40,.11,.92).forEach(function(p){con(p,.9+R()*.3)});
      else if(v===2){P(9,.27,.85).forEach(function(p){oak(p,1.5+R()*.3)});P(5,.1,.9).forEach(function(p){rock(p,.8)})}
      else if(v===3){G.gb='meadow';P(30,.12,.9).forEach(function(p){oak(p,.8,pick([[150,170,80],[170,180,90],[128,158,70]]))})}
      else if(v===4){G.gb='autumn';P(30,.13,.9).forEach(function(p){R()<.25?con(p,1):oak(p,1,pick([[196,96,40],[214,150,50],[170,60,40],[200,176,70],[150,110,50]]))})}
      else if(v===5){G.gb='meadow';P(26,.13,.92,function(x,y){return Math.hypot(x,y)>.45}).forEach(function(p){R()<.5?con(p,1):oak(p,1)});P(3,.12,.3).forEach(function(p){rock(p,.7)})}
      else if(v===6)P(7,.32,.82).forEach(function(p){R()<.5?con(p,1.9):oak(p,1.8)});
      else if(v===7){G.gb='meadow';P(14,.13,.92,function(x,y){return Math.hypot(x,y)>.55}).forEach(function(p){con(p,1)});house([.08,-.05],.26,.17,.09,.07,0,[110,76,46],[124,92,60]);
        P(7,.09,.45,function(x,y){return Math.hypot(x-.08,y+.05)>.18}).forEach(function(p){stem(p,.025,.03,[150,112,70])});blk([-.24,.2],.22,.07,.045,.4,[132,96,60]);road([[-.9,.35],[-.3,.15],[.08,.05]],.08)}
      else if(v===8){river([[-.9,-.4],[-.3,-.1],[.2,.15],[.9,.45]],.16);P(28,.13,.92,function(x,y){return Math.abs(y-(x*.47+.03))>.17}).forEach(function(p){R()<.55?con(p,1):oak(p,1)})}
      else if(v===9){P(16,.15,.9).forEach(function(p){oak(p,1,pick([[60,110,90],[80,130,100],[100,90,140]]))});P(6,.17,.8).forEach(function(p){mush(p,.07+R()*.04,.12+R()*.06,pick([[190,50,50],[150,80,190],[220,120,60]]))});P(12,.06,.9).forEach(function(p){glow(p,.012,[190,255,200])})}
      else if(v===10){G.gb='blight';P(18,.14,.9).forEach(function(p){stem(p,.026,.24+R()*.14,[78,70,62])});P(5,.2,.85).forEach(function(p){blk(p,.2,.04,.03,R()*3,[96,84,70])});P(6,.15,.9).forEach(function(p){rock(p,.9,[104,98,92])})}
      else if(v===12){G.gb='meadow';P(26,.13,.93,function(x,y){return Math.hypot(x,y-.02)>.42&&!(Math.abs(x+.35)<.1&&y>.2)}).forEach(function(p){R()<.5?con(p,1.1):oak(p,1.1)});
        for(var s12=0;s12<7;s12++){var a12=s12/7*Math.PI*2+.3;stem([Math.cos(a12)*.24,Math.sin(a12)*.22],.03,.11+R()*.05,[150,146,136])}
        blk([0,0],.12,.08,.05,.2,[170,164,150]);glow([0,-.01],.03,[255,190,90]);road([[-.36,1],[-.3,.45],[-.12,.2]],.07,[150,130,96]);P(6,.05,.4).forEach(function(p){bush(p,1,[110,140,60])})}
      else{G.gb='jungle';P(36,.11,.93).forEach(function(p){oak(p,.8+R()*.8,pick([[40,130,60],[60,150,50],[30,110,70],[90,160,60]]))})}}
    else if(t==='mountain'){G.gb='mountain';G.up=1.4;
      if(v===14){G.mesa=1;G.mesac=[[122,116,110],[132,126,118],[112,108,102],[116,120,96]];G.snowline=9;G.up=1.5;
        /* One tall crag with fallen and clinging rock all round its sides, a lower stack beside it, a great ring of sticks on its flat top with eggs in it, and the eagle on the rim. */
        var ex=.02,ey=.02,CRG=[[132,124,114],[118,112,104],[146,138,126],[108,102,96]];peak(ex,ey,.25,1.15);peak(-.44,-.34,.2,.42);peak(.5,-.28,.15,.28);
        [[ex,ey,.25,60],[-.44,-.34,.2,24],[.5,-.28,.15,14]].forEach(function(c){for(var k=0;k<c[3];k++){var a=R()*6.28,d=c[2]*(.72+R()*.36);boulder([c[0]+Math.cos(a)*d,c[1]+Math.sin(a)*d/1.1],1.1+R()*1.3,pick(CRG))}});
        for(var nk=0;nk<13;nk++){var na=nk/13*6.28;O.push({k:'o',x:ex+Math.cos(na)*.12,y:ey+Math.sin(na)*.1,r:.045,b:.01,t:.05,c:pick([[124,96,64],[104,80,54],[140,110,74]])})}
        O.push({k:'o',x:ex,y:ey,r:.1,b:.01,t:.02,c:[86,66,46]});[[-.025,0],[.02,.012],[0,-.025]].forEach(function(o){O.push({k:'o',x:ex+o[0],y:ey+o[1],r:.019,b:.01,t:.038,c:[232,226,212]})});
        O.push({k:'o',x:ex+.1,y:ey+.05,r:.035,b:.02,t:.08,c:[92,64,40]});O.push({k:'o',x:ex+.11,y:ey+.065,r:.018,b:.02,t:.04,c:[236,232,222],z:.07});
        P(10,.13,.95,function(x,y){return y>.3&&Math.hypot(x-ex,y-ey)>.34}).forEach(function(p){con(p,.8)})}
      else if(v===15){G.snowline=.62;peak(-.45,-.5,.62,1.25);peak(.42,-.55,.6,1.1);peak(.7,.1,.34,.6);mound(0,.12,.18,.42,.32);
        /* A grim keep on a shoulder of the mountain: curtain walls with round towers under slate cones, a gatehouse, a tall keep, and a road that switches back down to the valley. */
        var MF=[132,126,118],MF2=[112,106,100],SL=[66,70,84],FC=[[-.42,.02],[-.18,-.22],[.22,-.24],[.46,0],[.38,.36],[-.36,.36]];
        for(var fk=0;fk<6;fk++){if(fk===4)continue;wall(FC[fk],FC[(fk+1)%6],.06,.13,MF)}wall([.38,.36],[.12,.38],.06,.13,MF);wall([-.06,.38],[-.36,.36],.06,.13,MF);
        FC.forEach(function(c,i){tower(c,.07,.24+(i===1?.08:0),.12,SL,MF)});
        tower([.03,.39],.06,.2,0,null,MF2);blk([.03,.4],.18,.09,.16,0,MF2);blk([.03,.445],.07,.02,.09,0,[28,24,24]);
        blk([-.06,.04],.26,.22,.36,.1,MF2,MF);[[-.19,-.07],[.07,-.07],[-.19,.15],[.07,.15]].forEach(function(q){tower([q[0]+.0,q[1]],.04,.42,0,null,MF2)});
        house([.24,.1],.2,.14,.1,.07,.4,SL,[150,142,130]);house([-.28,.2],.16,.12,.08,.06,-.3,SL,[150,142,130]);
        pole([-.06,.02],.14,[.08,.13,2],.36);glow([.03,.45],.012,[255,170,80]);
        road([[.03,.45],[.3,.6],[-.15,.72],[.12,.88],[0,1.05]],.06,[130,120,108]);P(6,.12,.95,function(x,y){return y>.55&&Math.abs(x)>.25}).forEach(function(p){con(p,.75)})}
      else if(v===13){G.snowline=.62;peak(-.3,-.3,.75,1.3);peak(.42,-.32,.6,1.1);G.cliff=1;var dg=[120,112,104];blk([-.02,.02],.38,.06,.3,0,dg);blk([-.02,.05],.12,.04,.17,0,[36,30,28]);stem([-.2,.08],.045,.26,[132,124,114]);stem([.16,.08],.045,.26,[132,124,114]);road([[-.02,.12],[0,.5],[-.3,.75],[-.4,1]],.12,[134,126,116]);P(5,.15,.9,function(x,y){return y>.4&&Math.abs(x+.15)>.2}).forEach(function(p){rock(p,1.1,[120,114,106])});glow([-.02,.07],.02,[255,170,70])}else if(v===0){peak(-.38+R()*.1,-.2+R()*.12,.62,.95+R()*.15);peak(.36+R()*.1,-.12+R()*.12,.58,.8+R()*.15);peak((R()-.5)*.2,.22+R()*.1,.72,1.2+R()*.15)}
      else if(v===1){peak(0,.05,1,1.6);G.up=1.8}
      else if(v===2){for(var i=0;i<5;i++)peak(-.62+i*.31,-.32+i*.16+(R()-.5)*.1,.42,.75+R()*.35)}
      else if(v===3){G.rock='dark';G.snowline=9;peak(0,.05,.95,1.15);G.crater={x:0,y:-.05,r:.24};O.push({k:'g',x:0,y:-.05,r:.17,t:0,c:[255,120,40],lava:1});river([[-.04,.12],[-.14,.3],[-.06,.45],[-.2,.62],[-.16,.78],[-.3,.95]],.075);G.lavaRiver=1}
      else if(v===4){G.snowline=.22;peak(-.3,-.15,.7,1.1);peak(.3,-.05,.7,1.0);peak(0,.3,.7,1.15)}
      else if(v===5){G.rock='red';G.gb='redrock';G.mesa=1;peak(-.3,-.15,.48,.6);peak(.32,.12,.5,.75);peak(-.1,.45,.3,.45);G.up=1}
      else if(v===6){peak(-.5,-.05,.62,1.1);peak(.5,.05,.62,1.1);road([[0,-1],[.02,0],[-.02,1]],.09,[140,124,96])}
      else if(v===7){for(var c7=0;c7<9;c7++)peak((R()-.5)*1.3,(R()-.5)*1.4,.25+R()*.12,.55+R()*.4)}
      else if(v===8){peak(-.45,-.35,.6,1.1);peak(.5,-.25,.55,.95);peak(.0,-.6,.5,.9);pond([.0,.35],.33,.15);G.wl=.02}
      else if(v===9){peak(0,-.1,.85,1.2);blk([.1,.6],.22,.07,.15,0,[30,26,24],[40,34,30]);road([[.1,.68],[.3,.85],[.7,.9]],.06,[120,100,80])}
      else if(v===10){G.snowline=.3;peak(-.5,-.2,.6,1.1);peak(.5,-.2,.6,1.05);G.glacier=1}
      else if(v===12){G.snowline=.6;peak(-.45,-.35,.62,1.2);peak(.45,-.4,.6,1.1);peak(.62,.35,.4,.7);mound(-.1,.2,.16,.42,.3);
        var mw=[214,200,172],mr=[150,62,44];house([-.15,.12],.3,.16,.12,.1,.1,mr,mw);house([.12,.22],.18,.14,.1,.08,-.2,mr,mw);tower([-.32,.05],.07,.32,.12,mr,mw);house([-.05,.38],.2,.12,.08,.06,.15,[120,70,50],mw);
        road([[-.2,1],[.1,.75],[-.15,.6],[.05,.48]],.05,[146,128,104]);P(6,.12,.9,function(x,y){return y>.55&&Math.abs(x)>.2}).forEach(function(p){con(p,.7)})}
      else{G.snowline=9;peak(-.35,-.1,.6,.55);peak(.35,.05,.6,.5);peak(0,.4,.5,.6);G.up=1;P(8,.15,.9).forEach(function(p){con(p,.8)})}}
    else if(t==='hills'){
      if(v===14){mound(-.18,-.12,.3,.42);mound(.38,.28,.16,.28);mound(-.5,.45,.1,.2);
        /* A village spread over the brow of a hill round its church, a lane winding up through it, gardens and a few fields on the lower slopes. */
        var HL=[[-1,.55],[-.5,.35],[-.15,.15],[-.1,-.1],[.2,-.35],[.6,-.55]];road(HL,.06,[160,138,100]);
        house([-.12,-.14],.28,.12,.1,.08,.5,[92,88,90],[204,196,180]);tower([-.26,-.2],.055,.3,.15,[92,88,90],[204,196,180]);
        var HV=[[-.4,-.02,.4],[-.3,.22,-.2],[.05,.1,.6],[.1,-.42,.3],[-.05,-.52,-.2],[.32,-.2,.8],[-.5,-.3,.1],[.22,.12,-.3],[-.62,.12,.5],[.42,-.42,.1],[-.25,.42,.3]];
        HV.forEach(function(h){house([h[0],h[1]],.15+R()*.05,.11,.065+R()*.02,.05,h[2],pick(ROOF),pick(PLASTER))});
        field([.4,.28],.4,.3,.5,[[150,160,70],[130,146,60]]);field([.1,.58],.36,.28,.5,[[176,150,80],[160,134,70]]);field([-.55,.55],.3,.25,.5,[[110,140,60],[96,128,52]]);
        P(8,.08,.9,function(x,y){return HV.every(function(h){return Math.hypot(x-h[0],y-h[1])>.13})&&lineD(x,y,HL)[0]>.1}).forEach(function(p){oak(p,.6)});
        [[-.35,.07],[.15,.02],[.0,-.3]].forEach(function(p){for(var k=0;k<3;k++)bush([p[0]+k*.04,p[1]+(R()-.5)*.02],1.2,[74,104,48])})}
      else if(v===15){mound(0,-.12,.3,.55,.28);mound(-.45,.45,.12,.24);
        /* Three windmills along a ridge, sails turned different ways; a mill track, the miller's house and fields of grain below. */
        var WM=[[-.42,-.12,.62],[.02,-.2,.15],[.44,-.06,-.4]];
        WM.forEach(function(m,i){if(i===1){blk([m[0],m[1]],.1,.1,.16,.2,[150,112,72],[122,90,60]);lift(.12);stem([m[0],m[1]],.025,.13,[96,72,50]);house([m[0],m[1]],.1,.1,.0,.05,.2,[110,82,56],[150,112,72]);lift(.28)}
          else tower([m[0],m[1]],.072,.3,.09,[96,80,64],[214,204,182]);sails([m[0],m[1]+.1],i===1?.25:.27,.2,m[2],[228,220,200],[110,84,58])});
        road([[-.42,-.04],[-.2,.12],[.02,-.1]],.05,[170,146,104]);road([[-.2,.12],[-.1,.5],[-.3,1]],.06,[170,146,104]);
        house([-.08,.24],.2,.13,.08,.06,.3,[120,70,50],[214,200,170]);blk([.1,.22],.1,.08,.05,.3,[140,106,70]);
        field([.38,.45],.42,.3,.35,[[214,180,90],[196,162,76]]);field([-.5,.42],.36,.3,.35,[[176,150,80],[160,134,70]]);field([.05,.68],.4,.26,.35,[[150,160,70],[130,146,60]]);
        P(5,.1,.9,function(x,y){return y>.15&&Math.hypot(x+.08,y-.24)>.15}).forEach(function(p){oak(p,.6)})}
      else if(v===16){mound(0,.02,.12,.5,.44);var RS16=[[150,148,140],[140,138,132],[160,156,146]];
        /* A rune circle: a ring of tall standing stones on a low rise, a rune cut in the face of each that kindles in turn round the ring, a flat altar stone in the middle where a soft light rises and falls, and the turf worn bare inside. */
        road([[0,1],[.04,.6],[0,.36]],.07,[128,118,92]);road([[-.01,.02],[.01,.02]],.56,[134,124,96]);glow([0,.02],.11,[104,130,140]);
        for(var r16=0;r16<9;r16++){var ra=Math.PI/2+r16/9*6.283,rp=[Math.cos(ra)*.4,.02+Math.sin(ra)*.34],rc16=pick(RS16);house(rp,.1+R()*.02,.055,.2+R()*.07,0,0,rc16,rc16);O[O.length-1].rc=[176,222,255];mg(MAGIC_RUNE,255,r16/9,2)}
        blk([0,.02],.2,.12,.045,0,[136,134,128]);mg(MAGIC_BREATH,90,0,0);
        aura([0,.02],.34,MAGIC_BREATH,120);
        P(10,.14,.95,function(x,y){return Math.hypot(x,(y-.02)*1.15)>.55}).forEach(function(p,i){i%3?rock(p,.9):bush(p,1.2,[86,110,50])})}
      else if(v<=1||v===6){P(4,.38,.62).forEach(function(p){mound(p[0],p[1],.22+R()*.16,.2+R()*.08)});if(v===6)G.gb='heather';P(v===1?10:5,.15,.85).forEach(function(p,i){v===1||i<2?rock(p,v===1?1.3:1):oak(p,.5)})}
      else if(v===2){G.gb='hills';mound(-.25,-.2,.3,.32);mound(.3,.15,.26,.3);G.terrace=1}
      else if(v===3){P(4,.38,.62).forEach(function(p){mound(p[0],p[1],.22+R()*.16,.2+R()*.08)});P(18,.13,.9).forEach(function(p){R()<.5?con(p,.8):oak(p,.8)})}
      else if(v===4){mound(0,0,.2,.4);for(var s4=0;s4<9;s4++){var a4=s4/9*Math.PI*2;O.push({k:'h',x:Math.cos(a4)*.32,y:Math.sin(a4)*.3,w:.07,d:.045,t:.15+R()*.06,rf:0,a:a4,ca:Math.cos(a4),sa:Math.sin(a4),r:.07,c:[150,148,140],wc:[132,130,124]})}}
      else if(v===5){mound(0,-.05,.26,.42,.2);blk([0,.2],.16,.06,.1,0,[120,116,108]);blk([0,.23],.07,.05,.06,0,[30,28,26])}
      else if(v===7){mound(0,0,.42,.38);oak([0,-.02],1.2)}
      else if(v===8){mound(-.25,-.1,.24,.32);mound(.3,.2,.2,.3);P(10,.08,.85).forEach(function(p){O.push({k:'o',x:p[0],y:p[1],r:.028,b:.02,t:.045,c:[232,228,214]})});G.fence=1}
      else if(v===9){mound(-.3,-.2,.26,.3);mound(.35,0,.22,.3);G.quarry={x:.05,y:.25,r:.3};P(4,.08,.2).forEach(function(p){blk([p[0]+.05,p[1]+.25],.06,.05,.04,R(),[170,166,156])})}
      else if(v===10){mound(0,0,.38,.36);tower([0,-.02],.09,.42,.12,[110,70,50],[170,160,140])}
      else if(v===12){mound(0,0,.34,.42);mound(-.5,.4,.14,.2);var fw=[176,166,148];ring(9,.34,.04,.065,fw,null,4);ring(7,.2,.032,.055,fw,null,2);tower([.3,.12],.06,.13,0,null,fw);tower([-.3,-.14],.06,.13,0,null,fw);
        house([0,-.04],.16,.12,.09,.06,.3,[110,90,72],[184,172,152]);road([[.2,.95],[.25,.55],[.33,.3]],.06,[150,128,92]);P(9,.15,.92,function(x,y){return Math.hypot(x,y)>.5}).forEach(function(p){R()<.5?oak(p,.6):rock(p,.9)})}
      else if(v===13){mound(.05,-.05,.26,.4);var rw2=[150,144,132];tower([-.12,-.12],.1,.3,0,null,rw2);tower([.22,-.2],.07,.16,0,null,rw2);
        wall([-.12,-.12],[.22,-.2],.04,.1,rw2);wall([-.12,-.12],[-.2,.2],.04,.06,rw2);wall([.22,-.2],[.3,.05],.04,.035,rw2);
        P(14,.06,.5,function(x,y){return Math.hypot(x+.12,y+.12)>.12}).forEach(function(p){R()<.6?rock(p,.7,[150,144,132]):bush(p,1.1,[86,110,50])});
        P(6,.14,.92,function(x,y){return Math.hypot(x,y)>.42}).forEach(function(p){oak(p,.7)});oak([.08,.12],.55)}
      else{mound(-.1,-.2,.45,.42,.3);G.cliff=1}}
    else if(t==='plains'){
      if(v===15){G.gb='plains';var CR2=[[-1,.5],[-.4,.24],[.2,.04],[1,-.28]];road(CR2,.15,[164,140,100]);
        /* A caravan on the road: covered wagons nose to tail behind their ox teams, a cart piled with crates, outriders, and the night camp pitched beside the road. */
        var CW=[[-.5,.3],[-.1,.14],[.3,-.02]],can=[[232,220,192],[218,204,174],[238,228,204],[208,194,164]],cwa=Math.atan2(-.22,.6);
        CW.forEach(function(p,i){var a=cwa+(R()-.5)*.08,ca=Math.cos(a),sa=Math.sin(a),cc=can[i%4];
          [[-.085,-.062],[.085,-.062],[-.085,.062],[.085,.062]].forEach(function(w){stem([p[0]+w[0]*ca-w[1]*sa,p[1]+w[0]*sa+w[1]*ca],.024,.048,[54,42,34])});
          slab(p,.25,.11,.05,.026,a,[120,92,62],[100,76,52],60);
          if(i===1){[[-.07,0],[.04,.02],[-.01,-.03],[.075,-.02]].forEach(function(o){blk([p[0]+o[0]*ca-o[1]*sa,p[1]+o[0]*sa+o[1]*ca],.06,.05,.045,a+R()*.4,pick([[150,116,76],[132,100,66]]));lift(.05)})}
          else O.push({k:'fl',x:p[0],y:p[1],w:.24,d:.13,t:.1,th:.065,ca:ca,sa:sa,r:.14,c:cc,c2:[cc[0]*.9,cc[1]*.9,cc[2]*.88],n:30,dh:.06,sl:1});
          [[.2,-.03],[.2,.03],[.3,-.03],[.3,.03]].forEach(function(o){beast([p[0]+o[0]*ca-o[1]*sa,p[1]+o[0]*sa+o[1]*ca],a,1.1,pick([[128,96,68],[98,76,58],[156,134,106]]),{horn:[226,214,190]})})});
        [[.68,-.2],[-.76,.42]].forEach(function(p){beast(p,cwa,1.4,[84,62,46],{rider:[120,60,48]})});
        [[-.3,-.3],[-.05,-.42],[-.52,-.16]].forEach(function(p){tent(p,.09,.14,pick([[206,190,154],[170,96,70],[186,172,140]]))});glow([-.27,-.14],.03,[255,170,60]);
        P(6,.2,.95,function(x,y){return lineD(x,y,CR2)[0]>.25&&Math.hypot(x+.28,y+.3)>.32}).forEach(function(p){R()<.7?oak(p,.6):rock(p,.9)})}
      else if(v===16){G.gb='plains';
        /* The lists: a railed field with the tilt barrier down its middle and a knight at each end, a covered stand hung with banners, and the knights' pavilions in their colours round about. */
        var TA=-.12,tc=Math.cos(TA),ts=Math.sin(TA),tl=function(u,v){return [u*tc-v*ts,u*ts+v*tc+.05]};
        road([tl(-.6,0),tl(.6,0)],.42,[176,156,110]);
        var tk=[tl(-.58,-.21),tl(.58,-.21),tl(.58,.21),tl(-.58,.21)];for(var tq=0;tq<4;tq++)wall(tk[tq],tk[(tq+1)%4],.014,.04,[206,190,150]);
        wall(tl(-.44,0),tl(.44,0),.022,.055,[236,230,214]);[[-.33,[176,40,36]],[-.11,[44,76,140]],[.11,[176,40,36]],[.33,[44,76,140]]].forEach(function(b){blk(tl(b[0],0),.1,.026,.058,TA,b[1])});
        blk(tl(0,-.32),.46,.12,.04,TA,[150,116,80]);blk(tl(0,-.35),.46,.07,.08,TA,[136,104,72]);awning(tl(0,-.33),.5,.17,.15,TA,[176,40,36],[236,222,190]);
        [-.2,0,.2].forEach(function(u,i){pole(tl(u,-.41),.13,[.04,.11,[2,4,3][i]],.15)});
        var TP=[[-.6,.46,[176,40,36]],[-.3,.54,[44,76,140]],[0,.52,[222,176,62]],[.3,.48,[46,120,112]],[.58,.4,[124,58,96]],[-.66,-.36,[44,76,140]],[.62,-.46,[176,40,36]]];
        TP.forEach(function(t){tent([t[0],t[1]],.09,.2,t[2]);tower([t[0],t[1]],.075,.05,0,null,[232,224,204]);pole([t[0],t[1]],.06,[.02,.05,5],.2)});
        beast(tl(-.44,.07),TA,1.6,[230,226,216],{rider:[176,40,36],hat:[200,204,210]});beast(tl(.44,-.07),TA+Math.PI,1.6,[70,56,44],{rider:[44,76,140],hat:[200,204,210]});
        road([[-1,-.05],[-.62,.02]],.07,[168,142,100]);P(5,.2,.95,function(x,y){return Math.hypot(x,y)>.78}).forEach(function(p){oak(p,.6)})}
      else if(v===0)P(11,.14,.88).forEach(function(p,i){i<2&&R()<.7?rock(p,1):oak(p,.45)});
      else if(v===1){G.flowers=1;P(5,.2,.85).forEach(function(p){oak(p,.4)})}
      else if(v===2){var cols=[[[150,160,70],[130,146,60]],[[176,150,80],[160,134,70]],[[110,140,60],[96,128,52]],[[122,92,60],[110,82,52]]];var ang=R()*.6-.3;for(var f=0;f<4;f++)field([(f%2?.25:-.25),(f<2?-.25:.25)],.48,.48,ang,pick(cols));road([[-1,.02],[1,-.02]],.05);road([[0,-1],[0,1]],.04)}
      else if(v===3){G.gb='wheat';field([0,0],2,2,.4,[[214,180,90],[196,162,76]])}
      else if(v===4)oak([0,0],2.1);
      else if(v===5)P(9,.2,.88).forEach(function(p){R()<.6?oak(p,.9):con(p,.9)});
      else if(v===6)P(18,.12,.92).forEach(function(p){rock(p,.9+R()*.9)});
      else if(v===7){pond([0,.05],.38,.3);P(8,.1,.92,function(x,y){return Math.hypot(x,y-.05)>.45}).forEach(function(p){oak(p,.45)})}
      else if(v===8){G.gb='savanna';P(5,.32,.85).forEach(function(p){oak(p,1.2,[110,124,58],true)});P(4,.2,.9).forEach(function(p){rock(p,.8,[176,150,110])})}
      else if(v===9){road([[-1,.3],[1,-.3]],.08);road([[-.3,-1],[.3,1]],.08);P(4,.25,.9,function(x,y){return Math.abs(y+x*.3)>.15&&Math.abs(x-y*.3)>.15}).forEach(function(p){oak(p,.6)})}
      else if(v===10){house([-.2,-.18],.32,.2,.11,.08,0,[150,72,52],[222,208,178]);house([.28,-.18],.38,.22,.13,.1,Math.PI/2,[120,64,48],[150,110,70]);field([-.05,.42],.9,.36,0,[[176,150,80],[160,134,70]]);G.fence=1}
      else if(v===12){G.flowers=1;var rb=[[-.95,-.55],[-.45,-.32],[-.05,.02],[.18,.32],[.55,.42],[.95,.3]];river(rb,.17);
        P(9,.15,.92,function(x,y){return lineD(x,y,rb)[0]>.2}).forEach(function(p){R()<.75?oak(p,.6+R()*.35):con(p,.7)});P(8,.06,.92,function(x,y){var d=lineD(x,y,rb)[0];return d>.1&&d<.17}).forEach(function(p){bush(p,1,[96,122,52])})}
      else if(v===13){var rv=[[-.12,-1],[-.02,-.3],[.04,.2],[.16,1]];river(rv,.2);road([[-1,.1],[-.3,.04],[.3,-.06],[1,-.12]],.075,[160,134,96]);
        blk([.01,-.01],.34,.11,.032,-.12,[176,168,154],[150,142,128]);blk([.01,-.065],.34,.018,.05,-.12,[160,152,140]);blk([.01,.045],.34,.018,.05,-.12,[160,152,140]);
        house([.38,-.42],.24,.17,.1,.08,.1,[128,62,44],[214,200,170]);house([-.42,.4],.22,.16,.09,.08,-.2,[112,74,50],[200,186,158]);
        P(8,.15,.92,function(x,y){return lineD(x,y,rv)[0]>.2&&Math.abs(y-.0+x*.1)>.16&&Math.hypot(x-.38,y+.42)>.2&&Math.hypot(x+.42,y-.4)>.2}).forEach(function(p){oak(p,.65)})}
      else if(v===14){pond([.12,.32],.46,.18);G.wl=.012;road([[-1,-.2],[-.4,-.25],[.2,-.18],[.9,-.45]],.06,[156,130,94]);
        [[-.42,-.02,.3],[-.15,-.45,1.5],[.18,-.42,.2],[.45,-.2,-.4],[-.6,-.42,.1],[.62,.02,-.9]].forEach(function(h,i){house([h[0],h[1]],.2+R()*.06,.15,.085+R()*.03,.07,h[2],pick([[150,72,52],[120,64,48],[96,84,74]]),[218,204,176])});
        blk([-.12,.05],.05,.22,.012,.5,[110,84,56]);blk([-.05,.32],.1,.04,.02,.3,[90,62,40]);blk([.3,.55],.1,.04,.02,-.6,[90,62,40]);
        P(7,.15,.92,function(x,y){return Math.hypot(x-.12,y-.32)>.55&&y>-.1}).forEach(function(p){oak(p,.7)})}
      else{G.gb='dirt';P(6,.3,.75).forEach(function(p){tent(p,.1,.17,pick([[200,186,150],[170,60,50],[180,170,140]]))});glow([0,0],.04,[255,170,60]);P(4,.1,.15).forEach(function(p){rock(p,.4,[90,86,80])})}}
    else if(t==='swamp'){G.wcol=[46,66,58];
      if(v===14){G.gb='swampwater';var BW=[118,92,62],BW3=[96,74,52],TH=[[132,112,66],[118,98,58],[140,118,72]];
        /* Huts on stilts above the bog, each on its own deck, joined by plank walks; dugouts tied up, lamps lit, and dead trees standing in the water. */
        var BH=[[-.3,-.22,.2],[.2,-.32,-.3],[.4,.1,.5],[-.05,.18,.1],[-.42,.32,-.4],[.18,.5,.2]];
        BH.forEach(function(h,i){var p=[h[0],h[1]];disc([p[0],p[1]+.02],.13,.07,.014,BW);for(var k=0;k<4;k++){var a=k/4*6.28+.4;stem([p[0]+Math.cos(a)*.11,p[1]+.02+Math.sin(a)*.1],.012,.07,BW3)}
          house(p,.17,.13,.07,.07,h[2],pick(TH),[110,90,64]);lift(.06);glow([p[0]+.08,p[1]+.1],.013,[255,190,100])});
        [[0,3],[1,3],[3,2],[0,4],[3,5]].forEach(function(l){var a=BH[l[0]],b=BH[l[1]],an=Math.atan2(b[1]-a[1],b[0]-a[0]),ln=Math.hypot(b[0]-a[0],b[1]-a[1]);slab([(a[0]+b[0])/2,(a[1]+b[1])/2+.02],ln-.2,.045,.055,.012,an,BW,BW3,70)});
        [[.5,-.3,.3],[-.6,-.05,-.5]].forEach(function(d){blk([d[0],d[1]],.16,.04,.02,d[2],[92,70,48])});
        P(7,.18,.95,function(x,y){return BH.every(function(h){return Math.hypot(x-h[0],y-h[1])>.2})}).forEach(function(p){stem(p,.018,.16+R()*.12,[66,58,48])});
        P(4,.2,.95,function(x,y){return BH.every(function(h){return Math.hypot(x-h[0],y-h[1])>.22})}).forEach(function(p){oak(p,.6,[70,94,50],true)})}
      else if(v===15){G.fen=1;G.murk=1;G.wcol=[40,50,44];var FW=[[-.95,-.62],[-.4,-.22],[.1,.05],[.5,.28],[.95,.6]];river(FW,.5);
        /* A dark channel through the fen, a rope slung across it between posts, and the ferry raft halfway over with its ferryman poling; landings and the ferry house on the banks. */
        var FA=[-.12,-.38],FB=[.3,.42],fan=Math.atan2(FB[1]-FA[1],FB[0]-FA[0]),fln=Math.hypot(FB[0]-FA[0],FB[1]-FA[1]),fm=function(f){return [FA[0]+(FB[0]-FA[0])*f,FA[1]+(FB[1]-FA[1])*f]};
        stem(FA,.018,.12,[84,64,46]);stem(FB,.018,.12,[84,64,46]);slab(fm(.5),fln,.008,.085,.008,fan,[150,130,96],null,0,1);
        var rp=fm(.52);slab([rp[0]-.01,rp[1]],.2,.14,.028,.02,fan+Math.PI/2,[130,100,66],[104,80,54],60,1);stem([rp[0]+.03,rp[1]-.02],.012,.07,[60,52,46]);O.push({k:'o',x:rp[0]+.03,y:rp[1]-.02,r:.016,b:.01,t:.02,c:[150,120,96],z:.07});stem([rp[0]-.03,rp[1]-.03],.005,.14,[110,84,56]);
        [[FA,fan],[FB,fan+Math.PI]].forEach(function(d){var p=[d[0][0]+Math.cos(d[1])*.08,d[0][1]+Math.sin(d[1])*.08];slab(p,.14,.09,.03,.015,d[1],[124,96,64],[100,78,54],70)});
        house([-.34,-.5],.22,.15,.09,.08,.3,[110,96,64],[104,84,60]);glow([-.24,-.42],.014,[255,190,100]);stem([-.08,-.42],.008,.1,[84,64,46]);glow([-.08,-.42],.012,[255,190,100]);
        P(8,.16,.95,function(x,y){return lineD(x,y,FW)[0]>.35}).forEach(function(p){R()<.6?stem(p,.016,.16+R()*.1,[62,54,46]):oak(p,.6,[64,88,48],true)})}
      else if(v===12){G.fen=1;G.dark=1;house([0,-.04],.24,.2,.13,.1,.35,[70,64,46],[96,80,58]);[[-.09,.06],[.1,.06],[-.09,-.12],[.1,-.13]].forEach(function(p){stem(p,.012,.05,[60,48,36])});glow([.14,.12],.025,[160,255,120]);O.push({k:'g',x:-.2,y:.14,r:.04,t:0,c:[120,220,90]});P(8,.18,.9,function(x,y){return Math.hypot(x,y)>.32}).forEach(function(p){stem(p,.02,.18+R()*.14,[58,50,42])});P(5,.12,.9).forEach(function(p){glow(p,.012,[180,255,150])})}
      else if(v===13){G.fen=1;G.gb='swampwater';var BW2=[[-1,.35],[-.45,.18],[-.05,-.05],[.35,-.2],[1,-.4]];for(var k=0;k<=20;k++){var f=k/20,seg=Math.min(3,Math.floor(f*4)),lf=f*4-seg,a=BW2[seg],b=BW2[seg+1];blk([a[0]+(b[0]-a[0])*lf,a[1]+(b[1]-a[1])*lf],.07,.11,.03,Math.atan2(b[1]-a[1],b[0]-a[0]),[120,92,62])}
        stem([-.45,.08],.012,.12,[80,62,44]);glow([-.45,.07],.015,[255,190,90]);P(6,.2,.9,function(x,y){return lineD(x,y,BW2)[0]>.18}).forEach(function(p){oak(p,.7,[70,96,48])})}else if(v===0){G.fen=1;P(2,.4,.7).forEach(function(p){stem(p,.022,.26+R()*.1,[62,50,38])});P(4,.3,.8).forEach(function(p){oak(p,.5,[74,92,50])})}
      else if(v===1){G.gb='swampwater';P(16,.18,.9).forEach(function(p){oak(p,1,pick([[60,96,50],[50,86,46]]),true)})}
      else if(v===2){G.fen=1;G.reeds=.35}
      else if(v===3){G.fen=1;G.dark=1;P(10,.16,.9).forEach(function(p){stem(p,.024,.22+R()*.15,[70,60,50])})}
      else if(v===4){G.gb='swampwater';G.lily=1;P(3,.3,.8).forEach(function(p){oak(p,.5,[74,92,50])})}
      else if(v===5){G.fen=1;G.wcol=[70,52,34];G.gb='peat'}
      else if(v===6){G.gb='swampwater';P(14,.17,.9).forEach(function(p){con(p,1.1,[50,70,48])})}
      else if(v===7){G.gb='swampwater';P(4,.2,.8).forEach(function(p){stem(p,.012,.06,[80,64,44])});P(4,.25,.25).forEach(function(p){stem(p,.016,.1,[80,64,44])});house([0,0],.32,.22,.18,.1,.2,[100,80,50],[120,96,66]);G.reeds=.15}
      else if(v===8){G.gb='swampwater';[[-.3,-.2],[.25,-.25],[.1,.3],[-.25,.3]].forEach(function(p){blk(p,.09,.09,.14+R()*.18,0,[150,146,132])});wall([-.45,.05],[.15,.12],.08,.1,[140,136,124])}
      else if(v===9){G.fen=1;P(8,.16,.85).forEach(function(p){mush(p,.05+R()*.04,.08+R()*.06,pick([[200,170,110],[170,80,60],[220,210,180]]))})}
      else if(v===10){G.fen=1;P(14,.08,.9).forEach(function(p){glow(p,.015,[170,255,170])})}
      else{G.gb='swampwater';G.island={x:0,y:0,r:.45};oak([0,-.02],1.2,[74,104,50]);P(4,.1,.35).forEach(function(p){rock(p,.6)})}}
    else if(t==='desert'){
      /* Each piece gets its own stretch of the dune field, so neighbouring desert pieces do not repeat one crest pattern. */
      var DRY=[[150,138,84],[128,124,74],[166,146,92],[112,116,70]];G.dox=v<2?0:v*53.7;G.doy=v<2?0:v*31.3;
      if(v===0){G.peb=.1;P(3,.3,.78).forEach(function(p){boulder(p,.7+R()*.5)});P(6,.18,.88).forEach(function(p){bush(p,.7+R()*.5,pick(DRY))});cactus(P(1,.3,.55)[0],1)}
      else if(v===1)G.dunes=2;
      else if(v===2){G.gb='rockdesert';P(14,.12,.92).forEach(function(p){rock(p,.8+R()*.8,[170,130,96])})}
      else if(v===3){pond([0,.05],.3,.2);P(8,.17,.66,function(x,y){return Math.hypot(x,y-.05)>.36}).forEach(function(p){palm2(p,.85+R()*.3)});P(9,.09,.6,function(x,y){var d=Math.hypot(x,y-.05);return d>.33&&d<.5}).forEach(function(p){bush(p,.8+R()*.5,pick([[96,140,66],[116,150,72],[84,126,70]]))});G.oasis=1}
      else if(v===4){G.rock='red';G.mesa=1;peak(-.3,-.2,.36,.5);peak(.35,.25,.32,.42)}
      else if(v===5){G.gb='salt'}
      else if(v===6)P(12,.16,.9).forEach(function(p){cactus(p,.9+R()*.3)});
      else if(v===7){G.gb='rockdesert';G.canyon=1}
      else if(v===8){for(var b8=0;b8<7;b8++){var bx=-.4+b8*.12;stem([bx,-.13],.026,.16+Math.sin(b8/6*Math.PI)*.14,[226,218,196]);stem([bx,.13],.026,.16+Math.sin(b8/6*Math.PI)*.14,[226,218,196])}blk([.5,0],.2,.15,.09,0,[226,218,196])}
      else if(v===9){pyr([0,-.02],.82,.55,[214,186,132]);G.up=.9}
      else if(v===10){[[-.3,-.1],[.2,-.3],[.3,.2],[-.1,.35]].forEach(function(p){blk(p,.1,.1,.16+R()*.16,0,[204,176,126])});wall([-.5,.2],[.0,.08],.08,.12,[196,168,120]);wall([.1,-.45],[.5,-.1],.08,.09,[196,168,120])}
      else if(v===11){P(5,.3,.75).forEach(function(p){tent(p,.1,.17,pick([[180,90,60],[200,180,140],[120,80,60]]))});glow([0,0],.035,[255,170,60])}
      /* The pieces after the first twelve are picked by hand only: Mix keeps to the first twelve so painted areas keep their look. */
      else if(v===12){G.gb='hardpan';G.peb=.12;P(4,.25,.85).forEach(function(p){boulder(p,.6+R()*.6)});P(7,.16,.9).forEach(function(p){bush(p,.7+R()*.5,pick(DRY))})}
      else if(v===13){G.dunes=0;G.wadi=1;G.peb=.1;
        P(6,.14,.95,function(x,y){return Math.abs(y-wadiY(x))<.14}).forEach(function(p){boulder(p,.5+R()*.5)});
        P(16,.08,.95,function(x,y){var d=Math.abs(y-wadiY(x));return d>.27&&d<.42}).forEach(function(p){bush(p,.8+R()*.6,pick([[112,124,66],[132,132,74],[96,112,62],[150,140,84]]))});
        P(3,.4,.9,function(x,y){var d=Math.abs(y-wadiY(x));return d>.32&&d<.48}).forEach(function(p){acacia(p,.9+R()*.3)});
        blk([-.3,wadiY(-.3)+.05],.16,.022,.016,.5,[112,90,68]);blk([.42,wadiY(.42)-.06],.12,.02,.014,-.3,[124,100,76])}
      else if(v===14){var RW=[[-1,.34],[-.4,.12],[.25,-.02],[1,-.26]],ck=[.12,.36],far=function(x,y){return lineD(x,y,RW)[0]>.18&&Math.hypot(x-ck[0],y-ck[1])>.3};G.dunes=0;G.peb=.1;track(RW,.19);
        /* The cairn: a ring of big stones, smaller ones stacked on them in narrowing courses, and a pole with a strip of cloth so it shows from far off. */
        [[7,.12,0,.95],[5,.075,.05,.85],[3,.04,.098,.72],[1,0,.14,.62]].forEach(function(c){for(var i=0;i<c[0];i++){var a=i/c[0]*6.28+c[2]*40;boulder([ck[0]+Math.cos(a)*c[1],ck[1]+Math.sin(a)*c[1]*.8],c[3]+R()*.1,pick([[158,136,110],[172,148,118],[144,122,100]]),c[2])}});
        pole([ck[0]-.005,ck[1]-.02],.34,[.25,.33,2]);
        P(5,.2,.9,far).forEach(function(p){boulder(p,.5+R()*.5)});P(7,.16,.9,far).forEach(function(p){bush(p,.7+R()*.5,pick(DRY))})}
      else if(v===15){var HW=[[-1,.36],[-.3,.2],[.3,.24],[1,.42]],WT=[226,206,170];G.dunes=0;G.peb=.1;track(HW,.15);
        mud([-.5,-.1],.26,.19,.1,.08,null,{door:[.04,.04,.06],win:[-.07]});mud([-.56,-.15],.12,.1,.17,.08,null,{win:[0]});awning([-.44,.06],.14,.08,.075,.08,CLOTH[0][0],CLOTH[0][1]);
        mud([-.1,-.37],.3,.2,.12,-.05,null,{door:[-.07,.04,.065],win:[.06]});dome([-.03,-.38],.06,.12,WT);
        mud([.34,-.22],.24,.19,.1,.12,null,{door:[.02,.04,.06],win:[-.07]});awning([.33,-.24],.1,.07,.004,.12,[168,60,48],[226,200,150],.115);awning([.36,-.05],.12,.07,.07,.12,CLOTH[1][0],CLOTH[1][1]);
        mud([.14,-.66],.22,.15,.09,0,null,{door:[.04,.035,.055]});mud([-.38,-.6],.2,.15,.09,.2,null,{door:[0,.035,.055]});
        mud([.44,.62],.22,.16,.09,-.1,null,{door:[-.04,.035,.055],win:[.05]});mud([-.42,.6],.24,.17,.1,.1,null,{door:[.05,.04,.06],win:[-.05]});awning([-.42,.6],.09,.06,.004,.1,[52,84,132],[226,214,188],.115);
        wall([-.36,-.02],[-.26,-.28],.028,.045,[196,160,116]);wall([.06,-.3],[.2,-.3],.028,.045,[196,160,116]);
        tower([.04,0],.05,.04,0,null,[156,146,132]);glow([.04,0],.03,[64,116,150]);pole([.1,0],.1);
        field([.02,.56],.3,.2,.1,[[126,150,68],[98,128,54]]);boulder([.66,-.02],.7);
        [[-.22,-.06],[-.2,.02],[.2,.0],[.52,.3]].forEach(function(p){stem(p,.013,.022,[156,96,64])});
        [[-.22,.08],[.2,.1],[.66,.26],[-.74,.12],[.22,.52]].forEach(function(p){palm2(p,.8+R()*.25)})}
      else if(v===16){var SS=[214,182,132],S2=[200,166,118],WH=[228,208,172];G.dunes=0;G.peb=.1;G.up=1;track([[0,1],[.03,.5],[0,0]],.2);
        /* The wall and its gate: crenellated curtain walls, a gatehouse with an arched way through between two taller towers, banners down their faces. */
        mud([-.6,-.06],.56,.11,.25,.03,SS,{cren:30});mud([.6,-.06],.56,.11,.25,-.03,SS,{cren:30});
        mud([-.8,-.04],.13,.16,.31,0,S2,{cren:30,win:[0]});mud([.8,-.04],.13,.16,.31,0,S2,{cren:30,win:[0]});
        mud([0,-.07],.3,.16,.33,0,S2,{cren:30,door:[0,.13,.22,1]});
        mud([-.22,-.03],.17,.2,.45,0,SS,{cren:30,ban:[0,.032,.15,.39,2]});mud([.22,-.03],.17,.2,.45,0,SS,{cren:30,ban:[0,.032,.15,.39,2]});
        pole([-.22,-.05],.15,[.08,.14,4],.45);pole([.22,-.05],.15,[.08,.14,4],.45);
        [[-.56,-.36,.15],[-.3,-.4,.12],[.02,-.44,.17],[.34,-.38,.13],[.6,-.34,.11],[-.44,-.62,.12],[-.14,-.68,.14],[.2,-.66,.11],[.46,-.58,.15],[0,-.86,.1]].forEach(function(b,i){
          mud([b[0],b[1]],.19+R()*.05,.14+R()*.03,b[2],(R()-.5)*.3,null,{win:[-.04,.04]});if(i%3===0)dome([b[0],b[1]],.05,b[2],WH);else if(i%3===1)awning([b[0],b[1]],.08,.06,.004,0,pick(CLOTH)[0],[230,210,170],b[2]+.016)});
        tower([.34,-.56],.034,.44,0,null,WH);dome([.34,-.56],.04,.44,[64,150,150],WH);
        awning([-.3,.3],.17,.1,.075,.1,CLOTH[0][0],CLOTH[0][1]);awning([-.34,.54],.15,.1,.07,-.1,CLOTH[2][0],CLOTH[2][1]);awning([.3,.34],.16,.1,.075,-.08,CLOTH[1][0],CLOTH[1][1]);awning([.36,.58],.14,.09,.07,.1,CLOTH[4][0],CLOTH[4][1]);
        [[-.3,.3],[-.34,.54],[.3,.34],[.36,.58]].forEach(function(p){blk([p[0]+.03,p[1]],.05,.04,.03,0,[150,110,70]);stem([p[0]-.04,p[1]+.01],.013,.022,[156,96,64])});
        [[-.62,.22],[.62,.2],[-.58,.5],[.66,.44],[-.16,.78],[.2,.8]].forEach(function(p){palm2(p,.8+R()*.25)})}
      else if(v===17){var KS=[212,178,130],K2=[198,162,116],KD=[186,150,106],CAM=[[178,140,96],[160,122,82],[196,160,112],[142,108,74]];G.dunes=0;G.peb=.08;G.up=.9;
        /* A caravanserai: a square walled court with one gate, corner towers, rooms round the inside, a well in the middle and the caravan's camels and goods in the yard. */
        track([[.7,.9],[.3,.6],[0,.36]],.17);
        mud([0,-.5],1.0,.1,.17,0,KS,{cren:30});mud([-.52,-.1],.1,.8,.17,0,KS,{cren:30});mud([.52,-.1],.1,.8,.17,0,K2,{cren:30});
        mud([-.32,.3],.36,.1,.17,0,KS,{cren:30,win:[-.09,.07]});mud([.32,.3],.36,.1,.17,0,K2,{cren:30,win:[-.07,.09]});
        mud([0,.31],.28,.17,.29,0,K2,{cren:30,door:[0,.11,.2,1]});pole([.1,.3],.14,[.06,.12,2],.29);
        [[-.53,-.5],[.53,-.5],[-.53,.3],[.53,.3]].forEach(function(c){mud(c,.16,.16,.22+R()*.04,0,KD,{cren:30})});
        mud([0,-.405],.9,.09,.11,0,K2,{door:[0,.07,.09,1],win:[-.36,-.24,-.12,.12,.24,.36]});
        awning([-.3,-.33],.3,.06,.085,0,[124,96,66],[146,114,78]);awning([.3,-.33],.3,.06,.085,0,[124,96,66],[146,114,78]);
        mud([-.43,-.1],.08,.52,.1,0,KD);mud([.43,-.1],.08,.52,.1,0,KD);
        tower([0,-.1],.05,.05,0,null,[150,138,122]);glow([0,-.1],.03,[60,104,128]);stem([-.05,-.1],.008,.12,[96,72,50]);stem([.05,-.1],.008,.12,[96,72,50]);slab([0,-.1],.12,.014,.13,.014,0,[96,72,50]);
        camel([-.22,-.2],.35,2,CAM[0],{load:[150,60,46]});camel([.2,-.2],2.7,2,CAM[1],{kneel:1});camel([-.16,.12],-.5,2,CAM[2],{kneel:1,load:[60,84,120]});camel([.24,.08],3.6,2,CAM[3]);
        bales([-.3,-.3],7,.14);bales([.32,-.29],6,.13);bales([-.36,.12],5,.1);
        camel([.14,.5],-2.3,2,CAM[2],{load:[150,60,46],rider:[90,70,56]});camel([.3,.62],-2.5,2,CAM[0],{load:[200,180,140]});camel([.46,.72],-2.45,2,CAM[1],{load:[96,74,56]});
        [[-.62,.56],[-.5,.7],[.66,.36]].forEach(function(p){palm2(p,.85+R()*.25)});
        P(6,.16,.95,function(x,y){return (Math.abs(x)>.62||y<-.6||y>.4)&&lineD(x,y,[[.7,.9],[.3,.6],[0,.36]])[0]>.14}).forEach(function(p){bush(p,.7+R()*.5,pick(DRY))})}
      else if(v===18){var OT=[[-.5,-.44,.13],[-.2,-.64,.11],[.22,-.62,.14],[.54,-.4,.11],[-.68,-.04,.1],[.68,-.02,.12],[-.52,.42,.12],[.54,.44,.1],[-.2,.66,.11],[.22,.68,.09]];G.dunes=0;G.peb=.06;G.up=.9;
        /* An oasis town: the spring's pool in the middle under a ring of palms, garden plots by the water, and mud-brick houses round it facing in, with a domed shrine at the back. */
        pond([0,.02],.27,.18);track([[-1,.2],[-.56,.2],[-.36,.12]],.13);track([[.36,.08],[.7,.22],[1,.2]],.13);
        P(10,.15,.62,function(x,y){var d=Math.hypot(x,y-.02);return d>.34&&d<.56}).forEach(function(p){palm2(p,.9+R()*.3)});
        P(10,.07,.5,function(x,y){var d=Math.hypot(x,y-.02);return d>.3&&d<.4}).forEach(function(p){bush(p,.8+R()*.5,pick([[96,140,66],[116,150,72],[84,126,70]]))});
        field([-.36,-.28],.18,.14,.5,[[118,146,64],[96,126,54]]);field([.38,-.26],.18,.13,-.5,[[132,150,70],[104,132,58]]);field([.02,.42],.22,.12,0,[[110,140,60],[92,120,52]]);
        wall([-.46,-.2],[-.28,-.4],.022,.04,[196,160,116]);wall([.3,-.38],[.48,-.18],.022,.04,[196,160,116]);
        OT.forEach(function(h,i){var a=Math.atan2(-h[1],-h[0])+Math.PI/2,w=.2+R()*.06,d=.15+R()*.03;mud([h[0],h[1]],w,d,h[2],Math.abs(a)>1.2&&Math.abs(a)<1.9?0:(R()-.5)*.3,null,{door:[(R()-.5)*.06,.035,.06],win:[w*.3]});
          if(i%4===0){mud([h[0]-w*.2,h[1]-d*.15],w*.45,d*.55,.09,0,null,{win:[0]});lift(h[2])}else if(i%4===1)dome([h[0]+w*.15,h[1]],.05,h[2],[226,206,170]);else if(i%4===2)awning([h[0],h[1]+d*.5],w*.6,.07,.065,0,pick(CLOTH)[0],[226,210,176])});
        mud([0,-.86],.2,.14,.13,0,[220,198,160],{door:[0,.05,.08,1]});dome([0,-.86],.075,.13,[232,222,200]);tower([.12,-.84],.025,.3,0,null,[220,198,160]);
        [[-.46,-.04],[.44,.14],[-.04,.58]].forEach(function(p){bales(p,3,.06)});camel([-.36,.3],.4,1.6,[170,132,90],{kneel:1});camel([.4,-.1],2.6,1.6,[150,116,80])}
      else if(v===19){var CS=[204,176,132],CD=[170,140,102];G.peb=.06;G.up=1.1;
        /* A fallen colossus: the statue's legs still stand on their plinth at the back, broken off at the thigh; its head lies face up and half buried in the sand before them, an open hand beside it, and broken blocks of the body further off. */
        blk([-.32,-.42],.42,.3,.11,.08,CD,[150,124,92]);blk([-.32,-.42],.36,.24,.03,.08,CS);lift(.11);
        [[-.42,-.41,.34],[-.22,-.43,.42]].forEach(function(l){blk([l[0],l[1]+.03],.1,.15,.05,.08,CS);lift(.14);stem([l[0],l[1]],.055,l[2],CS);lift(.14);boulder([l[0]+.01,l[1]+.01],.7,CD,l[2]+.12)});
        var HX=-.16,HY=.28,hs=function(dx,dy){return .2*Math.sqrt(Math.max(0,1-(dx*dx+dy*dy)/.0625))},bump=function(dx,dy,rad,up,col){O.push({k:'dm',x:HX+dx,y:HY+dy,r:rad,t:rad*.8,z:hs(dx,dy)+up-rad*.8,c:col,wc:CD})};
        dome([HX,HY],.25,0,CS,CD);
        [-1,1].forEach(function(sd){bump(sd*.06,-.05,.034,.01,[66,52,40]);bump(sd*.092,-.046,.028,.008,[66,52,40])});
        bump(0,-.01,.026,.02,[218,192,150]);bump(0,.03,.03,.026,[218,192,150]);
        mound(HX,HY+.25,.09,.22,.09);mound(HX-.27,HY-.02,.07,.1,.2);mound(HX+.26,HY+.04,.05,.1,.14);
        /* The hand lies open, palm up, fingers spread toward the back; each finger a rounded log of stone. */
        var HD=[.42,.12];O.push({k:'dm',x:HD[0],y:HD[1],r:.13,t:.07,c:CS,wc:CD});
        [[-.5,.24,.05],[-.17,.28,.052],[.15,.27,.05],[.46,.22,.045],[-1.45,.17,.055]].forEach(function(fg){var a=-Math.PI/2+fg[0],ca=Math.cos(a),sa=Math.sin(a),L=fg[1];O.push({k:'fl',x:HD[0]+ca*(.09+L/2),y:HD[1]+sa*(.09+L/2)*.9,w:L,d:fg[2],t:.05,th:.05,ca:ca,sa:sa,r:L/2+.02,c:CS,c2:CS,n:0,dh:.022})});
        mound(.46,.32,.06,.14,.08);mound(.2,.1,.04,.06,.1);
        boulder([.4,-.5],2.2,CS);boulder([.54,-.42],1.6,CD);boulder([.3,-.4],1.2,CS);boulder([-.62,.0],1.2,CD);
        P(7,.12,.92,function(x,y){return Math.hypot(x+.16,y-.28)>.32&&Math.hypot(x+.32,y+.42)>.3&&Math.hypot(x-.42,y+.04)>.36}).forEach(function(p){boulder(p,.5+R()*.5,pick([CS,CD,[186,156,116]]))});
        P(4,.25,.9,function(x,y){return y>.5||x<-.6}).forEach(function(p){bush(p,.7+R()*.4,pick(DRY))})}
      else if(v===20){var TS=[222,192,146],TD=[196,160,114];G.mesa=1;G.mesac=[[196,150,104],[214,172,124],[176,130,90],[222,190,140]];G.up=1.2;G.dunes=0;G.peb=.1;
        /* A rock-cut tomb: a temple front carved into the cliff, columns under a pediment, a dark doorway, a second storey above with an urn, and smaller graves cut along the rock face. */
        peak(0,-.78,.8,.7);
        mud([0,-.1],.44,.06,.5,0,TS,{door:[0,.11,.2]});
        for(var c20=0;c20<6;c20++){stem([-.18+c20*.072,-.05],.016,.26,TS)}
        slab([0,-.06],.48,.06,.32,.06,0,TS,[204,172,128],40,0);slab([0,-.07],.28,.05,.39,.07,0,TS);
        [-.13,0,.13].forEach(function(x){stem([x,-.08],.016,.52,TS)});slab([0,-.08],.34,.04,.56,.04,0,TS);dome([0,-.08],.04,.56,TS,TD);
        blk([0,.03],.34,.06,.025,0,[184,150,108]);blk([0,.08],.28,.05,.012,0,[176,142,100]);
        [[-.46,-.2,.1],[-.38,-.16,.24],[.4,-.18,.18],[.5,-.24,.3]].forEach(function(g){blk([g[0],g[1]],.07,.03,.1,0,TD);lift(g[2]);blk([g[0],g[1]+.01],.04,.02,.075,0,[54,42,34]);lift(g[2])});
        track([[0,.1],[.06,.6],[-.04,1]],.14);
        P(6,.13,.9,function(x,y){return y>.15&&Math.abs(x-.02)>.12}).forEach(function(p){boulder(p,.6+R()*.5,pick([[196,160,114],[176,138,98]]))});P(5,.16,.9,function(x,y){return y>.25}).forEach(function(p){bush(p,.7+R()*.5,pick(DRY))})}
      else if(v===21){var SW=[[236,232,224],[222,216,204],[244,240,232]],SG=[[216,210,198],[200,194,182]];G.gb='hardpan';G.peb=.04;G.up=.9;
        /* A salt mine: a white pit cut in steps, rows of drying pans beside it, slabs of salt cut and stacked to dry, a shelter of canvas for the cutters and a camel to haul. */
        G.pit={x:-.22,y:-.24,r:.34,d:.16,c:[226,220,210]};
        [[-.44,-.26,.09],[-.12,-.42,.06],[.02,-.12,.04]].forEach(function(s){blk([s[0],s[1]],.14,.08,.03,.3,SG[0]);lift(-s[2])});
        for(var r21=0;r21<3;r21++)for(var c21=0;c21<3;c21++)field([.3+c21*.17,.1+r21*.15-c21*.02],.15,.12,0,[[226,220,208],[208,200,186]]);
        [[.42,-.38],[.62,-.28],[-.5,.38],[-.26,.5]].forEach(function(p,i){for(var k21=0;k21<6+i%2*3;k21++){var sp=[p[0]+(k21%3-1)*.075+(R()-.5)*.012,p[1]+Math.floor(k21/3)*.06];blk(sp,.068,.05,.04,(R()-.5)*.2,pick(SW),SG[1]);if(k21%3!==2){blk(sp,.064,.048,.036,(R()-.5)*.2,pick(SW),SG[1]);lift(.04);if(k21%3===0){blk(sp,.06,.045,.034,(R()-.5)*.2,pick(SW),SG[1]);lift(.076)}}}});
        awning([.1,.44],.2,.12,.08,.1,[150,120,86],[176,146,104]);bales([.12,.47],3,.06);
        mud([-.56,-.62],.2,.15,.09,0,null,{door:[0,.04,.06]});track([[-.2,.18],[-.1,.5],[0,1]],.14,[198,186,168]);
        camel([-.06,.7],-1.6,1.7,[170,132,90],{load:[236,232,224]});camel([.2,.72],-2.4,1.7,[150,116,80],{kneel:1})}
      else if(v===22){var AR=[[208,150,100],[196,134,88],[222,170,118]];G.peb=.08;G.up=1.2;
        /* A wind-carved arch: a sandstone span springing from two weathered legs, thick at the feet and thin at the crown, with fallen blocks and smaller pinnacles round it. Rubble lines the foot of the span because a floating slab paints the ground under it flat, and the stones give that strip a rock colour. */
        var AL=1.04,AH=.46,AY=-.08;
        for(var s22=-AL/2;s22<=AL/2+.001;s22+=.026){var e22=2*s22/AL,ae=Math.abs(e22),und=AH*Math.sqrt(Math.max(0,1-e22*e22)),thk=.09+.32*Math.pow(ae,5),tp=und+thk,sh=.9+.1*Math.cos(e22*2.2);
          slab([s22,AY],.026,.15+.09*e22*e22,tp,ae>.9?tp:thk,0,[AR[0][0]*sh,AR[0][1]*sh,AR[0][2]*sh])}
        for(var b22=-.36;b22<=.36;b22+=.06)boulder([b22,AY+.09+R()*.02],.55+R()*.35,pick(AR));
        [[-AL/2-.04,AY],[AL/2+.04,AY]].forEach(function(f){boulder([f[0],f[1]+.08],1.6,AR[1]);boulder([f[0]+(f[0]<0?-.07:.07),f[1]+.02],1.2,AR[2])});
        [[-.6,.4,.3],[.56,.42,.22],[.36,-.6,.34]].forEach(function(s){spire([s[0],s[1]],.06,s[2],pick(AR));boulder([s[0]+.05,s[1]+.04],.7,pick(AR))});
        P(8,.12,.9,function(x,y){return Math.abs(y+.08)>.2}).forEach(function(p){boulder(p,.6+R()*.6,pick(AR))});P(5,.16,.9,function(x,y){return y>.2}).forEach(function(p){bush(p,.7+R()*.4,pick(DRY))})}
      else if(v===23){var CH=[-.5,-.18,.14,.46];G.dunes=0;G.peb=.04;
        /* A date palm grove: palms planted in rows along irrigation ditches fed from a well at the head, crops between, a mud wall round it against the sand. */
        river([[-.9,-.6],[.9,-.6]],.045);CH.forEach(function(x){river([[x,-.6],[x+.02,.82]],.035)});
        CH.forEach(function(x,i){if(i<3)field([x+.16,.1],.22,1.2,0,i%2?[[112,138,58],[96,122,50]]:[[136,146,70],[118,132,60]])});
        CH.forEach(function(x,i){for(var y=-.44+(i%2)*.11;y<.78;y+=.22+R()*.03){if(inHex(x+.07,y,.08))palm2([x+.07+(R()-.5)*.03,y],.95+R()*.3)}});
        tower([-.62,-.68],.06,.06,0,null,[156,146,132]);glow([-.62,-.68],.035,[60,104,128]);pole([-.56,-.68],.16);slab([-.6,-.7],.18,.012,.16,.012,-.3,[96,72,50]);
        wall([-.72,-.76],[.6,-.76],.03,.07,[196,160,116]);wall([.72,-.62],[.72,.38],.03,.07,[196,160,116]);wall([-.74,-.6],[-.74,.32],.03,.06,[186,150,106]);
        mud([.6,.64],.18,.14,.09,.1,null,{door:[0,.035,.055]});bales([.42,.68],3,.06)}
      else if(v===24){var WS=[200,168,122],WD=[168,136,98];G.peb=.1;G.up=1.25;
        /* A ruined watchtower on a rise: a tall square mud-brick tower whose top has fallen, one corner still standing high, the rubble of its upper storeys round its foot, a broken ring wall and a path up. */
        mound(.0,-.08,.24,.34,.3);
        mud([0,-.12],.28,.28,.42,0,WS,{win:[-.06,.07],door:[.04,.06,.1,1]});mud([-.09,-.21],.1,.1,.22,0,WD);lift(.42);mud([.1,-.22],.08,.08,.1,0,WD);lift(.42);mud([-.11,-.05],.06,.06,.06,0,WD);lift(.42);
        [[.1,.02],[.16,-.1],[-.14,.02],[.0,.06],[.12,.08]].forEach(function(b){boulder(b,.7+R()*.4,pick([WS,WD,[184,152,110]]))});
        blk([.24,.0],.16,.05,.04,.7,WD);blk([-.22,-.02],.12,.05,.035,-.5,WS);
        wall([-.3,-.32],[-.36,0],.04,.08,WD);wall([-.36,0],[-.2,.2],.04,.05,WD);wall([.2,-.36],[.34,-.18],.04,.07,WD);wall([.34,-.18],[.32,0],.04,.03,WD);
        track([[-.12,.18],[-.3,.5],[-.2,1]],.12);
        stem([.42,.32],.012,.16,[86,70,56]);stem([.44,.3],.007,.08,[86,70,56]);lift(.1);
        P(6,.14,.9,function(x,y){return Math.hypot(x,y+.08)>.45}).forEach(function(p){boulder(p,.5+R()*.5)});P(6,.16,.9,function(x,y){return Math.hypot(x,y+.08)>.4}).forEach(function(p){bush(p,.7+R()*.5,pick(DRY))})}
      else if(v===25){var VW=[228,210,176],VC=[[214,180,134],[204,168,122],[220,190,146]];G.dunes=0;G.peb=.06;G.up=.9;
        /* A small village: a few mud-brick houses, each roofed with a dome or two, round a well in an open square; yard walls, palms, and the tracks that bring people in. */
        track([[-1,.42],[-.5,.22],[-.1,.06]],.13);track([[.1,-.04],[.5,-.3],[1,-.36]],.12);track([[.02,.1],[.1,.55],[.02,1]],.12);
        tower([0,0],.055,.05,0,null,[156,146,132]);glow([0,0],.032,[60,104,128]);stem([-.06,0],.009,.13,[96,72,50]);stem([.06,0],.009,.13,[96,72,50]);slab([0,0],.14,.014,.14,.014,0,[96,72,50]);
        blk([.13,.08],.12,.04,.022,.2,[150,140,124]);blk([.13,.08],.1,.024,.024,.2,[70,104,116],[150,140,124]);
        var VH=[[-.44,-.3,.22,.17,.1],[.08,-.5,.24,.18,-.08],[.5,-.08,.2,.16,.2],[-.52,.16,.19,.15,-.15],[.36,.42,.2,.15,.1],[-.24,.52,.18,.14,0]];
        VH.forEach(function(h,i){var hg=.09+R()*.025;mud([h[0],h[1]],h[2],h[3],hg,h[4],pick(VC),{door:[(R()-.5)*.05,.035,.06],win:[h[2]*.3]});dome([h[0],h[1]],Math.min(h[2],h[3])*.44,hg,VW);
          if(i%2===0){var ax=h[0]+h[2]*.6*(h[0]<0?-1:1);mud([ax,h[1]-.03],.11,.11,hg*.78,h[4],pick(VC));dome([ax,h[1]-.03],.045,hg*.78,VW)}});
        wall([-.3,-.18],[-.22,-.36],.022,.045,[196,160,116]);wall([.3,.3],[.5,.24],.022,.04,[196,160,116]);wall([-.36,.32],[-.12,.4],.022,.04,[196,160,116]);
        [[-.2,-.14],[.28,-.24],[-.7,-.08],[.7,.24],[-.02,.76],[.62,-.5],[-.16,.26]].forEach(function(p){palm2(p,.85+R()*.3)});
        bales([.24,.14],3,.06);bales([-.3,.04],2,.05);camel([.34,.18],2.6,1.6,[170,132,90],{kneel:1});
        P(5,.16,.95,function(x,y){return Math.hypot(x,y)>.72}).forEach(function(p){bush(p,.7+R()*.5,pick(DRY))})}
      else if(v===26){var BS=[[190,140,96],[208,162,114],[172,124,86],[218,180,130]],BT=[194,166,126],BTD=[164,138,104],BX=-.02,BY=-.2;G.mesa=1;G.mesac=BS;G.dunes=0;G.peb=.08;G.up=1.3;
        /* A beacon: a slim round signal tower of dressed stone, whole and kept, on a sandstone outcrop; an iron fire basket burns on its top. Steps climb the rock to its door, and the keeper's hut and woodpile stand below. */
        peak(BX,BY+.04,.4,.24);peak(.26,.02,.2,.12);peak(-.34,.06,.16,.08);
        tower([BX,BY],.08,.38,0,null,BT);tower([BX,BY],.09,.06,0,null,BTD);mud([BX,BY+.07],.05,.03,.1,0,BT,{door:[0,.034,.075,1],rock:1});
        [-.5,.5,1.57,-1.57].forEach(function(a){blk([BX+Math.cos(a)*.072,BY+Math.sin(a)*.068],.014,.014,.026,0,[60,50,44]);lift(.39)});
        disc([BX,BY],.064,.405,.022,[60,50,44]);tent([BX,BY],.062,.14,[250,126,40]);lift(.405);emit();tent([BX+.01,BY+.008],.04,.21,[255,196,96]);lift(.405);emit();tent([BX-.02,BY+.004],.024,.14,[255,232,164]);lift(.405);emit();
        for(var s26=0;s26<6;s26++)blk([.12+s26*.045,.08+s26*.035],.06,.03,.012,.6,[168,124,88]);
        mud([.42,.36],.2,.15,.085,.15,null,{door:[0,.035,.06],win:[.06]});dome([.42,.36],.06,.085,[226,206,170]);for(var w26=0;w26<5;w26++)blk([.22+(R()-.5)*.03,.44+w26*.012],.13,.018,.016+w26%2*.012,.1+(R()-.5)*.1,pick([[112,84,58],[124,92,62],[98,74,52]]));
        track([[.4,.46],[.34,.7],[.2,1]],.12);
        P(9,.12,.95,function(x,y){return Math.hypot(x-BX,y-BY)>.42}).forEach(function(p){boulder(p,.6+R()*.6,pick([[196,150,104],[176,130,90]]))});P(5,.16,.95,function(x,y){return Math.hypot(x-BX,y-BY)>.46}).forEach(function(p){bush(p,.7+R()*.5,pick(DRY))})}
      else if(v===27){G.dunes=0;G.wadi=1;G.wadiF=1;var WY=function(x){return wadiY(-x)};G.peb=.08;
        /* A wadi in the dry season: the wash between its banks, the last of its water standing in two shrinking pools ringed with cracked mud, and acacias and green scrub along the banks where water lies close under the sand. */
        pond([-.34,WY(-.34)+.01],.14,.3);pond([.32,WY(.32)],.1,.35);
        P(7,.24,.95,function(x,y){var d=Math.abs(y-WY(x));return d>.3&&d<.52}).forEach(function(p){acacia(p,.95+R()*.35)});
        P(18,.07,.95,function(x,y){var d=Math.abs(y-WY(x));return d>.26&&d<.46}).forEach(function(p){bush(p,.8+R()*.6,pick([[96,124,60],[112,134,66],[84,112,58],[130,136,74]]))});
        P(5,.13,.9,function(x,y){return Math.abs(y-WY(x))<.13&&Math.hypot(x+.34,y-WY(-.34))>.2&&Math.hypot(x-.32,y-WY(.32))>.16}).forEach(function(p){boulder(p,.5+R()*.5)});
        blk([0,WY(0)+.05],.16,.022,.016,.3,[112,90,68])}
      else if(v===28){var RS=[[202,146,98],[220,168,118],[180,124,84],[228,188,138]],RSD=[170,118,80];G.rock='red';G.snowline=9;G.dunes=0;G.peb=.12;G.up=1.1;
        /* A sandstone outcrop: a heap of rounded, wind-worn rock, a low cave mouth at its foot with a fallen slab beside it, and broken blocks scattered round. */
        peak(-.08,-.2,.52,.42);peak(.3,-.06,.3,.24);peak(-.44,.06,.24,.16);
        mud([-.04,.14],.22,.09,.14,.05,RS[2],{door:[0,.09,.09,1],rock:1});
        boulder([-.2,.18],1.8,RS[0]);boulder([.12,.2],1.5,RS[1]);boulder([-.04,.07],1.6,RS[0],.12);boulder([.2,.26],.9,RSD);
        blk([.26,.32],.14,.06,.03,.5,RS[1]);
        P(12,.1,.95,function(x,y){return y>.2||Math.hypot(x+.08,y+.2)>.62}).forEach(function(p){boulder(p,.5+R()*.8,pick(RS))});P(5,.16,.95,function(x,y){return y>.3}).forEach(function(p){bush(p,.7+R()*.5,pick(DRY))})}
      else if(v===29){var WST=[164,152,134],WD=[96,72,50];G.peb=.12;
        /* An old well alone in the sand: a stone curb with a frame and a pulley over it, a bucket on the curb, a stone trough beside it, and the tracks of travellers and herds all leading to it. */
        [[[-1,.3],[-.42,.12],[-.08,.03]],[[1,.08],[.42,0],[.1,-.01]],[[.24,1],[.1,.42],[.02,.1]],[[-.36,-1],[-.14,-.42],[-.02,-.1]]].forEach(function(L){track(L,.13)});
        slab([0,.02],.5,.4,.012,.012,.2,[178,160,132],[164,146,120],30);
        tower([0,0],.1,.085,0,null,WST);glow([0,0],.062,[36,70,90]);
        stem([-.12,-.005],.016,.27,WD);stem([.12,-.005],.016,.27,WD);slab([0,-.005],.3,.024,.28,.024,0,WD);disc([0,-.005],.026,.27,.03,[70,54,40]);stem([0,-.005],.004,.27,[170,150,120]);
        tower([.11,.08],.028,.045,0,null,[118,88,60]);lift(.085);
        blk([.32,.16],.28,.09,.055,.25,[150,140,124]);blk([.32,.16],.24,.06,.057,.25,[64,98,108],[150,140,124]);
        blk([-.24,.16],.07,.05,.04,.4,[176,110,74]);blk([-.2,.22],.04,.04,.024,-.3,[176,110,74]);stem([-.36,-.1],.018,.09,WD);stem([.18,-.24],.018,.08,WD);
        P(6,.18,.92,function(x,y){return Math.hypot(x,y)>.4}).forEach(function(p){boulder(p,.5+R()*.5)});P(7,.16,.92,function(x,y){return Math.hypot(x,y)>.4}).forEach(function(p){bush(p,.7+R()*.5,pick(DRY))});acacia([-.46,-.36],1.1)}
      else if(v===30){G.peb=.04;
        /* A stand of wild palms in a hollow between dunes, where water lies close under the sand: tall and young palms crowded together, dead fronds and a fallen trunk under them, scrub round the edge. */
        mound(0,.04,-.05,.32,.26);
        P(10,.11,.42).forEach(function(p){palm2([p[0],p[1]+.04],.7+R()*.55)});
        blk([.26,.24],.28,.03,.03,.5,[122,96,68]);boulder([.38,.3],.6,[120,94,66]);
        P(8,.05,.5).forEach(function(p){blk([p[0],p[1]+.04],.1,.025,.008,R()*3,pick([[150,122,76],[138,110,70],[164,134,84]]))});
        P(14,.07,.72,function(x,y){var d=Math.hypot(x,y-.04);return d>.36&&d<.64}).forEach(function(p){bush(p,.8+R()*.6,pick([[106,132,64],[124,140,70],[96,120,60],[146,146,80]]))})}
    }
    else if(t==='snow'){
      if(v===14){road([[-1,.36],[-.3,.12],[.4,-.04],[1,-.2]],.3,[206,212,220]);
        /* A herd moving across the snow, bunched close and all heading one way, antlers up; the herder's tent, sled and fire behind them, and a few pines. */
        var RH=P(10,.12,.42).map(function(p){return [p[0]*1.35+.02,p[1]*.62+.1-p[0]*.15]});
        RH.forEach(function(p){beast(p,Math.PI+.25+(R()-.5)*.4,1.75,pick([[112,90,70],[98,80,64],[132,110,86],[86,72,60]]),{ant:[206,190,160],head:[150,130,108]})});
        tent([.52,-.42],.11,.22,[140,112,84]);glow([.38,-.36],.026,[255,170,60]);slab([.34,-.24],.16,.06,.03,.015,.3,[120,92,62],[100,76,52],50);
        P(9,.12,.88,function(x,y){return Math.hypot(x,y-.08)>.58&&Math.hypot(x-.5,y+.42)>.2}).forEach(function(p){con(p,.9,[34,66,50])})}
      else if(v===15){G.snowy=1;mound(0,0,.08,.5);
        /* A stone fort in the snow: curtain walls with snow on their walks, round towers with snow-capped cones, a gatehouse, a hall with a smoking chimney, and a trampled road up to the gate. */
        var SW2=[160,156,150],SR2=[84,72,64],SC=[[-.48,-.1],[-.12,-.46],[.42,-.36],[.52,.12],[.18,.46],[-.32,.4]];
        for(var sk=0;sk<6;sk++){if(sk===4)continue;wall(SC[sk],SC[(sk+1)%6],.055,.13,SW2)}wall([.18,.46],[.02,.44],.055,.13,SW2);wall([-.14,.43],[-.32,.4],.055,.13,SW2);
        SC.forEach(function(c){tower(c,.07,.22,.12,SR2,SW2)});tower([-.06,.44],.06,.2,0,null,SW2);
        house([-.06,-.08],.38,.18,.14,.1,.2,SR2,[136,110,84]);house([.24,-.08],.16,.12,.1,.07,1.6,SR2,[136,110,84]);blk([-.32,.06],.14,.12,.1,0,[140,136,130]);
        tower([.0,.1],.08,.34,.13,SR2,SW2);glow([-.02,.06],.012,[255,180,90]);
        road([[-.06,.44],[0,.7],[-.15,1]],.12,[196,200,206]);P(10,.12,.95,function(x,y){return Math.hypot(x,y)>.72}).forEach(function(p){con(p,1,[34,66,50])})}
      else if(v===12){road([[-1,.2],[0,.05],[1,-.1]],.07,[200,200,206]);town(9,.8,.2,1,function(x,y){return Math.abs(y-.05+x*.15)>.1});tower([.05,-.32],.06,.28,.1,[110,70,60],[200,190,170]);P(8,.13,.93,function(x,y){return Math.hypot(x,y)>.72}).forEach(function(p){con(p,1,[34,66,50])});P(3,.2,.5).forEach(function(p){glow(p,.015,[255,190,110])})}
      else if(v===13){var FR=[[-.9,-.6],[-.4,-.2],[0,-.05],[.35,.25],[.9,.6]];river(FR,.26);G.ice=1;P(22,.12,.93,function(x,y){return lineD(x,y,FR)[0]>.2}).forEach(function(p){con(p,.9+R()*.3,[34,66,50])});P(4,.15,.9,function(x,y){return lineD(x,y,FR)[0]<.13}).forEach(function(p){rock(p,.7,[110,106,100])})}else if(v===0)P(7,.2,.8).forEach(function(p){con(p,1,[34,66,50])});
      else if(v===1)P(30,.12,.92).forEach(function(p){con(p,1,[34,66,50])});
      else if(v===2)P(9,.2,.85).forEach(function(p){O.push({k:'c',x:p[0],y:p[1],r:.06+R()*.03,b:0,t:.35+R()*.22,c:[150,200,230],ice:1})});
      else if(v===3){pond([0,0],.62,.12);G.ice=1}
      else if(v===4){G.crev=1}
      else if(v===5){P(4,.38,.62).forEach(function(p){mound(p[0],p[1],.1+R()*.08,.24+R()*.08)});P(4,.2,.85).forEach(function(p){con(p,.9,[34,66,50])})}
      else if(v===6){G.gb='tundra';P(5,.2,.85).forEach(function(p){rock(p,.8,[120,116,108])})}
      else if(v===7)P(12,.15,.9).forEach(function(p){rock(p,1.2+R()*.6,[110,106,100])});
      else if(v===8){[[-.3,-.1],[.2,-.3],[.3,.2]].forEach(function(p){blk(p,.1,.1,.15+R()*.15,0,[160,156,150])});wall([-.5,.28],[.1,.22],.08,.1,[150,146,140]);G.snowy=1}
      else if(v===9){P(4,.34,.62).forEach(function(p){O.push({k:'o',x:p[0],y:p[1],r:.13,b:0,t:.11,c:[214,226,238]});blk([p[0],p[1]+.13],.06,.05,.05,0,[30,36,46])});glow([0,0],.04,[255,170,60])}
      else if(v===10){mound(0,-.12,.3,.36);blk([0,.24],.2,.06,.14,0,[24,30,40])}
      else{pond([0,.05],.35,.25);G.wcol=[60,150,170];G.steam=1;P(6,.12,.9,function(x,y){return Math.hypot(x,y-.05)>.42}).forEach(function(p){rock(p,.8,[110,106,100])})}}
    else if(t==='water'){
      if(v===14){/* A big merchant ship under full sail, heading toward the viewer, with a raised stern and three masts. */
        ship([0,0],1.05,.78,.2,{hull:[86,62,42],deck:[156,124,86],sail:[238,228,204],h:.07,masts:[[-.2,.42],[.02,.52],[.2,.4]],flag:[176,40,36]})}
      else if(v===15){G.island={x:0,y:.02,r:.42};
        /* A rock in the sea with a tall stone lighthouse, its lamp lit, the keeper's cottage beside it, steps to a jetty and a rowing boat. */
        P(14,.08,.5,function(x,y){return Math.hypot(x,y-.02)>.3}).forEach(function(p){boulder(p,1.2+R()*.9,pick([[128,124,118],[110,108,104],[146,140,132]]))});
        tower([-.04,-.08],.09,.56,0,null,[214,208,196]);tower([-.04,-.08],.055,.1,.08,[160,50,40],[250,236,170]);lift(.56);glow([-.04,-.08],.04,[255,236,150]);
        disc([-.04,-.08],.11,.56,.02,[70,66,64]);
        house([.17,.02],.2,.13,.08,.07,.3,[110,70,56],[226,220,206]);blk([.2,-.16],.08,.07,.05,.3,[200,194,182]);
        slab([.08,.5],.06,.22,.03,.018,0,[120,92,62],[100,76,52],50);blk([.17,.56],.12,.05,.025,.2,[110,80,52]);
        P(4,.1,.25,function(x,y){return y>.1}).forEach(function(p){bush(p,1.2,[96,120,56])})}
      else if(v===12){[[-.35,-.25,.3],[.2,-.38,-.2],[.35,.15,.5],[-.25,.3,-.1],[.0,.0,.9]].forEach(function(b){blk([b[0],b[1]],.28,.09,.045,b[2],[110,80,52],[86,62,42]);stem([b[0],b[1]],.012,.24,[90,70,50]);blk([b[0]+.015,b[1]-.003],.13,.018,.2,b[2],[232,222,200])})}
      else if(v===13){G.island={x:0,y:0,r:.42};house([-.04,-.05],.22,.13,.09,.08,.1,[110,70,56],[226,220,206]);tower([.13,-.1],.045,.22,.09,[110,70,56],[226,220,206]);P(3,.1,.32,function(x,y){return y>.05}).forEach(function(p){oak(p,.6)});blk([.0,.4],.05,.18,.015,0,[110,80,52]);P(4,.2,.5,function(x,y){return Math.hypot(x,y)>.32}).forEach(function(p){rock(p,.6,[120,116,108])})}else if(v===1)G.calm=1;else if(v===2)G.rough=1;else if(v===3){G.wcol=[70,150,160];G.shallow=1}
      else if(v===4){G.wcol=[60,140,160];G.reef=1}
      else if(v===5)P(6,.18,.8).forEach(function(p){rock(p,1.5,[96,96,92])});
      else if(v===6){G.island={x:0,y:0,r:.35};oak([.02,-.02],1);rock([-.12,.08],.6)}
      else if(v===7)G.kelp=1;else if(v===8)G.whirl=1;
      else if(v===9)G.floes=1;
      else if(v===10){blk([-.05,0],.42,.13,.07,.5,[96,70,46],[80,58,38]);blk([.32,.25],.16,.12,.05,.9,[90,66,44]);stem([.0,-.03],.02,.3,[90,66,44]);stem([-.2,-.12],.016,.16,[90,66,44])}
      else if(v===11)P(5,.25,.8).forEach(function(p){stem(p,.06,.25+R()*.2,[130,120,104])})}
    else if(t==='town'){G.gb='townground';
      if(v===14){road([[-1,.38],[1,.22]],.08);road([[-.1,-1],[.0,.25]],.07);
        /* A great cathedral at the heart of the town: a long nave and transept under slate, twin west towers and a spire over the crossing, set in its own close with the town packed round it. */
        var CA=.12,cc=Math.cos(CA),cs=Math.sin(CA),cat=function(u,v){return [u*cc-v*cs,u*cs+v*cc-.08]},CS=[206,198,180],CSL=[74,78,92];
        road([cat(-.5,0),cat(.45,0)],.42,[176,166,148]);
        house(cat(0,0),.62,.2,.2,.12,CA,CSL,CS);house(cat(.12,0),.18,.5,.2,.12,CA+Math.PI/2,CSL,CS);tower(cat(.33,0),.1,.2,.1,CSL,CS);
        tower(cat(-.31,-.08),.065,.42,.2,CSL,CS);tower(cat(-.31,.08),.065,.42,.2,CSL,CS);tower(cat(.12,0),.045,.3,.3,CSL,CS);lift(.06);
        [[-.15,-.11],[0,-.11],[.24,-.11],[-.15,.11],[0,.11],[.24,.11]].forEach(function(q){stem(cat(q[0],q[1]),.014,.22,[190,182,166])});
        town(20,.9,.16,1,function(x,y){var u=x*cc+(y+.08)*cs,v=-x*cs+(y+.08)*cc;return (Math.abs(u)>.52||Math.abs(v)>.26)&&Math.abs(y-.3+x*.08)>.08&&Math.abs(x+.05+y*.05)>.06})}
      else if(v===15){G.gb='dirt';
        /* A mining town: the pithead frame over the shaft with its winding wheel and back-stays, the engine house and its tall chimney, black spoil heaps, a tramway out to them, and rows of miners' cottages. */
        var MS=[[64,60,58],[78,72,68],[56,52,52]],TW=[100,74,52];
        [[.42,-.42,.24,.3],[.64,-.08,.16,.2],[.18,-.66,.14,.17]].forEach(function(s){tent([s[0],s[1]],s[2],s[3],pick(MS));P(4,.05,s[2]*.6).forEach(function(p){boulder([s[0]+p[0],s[1]+s[2]*.5+p[1]*.4],.5,pick(MS))})});
        var HF=[-.06,-.18],HT=.5;[[-.07,-.05],[.07,-.05],[-.07,.05],[.07,.05]].forEach(function(o){stem([HF[0]+o[0],HF[1]+o[1]],.013,HT,TW)});slab(HF,.11,.07,HT+.02,.03,0,[110,80,56]);
        for(var bs=0;bs<11;bs++){var bf=bs/10;[-1,1].forEach(function(sd){slab([HF[0]+sd*.07,HF[1]-.07-bf*.26],.014,.016,HT*(1-bf)*.92+.01,.02,0,TW)})}
        for(var wk=0;wk<20;wk++){var wa=wk/20*6.28,wz=HT+.1+Math.sin(wa)*.08;slab([HF[0]+Math.cos(wa)*.08,HF[1]+.03-Math.sin(wa)*.004],.018,.014,wz,.018,0,[54,50,48])}slab([HF[0],HF[1]+.03],.16,.012,HT+.105,.012,0,[54,50,48]);
        blk([HF[0],HF[1]],.12,.12,.03,0,[40,36,34]);
        blk([-.36,-.24],.24,.16,.18,0,[156,96,68],[138,84,60]);house([-.36,-.24],.24,.16,.18,.07,0,[70,72,80],[138,84,60]);stem([-.46,-.34],.035,.62,[124,78,60]);
        track([[HF[0],HF[1]+.02],[.2,-.32],[.44,-.4]],.06,[64,58,54]);slab([.2,-.32],.07,.05,.045,.035,-.3,[90,76,64]);slab([.32,-.36],.07,.05,.045,.035,-.3,[90,76,64]);
        for(var mr=0;mr<2;mr++){for(var mc=0;mc<4;mc++){var mx=-.56+mc*.19+mr*.05,my=.24+mr*.27+(R()-.5)*.03;house([mx,my],.15,.12,.07+R()*.015,.055,(R()-.5)*.1,pick([[78,76,84],[90,86,92],[120,66,52]]),pick([[150,98,76],[160,110,86],[140,90,72]]));blk([mx,my+.1],.13,.07,.012,0,[96,84,70])}}
        road([[-1,.06],[1,-.04]],.09,[110,96,80]);road([[-.06,-.08],[-.08,.06]],.06,[110,96,80]);
        [[.3,.3,.1],[.5,.26,-.1],[.38,.52,0],[.6,.48,.15]].forEach(function(h){house([h[0],h[1]],.15,.11,.07,.05,h[2],pick([[78,76,84],[120,66,52]]),pick([[150,98,76],[160,110,86]]))});P(5,.06,.2).forEach(function(p){glow([p[0]+.1,p[1]+.42],.01,[255,180,90])})}
      else if(v===12){road([[-1,.2],[1,-.15]],.07);road([[0,-1],[0,1]],.07);town(18,.86,.17,1,function(x,y){return Math.hypot(x,y)>.32&&Math.abs(x)>.07&&Math.abs(y-.02+x*.17)>.08});
        for(var m=0;m<6;m++){var am=m/6*Math.PI*2+.3,cl=CLOTH[m%CLOTH.length];awning([Math.cos(am)*.17,Math.sin(am)*.15],.1,.07,.06,am,cl[0],cl[1])}stem([0,0],.035,.07,[170,164,150])}
      else if(v===13){var TR=[[-.2,-1],[-.05,-.3],[.08,.2],[.25,1]];G.wcol=[48,96,120];river(TR,.17);road([[-1,.1],[1,-.08]],.07);blk([.0,.0],.25,.1,.035,-.05,[170,162,148]);
        town(18,.86,.17,1,function(x,y){return lineD(x,y,TR)[0]>.17&&Math.abs(y-.0+x*.09)>.08});blk([.18,.52],.2,.05,.02,0,[110,82,52])}else if(v===0){town(4,.62,.3,1);field([.3,.4],.5,.3,.2,[[176,150,80],[160,134,70]]);road([[-1,.1],[1,-.1]],.06)}
      else if(v===1){road([[-1,.15],[1,-.1]],.07);road([[.05,-1],[-.05,1]],.06);town(9,.8,.24,1,function(x,y){return Math.abs(y-.15+x*.12)>.1&&Math.abs(x+y*.05)>.09});stem([.12,.05],.025,.03,[120,116,110])}
      else if(v===2){road([[-1,.1],[1,-.05]],.07);road([[.0,-1],[.0,1]],.07);town(20,.86,.17,1,function(x,y){return Math.abs(y-.1+x*.07)>.08&&Math.abs(x)>.08});house([-.3,-.45],.3,.2,.16,.1,0,[80,82,100],[210,200,180])}
      else if(v===3){ring(8,.82,.05,.1,[160,152,140],{rf:.06,rc:[90,90,100]});road([[0,-1],[0,1]],.06);town(22,.7,.16,1,function(x,y){return Math.abs(x)>.07})}
      else if(v===4){ring(8,.84,.05,.11,[176,168,152],{rf:.07,rc:[60,70,110]});town(14,.74,.17,1,function(x,y){return Math.hypot(x,y)>.3});blk([0,0],.32,.27,.18,0,[170,162,146]);[[-.16,-.13],[.16,-.13],[-.16,.13],[.16,.13]].forEach(function(q){tower(q,.06,.3,.12,[60,70,110],[176,168,152])});tower([0,0],.09,.46,.16,[60,70,110],[186,178,162])}
      else if(v===5){mound(0,0,.2,.45);ring(6,.5,.06,.12,[150,144,132],{rf:0});blk([0,0],.3,.26,.22,0,[156,150,138]);tower([.08,-.06],.07,.4,0,null,[156,150,138]);house([-.25,.25],.2,.13,.07,.05,.3,[120,64,48],[200,186,160])}
      else if(v===6){G.gb='plains';tower([0,0],.11,.55,.14,[110,70,50],[170,160,140]);ring(6,.25,.03,.05,[150,140,120],null,2)}
      else if(v===7){house([0,-.04],.56,.38,.18,.1,0,[150,90,60],[226,220,204]);for(var c7b=0;c7b<7;c7b++)stem([-.25+c7b*.083,.22],.024,.18,[236,230,214]);road([[0,.26],[0,1]],.14,[200,190,170])}
      else if(v===8){G.gb='plains';[[-.35,-.2],[.25,-.3],[.3,.25],[-.1,.35],[0,0]].forEach(function(p){blk(p,.11,.1,.1+R()*.16,R(),[150,144,132])});wall([-.55,.1],[-.05,-.05],.08,.12,[140,134,124]);wall([.05,-.55],[.55,-.2],.08,.08,[140,134,124]);P(4,.15,.9).forEach(function(p){oak(p,.5)})}
      else if(v===9){G.port=1;town(9,.82,.2,1,function(x,y){return y<.05&&inHex(x,y,.08)});for(var d9=0;d9<3;d9++)blk([-.4+d9*.38,.36],.07,.34,.02,0,[120,92,60]);[[-.2,.42],[.2,.5],[.55,.35]].forEach(function(p){blk(p,.2,.07,.04,0,[110,80,50]);stem([p[0],p[1]],.012,.16,[100,76,50])})}
      else if(v===10){G.gb='dirt';for(var s10=0;s10<4;s10++){var a10=[[-.4,-.4],[.4,-.4],[.4,.4],[-.4,.4]],b10=a10[(s10+1)%4];for(var k10=0;k10<12;k10++){var f10=k10/12;stem([a10[s10][0]+(b10[0]-a10[s10][0])*f10,a10[s10][1]+(b10[1]-a10[s10][1])*f10],.022,.08+R()*.02,[110,82,52])}}P(4,.24,.28).forEach(function(p){tent(p,.11,.13,[200,186,150])});tower([.4,-.4],.06,.22,0,null,[110,82,52])}
      else{G.gb='plains';mound(0,0,.12,.4);tower([0,0],.1,.75,.22,[70,50,120],[140,130,150]);glow([0,-.02],.012,[200,180,255]);G.up=1.1;P(6,.15,.9).forEach(function(p){con(p,.8)})}}

    else if(t==='jungle'){G.gb='jungle';var JG=[[40,130,60],[60,150,50],[30,110,70],[90,160,60],[24,96,52]],JR=[[-.9,-.5],[-.35,-.25],[-.1,.1],[.4,.2],[.9,.5]];
      if(v===14){var ZS=[[156,150,118],[142,138,110],[166,158,124]],ZY=-.08;
        /* A stepped temple: four terraces, a broad stair up the front, a shrine on top with its fire lit, braziers at the corners and the jungle crowding in. */
        [[.68,0],[.52,.09],[.38,.18],[.24,.27]].forEach(function(t,i){blk([0,ZY],t[0],t[0]*.9,.09,0,ZS[i%3],[ZS[i%3][0]*.82,ZS[i%3][1]*.82,ZS[i%3][2]*.8]);lift(t[1])});
        for(var zs=0;zs<10;zs++){blk([0,ZY+.33-zs*.022],.12,.025,.036*(zs+1),0,[176,168,134],[150,144,114])}
        blk([0,ZY-.02],.15,.12,.1,0,[132,124,100]);lift(.36);blk([0,ZY+.04],.05,.02,.06,0,[40,30,26]);lift(.36);glow([0,ZY-.02],.035,[255,150,60]);
        [[-.3,ZY-.28],[.3,ZY-.28],[-.3,ZY+.28],[.3,ZY+.28]].forEach(function(p){stem(p,.022,.04,[120,110,90]);lift(.09);glow(p,.02,[255,160,70])});
        [[-.3,0,.09],[.26,-.1,.09],[-.2,-.2,.18],[.18,.1,.18]].forEach(function(v){bush([v[0],ZY+v[1]],1.4,pick(JG));lift(v[2])});
        P(30,.11,.95,function(x,y){return Math.max(Math.abs(x),Math.abs(y-ZY)*1.1)>.42}).forEach(function(p){R()<.3?palm(p,1+R()*.4):oak(p,.8+R()*.6,pick(JG))})}
      else if(v===15){G.chasm=[[-.9,-.26],[-.3,-.06],[.3,.06],[.9,.26]];G.chw=.2;
        /* A rope bridge slung over a deep gorge: a long plank deck sagging to the middle, hand-ropes on posts at each end, and the jungle up to the lip but cleared back where the path comes in. */
        var RB=[-.06,-.46],RB2=[.06,.46],rn=30;for(var rk=0;rk<rn;rk++){var f=(rk+.5)/rn,sg=Math.sin(f*Math.PI)*.1,x=RB[0]+(RB2[0]-RB[0])*f,y=RB[1]+(RB2[1]-RB[1])*f;slab([x,y],.12,.026,.035-sg,.014,.13,pick([[156,120,78],[136,104,68],[168,132,88]]),null,0,1);
          [-1,1].forEach(function(sd){slab([x+sd*.07,y-sd*.009],.009,.034,.095-sg*.9,.007,.13,[190,170,128],null,0,1)})}
        [RB,RB2].forEach(function(e){[-1,1].forEach(function(sd){stem([e[0]+sd*.075,e[1]],.016,.12,[110,84,56])})});
        road([[RB[0],RB[1]],[-.15,-.7],[-.3,-1]],.08,[130,104,70]);road([[RB2[0],RB2[1]],[.15,.7],[.3,1]],.08,[130,104,70]);
        var clr=function(x,y){return lineD(x,y,G.chasm)[0]>.27&&Math.hypot(x-RB[0],y-RB[1])>.18&&Math.hypot(x-RB2[0],y-RB2[1])>.18&&lineD(x,y,[[RB[0],RB[1]],[-.15,-.7],[-.3,-1]])[0]>.1&&lineD(x,y,[[RB2[0],RB2[1]],[.15,.7],[.3,1]])[0]>.1};
        P(30,.11,.95,clr).forEach(function(p){R()<.3?palm(p,1+R()*.4):oak(p,.8+R()*.5,pick(JG))});
        P(14,.07,.95,function(x,y){var d=lineD(x,y,G.chasm)[0];return d>.22&&d<.29&&Math.abs(x)>.14}).forEach(function(p){bush(p,1.4,pick(JG))})}
      else if(v===12){G.chasm=[[-.9,-.3],[-.3,-.1],[.2,.12],[.9,.35]];blk([-.03,0],.06,.34,.025,-.35,[120,92,60]);P(34,.11,.93,function(x,y){return lineD(x,y,G.chasm)[0]>.18}).forEach(function(p){oak(p,.8+R()*.6,pick(JG))})}
      else if(v===13){G.wcol=[78,116,92];river(JR,.22);[[-.35,-.05],[0,.22],[.3,.0],[-.6,-.25],[.55,.28]].forEach(function(p){[[-.05,-.04],[.05,-.04],[-.05,.04],[.05,.04]].forEach(function(o){stem([p[0]+o[0],p[1]+o[1]],.01,.05,[90,70,48])});house(p,.15,.12,.07,.08,R()*.5,[206,176,100],[150,116,74])});
        P(30,.11,.93,function(x,y){return lineD(x,y,JR)[0]>.22}).forEach(function(p){R()<.5?palm(p,.9+R()*.4):oak(p,.8+R()*.5,pick(JG))})}else if(v===0)P(38,.11,.93).forEach(function(p){oak(p,.8+R()*.8,pick(JG))});
      else if(v===1){P(30,.11,.92).forEach(function(p){palm(p,.9+R()*.6)});P(16,.1,.92).forEach(function(p){bush(p,1.5,pick(JG))})}
      else if(v===2){G.gb='meadow';P(26,.13,.92).forEach(function(p){for(var b2=0;b2<7;b2++)stem([p[0]+(R()-.5)*.1,p[1]+(R()-.5)*.1],.014,.2+R()*.2,pick([[112,164,64],[134,180,76],[92,146,60]]))})}
      else if(v===3){P(6,.36,.78).forEach(function(p){oak(p,2.3+R()*.4,pick(JG))});P(16,.1,.92).forEach(function(p){bush(p,1.4,pick(JG))})}
      else if(v===4){G.wcol=[78,116,92];river(JR,.2);P(36,.11,.93,function(x,y){return lineD(x,y,JR)[0]>.17}).forEach(function(p){oak(p,.8+R()*.7,pick(JG))})}
      else if(v===5)P(70,.075,.94).forEach(function(p){bush(p,2+R()*.8,pick([[24,82,46],[30,98,52],[20,72,52],[44,104,48]]))});
      else if(v===6){G.gb='meadow';P(30,.11,.93,function(x,y){return Math.hypot(x,y)>.5}).forEach(function(p){oak(p,.8+R()*.7,pick(JG))});P(5,.12,.36).forEach(function(p){bush(p,1,[60,150,50])})}
      else if(v===7){G.wcol=[64,150,150];G.rock='grey';G.snowline=9;peak(-.1,-.55,.5,.6);river([[-.12,-.5],[-.06,-.2],[.02,.1]],.08);pond([.05,.28],.3,.2);P(26,.11,.93,function(x,y){return Math.hypot(x-.05,y-.28)>.36&&Math.hypot(x+.1,y+.5)>.4}).forEach(function(p){oak(p,.8+R()*.6,pick(JG))})}
      else if(v===8){pyr([0,-.02],.62,.32,[150,150,124]);blk([0,-.02],.12,.12,.4,0,[134,134,112]);P(30,.11,.93,function(x,y){return Math.max(Math.abs(x),Math.abs(y+.02))>.4}).forEach(function(p){oak(p,.8+R()*.6,pick(JG))});P(5,.1,.3).forEach(function(p){bush(p,1.2,pick(JG))})}
      else if(v===9){G.gb='meadow';[[-.25,-.2],[.2,-.28],[.28,.18],[-.15,.25],[0,0]].forEach(function(p){house(p,.2,.15,.09,.11,R()*.6,[206,176,100],[150,116,74])});glow([.06,.14],.03,[255,170,60]);P(24,.11,.93,function(x,y){return Math.hypot(x,y)>.55}).forEach(function(p){oak(p,.8+R()*.6,pick(JG))})}
      else if(v===10)P(36,.11,.93).forEach(function(p){oak(p,.8+R()*.7,R()<.34?pick([[232,112,152],[242,164,72],[204,124,224],[244,222,96]]):pick(JG))});
      else{P(4,.4,.6).forEach(function(p){mound(p[0],p[1],.2+R()*.14,.22+R()*.08)});P(32,.11,.93).forEach(function(p){oak(p,.7+R()*.6,pick(JG))})}}
    else if(t==='farmland'){G.gb='plains';var FC=[[[150,160,70],[130,146,60]],[[176,150,80],[160,134,70]],[[110,140,60],[96,128,52]],[[122,92,60],[110,82,52]],[[214,180,90],[196,162,76]],[[134,152,64],[150,168,76]]],fa=R()*.5-.25,
        grid=function(n,sz,gapf,each){for(var a=0;a<n;a++)for(var b=0;b<n;b++){var u=(a-(n-1)/2)*sz,w2=(b-(n-1)/2)*sz;each([u*Math.cos(fa)-w2*Math.sin(fa),u*Math.sin(fa)+w2*Math.cos(fa)],sz*gapf)}};
      if(v===14){G.gb='meadow';
        /* A walled garden: stone walls with fruit trained along them, a gate, beds in rows either side of gravel paths that meet at a fountain, a glasshouse and the gardener's cottage. */
        var WA=fa*.5,wc2=Math.cos(WA),ws=Math.sin(WA),wg=function(u,v){return [u*wc2-v*ws,u*ws+v*wc2]},WGS=[178,164,140];
        var wq=[wg(-.52,-.46),wg(.52,-.46),wg(.52,.42),wg(-.52,.42)];wall(wq[0],wq[1],.04,.1,WGS);wall(wq[1],wq[2],.04,.1,WGS);wall(wq[3],wq[0],.04,.1,WGS);wall(wq[2],wg(.07,.42),.04,.1,WGS);wall(wg(-.07,.42),wq[3],.04,.1,WGS);
        stem(wg(-.07,.42),.03,.14,WGS);stem(wg(.07,.42),.03,.14,WGS);
        road([wg(0,.6),wg(0,-.42)],.07,[206,196,170]);road([wg(-.5,0),wg(.5,0)],.07,[206,196,170]);
        var BED=[[[96,140,60],[80,122,52]],[[150,118,198],[128,98,176]],[[214,180,90],[196,162,76]],[[120,90,60],[106,80,52]],[[200,96,84],[96,140,60]],[[110,150,70],[134,170,84]]];
        [[-.25,-.22],[.25,-.22],[-.25,.2],[.25,.2]].forEach(function(b,i){for(var k=0;k<2;k++)field(wg(b[0],b[1]+(k-.5)*.17),.36,.13,WA,pick(BED))});
        tower(wg(0,0),.07,.035,0,null,[190,180,160]);pond(wg(0,0),.045,.05);stem(wg(0,0),.012,.07,[200,192,172]);
        for(var wk=0;wk<7;wk++){oak(wg(-.42+wk*.14,-.38),.45,[84,130,56]);if(wk!==3)oak(wg(-.42+wk*.14,.34),.42,[84,130,56])}
        blk(wg(.36,-.02),.12,.24,.07,WA,[196,222,224],[170,196,200]);
        house(wg(-.66,-.2),.18,.14,.08,.06,WA,[150,72,52],[222,208,178]);
        P(8,.18,.95,function(x,y){return Math.max(Math.abs(x*wc2+y*ws)-.06,Math.abs(-x*ws+y*wc2)-.02)>.6}).forEach(function(p){oak(p,.7)})}
      else if(v===12){house([0,-.22],.46,.24,.16,.12,0,[80,84,100],[226,218,196]);house([-.3,-.18],.16,.2,.12,.08,0,[80,84,100],[226,218,196]);house([.3,-.18],.16,.2,.12,.08,0,[80,84,100],[226,218,196]);road([[0,-.05],[0,1]],.1,[200,184,150]);
        for(var hx=-2;hx<=2;hx++){if(hx===0)continue;for(var hy=0;hy<3;hy++)blk([hx*.14,.12+hy*.16],.1,.1,.035,0,[78,112,52])}P(14,.13,.93,function(x,y){return Math.hypot(x,y)>.62}).forEach(function(p){oak(p,.75)})}
      else if(v===13){for(var lv=-4;lv<=4;lv++){var la=fa+.2,lo=lv*.2;field([-Math.sin(la)*lo,Math.cos(la)*lo],2.2,.13,la,lv%2?[[96,126,60],[88,118,56]]:[[150,118,198],[128,98,176]])}house([-.38,-.38],.22,.15,.08,.07,fa,[150,72,52],[222,208,178]);road([[-.38,-.3],[-.3,.2],[-.4,1]],.05);P(4,.2,.4,function(x,y){return y<-.4}).forEach(function(p){oak(p,.6)})}else if(v===0)grid(4,.5,.9,function(p,z){field(p,z,z,fa+(R()<.5?0:Math.PI/2),pick(FC))});
      else if(v===1){G.gb='wheat';field([0,0],2,2,fa+.4,[[214,180,90],[196,162,76]]);road([[-1,.25],[-.2,.05],[1,-.3]],.05);P(5,.3,.8).forEach(function(p){O.push({k:'o',x:p[0],y:p[1],r:.05,b:.01,t:.07,c:[226,196,104]})})}
      else if(v===2){G.gb='meadow';grid(7,.24,1,function(p){if(inHex(p[0],p[1],.06))oak(p,.62,R()<.2?[226,150,150]:pick([[84,140,56],[100,150,60]]))})}
      else if(v===3){field([0,0],2,2,fa+.5,[[72,112,52],[156,126,86]]);mound(-.2,-.15,.14,.5);house([.3,.3],.24,.16,.09,.07,fa,[150,72,52],[222,208,178]);road([[.3,.42],[.4,1]],.05)}
      else if(v===4){G.gb='meadow';var pen=[[-.5,-.35],[.45,-.42],[.55,.3],[-.42,.4]];for(var f4=0;f4<4;f4++)wall(pen[f4],pen[(f4+1)%4],.014,.035,[124,96,62]);P(9,.1,.42).forEach(function(p){O.push({k:'o',x:p[0],y:p[1],r:.03,b:.02,t:.048,c:R()<.7?[234,230,216]:[110,80,56]})});P(4,.3,.9,function(x,y){return Math.hypot(x,y)>.7}).forEach(function(p){oak(p,.7)});house([-.62,-.05],.16,.12,.07,.05,.2,[120,64,48],[150,110,70])}
      else if(v===5){G.wl=.02;G.calm=1;grid(5,.4,.86,function(p,z){field(p,z,z,fa,R()<.3?[[116,160,84],[98,146,80]]:[[96,150,138],[84,138,130]],1)})}
      else if(v===6)grid(3,.66,.92,function(p,z){field(p,z,z,fa+(R()<.5?0:Math.PI/2),pick([[[122,92,60],[104,78,50]],[[140,106,70],[120,90,58]],[[112,84,58],[96,72,48]]]))});
      else if(v===7){grid(3,.66,.9,function(p,z){if(Math.hypot(p[0],p[1])>.3)field(p,z,z,fa,pick(FC))});mound(0,-.05,.1,.26);tower([0,-.08],.085,.36,.12,[120,70,50],[228,218,198]);house([.2,.12],.2,.14,.07,.05,fa,[150,72,52],[222,208,178]);road([[0,.05],[-.1,.5],[-.2,1]],.05)}
      else if(v===8){grid(4,.5,.9,function(p,z){if(Math.hypot(p[0],p[1])>.45)field(p,z,z,fa,pick(FC))});town(8,.4,.17,1);road([[-1,.1],[0,0],[1,-.15]],.06)}
      else if(v===9){G.gb='dirt';house([-.22,-.15],.42,.24,.14,.11,fa,[150,60,48],[150,110,70]);house([.3,.12],.34,.22,.12,.1,fa+Math.PI/2,[132,54,44],[140,104,66]);tower([.42,-.3],.08,.3,.07,[92,86,84],[190,184,170]);tower([.24,-.36],.07,.24,.06,[92,86,84],[190,184,170]);field([-.2,.5],.9,.3,fa,[[176,150,80],[160,134,70]]);P(6,.1,.3,function(x,y){return y>.1&&x<0}).forEach(function(p){O.push({k:'o',x:p[0],y:p[1],r:.04,b:.01,t:.06,c:[226,196,104]})})}
      else if(v===10){grid(3,.66,.84,function(p,z){field(p,z,z,fa,pick(FC))});for(var h10=-2;h10<=2;h10++)for(var g10=-9;g10<=9;g10++){var a10=(h10+.5)*.66*(h10%1?1:1),b10=g10*.1;if(Math.abs(h10+.5)>1.6)continue;[[a10,b10],[b10,a10]].forEach(function(q){var px=q[0]*Math.cos(fa)-q[1]*Math.sin(fa),py=q[0]*Math.sin(fa)+q[1]*Math.cos(fa);if(inHex(px,py,.04)&&R()<.85)bush([px,py],1.5,pick([[60,104,46],[74,118,50],[52,92,48]]))})}}
      else{field([0,0],2,2,fa+.3,[[222,198,120],[204,178,104]]);grid(5,.34,1,function(p){if(inHex(p[0],p[1],.08)&&R()<.8)O.push({k:'o',x:p[0]+(R()-.5)*.08,y:p[1]+(R()-.5)*.08,r:.045,b:.012,t:.062,c:[232,204,112]})});house([.5,-.4],.2,.14,.08,.06,fa,[150,72,52],[222,208,178])}}
    else if(t==='scrub'){G.gb='scrub';var SB=[[122,130,68],[104,116,58],[138,134,76]],SD=[[84,96,50],[96,104,56],[70,84,48]],SW=[[-1,-.3],[-.3,.05],[.3,-.1],[1,.25]];
      if(v===14){var CD=[[-1,.34],[-.4,.12],[.3,-.02],[1,-.22]];road(CD,.34,[200,176,126]);
        /* A cattle drive along a dusty trail: the herd packed close and moving one way, riders on the flanks and at the drag, the cook's wagon trailing behind. */
        var CH=P(13,.1,.44).map(function(p){return [p[0]*1.45+.08,p[1]*.55+.1-p[0]*.28]});
        CH.forEach(function(p){beast(p,-.25+(R()-.5)*.5,1.6,pick([[120,74,48],[60,46,40],[150,110,74],[176,150,120],[96,60,44]]),{horn:[226,214,190]})});
        [[.0,-.2,-.2],[.3,.3,-.3],[-.62,.34,-.3]].forEach(function(r){beast([r[0],r[1]],r[2],1.7,[110,78,54],{rider:[150,120,90],hat:[90,70,50]})});
        O.push({k:'fl',x:-.82,y:.42,w:.16,d:.09,t:.07,th:.045,ca:Math.cos(-.3),sa:Math.sin(-.3),r:.09,c:[228,216,188],c2:[210,198,170],n:40,dh:.04,sl:1});
        acacia([.55,.45],1.1);acacia([-.45,-.45],1);P(12,.14,.95,function(x,y){return lineD(x,y,CD)[0]>.3}).forEach(function(p){bush(p,1,pick(SB))})}
      else if(v===12){G.gb='redearth';road([[-1,.3],[0,.05],[1,-.2]],.09,[190,150,104]);var tp=[[-.32,-.42],[.3,-.48],[.38,-.08],[-.3,-.02]];for(var t4=0;t4<4;t4++){if(t4===3)continue;wall(tp[t4],tp[(t4+1)%4],.016,.05,[120,92,62])}
        house([-.08,-.28],.26,.16,.09,.06,.05,[150,104,64],[204,170,122]);house([.18,-.3],.14,.12,.07,.05,.05,[150,104,64],[204,170,122]);awning([.0,-.1],.16,.08,.06,.05,[176,56,44],[232,214,180]);P(10,.15,.93,function(x,y){return y>.3}).forEach(function(p){bush(p,1,pick(SB))});acacia([.55,.4],1)}
      else if(v===13){[[-.25,-.15,9],[.3,.2,7],[.15,-.4,4]].forEach(function(k){for(var i=0;i<k[2];i++)boulder([k[0]+(R()-.5)*.26,k[1]+(R()-.5)*.22],1.2+R()*1.1,pick([[176,150,116],[160,134,104],[186,160,124]]))});P(12,.14,.93).forEach(function(p){bush(p,1,pick(SB))});acacia([-.5,.35],1.1)}else if(v===0){P(12,.17,.9).forEach(function(p){bush(p,1,pick(SB))});P(3,.3,.8).forEach(function(p){rock(p,.8,[176,150,110])})}
      else if(v===1)P(50,.085,.93).forEach(function(p){bush(p,1.2+R()*.5,pick(SD))});
      else if(v===2){P(6,.3,.82).forEach(function(p){oak(p,1.15+R()*.2,[110,124,58],true)});P(10,.14,.92).forEach(function(p){bush(p,1,pick(SB))})}
      else if(v===3){P(14,.13,.92).forEach(function(p){rock(p,.9+R(),[176,150,110])});P(9,.14,.92).forEach(function(p){bush(p,1,pick(SB))})}
      else if(v===4){road(SW,.24,[214,198,158]);P(8,.12,.92,function(x,y){return lineD(x,y,SW)[0]<.12}).forEach(function(p){rock(p,.6,[170,156,130])});P(18,.12,.92,function(x,y){return lineD(x,y,SW)[0]>.16}).forEach(function(p){bush(p,1.1,pick(SB))})}
      else if(v===5){G.wcol=[96,134,124];pond([0,.05],.27,.3);P(6,.2,.6,function(x,y){return Math.hypot(x,y-.05)>.34}).forEach(function(p){oak(p,1,[100,124,58],true)});P(12,.13,.93,function(x,y){return Math.hypot(x,y-.05)>.34}).forEach(function(p){bush(p,1,pick(SB))})}
      else if(v===6){P(10,.2,.85).forEach(function(p){spire(p,.04+R()*.02,.12+R()*.12,[180,124,84])});P(10,.13,.93).forEach(function(p){bush(p,1,pick(SB))})}
      else if(v===7){P(170,.03,.96).forEach(function(p){stem(p,.011,.045+R()*.05,pick([[212,186,100],[196,170,88],[224,200,116]]))})}
      else if(v===8){G.gb='redearth';P(14,.14,.92).forEach(function(p){bush(p,1.1,pick(SD))});P(5,.2,.9).forEach(function(p){rock(p,.9,[160,96,66])})}
      else if(v===9){G.gb='redearth';P(5,.3,.6).forEach(function(p){tent(p,.1,.15,pick([[190,110,70],[206,186,150],[130,90,66]]))});glow([0,0],.035,[255,170,60]);var cp=[[.42,-.3],[.66,-.2],[.62,.06],[.4,.02]];for(var f9=0;f9<4;f9++)wall(cp[f9],cp[(f9+1)%4],.012,.03,[124,96,62]);P(5,.06,.1).forEach(function(p){O.push({k:'o',x:p[0]+.52,y:p[1]-.1,r:.026,b:.018,t:.044,c:[150,110,80]})});P(8,.14,.93,function(x,y){return Math.hypot(x,y)>.6}).forEach(function(p){bush(p,1,pick(SD))})}
      else if(v===10){O.push({k:'o',x:0,y:-.02,r:.2,b:.34,t:.44,c:[110,130,60],wc:[156,128,98]});O.push({k:'s',x:0,y:-.02,r:.1,t:.3,c:[156,128,98]});P(10,.15,.93,function(x,y){return Math.hypot(x,y)>.4}).forEach(function(p){bush(p,1,pick(SB))})}
      else{G.burnt=1;P(14,.15,.9).forEach(function(p){stem(p,.016,.08+R()*.1,[40,36,34])});P(6,.2,.9).forEach(function(p){bush(p,1,pick(SB))})}}
    else if(t==='badlands'){G.gb='badland';var BR=[[196,124,80],[214,160,110],[176,104,70]];
      if(v===14){G.canyon=1;G.gully=.03;
        /* A timber trestle bridge across the canyon in line with the trail: a plank deck long along the trail and narrow across it, hand-rails on its long sides, stone abutments on both rims and trestle piers down in the gorge. slab's width runs along its angle, so a deck along the trail (y) lies at angle pi/2. */
        var BX=.02;slab([BX,-.03],.78,.13,.215,.03,Math.PI/2,[156,122,82],[134,104,70],0,1);
        for(var bk=0;bk<11;bk++){var by=-.4+bk*.075;slab([BX,by],.13,.02,.218,.032,0,[134,104,70],null,0,1)}
        [-1,1].forEach(function(sd){var rx=BX+sd*.06;slab([rx,-.03],.78,.012,.27,.012,Math.PI/2,[110,84,56],null,0,1);for(var rp=0;rp<6;rp++)slab([rx,-.39+rp*.144],.014,.014,.27,.055,0,[96,72,48],null,0,1)});
        [[-.36,.2],[.3,.2]].forEach(function(a){blk([BX,a[0]],.22,.1,.025,0,[150,128,104],[132,110,88]);boulder([BX-.13,a[0]],.55,[150,128,104]);boulder([BX+.13,a[0]],.5,[140,118,96])});
        [[BX,-.02,.2],[BX,.1,.17],[BX,-.14,.17]].forEach(function(p){tower([p[0]-.045,p[1]],.022,p[2],0,null,[120,94,66]);tower([p[0]+.045,p[1]],.022,p[2],0,null,[120,94,66])});
        track([[BX,-.4],[-.1,-.6],[-.4,-.9]],.12,[206,170,124]);track([[BX,.34],[.15,.6],[.35,1]],.12,[206,170,124]);
        P(6,.15,.95,function(x,y){return Math.abs(y-(x*.3))>.35}).forEach(function(p){bush(p,.9,[140,130,80])});P(4,.2,.95,function(x,y){return Math.abs(y-(x*.3))>.35}).forEach(function(p){boulder(p,.8,pick(BR))})}
      else if(v===12){G.gully=.03;road([[-1,.05],[1,-.05]],.12,[206,160,116]);[[-.5,-.15],[-.25,-.16],[0,-.17],[.25,-.18],[.5,-.19],[-.38,.22],[-.1,.21],[.2,.2]].forEach(function(p,i){house(p,.16,.12,.08+R()*.04,i%3?.04:0,0,[110,86,64],[150,118,84])});stem([.45,.24],.014,.16,[90,70,50]);P(6,.15,.93,function(x,y){return Math.abs(y)>.4}).forEach(function(p){bush(p,.9,[140,130,80])})}
      else if(v===13){G.rock='red';G.mesa=1;peak(-.05,-.4,.7,.55);G.up=1;blk([-.05,.02],.14,.04,.12,0,[40,30,24]);stem([-.13,.03],.015,.14,[110,80,50]);stem([.03,.03],.015,.14,[110,80,50]);road([[-.05,.05],[.05,.5],[.2,1]],.05,[96,80,64]);
        [[-.4,.35,.06,.22],[.38,.3,.05,.18]].forEach(function(m){mound(m[0],m[1],m[2],m[3])});blk([.1,.32],.08,.05,.04,.4,[90,70,50]);house([.45,-.0],.18,.13,.07,.03,0,[110,86,64],[150,118,84])}else if(v===0){G.gully=.15;P(5,.25,.9).forEach(function(p){rock(p,1,[186,126,88])})}
      else if(v===1)P(15,.16,.86).forEach(function(p){spire(p,.04+R()*.025,.2+R()*.26,pick(BR))});
      else if(v===2){G.rock='red';G.mesa=1;peak(0,-.02,.66,.52);G.up=1}
      else if(v===3){G.canyon=1;G.gully=.03}
      else if(v===4){G.rock='red';G.mesa=1;[[-.42,-.3,.26,.5],[.3,-.38,.22,.38],[.45,.2,.28,.58],[-.2,.35,.24,.44],[0,-.02,.18,.3]].forEach(function(b){peak(b[0],b[1],b[2],b[3])});G.up=1}
      else if(v===5){G.gully=.02;P(5,.36,.62).forEach(function(p){mound(p[0],p[1],.2+R()*.14,.2+R()*.07)})}
      else if(v===6){var BW=[[-1,.3],[-.35,.0],[.2,.12],[1,-.25]];road(BW,.2,[226,204,160]);G.gully=.1;P(8,.12,.92,function(x,y){return lineD(x,y,BW)[0]<.1}).forEach(function(p){rock(p,.6,[190,160,130])})}
      else if(v===7){G.gully=.03;P(20,.13,.92).forEach(function(p){rock(p,1.3+R()*1.4,pick(BR))})}
      else if(v===8){G.gully=.03;P(12,.17,.9).forEach(function(p){stem(p,.03,.08+R()*.2,pick([[150,130,116],[170,146,124],[132,112,100]]))});P(6,.2,.85).forEach(function(p){blk(p,.24,.05,.04,R()*3,[156,134,118])})}
      else if(v===9){G.rock='red';G.mesa=1;peak(0,-.3,.75,.6);G.up=1;for(var c9=0;c9<6;c9++){var cx9=-.38+c9*.15,cy9=.2+Math.abs(c9-2.5)*-.03;blk([cx9,cy9],.11,.09,.1+(c9%2)*.07,0,[224,190,146]);blk([cx9,cy9+.05],.035,.02,.05,0,[60,40,30])}road([[0,.4],[.1,.7],[0,1]],.05,[226,204,160])}
      else if(v===10){G.gully=.03;ribs(-.42,-.05,8,.11,.15,.34,[232,224,202]);blk([.58,-.05],.2,.16,.1,0,[232,224,202]);blk([.66,-.05],.05,.1,.12,0,[60,50,44]);P(4,.2,.9,function(x,y){return Math.abs(y+.05)>.3}).forEach(function(p){rock(p,.9,pick(BR))})}
      else{G.gully=.04;for(var k11=0;k11<16;k11++){var a11=k11/16*Math.PI*2;if(k11===4)continue;stem([Math.cos(a11)*.36,Math.sin(a11)*.34],.024,.1+R()*.02,[110,82,52])}P(3,.2,.2).forEach(function(p){tent(p,.09,.12,pick([[150,60,50],[200,186,150]]))});tower([-.3,-.24],.055,.24,0,null,[110,82,52]);glow([.02,.02],.03,[255,170,60]);P(9,.14,.93,function(x,y){return Math.hypot(x,y)>.55}).forEach(function(p){rock(p,1.4+R(),pick(BR))})}}
    else if(t==='waste'){G.gb='waste';var WG=[[70,62,56],[84,76,70],[58,52,50]];
      if(v===14){G.tint=[96,104,96];road([[-1,.07],[1,-.07]],.12,[124,116,106]);road([[-.05,-1],[.05,1]],.12,[124,116,106]);
        /* A city of the dead: streets of mausoleums with pitched stone roofs, obelisks and grave slabs in rows, a great domed tomb where the avenues cross, and cold lights among the stones. */
        var NS=[[138,132,126],[124,120,116],[150,144,136]],NR=[[84,82,88],[72,70,76],[96,92,94]];
        for(var na=-4;na<=4;na++)for(var nb2=-4;nb2<=4;nb2++){var nx=na*.17+(nb2%2)*.02,ny=nb2*.19;if(!inHex(nx,ny,.08)||Math.abs(nx-ny*.05)<.11||Math.abs(ny+nx*.07)<.11)continue;var rr=R();
          if(rr<.5)house([nx,ny],.13,.1,.07+R()*.04,.05,0,pick(NR),pick(NS));else if(rr<.7)spire([nx,ny],.032,.2+R()*.12,pick(NS));else if(rr<.85){tower([nx,ny],.045,.09,.05,pick(NR),pick(NS))}else for(var k=0;k<3;k++)blk([nx-.04+k*.04,ny],.025,.06,.03,0,pick(NS))}
        blk([0,0],.26,.26,.16,0,[146,140,132]);O.push({k:'dm',x:0,y:0,r:.11,t:.1,z:.16,c:[96,112,104],wc:[96,112,104]});[[-.12,-.12],[.12,-.12],[-.12,.12],[.12,.12]].forEach(function(q){spire(q,.024,.3,[150,144,136])});blk([0,.13],.06,.02,.1,0,[34,30,32]);
        [[-.4,-.2],[.32,.32],[.2,-.5],[-.3,.5]].forEach(function(p){for(var k=0;k<3;k++)glow([p[0]+(R()-.5)*.08,p[1]+(R()-.5)*.06],.014,[170,255,200])});
        P(4,.2,.95,function(x,y){return !inHex(x,y,.12)}).forEach(function(p){stem(p,.016,.16+R()*.08,[58,52,50])})}
      else if(v===15){var RF=[[-.9,.3],[-.52,.14],[-.3,.2],[-.04,-.02],[.2,.04],[.46,-.16],[.9,-.32]],GL=[[52,40,70],[64,48,84],[44,34,58]];G.tint=[92,70,112];G.cracked=1;G.rift=RF;G.riftw=.075;
        /* An arcane rift: a jagged crack torn across dead ground, violet light welling from deep inside it and running along it in slow pulses, motes of it rising into the air; the earth round it is scorched and split, shards of dark glass stand from its lips, and dead trees lean away from it. */
        aura(null,.26,MAGIC_RIFT,0,RF);
        P(16,.06,.95,function(x,y){var d=lineD(x,y,RF)[0];return d>.07&&d<.17}).forEach(function(p,i){shard(p,.022+R()*.018,.08+R()*.12,pick(GL));if(i%3===0){shard([p[0]+.02,p[1]+.01],.014,.06+R()*.05,[170,120,236]);emit();mg(MAGIC_RIFT,170,lineD(p[0],p[1],RF)[1]/(RF.length-1),1)}});
        P(6,.2,.95,function(x,y){return lineD(x,y,RF)[0]>.3}).forEach(function(p){stem(p,.018,.16+R()*.1,pick(WG))});
        P(10,.1,.95,function(x,y){return lineD(x,y,RF)[0]>.22}).forEach(function(p){blk(p,.05+R()*.05,.04+R()*.04,.02+R()*.04,R()*3,pick([[110,104,100],[96,90,88]]))})}
      else if(v===12){var RT2=[132,126,120];tower([0,-.08],.13,.5,0,null,RT2);blk([.12,-.02],.08,.1,.26,.3,RT2);wall([-.5,.2],[-.1,.12],.05,.12,RT2);wall([.12,.12],[.45,.3],.05,.07,RT2);P(14,.08,.6).forEach(function(p){rock(p,.8,pick([[140,134,126],[124,118,112]]))});P(5,.2,.9).forEach(function(p){stem(p,.02,.16+R()*.1,pick(WG))})}
      else if(v===13){road([[-1,.15],[1,-.1]],.08,[110,100,90]);[[-.45,-.2],[-.12,-.3],[.25,-.28],[-.3,.25],[.1,.3],[.45,.15]].forEach(function(p){var an=R()*.5-.25,hw2=.08,hd2=.06,ca=Math.cos(an),sa=Math.sin(an),cs=[[-hw2,-hd2],[hw2,-hd2],[hw2,hd2],[-hw2,hd2]].map(function(q){return [p[0]+q[0]*ca-q[1]*sa,p[1]+q[0]*sa+q[1]*ca]});for(var e=0;e<4;e++)if(R()<.8)wall(cs[e],cs[(e+1)%4],.018,.04+R()*.05,pick([[44,38,36],[60,52,48],[96,88,82]]));glow(p,.02,[255,120,40]);stem([p[0]+.03,p[1]],.012,.1,[40,34,32])});P(6,.2,.9).forEach(function(p){stem(p,.02,.16+R()*.14,pick(WG))})}else if(v===0){P(5,.3,.6).forEach(function(p){mound(p[0],p[1],.03+R()*.03,.2+R()*.1)});P(4,.3,.85).forEach(function(p){rock(p,.9,[104,98,92])});P(3,.3,.85).forEach(function(p){stem(p,.02,.05+R()*.04,[70,62,56])})}
      else if(v===1)G.cracked=1;
      else if(v===2){P(16,.15,.9).forEach(function(p){stem(p,.022,.18+R()*.18,pick(WG))});P(4,.25,.85).forEach(function(p){blk(p,.24,.04,.03,R()*3,[84,74,66])})}
      else if(v===3)P(18,.13,.9).forEach(function(p){blk(p,.06+R()*.07,.05+R()*.05,.03+R()*.07,R()*3,pick([[140,134,126],[124,118,112],[156,150,140]]))});
      else if(v===4){G.wcol=[22,20,24];G.calm=1;[[-.3,-.2,.24],[.3,.1,.28],[-.1,.45,.17]].forEach(function(b){pond([b[0],b[1]],b[2],.3)});P(5,.2,.9,function(x,y){return Math.hypot(x+.3,y+.2)>.3&&Math.hypot(x-.3,y-.1)>.34}).forEach(function(p){stem(p,.016,.1+R()*.08,[226,218,196])})}
      else if(v===5){P(30,.09,.9).forEach(function(p){stem(p,.011,.08+R()*.1,[110,96,80])});P(12,.14,.85).forEach(function(p){O.push({k:'o',x:p[0],y:p[1],r:.034,b:.006,t:.02,c:pick([[170,50,44],[66,84,140],[190,166,84]])})});[[-.32,.12,[170,50,44]],[.26,-.2,[66,84,140]],[.05,.4,[170,50,44]]].forEach(function(b){stem([b[0],b[1]],.016,.32,[110,96,80]);blk([b[0]+.07,b[1]],.12,.016,.32,0,b[2],b[2]);blk([b[0]+.07,b[1]+.012],.13,.02,.2,0,[110,96,80])});G.pit={x:.3,y:.25,r:.2,d:.05,c:[70,64,60]}}
      else if(v===6){ribs(-.5,-.3,5,.09,.1,.2,[226,218,196]);ribs(.05,.25,6,.09,.11,.24,[226,218,196]);blk([.62,.25],.14,.12,.08,0,[226,218,196]);P(8,.14,.9).forEach(function(p){stem(p,.014,.03+R()*.03,[226,218,196])})}
      else if(v===7){G.wcol=[104,150,66];G.calm=1;[[-.28,-.15,.22],[.3,-.05,.2],[0,.4,.24]].forEach(function(b){pond([b[0],b[1]],b[2],.35)});P(10,.1,.9).forEach(function(p){glow(p,.022,[196,244,120])});P(7,.2,.9).forEach(function(p){stem(p,.02,.14+R()*.12,pick(WG))})}
      else if(v===8){var WS=[150,144,136];ring(7,.7,.06,.11,WS,{rf:0},2);[[-.3,-.2],[.22,-.3],[.3,.22],[-.12,.3],[0,-.02],[-.4,.15]].forEach(function(p){blk(p,.12,.1,.08+R()*.2,R(),pick([[150,144,136],[132,126,120]]))});tower([.05,.05],.08,.4,0,null,[140,134,126]);P(8,.1,.6).forEach(function(p){rock(p,.7,[124,118,112])})}
      else if(v===9){G.pit={x:0,y:0,r:.6,d:.14,c:[60,54,52]};glow([0,.02],.05,[255,150,70]);rock([0,.02],1.6,[70,64,62]);P(6,.2,.92,function(x,y){return Math.hypot(x,y)>.72}).forEach(function(p){rock(p,.8,[104,98,92])})}
      else if(v===10){G.tint=[104,64,128];for(var s10=0;s10<7;s10++){var c10=s10/7*Math.PI*2;O.push({k:'h',x:Math.cos(c10)*.34,y:Math.sin(c10)*.32,w:.07,d:.045,t:.17+R()*.08,rf:0,a:c10,ca:Math.cos(c10),sa:Math.sin(c10),r:.07,c:[62,56,70],wc:[50,44,58]})}glow([0,0],.06,[190,120,255]);P(8,.12,.9,function(x,y){return Math.hypot(x,y)>.5}).forEach(function(p){glow(p,.012,[190,120,255])})}
      else{P(5,.3,.55).forEach(function(p){tent(p,.13,.17,pick([[150,124,96],[170,110,80],[134,120,104]]))});glow([0,0],.045,[255,170,60]);P(6,.15,.9,function(x,y){return Math.hypot(x,y)>.55}).forEach(function(p){blk(p,.07+R()*.05,.06,.04+R()*.05,R()*3,[132,126,120])});P(3,.3,.85).forEach(function(p){stem(p,.02,.15,pick(WG))})}}
    else if(t==='volcanic'){G.gb='basalt';G.rock='dark';G.snowline=9;var VB=[[60,54,54],[78,70,68],[46,42,44]],VL=[[-.8,-.6],[-.3,-.3],[-.1,.05],[.3,.2],[.5,.55],[.9,.7]];
      if(v===14){G.cracks=.015;G.pit={x:.04,y:.06,r:.52,d:.2,c:[26,22,30]};
        /* An obsidian quarry: a pit cut into black glass with glassy faces left standing in it, cut blocks stacked on the rim in rows, a crane swinging a block over the pit, sledges, and the quarrymen's hut. */
        var OB=[[44,36,56],[30,26,40],[60,48,72]];
        [[-.18,-.02,5],[.24,-.06,4],[.08,.26,5]].forEach(function(c){for(var k=0;k<c[2];k++)shard([c[0]+(R()-.5)*.14,c[1]+(R()-.5)*.1],.045+R()*.035,.16+R()*.2,pick(OB))});
        [[-.52,-.44],[.5,-.48],[-.66,.12],[.62,.34]].forEach(function(c){for(var k=0;k<3;k++)for(var l=0;l<3-k;l++){blk([c[0]+(l-(2-k)/2)*.08,c[1]+k*.004],.075,.07,.055,0,[34,28,42],[50,42,60]);lift(k*.055)}});
        var CK=[.44,-.04];stem(CK,.02,.44,[110,84,56]);stem([CK[0]+.04,CK[1]-.08],.012,.3,[110,84,56]);slab([CK[0]-.14,CK[1]+.07],.36,.03,.44,.025,2.68,[120,92,62]);stem([CK[0]-.27,CK[1]+.14],.004,.44,[70,64,60]);blk([CK[0]-.27,CK[1]+.14],.08,.07,.07,0,[34,28,42],[50,42,60]);lift(.18);
        road([[-.95,.6],[-.5,.5],[-.25,.25],[-.1,.1]],.09,[84,76,72]);[[-.5,.5],[-.3,.3]].forEach(function(p){slab(p,.1,.06,.05,.03,.6,[110,84,56]);blk(p,.06,.05,.045,.6,[34,28,42],[50,42,60]);lift(.05)});
        house([.3,-.62],.2,.14,.08,.06,.2,[54,48,48],[110,98,92]);glow([.26,-.54],.013,[255,150,60]);P(6,.1,.9,function(x,y){return Math.hypot(x-.04,y-.06)>.62}).forEach(function(p){glow(p,.01,[255,130,50])})}
      else if(v===15){G.cracks=.02;G.lavaRiver=1;
        /* A fire giant's fort, built to their scale: a lava moat, massive basalt walls and round towers with forge fires burning on top, and a great hall with its doors glowing. */
        var FG=[66,58,56],FG2=[84,74,70],FR=[];for(var fk=0;fk<=6;fk++){var fa2=fk/6*6.28+.26;FR.push([Math.cos(fa2)*.72,Math.sin(fa2)*.66])}river(FR,.11);
        var FT2=[];for(fk=0;fk<6;fk++){var fa3=fk/6*6.28+.26;FT2.push([Math.cos(fa3)*.5,Math.sin(fa3)*.46])}
        for(fk=0;fk<6;fk++){if(fk===1)continue;wall(FT2[fk],FT2[(fk+1)%6],.1,.24,FG)}
        FT2.forEach(function(c){tower(c,.11,.44,0,null,FG2);glow(c,.07,[255,140,50])});
        house([0,-.08],.46,.28,.26,.12,0,[44,38,38],FG2);blk([.0,.07],.12,.03,.2,0,[255,150,60],[255,150,60]);
        blk([.1,.56],.16,.26,.05,0,[70,62,60]);stem([-.22,.22],.04,.08,FG2);glow([-.22,.22],.03,[255,160,60]);stem([.22,.22],.04,.08,FG2);glow([.22,.22],.03,[255,160,60])}
      else if(v===12){G.cracks=.02;road([[-1,.15],[1,-.1]],.08,[70,62,60]);[[-.4,-.25],[-.1,-.32],[.25,-.28],[-.3,.25],[.1,.3],[.42,.2]].forEach(function(p){house(p,.18,.14,.08,.06,R()*.4-.2,[54,48,48],[96,86,82]);stem([p[0]+.05,p[1]-.03],.02,.16,[70,62,60]);glow([p[0],p[1]+.08],.018,[255,140,50])});P(4,.18,.92,function(x,y){return Math.abs(y)>.55}).forEach(function(p){rock(p,1,[60,54,54])})}
      else if(v===13){peak(0,-.2,.85,.75);G.up=1;blk([0,.25],.26,.05,.18,0,[20,16,16]);O.push({k:'g',x:0,y:.33,r:.08,t:0,c:[255,170,60]});ribs(-.4,.52,5,.07,.06,.12,[226,218,196]);P(10,.05,.15).forEach(function(p){O.push({k:'o',x:p[0],y:p[1]+.42,r:.02,b:.005,t:.025,c:[236,190,70]})})}else if(v===0)G.cracks=.07;
      else if(v===1){G.cracks=.02;[[-.4,-.25,.36,.5],[.35,-.3,.3,.4],[.38,.25,.34,.52],[-.2,.32,.3,.42]].forEach(function(b){peak(b[0],b[1],b[2],b[3]);O.push({k:'g',x:b[0],y:b[1]-.01,r:.075,t:0,c:[255,120,40],lava:1})});G.up=1}
      else if(v===2){G.cracks=.025;G.lavaRiver=1;river(VL,.15)}
      else if(v===3){G.lavaRiver=1;pond([0,.03],.52,.2);[[-.12,-.05],[.2,.14],[.02,.26]].forEach(function(p){rock(p,1.6,[50,44,44])})}
      else if(v===4){G.cracks=.02;P(13,.17,.86).forEach(function(p){shard(p,.045+R()*.03,.24+R()*.3,pick([[44,38,54],[36,32,44],[58,48,66]]))})}
      else if(v===5){G.gb='ash';P(4,.3,.85).forEach(function(p){stem(p,.016,.1+R()*.1,[40,36,34])})}
      else if(v===6){G.tint=[196,176,72];G.steams=[];P(5,.34,.7).forEach(function(p){spire(p,.09,.1,[84,74,68]);O.push({k:'g',x:p[0],y:p[1],r:.035,t:0,c:[255,170,80]});G.steams.push([p[0],p[1]-.2,.34])})}
      else if(v===7){peak(0,.05,1.05,.62);G.crater={x:0,y:0,r:.5};O.push({k:'g',x:0,y:0,r:.38,t:0,c:[255,120,40],lava:1});G.up=1}
      else if(v===8){G.cracks=.015;P(60,.062,.62).forEach(function(p){stem(p,.034,.06+(1-Math.hypot(p[0],p[1])/.62)*.3+R()*.06,pick([[104,96,94],[126,116,112],[88,80,80]]))})}
      else if(v===9){G.tint=[204,184,76];G.wcol=[70,176,164];G.calm=1;[[-.25,-.12,.24],[.28,.02,.2],[-.02,.4,.2]].forEach(function(b){pond([b[0],b[1]],b[2],.3)});G.steams=[[-.25,-.3,.3],[.28,-.15,.26]]}
      else if(v===10){G.gb='ash';P(22,.13,.9).forEach(function(p){stem(p,.018,.12+R()*.2,pick([[34,30,30],[48,40,38]]))});P(7,.2,.9).forEach(function(p){glow(p,.012,[255,140,50])})}
      else{G.cracks=.02;G.lavaRiver=1;river([[-.9,.45],[-.3,.5],[.3,.5],[.9,.4]],.12);blk([0,-.1],.62,.44,.2,0,[96,82,82]);blk([0,-.1],.36,.26,.34,0,[116,98,96]);[[-.31,-.32],[.31,-.32],[-.31,.12],[.31,.12]].forEach(function(q){tower(q,.075,.4,.14,[190,64,40],[96,82,82])});blk([0,.13],.1,.03,.13,0,[255,150,60],[255,150,60]);road([[0,.14],[0,.42]],.1,[120,104,100])}}
    else if(t==='coast'){G.gb='coast';G.wcol=[58,138,168];G.wl=.012;G.shore={k:'line',y:.2};var sea=function(y){return function(px,py){return py<y}};
      if(v===14){G.shore.y=.02;G.grass=.5;
        /* A busy harbour: a stone quay along the shore, a mole and a breakwater with a light at its end, ships and boats moored at the steps, warehouses behind and a crane at work. */
        var HQ=[168,160,146];blk([0,.06],1.8,.12,.05,0,HQ,[150,142,128]);blk([-.4,.36],.12,.5,.05,0,HQ,[150,142,128]);wall([.62,.52],[.1,.68],.08,.07,HQ);tower([.1,.68],.05,.16,.06,[150,60,44],HQ);glow([.1,.68],.02,[255,220,140]);
        ship([.14,.34],.1,.56,.16,{furled:1,masts:[[-.08,.4],[.14,.32]],h:.06});ship([-.64,.44],-1.4,.38,.12,{furled:1,masts:[[0,.26]],h:.045,hull:[70,56,44]});
        [[-.22,.25,1.6],[-.28,.52,1.5],[.45,.28,.2]].forEach(function(b){blk([b[0],b[1]],.12,.045,.03,b[2],[110,80,52],[86,62,42])});
        [[-.62,-.14],[-.3,-.16],[.0,-.16],[.3,-.14],[.6,-.12]].forEach(function(p,i){house(p,.26,.16,.12+R()*.03,.08,0,pick([[150,72,52],[120,64,48],[92,86,84]]),pick(PLASTER))});
        stem([.22,.0],.014,.24,[96,72,50]);slab([.22,.08],.03,.18,.24,.02,0,[110,84,56]);stem([.22,.15],.003,.22,[60,54,50]);
        [[-.1,.06],[.42,.05],[-.5,.06]].forEach(function(p){for(var k=0;k<3;k++){stem([p[0]+(k-1)*.03,p[1]],.013,.03,[120,90,60]);lift(.05)}});
        town(5,.9,.2,.9,function(x,y){return y<-.4&&inHex(x,y,.05)})}
      else if(v===15){G.shore.y=.25;G.grass=.5;
        /* A shipyard: a hull half built on the slipway, its ribs up and the lower strakes planked, scaffold walks along its sides, timber stacked by the sawpit and sheds behind. */
        var SY=[-.08,0],sl2=.62,SC2=[150,116,78];road([[SY[0],-.38],[SY[0],.5]],.26,[124,96,66]);
        blk([SY[0],SY[1]],.03,sl2,.03,Math.PI/2,[100,76,52]);
        for(var sk2=0;sk2<12;sk2++){var f2=sk2/11,yy=SY[1]-sl2/2+f2*sl2,hw=.11*Math.pow(Math.sin(Math.min(1,f2*1.15+.05)*Math.PI),.5),hg2=.1+.1*Math.sin(f2*Math.PI);
          stem([SY[0]-hw,yy],.012,hg2,[176,146,104]);stem([SY[0]+hw,yy],.012,hg2,[176,146,104]);if(f2<.75)slab([SY[0],yy],hw*2,.04,.05,.03,0,SC2,[132,100,66],80)}
        stem([SY[0],SY[1]-sl2/2],.014,.22,[150,116,78]);
        [-1,1].forEach(function(s){slab([SY[0]+s*.17,SY[1]-.04],.05,.5,.12,.012,0,[140,110,76],[118,90,60],60);for(var k=0;k<4;k++)stem([SY[0]+s*.19,SY[1]-.26+k*.15],.008,.12,[110,84,56])});
        [[.38,-.25],[.45,-.08],[.3,-.42]].forEach(function(p){for(var k=0;k<3;k++){blk(p,.24,.03,.03,.2,[160,126,84],[136,104,70]);lift(k*.03)}});
        house([-.5,-.32],.3,.18,.1,.07,0,[120,64,48],[150,110,70]);house([.12,-.56],.22,.14,.08,.06,0,[92,86,84],[150,110,70]);
        ship([.45,.55],.05,.4,.12,{furled:1,masts:[[0,.32]],h:.05});P(4,.2,.95,function(x,y){return y<-.4&&x<-.1}).forEach(function(p){oak(p,.6)})}
      else if(v===12){G.shore.k='cove';G.grass=.24;blk([0,-.55],.16,.05,.12,0,[30,26,24]);G.cliffs=.2;blk([.02,.05],.16,.06,.03,.2,[110,80,52]);stem([.02,.05],.008,.13,[90,70,50]);P(4,.1,.3,function(x,y){return y<-.35}).forEach(function(p){blk([p[0],p[1]+.1],.05,.05,.04,R(),[140,104,64])});P(8,.14,.93,function(x,y){return Math.hypot(x,(y-.2)*1.15)>.75&&y<.5}).forEach(function(p){oak(p,.7)})}
      else if(v===13){G.shore.k='head';G.cliffs=.12;G.grass=.05;G.up=1;var SF=[176,168,152];ring(6,.3,.045,.09,SF,{rf:0},4);tower([0,-.22],.09,.34,.1,[90,90,100],SF);blk([.0,-.25],.2,.16,.14,0,SF);O.push({k:'g',x:.1,y:-.24,r:.015,t:0,c:[255,220,140]})}else if(v===0)P(4,.3,.5,sea(0)).forEach(function(p){rock(p,.5,[170,160,140])});
      else if(v===1){G.pebble=1;G.shore.y=.12;P(22,.12,.94).forEach(function(p){rock(p,1+R()*1.3,pick([[110,106,100],[132,126,116],[92,90,88]]))})}
      else if(v===2){G.shore.y=.42;G.duneland=1;P(16,.13,.9,sea(.2)).forEach(function(p){bush(p,.8,pick([[128,150,84],[150,160,96]]))})}
      else if(v===3){G.shore.y=.1;G.cliffs=.24;G.grass=.02;G.up=.9;P(6,.2,.9,sea(-.1)).forEach(function(p){bush(p,1,[96,128,58])});P(4,.2,.9,function(x,y){return y>.3}).forEach(function(p){rock(p,1.3,[120,114,104])})}
      else if(v===4){G.shore.y=.72;G.tidal=1;P(5,.25,.85,sea(.5)).forEach(function(p){rock(p,.6,[120,114,104])})}
      else if(v===5){G.shore.k='cove';G.grass=.24;P(10,.14,.93,function(x,y){return Math.hypot(x,(y-.2)*1.15)>.7&&y<.5}).forEach(function(p){oak(p,.7)})}
      else if(v===6){G.shore.y=.25;P(14,.13,.92,sea(.12)).forEach(function(p){palm(p,1+R()*.5)})}
      else if(v===7){G.shore.k='lagoon';G.wcol=[64,170,176];P(7,.16,.93,function(x,y){return Math.hypot(x*.9,y+.08)>.52&&y<.6}).forEach(function(p){palm(p,.9+R()*.4)})}
      else if(v===8){G.shore.y=.24;G.grass=.4;P(7,.2,.86,sea(.06)).forEach(function(p){house(p,.17,.12,.06,.05,pick([0,.3,-.3]),pick([[150,72,52],[120,64,48],[164,96,58]]),[214,200,170])});for(var d8=0;d8<2;d8++)blk([-.3+d8*.5,.36],.06,.3,.03,0,[120,92,60]);[[-.05,.5],[.42,.45],[-.5,.52]].forEach(function(p){blk(p,.17,.06,.035,R()*.6-.3,[110,80,50])})}
      else if(v===9){G.shore.k='head';G.cliffs=.12;G.grass=.05;tower([0,-.26],.085,.52,.1,[170,50,44],[236,232,224]);O.push({k:'g',x:0,y:-.26,r:.03,t:0,c:[255,230,140]});house([.2,-.12],.18,.12,.07,.05,.2,[150,72,52],[222,208,178]);G.up=1}
      else if(v===10){G.shore.y=.3;blk([-.05,.24],.5,.15,.09,.35,[96,70,46],[80,58,38]);stem([-.12,.2],.02,.34,[90,66,44]);stem([.1,.28],.016,.2,[90,66,44]);blk([.4,.02],.2,.05,.03,1.2,[110,80,50]);P(4,.2,.6,sea(0)).forEach(function(p){rock(p,.5,[170,160,140])})}
      else{G.shore.y=.5;G.grass=.3;G.mouth=[[-.2,-1],[-.1,-.5],[.08,-.1],[.02,.5]];P(14,.13,.93,function(x,y){return y<.2&&lineD(x,y,G.mouth)[0]>.25}).forEach(function(p){bush(p,1,[96,128,58])})}}
    else if(t==='deep'){G.wcol=[26,54,96];
      if(v===14){/* Two ships fighting broadside to broadside: one dark under black sails, the other under white; flashes along their gun decks, smoke drifting between them, a fire aboard, and wreckage in the water. */
        ship([-.24,-.02],Math.PI/2-.42,.62,.17,{sail:[232,222,198],flag:[44,76,140],masts:[[-.16,.4],[.06,.48],[.22,.36]]});
        ship([.26,.02],-Math.PI/2-.42,.58,.16,{hull:[52,42,38],deck:[112,90,68],sail:[74,66,64],flag:[30,28,30],masts:[[-.14,.38],[.12,.44]]});
        for(var gf=0;gf<6;gf++){var gt=-.2+gf*.08;glow([-.15+gt*.41,-.02+gt*.91],.02,[255,206,120]);if(gf%2)glow([.17+gt*.41,.02+gt*.91],.018,[255,190,100])}
        [[.0,-.22],[.02,-.04],[.0,.14],[-.04,.3],[.05,.06]].forEach(function(c){for(var k=0;k<3;k++){var r0=.05+R()*.04;cap([c[0]+(R()-.5)*.12,c[1]+(R()-.5)*.1],r0,.12+R()*.1,r0*.25,.02,0,pick([[208,206,200],[190,188,184],[222,220,214]]))}});
        glow([.3,-.2],.05,[255,140,50]);glow([.26,-.14],.03,[255,190,80]);
        P(7,.08,.9,function(x,y){return Math.abs(x)>.45}).forEach(function(p){blk(p,.06+R()*.05,.02,.012,R()*3,[96,72,50])})}
      else if(v===12){G.rough=1;blk([0,0],.6,.17,.09,.25,[70,48,34],[56,38,28]);blk([-.24,-.06],.14,.15,.13,.25,[80,56,40]);[[-.1,-.03,.42],[.12,.03,.36]].forEach(function(m){stem([m[0],m[1]],.012,m[2],[80,60,44]);blk([m[0]+.01,m[1]],.035,.2,m[2]*.85,.25,[44,40,40])});blk([.3,.08],.04,.06,.2,.25,[200,40,40])}
      else if(v===13){G.wcol=[34,74,110];ribs(-.45,0,9,.11,.15,.26,[226,222,206]);blk([.58,0],.2,.16,.1,0,[226,222,206]);blk([.66,0],.05,.1,.12,0,[50,56,66])}else if(v===1)G.rough=1;
      else if(v===2)G.abyss=1;
      else if(v===3){G.whirl=1;G.abyss=.5}
      else if(v===4){var SS=[40,110,84];[[-.5,.12,.1,.1],[-.26,-.02,.12,.17],[0,-.1,.12,.2],[.24,-.03,.11,.15],[.46,.1,.09,.08]].forEach(function(b){O.push({k:'o',x:b[0],y:b[1],r:b[2],b:0,t:b[3],c:SS})});O.push({k:'o',x:-.68,y:.26,r:.08,b:.06,t:.15,c:[54,128,96]});stem([.62,.22],.03,.12,SS)}
      else if(v===5)[[-.3,-.2,.2,.42],[.32,.05,.16,.3],[-.05,.42,.12,.2],[.4,-.42,.09,.14]].forEach(function(b){shard([b[0],b[1]],b[2],b[3],[214,234,246])});
      else if(v===6){G.abyss=.6;O.push({k:'o',x:0,y:0,r:.2,b:0,t:.16,c:[150,60,80]});for(var k6=0;k6<7;k6++){var a6=k6/7*Math.PI*2+.3,d6=.42+R()*.2;spire([Math.cos(a6)*d6,Math.sin(a6)*d6*.9],.045,.2+R()*.2,[170,74,92])}}
      else if(v===7)G.sarg=1;
      else if(v===8){[[-.3,-.2,.07,.34],[.2,-.3,.06,.26],[.32,.2,.07,.4],[-.1,.3,.055,.2]].forEach(function(b){tower([b[0],b[1]],b[2],b[3],.1,[70,110,110],[128,140,136])});blk([-.5,.1],.2,.07,.05,.3,[128,140,136]);blk([.05,0],.22,.2,.06,.2,[120,134,130])}
      else if(v===9){G.storm=1;var GH=[196,214,204];blk([0,0],.62,.19,.1,.3,GH,[160,180,172]);stem([-.15,-.06],.024,.46,GH);stem([.1,.03],.024,.4,GH);stem([.3,.09],.016,.22,GH);blk([-.15,-.06],.03,.26,.34,.3,[214,230,222]);blk([.1,.03],.03,.24,.3,.3,[214,230,222])}
      else if(v===10){G.rough=1;G.storm=1}
      else if(v===11){stem([0,0],.16,.2,[112,106,98]);P(5,.14,.3).forEach(function(p){rock(p,1.6,[96,92,88])});tower([0,-.02],.05,.5,.08,[150,60,50],[214,208,196]);O.push({k:'g',x:0,y:-.02,r:.02,t:0,c:[255,230,140]})}}
    else if(t==='ice'){G.gb='ice';var IC=[[170,214,238],[196,228,244],[140,196,230]];
      if(v===14){G.up=1.1;
        /* A palace of ice: a great hall and a central tower crowned with a spire of clear ice, four corner towers each with its own shard, ice walls between, a stair up to the doors, and a blue light inside. */
        var IP=[184,220,240],IP2=[150,196,228],IR=[214,236,250];
        blk([0,-.05],.42,.3,.18,0,IR,IP2);tower([0,-.08],.12,.34,0,null,IP);shard([0,-.08],.1,.42,[170,216,240]);lift(.34);
        [[-.38,-.3],[.38,-.3],[-.38,.24],[.38,.24]].forEach(function(c,i){tower(c,.075,.28,0,null,IP);shard(c,.07,.3,pick([[170,216,240],[196,230,248]]));lift(.28)});
        wall([-.38,-.3],[.38,-.3],.05,.14,IP2);wall([-.38,-.3],[-.38,.24],.05,.14,IP2);wall([.38,-.3],[.38,.24],.05,.14,IP2);wall([-.38,.24],[-.1,.24],.05,.14,IP2);wall([.1,.24],[.38,.24],.05,.14,IP2);
        for(var is=0;is<6;is++)blk([0,.32-is*.03],.18,.03,.02+is*.025,0,IR,IP2);
        glow([0,.11],.03,[150,220,255]);glow([-.12,.11],.015,[150,220,255]);glow([.12,.11],.015,[150,220,255]);
        P(10,.12,.95,function(x,y){return Math.max(Math.abs(x)-.05,Math.abs(y+.03))>.5}).forEach(function(p){shard(p,.04,.1+R()*.12,pick(IC))})}
      else if(v===12){[[-.3,-.1],[.15,.2],[.35,-.25],[-.1,.38]].forEach(function(h){pond(h,.05,.1)});G.wcol=[40,90,120];[[-.2,-.3],[.1,-.05],[-.4,.2]].forEach(function(p){house(p,.12,.1,.06,.05,R(),[140,72,52],[150,116,80])});glow([-.05,.1],.025,[255,170,60]);P(5,.12,.9).forEach(function(p){stem(p,.008,.06,[90,70,50])})}
      else if(v===13){P(7,.2,.75).forEach(function(p){var mc=pick([[104,74,52],[90,64,46],[118,86,60]]);O.push({k:'o',x:p[0],y:p[1],r:.07,b:.04,t:.11,c:mc});blk([p[0]-.07,p[1]+.01],.04,.04,.08,0,mc);stem([p[0]-.1,p[1]+.02],.006,.05,[240,236,220])});P(4,.2,.9).forEach(function(p){shard(p,.04,.08+R()*.06,pick(IC))})}else if(v===1)G.pack=1;
      else if(v===2){G.ridges=.42;G.up=.9}
      else if(v===3)G.blue=1;
      else if(v===4)P(16,.15,.88).forEach(function(p){shard(p,.045+R()*.035,.2+R()*.32,pick(IC))});
      else if(v===5)G.crev=1;
      else if(v===6){G.wcol=[60,176,206];G.calm=1;[[-.3,-.2,.24],[.28,.02,.2],[-.02,.42,.2],[.3,-.45,.12]].forEach(function(b){pond([b[0],b[1]],b[2],.3)})}
      else if(v===7){G.shelf=.26;G.up=.9;P(5,.2,.9,function(x,y){return y>.2}).forEach(function(p){shard(p,.05,.08+R()*.08,pick(IC))})}
      else if(v===8){blk([0,0],.5,.15,.1,.3,[96,70,46],[80,58,38]);stem([-.12,-.05],.02,.36,[90,66,44]);stem([.12,.03],.018,.26,[90,66,44]);P(8,.14,.6,function(x,y){return Math.hypot(x,y)>.3}).forEach(function(p){shard(p,.05,.1+R()*.1,pick(IC))})}
      else if(v===9){shard([0,-.02],.2,.7,[150,206,238]);for(var k9=0;k9<6;k9++){var a9=k9/6*Math.PI*2;shard([Math.cos(a9)*.36,Math.sin(a9)*.33],.07,.24+R()*.1,pick(IC))}glow([0,.22],.025,[150,220,255]);G.up=1}
      else if(v===10){P(4,.38,.55).forEach(function(p){O.push({k:'o',x:p[0],y:p[1],r:.15,b:0,t:.13,c:[236,242,250]});blk([p[0],p[1]+.15],.07,.05,.055,0,[30,36,46])});glow([0,0],.05,[255,170,60]);blk([.5,-.3],.26,.04,.05,.4,[110,80,50]);tent([-.5,.3],.1,.14,[150,110,80])}
      else if(v===11){ribs(-.45,-.02,8,.12,.17,.4,[232,236,236]);blk([.62,-.02],.22,.18,.12,0,[232,236,236]);blk([.71,-.02],.05,.11,.14,0,[60,70,84])}}
    else if(t==='cavern'){G.gb='cave';var CV=[[96,90,104],[112,104,116],[80,74,90]],CR=[[-.9,-.35],[-.3,-.1],[.15,.2],[.9,.4]];
      if(v===14){/* A village of giant mushrooms hollowed into houses: doors and lit windows in their stems, lamps on posts, smaller mushrooms and glowing caps round them, and paths worn between. */
        var FV=[[-.32,-.26,.17,.34],[.28,-.34,.15,.3],[.0,.06,.2,.42],[-.46,.26,.14,.26],[.44,.16,.15,.3],[.12,.5,.12,.22]],FST=[[222,212,190],[206,196,176],[214,204,186]];
        road([[-.32,-.26],[0,.06],[.28,-.34]],.06,[100,92,88]);road([[0,.06],[.12,.5],[.2,1]],.06,[100,92,88]);road([[-.46,.26],[0,.06],[.44,.16]],.06,[100,92,88]);
        FV.forEach(function(m,i){var sr=m[2]*.42,cc=pick([[168,84,64],[140,104,190],[188,142,80],[112,150,172],[176,96,120]]);
          cap([m[0],m[1]],m[2],m[3],m[2]*.55,m[2]*.4,sr,cc,pick(FST),[236,228,212]);
          blk([m[0],m[1]+sr*.92],.035,.02,.08,0,[70,48,34],[70,48,34]);glow([m[0]-sr*.55,m[1]+sr*.8],.012,[255,200,120]);glow([m[0]+sr*.6,m[1]+sr*.75],.012,[255,200,120]);
          stem([m[0]+m[2]*.9,m[1]+m[2]*.7],.007,.09,[90,80,70]);glow([m[0]+m[2]*.9,m[1]+m[2]*.7],.016,[255,196,110])});
        P(16,.08,.95,function(x,y){return FV.every(function(m){return Math.hypot(x-m[0],y-m[1])>m[2]+.07})}).forEach(function(p){var r0=.035+R()*.035;cap(p,r0,r0*1.5,r0*.5,r0*.6,r0*.35,pick([[90,204,192],[150,112,224],[224,124,176],[200,170,110]]),[226,218,200])});
        P(6,.2,.95).forEach(function(p){for(var k=0;k<3;k++)glow([p[0]+(R()-.5)*.06,p[1]+(R()-.5)*.05],.01,[150,255,230])})}
      else if(v===15){/* A dragon's hoard: a heaped mound of coin, lumpy and catching the light, chests spilled open, gems and goblets, a sword thrust in the top, and the bones of those who came for it. */
        var GD=[[206,162,60],[184,138,46],[226,186,84],[164,120,40],[196,152,54],[150,108,36]],GR=.44,GH=.22,gz=function(x,y){var d=Math.hypot(x,y)/GR;return d<1?GH*Math.sqrt(1-d*d):0};
        O.push({k:'dm',x:0,y:0,r:GR,t:GH,c:[150,110,36],wc:[120,86,30]});
        for(var gk=0;gk<260;gk++){var ga=R()*6.28,gr=Math.sqrt(R())*GR*1.05,gx=Math.cos(ga)*gr,gy=Math.sin(ga)*gr;O.push({k:'dm',x:gx,y:gy,r:.02+R()*.022,t:.012+R()*.014,z:Math.max(0,gz(gx,gy)-.012),c:R()<.06?[200,204,210]:pick(GD),wc:[160,120,40]})}
        [[-.44,-.16,.3],[.46,-.2,-.4],[.36,.36,.6],[-.32,.38,-.2]].forEach(function(c){house([c[0],c[1]],.12,.08,.055,.035,c[2],[120,74,40],[96,60,36]);for(var k=0;k<4;k++){O.push({k:'dm',x:c[0]+(R()-.3)*.1,y:c[1]+.05+R()*.04,r:.02,t:.012,c:pick(GD)})}});
        [[.14,-.12,[200,36,48]],[-.16,.02,[36,170,90]],[.05,.18,[56,104,224]],[-.08,-.22,[200,36,48]]].forEach(function(g){for(var k=0;k<3;k++){var q=[g[0]+(R()-.5)*.05,g[1]+(R()-.5)*.04];shard(q,.016,.035,g[2]);lift(gz(q[0],q[1])-.005)}});
        stem([.02,-.04],.007,.4,[206,210,216]);blk([.02,-.04],.08,.014,.014,0,[190,156,60]);lift(.3);
        [[-.2,-.06],[.22,.04]].forEach(function(p){stem(p,.012,.04,[226,190,80]);lift(gz(p[0],p[1])-.01)});
        ribs(-.62,.52,5,.06,.05,.09,[226,218,196]);O.push({k:'dm',x:-.3,y:.56,r:.03,t:.035,c:[230,224,206]});blk([-.66,.18],.14,.015,.01,.5,[226,218,196]);blk([.6,.42],.12,.015,.01,-.3,[226,218,196]);
        P(46,.03,GR).forEach(function(p){glow(p,.008,[255,250,214])});
        P(9,.15,.95,function(x,y){return Math.hypot(x,y)>.64}).forEach(function(p){spire(p,.035,.1+R()*.14,pick(CV))})}
      else if(v===16){G.tint=[60,108,116];var CC=[[110,214,204],[130,226,214],[96,196,196],[150,232,222]];
        /* A crystal heart: a cluster of great crystals grown from the cave floor, the biggest at its heart, glowing a cold sea-green from within and pulsing slowly, each on its own beat; small crystals and broken shards round them, the floor lit pale by them, and faint motes drifting up. */
        [[0,0,.3],[.24,.1,.16],[-.24,.08,.16],[.02,.26,.14]].forEach(function(g){glow([g[0],g[1]],g[2],[60,124,122])});
        shard([0,-.02],.16,.72,CC[1]);mg(MAGIC_CRYSTAL,200,0,1);
        [[-.18,-.1,.1,.46],[.17,-.12,.095,.42],[.22,.08,.085,.34],[-.22,.1,.08,.3],[.02,.18,.085,.36],[-.07,-.22,.07,.32],[.11,-.26,.06,.26],[-.3,-.04,.05,.2],[.32,-.02,.05,.18]].forEach(function(c,i){shard([c[0],c[1]],c[2],c[3],pick(CC));mg(MAGIC_CRYSTAL,170,i/9,1)});
        P(16,.06,.6,function(x,y){return Math.hypot(x,y)>.3}).forEach(function(p,i){shard(p,.02+R()*.02,.05+R()*.1,pick(CC));mg(MAGIC_CRYSTAL,130,R(),1)});
        aura([0,0],.6,MAGIC_CRYSTAL,50);
        P(12,.15,.95,function(x,y){return Math.hypot(x,y)>.64}).forEach(function(p){spire(p,.035+R()*.02,.1+R()*.16,pick(CV))})}
      else if(v===12){var MT=[[-1,.2],[-.3,.05],[.3,-.05],[1,-.2]];road(MT,.08,[90,80,70]);[[-.4,.1],[.35,-.06]].forEach(function(p){blk(p,.12,.08,.06,-.15,[100,84,64])});for(var k=0;k<5;k++){var x5=-.6+k*.3;stem([x5,-.1],.02,.16,[110,84,56]);stem([x5,.22],.02,.16,[110,84,56]);glow([x5,.05],.012,[255,190,100])}P(8,.15,.9,function(x,y){return Math.abs(y-.05)>.3}).forEach(function(p){spire(p,.035,.1+R()*.12,pick(CV))})}
      else if(v===13){P(14,.14,.88).forEach(function(p){spire(p,.035+R()*.02,.12+R()*.2,pick(CV))});P(18,.08,.75).forEach(function(p){O.push({k:'o',x:p[0],y:p[1],r:.05+R()*.04,b:.01,t:.04+R()*.04,c:[224,222,228]})});O.push({k:'o',x:0,y:0,r:.07,b:.03,t:.08,c:[40,30,40]});P(6,.04,.12).forEach(function(p){glow(p,.008,[255,60,60])})}else if(v===0){P(7,.22,.88).forEach(function(p){spire(p,.04+R()*.02,.08+R()*.1,pick(CV))});P(6,.18,.9).forEach(function(p){rock(p,1,pick(CV))})}
      else if(v===1)P(28,.115,.9).forEach(function(p){spire(p,.03+R()*.03,.12+R()*.32,pick(CV))});
      else if(v===2){P(13,.16,.86).forEach(function(p){mush(p,.055+R()*.05,.1+R()*.16,pick([[90,204,192],[150,112,224],[224,124,176]]))});P(14,.07,.9).forEach(function(p){glow(p,.02,[150,255,230])})}
      else if(v===3){G.wcol=[30,76,98];G.calm=1;pond([0,.06],.52,.22);P(12,.13,.93,function(x,y){return Math.hypot(x,y-.06)>.6}).forEach(function(p){spire(p,.035+R()*.02,.1+R()*.2,pick(CV))})}
      else if(v===4)P(15,.15,.88).forEach(function(p){shard(p,.055+R()*.04,.18+R()*.32,pick([[176,124,236],[112,204,236],[236,134,206]]))});
      else if(v===5){G.chasm=[[-.9,-.5],[-.3,-.15],[.05,.1],[.5,.2],[.9,.55]];P(8,.16,.9,function(x,y){return lineD(x,y,G.chasm)[0]>.2}).forEach(function(p){spire(p,.035+R()*.02,.1+R()*.14,pick(CV))})}
      else if(v===6){G.lavaRiver=1;river(CR,.11);P(9,.16,.9,function(x,y){return lineD(x,y,CR)[0]>.16}).forEach(function(p){spire(p,.035+R()*.02,.1+R()*.16,pick(CV))})}
      else if(v===7){P(50,.07,.92).forEach(function(p){glow(p,.018+R()*.012,[150,236,255])});P(7,.2,.88).forEach(function(p){spire(p,.04+R()*.02,.1+R()*.14,pick(CV))})}
      else if(v===8){road([[0,-1],[0,1]],.26,[122,116,124]);for(var k8=0;k8<5;k8++){stem([-.26,-.62+k8*.31],.045,.34,[140,134,142]);stem([.26,-.62+k8*.31],.045,.34,[140,134,142])}blk([0,-.5],.26,.14,.12,0,[150,144,150]);O.push({k:'g',x:0,y:-.5,r:.03,t:0,c:[255,170,60]});[[-.5,.0],[.5,.0]].forEach(function(p){blk(p,.16,.5,.2,0,[104,98,108])});G.up=.8}
      else if(v===9){G.wcol=[34,84,110];river(CR,.17);P(11,.15,.92,function(x,y){return lineD(x,y,CR)[0]>.18}).forEach(function(p){spire(p,.035+R()*.02,.1+R()*.2,pick(CV))})}
      else if(v===10){G.pit={x:0,y:0,r:.5,d:.12,c:[34,30,40]};ribs(-.22,0,5,.1,.1,.16,[226,218,196]);P(9,.1,.4).forEach(function(p){stem(p,.012,.02+R()*.03,[226,218,196])});P(7,.18,.93,function(x,y){return Math.hypot(x,y)>.66}).forEach(function(p){spire(p,.035,.1+R()*.12,pick(CV))})}
      else{var DC=[84,72,112];[[-.3,-.22,.07,.5],[.22,-.3,.06,.38],[.3,.2,.075,.6],[-.12,.3,.055,.3],[0,-.02,.09,.74],[-.45,.15,.05,.26]].forEach(function(b){tower([b[0],b[1]],b[2],b[3],.14,[84,60,120],DC);O.push({k:'g',x:b[0],y:b[1]+b[2]+.03,r:.03,t:0,c:[214,170,255]})});wall([-.6,.42],[.0,.55],.05,.09,DC);wall([.0,.55],[.6,.4],.05,.09,DC);G.up=1.1}}
    /* The roads, trails and rivers the map draws through this hex, painted into the ground as a piece's own are. Each is the number the map keeps, bit i set where the line leaves by side i (east first, then clockwise), or null. A line meets every side it leaves by at that side's middle and square to it, so it runs on into the next hex: one exit runs to the middle, two curve through it, more meet there. A drawn road or trail takes the place of the piece's own (a town keeps its streets), whatever stood on a line is cleared away, and a road over water crosses on a plank bridge. */
    if(ln)drawLines(ln);
    function drawLines(ln){var LR=rng('lines|'+t+'|'+ln.road+'|'+ln.trail+'|'+ln.river),wet=t==='water'||t==='deep',dry=t==='desert'||t==='badlands'||t==='scrub',L=[];
      function at(i,d){var a=i*Math.PI/3;return [Math.cos(a)*d,Math.sin(a)*d]}
      function paths(b,wob){var ex=[],out=[],c=[(LR()-.5)*wob,(LR()-.5)*wob];for(var i=0;i<6;i++)if(b&(1<<i))ex.push(i);
        if(!ex.length)return [[[c[0]-.06,c[1]],[c[0]+.06,c[1]]]];
        if(ex.length===2){var a0=at(ex[0],.866),a1=at(ex[0],.4),b1=at(ex[1],.4),b0=at(ex[1],.866),pl=[at(ex[0],1.02)];a1=[a1[0]+c[0],a1[1]+c[1]];b1=[b1[0]+c[0],b1[1]+c[1]];
          for(var s=0;s<=16;s++){var u=s/16,m=1-u;pl.push([m*m*m*a0[0]+3*m*m*u*a1[0]+3*m*u*u*b1[0]+u*u*u*b0[0],m*m*m*a0[1]+3*m*m*u*a1[1]+3*m*u*u*b1[1]+u*u*u*b0[1]])}pl.push(at(ex[1],1.02));return [pl]}
        ex.forEach(function(i){var h=at(i,.45);out.push([at(i,1.02),at(i,.866),[h[0]+c[0]*.5,h[1]+c[1]*.5],c])});return out}
      if(ln.river!=null&&!wet)paths(ln.river,.22).forEach(function(pl){river(pl,.2);G.water[G.water.length-1].dyn=1;L.push([pl,.1])});
      if(ln.road!=null||ln.trail!=null){if(t!=='town')G.roads.length=0;G.droads=[]}
      var RC={snow:[160,164,172],ice:[160,164,172],town:[148,138,124],cavern:[112,104,98],waste:[124,114,104],volcanic:[132,120,108],swamp:[124,100,70],desert:[160,122,86],badlands:[150,100,70],scrub:[170,132,92]}[t]||[168,138,98],
        TC=t==='snow'||t==='ice'?[176,180,190]:dry?[190,154,112]:[170,146,110];
      if(ln.road!=null&&!wet)paths(ln.road,0).forEach(function(pl){G.droads.push({line:pl,w:.2,c:RC,tr:1});L.push([pl,.1,1])});
      if(ln.trail!=null&&!wet)paths(ln.trail,.26).forEach(function(pl){G.droads.push({line:pl,w:.11,c:TC,tr:1});L.push([pl,.055,1])});
      /* Peaks step aside for a line, so a road or river finds a pass between them rather than cutting through rock. */
      G.peaks.forEach(function(e){for(var it=0;it<14;it++){var d=9,gx=0,gy=0,ee=.02;L.forEach(function(l){var d0=lineD(e.x,e.y,l[0])[0];if(d0<d){d=d0;gx=lineD(e.x+ee,e.y,l[0])[0]-lineD(e.x-ee,e.y,l[0])[0];gy=lineD(e.x,e.y+ee,l[0])[0]-lineD(e.x,e.y-ee,l[0])[0]}});
        var need=e.r*.55+.12,gl=Math.hypot(gx,gy);if(!L.length||d>=need)break;if(gl<1e-6){gx=LR()-.5;gy=LR()-.5;gl=Math.hypot(gx,gy)}e.x+=gx/gl*(need-d)*.9;e.y+=gy/gl*(need-d)*.9;e.r*=.96;e.a*=.97}});
      /* Clear the lines: nothing stands on a road or in a river, except magic, which the piece is about. */
      for(var i=O.length-1;i>=0;i--){var ob=O[i];if(ob.mg)continue;for(var j=0;j<L.length;j++)if(lineD(ob.x,ob.y,L[j][0])[0]<L[j][1]+(ob.r||0)*.9+.02){O.splice(i,1);break}}
      O.forEach(function(o,k){if(o.mg)o.ix=k});
      /* A bridge wherever a road or trail crosses water, a canyon or a chasm: a plank deck as long as the crossing and a little more, a rail along each side with a post at each corner. Over water the deck sits on the banks; over a canyon or chasm it spans level from rim to rim. gapAt says what lies under a point: 0 nothing, 1 water, 2 a canyon, 3 a chasm. */
      function gapAt(x,y){if(G.canyon&&lineD(x,y,CANYON)[0]<.2)return 2;if(G.chasm&&lineD(x,y,G.chasm)[0]<(G.chw||.1)+.05)return 3;
        for(var k=0;k<G.water.length;k++){var wb=G.water[k];if(wb.line?lineD(x,y,wb.line)[0]<wb.w/2+.04:Math.hypot(x-wb.x,y-wb.y)<wb.r+.04)return 1}return 0}
      L.forEach(function(e){if(!e[2])return;var pl=e[0],pts=[];for(var k=1;k<pl.length;k++){var n=Math.max(1,Math.ceil(Math.hypot(pl[k][0]-pl[k-1][0],pl[k][1]-pl[k-1][1])/.02));for(var s=0;s<n;s++){var u=s/n;pts.push([pl[k-1][0]+(pl[k][0]-pl[k-1][0])*u,pl[k-1][1]+(pl[k][1]-pl[k-1][1])*u])}}
        var run=null;pts.push(null);pts.forEach(function(p){var g=p&&Math.abs(p[1])+Math.abs(p[0])*.57735<.98?gapAt(p[0],p[1]):0;if(g){if(!run)run=[p,p,g];else{run[1]=p;run[2]=Math.max(run[2],g)}return}
          if(!run)return;var a=run[0],b=run[1],kind=run[2],dx=b[0]-a[0],dy=b[1]-a[1],len=Math.hypot(dx,dy);run=null;if(len<.03)return;
          var ang=Math.atan2(dy,dx),nx=-dy/len,ny=dx/len,mid=[(a[0]+b[0])/2,(a[1]+b[1])/2],hw=e[1]*1.1,ab=kind>1?1:0,top=kind===2?.215:kind===3?.07:.05,stone=G.lavaRiver,
            dc=stone?[120,112,104]:[150,116,78],dc2=stone?[108,100,92]:[128,98,66],rc=stone?[98,92,86]:[104,78,52],ext=kind>1?.1:.07;
          slab(mid,len+ext*2,hw*2,top,.022,ang,dc,dc2,stone?0:30,ab);
          [-1,1].forEach(function(sd){slab([mid[0]+nx*hw*sd,mid[1]+ny*hw*sd],len+ext*2,.012,top+.035,.012,ang,rc,null,0,ab);[-1,1].forEach(function(en){var q=[mid[0]+nx*hw*sd+dx/len*(len/2+ext-.01)*en,mid[1]+ny*hw*sd+dy/len*(len/2+ext-.01)*en];if(ab)slab(q,.014,.014,top+.045,.05,0,rc,null,0,1);else stem(q,.012,top+.04,rc)})})})})}
    return G}
  /* Cell noise with the two nearest distances, for crack and plate edges. */
  function wor2(x,y,s){var xi=Math.floor(x),yi=Math.floor(y),b1=9,b2=9,id=0;for(var j=-1;j<=1;j++)for(var i=-1;i<=1;i++){var cx=xi+i,cy=yi+j,px=cx+hsh(cx,cy,s),py=cy+hsh(cx,cy,s+1),d=(px-x)*(px-x)+(py-y)*(py-y);if(d<b1){b2=b1;b1=d;id=hsh(cx,cy,s+2)}else if(d<b2)b2=d}return [Math.sqrt(b1),Math.sqrt(b2),id]}
  function segD(px,py,ax,ay,bx,by){var dx=bx-ax,dy=by-ay,l=dx*dx+dy*dy,t=l?Math.max(0,Math.min(1,((px-ax)*dx+(py-ay)*dy)/l)):0;return [Math.hypot(px-ax-dx*t,py-ay-dy*t),t]}
  function lineD(px,py,L){var best=9,al=0;for(var i=1;i<L.length;i++){var s=segD(px,py,L[i-1][0],L[i-1][1],L[i][0],L[i][1]);if(s[0]<best){best=s[0];al=i-1+s[1]}}return [best,al]}
  /* The dry wash's centre line across the tile (it repeats once per tile width, so the wash runs on from one hex into the next), shared by the scene (to place things in and beside it) and the surface. */
  function wadiY(p){return .08+.12*Math.sin(p*3.628+.5)+.04*Math.sin(p*7.255+2)}
  /* Loose stones: one rounded pebble in some cells of a cell grid, each with its own size and colour. Returns the bump height and leaves the colour in o[1]. */
  var PEB=[[150,124,96],[172,142,106],[122,98,78],[184,158,124],[140,100,72],[158,130,102]],PB=[0,null];
  function pebbles(Xs,Ys,sz,seed,dens,o){var w=worley(Xs/sz,Ys/sz,seed),id=w[1];o[0]=0;if(id<dens){var rad=.2+.27*((id*37.7)%1),e=w[0]/rad;if(e<1){o[0]=Math.sqrt(1-e*e)*rad*sz/30*.4;o[1]=PEB[Math.floor(((id*91.3)%1)*PEB.length)]}}return o[0]}
  /* Which water a tile's water gets, from what the scene flagged. Rough: the scene is rough, stormy or a whirlpool. Deep: open sea (water and deep terrain) and any lake of radius .45 or more, such as the lakeside village's or the underground lake. Clear, with a sandy bed showing through: everything shallower, the shallows and reefs, coasts and lagoons, rivers, small ponds and paddies. Swamp water is murky and keeps its still look (-1). 0 deep, 1 rough, 2 clear. */
  var WATER_DEEP=0,WATER_ROUGH=1,WATER_CLEAR=2,LAKE_R=.45;
  /* The overlay also carries magic: info codes 0-5 are water (a look, plus 3 on a cut side), 6 and up a kind of magic. Fey light with fireflies, runes lit in turn round a ring, a slow breathing glow, a rift's pulse and rising motes, a crystal's slow pulse. Codes are INFO_STEP apart in the info's blue. */
  var MAGIC_FEY=0,MAGIC_RUNE=1,MAGIC_BREATH=2,MAGIC_RIFT=3,MAGIC_CRYSTAL=4,MAGIC_CODE=6,INFO_STEP=23;
  // newCanvas makes a canvas on the page, or an off-screen one in a worker.
  function newCanvas(w,h){if(typeof document==='undefined')return new OffscreenCanvas(w,h);var c=document.createElement('canvas');c.width=w;c.height=h;return c}
  /* ---- The soft edge between two kinds of land ----
     edgeMask is the ragged shape of a hex side: a strip along it, x outward from the side and y along it, solid on the inner land and fading out in tongues over the next hex. gap leaves the middle bare, where a road or river crosses. */
  var EDGE_IN=.1,EDGE_OUT=.4,EDGE_HALF=.56,EDGE_PX=96,EDGE_TAKES=3,EDGE_BOX=1.4,edgeMasks={};
  function edgeMask(take,gap){
    var id=take+(gap?'g':'');if(edgeMasks[id])return edgeMasks[id];
    var w=Math.ceil((EDGE_IN+EDGE_OUT)*EDGE_PX),h=Math.ceil(2*EDGE_HALF*EDGE_PX),cv=newCanvas(w,h),x=cv.getContext('2d'),im=x.createImageData(w,h),d=im.data,i=3;
    for(var py=0;py<h;py++)for(var px=0;px<w;px++,i+=4){
      var out=(px+.5)/EDGE_PX-EDGE_IN,al=(py+.5)/EDGE_PX-EDGE_HALF,aa=Math.abs(al);
      var reach=(.02+.34*fbm(out*5+take*9,al*5+take*3,4,77))*Math.max(0,1-Math.pow(aa/EDGE_HALF,4)),keep=sstep(0,.09,.5-aa);
      if(gap){keep*=sstep(.1,.2,aa)}
      var m=out<0?Math.max(0,1+out/.07):reach<.015?0:Math.max(0,Math.min(1,(reach-out)/.05+(fbm(out*22+take*31,al*22,2,78)-.5)*.8));
      d[i]=255*keep*m}
    x.putImageData(im,0,0);return (edgeMasks[id]=cv)}
  /* landEdge paints what creeps over side `side` (0 is east, clockwise): the ground tile slid out over the side and cut by the mask. The picture is EDGE_BOX hex radii square around the middle of the side. tile is the ground's painted tile, b its size. */
  function landEdge(tile,side,take,gap,b){
    var S=Math.ceil(EDGE_BOX*b),cv=newCanvas(S,S),x=cv.getContext('2d'),a=side*Math.PI/3,slide=.85-Math.sqrt(3)/2,m=S/2;
    x.drawImage(tile.canvas,m+(Math.cos(a)*slide+tile.x)*b,m+(Math.sin(a)*slide+tile.y)*b,tile.w*b,tile.h*b);
    x.globalCompositeOperation='destination-in';x.translate(m,m);x.rotate(a);
    x.drawImage(edgeMask(take%EDGE_TAKES,gap),-EDGE_IN*b,-EDGE_HALF*b,(EDGE_IN+EDGE_OUT)*b,2*EDGE_HALF*b);
    return cv}
  function waterLook(t,G){
    if(G.gb==='swamp'||G.gb==='swampwater'||G.gb==='peat')return -1;
    if(G.rough||G.storm||G.whirl)return WATER_ROUGH;
    if(t==='water'||t==='deep')return G.shallow||G.reef?WATER_CLEAR:WATER_DEEP;
    for(var i=0;i<G.water.length;i++)if(!G.water[i].line&&G.water[i].r>=LAKE_R)return WATER_DEEP;
    return WATER_CLEAR}
  function waterLookOf(t,v){return waterLook(t,scene(t,v,rng(t+'|'+v)))}
  function iso3ModelJob(t,v,RQ,ln){var cx=0,cy=0,r=TILE_R;
    var take=Math.floor(v/TAKE);v%=TAKE;
    var R=rng(t+'|'+v+(take?'|'+take:'')),G=scene(t,v,R,ln);
    /* Rendered at 1.4x the display resolution and scaled down, which smooths every silhouette. */
    var Q=RQ*1.4,up=r*G.up,T=G.bank?0:r*.2,m=r*.04,W=Math.sqrt(3)*r+2*m,ox=cx-W/2,oy=cy-r-up,H=2*r+up+T+m,
      w=Math.ceil(W*Q),h=Math.ceil(H*Q),hw=Math.sqrt(3)/2*r,gx0=cx-hw,gy0=cy-r,gw=Math.ceil(2*hw*Q)+1,gh=Math.ceil(2*r*Q)+1,N=gw*gh,
      HP=new Float32Array(N),FT=new Float32Array(N*4),BC=new Float32Array(N*3),WC=new Float32Array(N*3),MT=new Uint8Array(N),IN=new Uint8Array(N),sc=30/r,k=r*Q,gb=G.gb;
    /* Objects are sorted into a coarse grid once, so a point only tests the few that can reach it; each cell keeps them in scene order. */
    var OGN=12,OG=[];for(var oa=0;oa<OGN*OGN;oa++)OG.push([]);
    function ogc(a){return Math.max(0,Math.min(OGN-1,Math.floor((a+1)/2*OGN)))}
    G.obs.forEach(function(ob){var rr=ob.r*(ob.k==='w'?2:1);for(var gy=ogc(ob.y-rr);gy<=ogc(ob.y+rr);gy++)for(var gx=ogc(ob.x-rr);gx<=ogc(ob.x+rr);gx++)OG[gy*OGN+gx].push(ob)});
    var LAVA=[255,128,40],BAN={2:[188,46,40],3:[44,76,140],4:[222,176,62],5:[238,230,210]};
    var SANDR=[[0,[200,152,94]],[.5,[222,180,116]],[1,[238,206,148]]];
    function grassC(Xs,Ys,tf,n){var c=lerpC(RT.plains.c(n*.9+vnoise(Xs*1.4,Ys*.3,62)*.1,Xs,Ys),[96,120,58],.3+.25*sstep(.4,.7,fbm(Xs/6,Ys/6,3,64)));return lerpC(c,[c[0]*.8,c[1]*.85,c[2]*.7],1-tf)}
    /* Ground: height (hex units), colour and material before landforms, water, roads and objects. */
    function ground(p,q,X,Y,o){var Xs=X*sc,Ys=Y*sc,hh,c,mt=0,gw=null,n=fbm(Xs/12,Ys/12,4,61),tf=hsh(Math.floor(X*Q),Math.floor(Y*Q),3);
      if(gb==='plains'||gb==='meadow'||gb==='townground'||gb==='wheat'){hh=.02+n*.03+tf*.009;c=grassC(Xs,Ys,tf,n);if(gb==='meadow')c=lerpC(c,[150,170,84],.25);
        if(gb==='townground')c=lerpC(c,[164,146,114],sstep(.3,.6,fbm(Xs/5,Ys/5,3,66))*.85);
        if(G.flowers&&tf>.93)c=[[230,200,70],[220,110,150],[240,240,240],[160,120,220]][Math.floor(hsh(Math.floor(X*Q),Math.floor(Y*Q),8)*4)]}
      else if(gb==='savanna'){hh=.02+n*.025+tf*.008;c=lerpC([196,172,98],[168,150,80],fbm(Xs/6,Ys/6,3,64));c=lerpC(c,[c[0]*.82,c[1]*.82,c[2]*.75],1-tf)}
      else if(gb==='dirt'){hh=.02+n*.02;c=lerpC([150,124,88],[118,96,64],fbm(Xs/5,Ys/5,3,67));c=lerpC(c,[96,120,58],sstep(.6,.8,n)*.6)}
      else if(gb==='forest'||gb==='autumn'||gb==='blight'||gb==='jungle'){n=fbm(Xs/8,Ys/8,3,83);hh=.02+n*.02;c=gb==='autumn'?lerpC([110,74,40],[150,100,50],n):gb==='blight'?lerpC(lerpC([58,54,44],[92,84,64],fbm(Xs/3,Ys/3,3,84)),[44,52,40],sstep(.55,.7,n)*.7):gb==='jungle'?lerpC([40,70,30],[66,96,40],n):lerpC([44,58,30],[72,84,40],n)}
      else if(gb==='hills'||gb==='heather'){hh=.02+fbm(Xs/14,Ys/14,3,21)*.04+(tf-.5)*.008;c=null;mt=10}
      else if(gb==='mountain'||gb==='redrock'){hh=.02+fbm(Xs/10,Ys/10,3,5)*.03;c=gb==='redrock'?lerpC([190,130,84],[168,108,70],n):[104,116,70]}
      else if(gb==='desert'){var ds=G.dunes===2?.5:.8;dune(Xs*ds+G.dox,Ys*ds+G.doy,DUNE);var dh=DUNE[0],flat=G.dunes===0,dg=tf>.972-.03*(1-dh)?.74:tf<.03?1.07:.93+.07*tf;
        hh=.015+dh*(G.dunes===2?.21:flat?.034:.078);c=ramp(SANDR,flat?.3+dh*.35:dh);c=lerpC(c,[188,130,78],sstep(.45,.72,n)*.4);c=lerpC(c,[242,216,168],sstep(.42,.24,n)*.35);
        if(!flat){c=lerpC(c,[216,160,92],DUNE[1]*.55);c=lerpC(c,[248,226,176],DUNE[2]*.6)}
        c=[c[0]*dg,c[1]*dg,c[2]*dg];mt=12;
        if(G.peb&&pebbles(Xs,Ys,1.2,129,G.peb*(flat?sstep(.45,.7,fbm(Xs/8,Ys/8,2,130)):sstep(.42,.15,dh)),PB)){hh+=PB[0];c=PB[1];mt=0}}
      else if(gb==='rockdesert'){hh=.02+n*.02+tf*.006;c=lerpC([196,156,110],[170,128,90],fbm(Xs/4,Ys/4,3,35));if(tf>.9)c=[150,116,84]}
      else if(gb==='hardpan'){
        /* A dried lake bed: big plates split by wide cracks, each broken again by finer ones, their edges curled up and paler; wind-blown sand lies over parts of it. */
        var hp=wor2(Xs/6.5,Ys/6.5,37),hq=wor2(Xs/2.3+hp[2]*9,Ys/2.3,131),e1=hp[1]-hp[0],e2=hq[1]-hq[0],ck=Math.max(sstep(.07,.025,e1),.6*sstep(.05,.015,e2)),sm=sstep(.5,.66,fbm(Xs/9,Ys/9,2,38)),curl=sstep(.2,.07,e1)*(1-ck);
        hh=.02+n*.012+curl*.005-ck*.009*(1-sm)+sm*.006;c=lerpC([226,200,158],[196,162,118],hp[2]*.7+hq[2]*.3);c=lerpC(c,[236,214,176],curl*.5);c=lerpC(c,[112,86,62],ck);
        if(sm>0){var sg2=.93+.07*tf;c=lerpC(c,[224*sg2,182*sg2,118*sg2],sm);if(sm>.6)mt=12}else c=lerpC(c,[c[0]*.92,c[1]*.92,c[2]*.9],1-tf);
        if(G.peb&&pebbles(Xs,Ys,1.3,129,G.peb*(.25+sm),PB)){hh+=PB[0];c=PB[1];mt=0}}
      else if(gb==='salt'){var wy=wor2(Xs/6,Ys/6,36);hh=.02+(wy[1]-wy[0]<.025?-.005:0);c=wy[1]-wy[0]<.025?[204,196,184]:lerpC([238,234,226],[222,216,206],n)}
      else if(gb==='snow'){hh=.02+RT.snow.h(Xs,Ys,9)*.16;c=[222,230,240];mt=4;
        if(G.crev){var cw=wor2(Xs/5,Ys/9,37);if(cw[1]-cw[0]<.028){hh-=.05;c=[60,96,130];mt=9}}}
      else if(gb==='tundra'){var sn=fbm(Xs/6,Ys/6,4,38);hh=.02+sn*.03;if(sn>.52){c=[222,230,240];mt=4}else c=lerpC([118,108,72],[140,128,86],tf)}
      else if(gb==='swamp'||gb==='peat'||gb==='swampwater'){var sp=warp(Xs,Ys,71,14),sm=fbm(sp[0]/16,sp[1]/16,4,77),th=gb==='swampwater'?.42:.53;
        if(sm>th){hh=G.wl;mt=3;c=lerpC(G.wcol,[G.wcol[0]*.8,G.wcol[1]*.8,G.wcol[2]*.85],Math.min(1,(sm-th)*6));
          if(G.lily){/* Lily pads float in loose rafts: round flat pads of varied size, a notch in each, a few pink flowers. */var lw=worley(Xs/2,Ys/2,39),lraft=sstep(.45,.6,fbm(Xs/10,Ys/10,2,143)),lcut=Math.abs(Math.atan2(Ys/2-Math.floor(Ys/2)-.5,Xs/2-Math.floor(Xs/2)-.5));if(lraft>.1&&lw[0]<.22+.12*lw[1]&&hsh(Math.floor(Xs/2),Math.floor(Ys/2),40)<lraft){hh=G.wl+.003;mt=1;c=lerpC([58,104,46],[96,140,60],lw[1]);if(lw[0]<.05&&lw[1]>.7)c=[236,180,206]}}}
        else{hh=.024+fbm(Xs/6,Ys/6,2,73)*.02;c=gb==='peat'?lerpC([70,60,40],[96,84,52],fbm(Xs/9,Ys/9,2,74)):lerpC([62,70,40],[96,98,56],fbm(Xs/9,Ys/9,2,74));if(G.dark)c=lerpC(c,[58,56,48],.6);
          /* Reeds: single-pixel spikes, densest at the water's edge. */
          var rd=hsh(Math.floor(X*Q),Math.floor(Y*Q),5);
          {/* Reeds grow in clumps along the water: inside a clump the stalks stand close, so it reads as one tuft with grain, not loose green specks. */
            var redg=sstep(th-.1-(G.reeds?.22:0),th,sm),rcw=worley(Xs/1.5,Ys/1.5,141),rcr=(.2+.3*redg+(G.reeds||0)*.5)*(.6+.5*rcw[1]);
            if(redg>.08&&rcw[0]<rcr){var rin=1-rcw[0]/rcr,rst=vnoise(Xs*5,Ys*1.6,142);if(rst>.32-.2*rin){hh+=(.03+.06*rin)*(.75+.35*rst);c=lerpC([66,82,36],[156,146,72],sstep(.3,.95,rst*.7+rin*.4));if(rd>.95)c=[112,78,44];mt=1}}}}}

      else if(gb==='scrub'||gb==='redearth'){var sb2=fbm(Xs/5,Ys/5,3,92);hh=.02+n*.025+tf*.008;c=gb==='redearth'?lerpC([190,116,74],[162,98,64],sb2):lerpC([194,174,110],[160,150,90],sb2);if(sb2>.56)c=lerpC(c,[122,130,68],Math.min(1,(sb2-.56)*4));c=lerpC(c,[c[0]*.84,c[1]*.84,c[2]*.78],1-tf);
        if(G.burnt)c=lerpC(c,[42,38,36],sstep(.42,.56,fbm(Xs/7,Ys/7,3,93))*.92)}
      else if(gb==='badland'){hh=.02+ridged(Xs/11,Ys/11,4,94)*(G.gully||.06);c=null;mt=11}
      else if(gb==='waste'){var wz=wor2(Xs/5,Ys/5,95),ck=wz[1]-wz[0]<(G.cracked?.05:.012);hh=.02+n*.02-(ck?.007:0);c=lerpC([132,124,114],[100,94,90],fbm(Xs/6,Ys/6,3,96));if(G.tint)c=lerpC(c,G.tint,sstep(.38,.66,fbm(Xs/8,Ys/8,3,97))*.6);c=ck?[50,46,44]:lerpC(c,[c[0]*.88,c[1]*.88,c[2]*.88],1-tf)}
      else if(gb==='basalt'){var bz=wor2(Xs/5,Ys/5,98),lk=G.cracks&&bz[1]-bz[0]<G.cracks*(.5+fbm(Xs/9,Ys/9,2,99));hh=.025+n*.03+bz[2]*.014;c=lerpC([50,44,44],[86,76,72],fbm(Xs/4,Ys/4,3,100));if(G.tint)c=lerpC(c,G.tint,sstep(.45,.7,fbm(Xs/6,Ys/6,3,97))*.75);if(lk){c=LAVA;mt=6;hh-=.008}}
      else if(gb==='ash'){var ah=RT.desert.h(Xs*.8,Ys*.8);hh=.015+ah*.055;c=lerpC([104,100,98],[136,132,128],ah);c=lerpC(c,[68,64,62],sstep(.5,.8,fbm(Xs/10,Ys/10,3,101))*.4)}
      else if(gb==='ice'){var izs=G.pack?9:6,iz=wor2(Xs/izs,Ys/izs,102),ie=iz[1]-iz[0];hh=.03+fbm(Xs/10,Ys/10,3,103)*.03;mt=9;c=lerpC([170,208,234],[210,232,246],fbm(Xs/5,Ys/5,3,104));if(G.ridges)hh+=Math.pow(ridged(Xs/8,Ys/8,4,119),2)*G.ridges;if(G.shelf){var shf=sstep(.06,-.02,q+(vnoise(Xs/3,0,120)-.5)*.14);hh+=G.shelf*shf;gw=[120,184,224]}
        if(G.blue)c=lerpC(c,[104,172,212],.5+.4*fbm(Xs/8,Ys/8,2,107));else{var isn=fbm(Xs/6,Ys/6,3,108);if(isn>.56){c=lerpC(c,[244,248,252],Math.min(1,(isn-.56)*5));mt=4}}
        if(G.pack&&ie<.1){hh=0;mt=3;c=[26,58,92]}else if(ie<.022){c=lerpC(c,[140,186,214],.7);mt=9}
        if(G.crev){var cw2=wor2(Xs/5,Ys/9,37);if(cw2[1]-cw2[0]<.03){hh-=.05;c=[44,90,132];mt=9}}}
      else if(gb==='cave'){hh=.02+fbm(Xs/7,Ys/7,3,105)*.045+tf*.006;c=lerpC([74,70,90],[112,106,124],fbm(Xs/5,Ys/5,3,106));if(G.tint)c=lerpC(c,G.tint,sstep(.4,.7,fbm(Xs/6,Ys/6,3,97))*.5);mt=2}
      else if(gb==='coast'){var S=G.shore,wb2=(vnoise(Xs/4,Ys/9,110)-.5)*.14+(vnoise(Xs/1.4,Ys/3,111)-.5)*.03,sd;
        if(S.k==='cove')sd=Math.max(q-.62,.44-Math.hypot(p,(q-.2)*1.15))+wb2*.6;
        else if(S.k==='lagoon')sd=Math.max(q-.8,.4-Math.hypot(p*.9,q+.08),Math.abs(p-.12)<.06&&q>.2?.05:-9)+wb2*.5;
        else if(S.k==='head')sd=Math.hypot(p,(q+.22)*.9)-.56+wb2;
        else sd=q-S.y+wb2;
        if(G.mouth){var rm=(.05+Math.max(0,q+.3)*.2)-lineD(p,q,G.mouth)[0];if(rm>sd)sd=rm}
        if(sd>0){hh=G.wl;mt=3;c=lerpC([126,200,198],G.wcol,sstep(0,.24,sd));if(sd<.028+.012*Math.sin(Xs*1.3))c=[238,248,250]}
        else{var ld=-sd;hh=.016+Math.min(.05,ld*.12)+n*.008;c=lerpC([238,220,172],[216,196,146],fbm(Xs/5,Ys/5,3,112));
          if(G.pebble)c=lerpC(c,[146,140,132],.5+.35*tf);
          if(G.tidal){c=lerpC([170,150,114],[200,180,136],n);var tp=worley(Xs/3.2,Ys/3.2,113);if(tp[0]<.3&&tp[1]>.45&&ld<.75){hh=G.wl;mt=3;c=[116,176,180]}}
          c=lerpC([186,164,120],c,sstep(0,.07,ld));
          if(G.duneland){hh+=RT.desert.h(Xs*.9,Ys*.9)*.08*sstep(.05,.3,ld);c=lerpC(c,[150,164,100],sstep(.56,.76,fbm(Xs/4,Ys/4,3,114))*sstep(.1,.3,ld)*.8)}
          if(G.grass){var gf=sstep(G.grass,G.grass+.1,ld+(fbm(Xs/5,Ys/5,2,115)-.5)*.14);if(gf>0)c=lerpC(c,grassC(Xs,Ys,tf,n),gf)}
          if(G.cliffs){hh+=G.cliffs*sstep(0,.035,ld);gw=[158,148,132]}}}
      else{hh=0;mt=3;c=G.wcol.slice();if(G.floes){var fw=wor2(Xs/7,Ys/7,60);if(fw[2]>.45&&fw[1]-fw[0]>.07){hh=.025;c=[228,236,244];mt=9}}}
      o[0]=hh;o[1]=c;o[2]=mt;o[3]=gw}
    var gnd=[0,null,0,null];
    /* Height, top colour, wall colour and material of the whole surface at a point. */
    function surf(p,q,X,Y,o){var Xs=X*sc,Ys=Y*sc,i,d;o[4]=o[7]=o[8]=0;ground(p,q,X,Y,gnd);var hh=gnd[0],c=gnd[1],mt=gnd[2],wc=gnd[3];
      if(G.island||G.port){var land=G.island?Math.hypot(p-G.island.x,q-G.island.y)<G.island.r*(1+.25*(vnoise(Xs/3,Ys/3,41)-.5)):q<.12+(vnoise(Xs/4,0,42)-.5)*.08;
        if(land){var n2=fbm(Xs/12,Ys/12,4,61),tf2=hsh(Math.floor(X*Q),Math.floor(Y*Q),3);hh=.03+n2*.02;c=G.port?lerpC(grassC(Xs,Ys,tf2,n2),[150,132,100],.6):grassC(Xs,Ys,tf2,n2);mt=0}
        else{hh=G.port?.0:G.wl;mt=3;c=G.wcol.slice()}}
      for(i=0;i<G.mounds.length;i++){var md=G.mounds[i];hh+=md.a*Math.exp(-((p-md.x)*(p-md.x)/(2*md.s*md.s)+(q-md.y)*(q-md.y)/(2*md.sy*md.sy)))}
      if(G.cliff&&q>-.1){var cf=sstep(.12,-.06,q+(vnoise(Xs/3,0,43)-.5)*.1);hh=.03+(hh-.03)*cf;if(cf<.98&&cf>.02)wc=G.cliffc||[132,124,112]}
      if(G.pit){d=Math.hypot(p-G.pit.x,q-G.pit.y)/G.pit.r+(vnoise(Xs/3,Ys/3,118)-.5)*.12;if(d<1){hh-=G.pit.d*(1-d*d);c=lerpC(G.pit.c,c||G.pit.c,d*d*.5);if(mt===11||mt===10)mt=0}else if(d<1.3)hh+=G.pit.d*.22*(1-(d-1)/.3)}
      if(G.chasm){var chw=G.chw||.1;d=lineD(p,q,G.chasm)[0]+(vnoise(Xs/3,Ys/3,117)-.5)*.07;if(d<chw){hh=-.34;c=[12,10,18];mt=6}else if(d<chw+.04)wc=[40,36,48]}
      /* A rift: a jagged crack that glows from inside, hottest at its heart, with the ground round it stained and scorched. Its light runs along it, so each point carries how far along the crack it lies. */
      if(G.rift){var rl0=lineD(p,q,G.rift),ral=rl0[1]/(G.rift.length-1),rjw=G.riftw*(.35+.9*vnoise(ral*7,0,152))*sstep(0,.12,Math.min(ral,1-ral)+.02),rd0=rl0[0]+(vnoise(Xs/1.4,Ys/1.4,151)-.5)*.045;
        if(rd0<rjw){var rcf=sstep(rjw,rjw*.2,rd0);hh=.006;mt=6;c=lerpC([120,52,196],[240,206,255],rcf*rcf);o[8]=MAGIC_RIFT+1;o[9]=140+115*rcf;o[10]=ral;o[11]=0;o[12]=255}
        else if(rd0<rjw+.07){var rsc=sstep(rjw+.07,rjw,rd0);hh-=.004*rsc;c=lerpC(c,[44,30,52],rsc*.7)}}
      if(G.terrace&&hh>.06){var st=.055;hh=Math.floor(hh/st)*st+.01;var band=Math.floor(hh/st);c=band%2?[150,160,70]:[118,140,60]}
      if(G.quarry){d=Math.hypot(p-G.quarry.x,q-G.quarry.y);if(d<G.quarry.r){hh=Math.min(hh,-.02+d*.1);c=[160,156,146];mt=2;wc=[150,146,136]}}
      if(G.canyon){var cl=lineD(p,q,CANYON)[0]+(vnoise(Xs/4,Ys/4,44)-.5)*.05;if(cl>.2){hh=.2+fbm(Xs/8,Ys/8,3,45)*.02;wc=[176,100,64]}else if(cl>.07){hh=.02+(cl-.07)/.13*.18;wc=[176,100,64];c=[190,120,76]}else{hh=.012;mt=3;c=[70,110,120]}}
      /* A dry wash: a channel cut into the sand between low scarps (wadiF runs it the other way across the tile). The bed is pale silt streaked along the flow, with stony bars, and a darker, cracked line where the last water ran; dry grass grows along the banks. */
      if(G.wadi){var wpp=G.wadiF?-p:p,wsl=.435*Math.cos(wpp*3.628+.5)+.29*Math.cos(wpp*7.255+2),wsd=(q-wadiY(wpp))/Math.sqrt(1+wsl*wsl)+(fbm(Xs/5,Ys/5,2,121)-.5)*.05,wd=Math.abs(wsd),ww=.2+.04*Math.sin(wpp*7.255+1);
        if(wd<ww+.13){var bank=sstep(ww+.03,ww,wd),ph=hsh(Math.floor(X*Q),Math.floor(Y*Q),127);
          if(bank>0){var wst=fbm(Xs/9,Ys/2,2,122);hh=hh*(1-bank)+(-.016+wst*.006)*bank;
            if(bank<.96){c=lerpC(c,[150,112,76],.8);mt=0}
            else{var wdt=Math.abs(wsd-ww*.5*Math.sin(wpp*10.88+1.7));c=lerpC([226,202,160],[198,168,126],wst);c=[c[0]*(.95+.05*ph),c[1]*(.95+.05*ph),c[2]*(.95+.05*ph)];mt=0;
              if(pebbles(Xs,Ys,1.25,123,.06+.8*sstep(.05,.11,wdt)*sstep(.42,.58,fbm(Xs/6,Ys/3.5,2,124)),PB)){hh+=PB[0];c=PB[1]}
              else if(wdt<.045){var wt=sstep(.045,.015,wdt),mz=wor2(Xs/1.5,Ys/1.5,126);c=lerpC(c,[166,130,94],wt*.85);hh-=.006*wt;if(mz[1]-mz[0]<.07){c=lerpC(c,[104,78,56],wt);hh-=.003}}}}
          else{var fr=sstep(ww+.13,ww+.03,wd);c=lerpC(c,[186,146,96],fr*.5);if(ph>1-.2*fr){hh+=.006+ph*.012;c=ph>.96?[190,164,92]:[128,124,68];mt=0}}}}
      if(G.peaks.length){var b=0;for(i=0;i<G.peaks.length;i++){var e=G.peaks[i],dd=Math.hypot(p-e.x,(q-e.y)*1.1)/e.r;if(dd<1.15){var f=Math.max(0,1-dd);b=Math.max(b,G.mesa?e.a*sstep(0,.32,f+(vnoise(Xs/2,Ys/2,46)-.5)*.08):e.a*Math.pow(f,1.35))}}
        if(b>.01){var wp=warp(Xs,Ys,11,10);hh+=G.mesa?b+fbm(Xs/6,Ys/6,2,47)*.02*b:b*(.78+.4*ridged(wp[0]/12,wp[1]/12,5,11))+(ridged(wp[0]/5,wp[1]/5,3,12)-.5)*.1*Math.min(1,b*2);mt=7;c=c||[104,116,70]}
        if(G.crater){d=Math.hypot(p-G.crater.x,q-G.crater.y);if(d<G.crater.r){var fl=G.peaks[0].a*.78;if(hh>fl)hh=fl+(d/G.crater.r)*.03;if(d<G.crater.r*.72){c=LAVA;mt=6}}}
        var gwd=.2+q*.06+(vnoise(Ys/3,0,62)-.5)*.06;if(G.glacier&&Math.abs(p)<gwd&&q>-.7){var ge=Math.abs(p)/gwd,gl=.2-q*.13-ge*ge*.05+fbm(Xs/5,Ys/5,3,48)*.015;if(gl>hh){hh=gl;mt=9;c=lerpC([210,228,240],[170,200,222],sstep(.06,.18,Math.abs(p)*.2+fbm(Xs/2,Ys/8,2,49)*.15))}}}
      for(i=0;i<G.water.length;i++){var wb=G.water[i],inW=false;if(wb.line){inW=lineD(p,q,wb.line)[0]<wb.w/2*(1+.4*(vnoise(Xs/3,Ys/3,50)-.5))}else inW=Math.hypot(p-wb.x,q-wb.y)<wb.r*(1+wb.wob*(vnoise(Xs/4,Ys/4,51)-.5)*2);
        /* A drawn river that still meets rock runs in a gorge with steep, not sheer, sides. */
        if(wb.dyn&&mt===7)hh=Math.min(hh,G.wl+.03+2.5*Math.max(0,lineD(p,q,wb.line)[0]-wb.w*.5));
        if(inW){if(G.lavaRiver){c=LAVA;mt=6;hh+=.004}else if(G.ice){hh=Math.min(hh,G.wl);mt=9;var iw=wor2(Xs/3,Ys/3,52);c=iw[1]-iw[0]<.04?[240,248,252]:lerpC([176,210,228],[200,224,238],iw[0])}else{hh=Math.min(hh,G.wl);mt=3;c=G.wcol.slice();
          {/* Water is shallow and sandy at the bank and deep in the middle, with a wet dark rim where it meets the land. */var wr0=wb.line?lineD(p,q,wb.line)[0]/(wb.w/2):Math.hypot(p-wb.x,q-wb.y)/wb.r,dpw=sstep(1.05,.35,wr0);c=G.murk?lerpC(G.wcol,[G.wcol[0]*.55,G.wcol[1]*.6,G.wcol[2]*.62],sstep(0,.8,dpw)):lerpC([118,126,96],lerpC([52,104,120],[22,58,86],sstep(.3,1,dpw)),sstep(0,.25,dpw));if(wr0>.92)c=lerpC(c,[70,64,46],.5)}}}
        else if(!G.lavaRiver&&!G.ice&&mt!==3&&mt!==7&&c){/* Water has a bank. The ground dips to it through a band of bare mudFb and gravel, with reeds and darker, wetter grass behind. */
          var bw0=wb.line?lineD(p,q,wb.line)[0]/(wb.w/2*(1+.4*(vnoise(Xs/3,Ys/3,50)-.5))):Math.hypot(p-wb.x,q-wb.y)/(wb.r*(1+wb.wob*(vnoise(Xs/4,Ys/4,51)-.5)*2)),bE=wb.line?1+.07/wb.w:1+.035/wb.r,bt=(bw0-1)/(bE-1)+(fbm(Xs/3,Ys/3,2,310)-.5)*.5;
          if(bt<2.2){var mudFb=sstep(1,.45,bt),wetg=sstep(2.2,1,bt)*(1-mudFb),bh=hsh(Math.floor(X*Q),Math.floor(Y*Q),311);c=lerpC(c,[c[0]*.72,c[1]*.84,c[2]*.72],wetg*.8);c=lerpC(c,lerpC([124,104,72],[164,148,112],bh*.6+fbm(Xs/2,Ys/2,2,312)*.4),mudFb*.9);hh-=(hh-G.wl)*.75*sstep(1.1,0,bt);
            if(bt>.5&&bt<1.7&&bh>.9&&fbm(Xs/4,Ys/4,2,313)>.5){hh+=.012+bh*.01;c=bh>.97?[150,140,84]:[74,98,48]}
            else if(mudFb>.5&&pebbles(Xs,Ys,1.3,314,.16,PB)){hh+=PB[0];c=PB[1]}}}}
      /* The piece's own roads, then its fields, then the roads drawn on the map, which run over the fields. */
      for(var rp=0;rp<2;rp++){var RS=rp?G.droads||[]:G.roads;
      for(i=0;i<RS.length;i++){var rl=lineD(p,q,RS[i].line);
        /* A road drawn through mountains runs in a pass: the rock is cut down to it in steep sides, and the peaks stand on either hand. */
        if(rp&&mt===7){if(hh>.07){var cw=Math.max(RS[i].w,.17);hh=Math.min(hh,.07+2.5*Math.max(0,rl[0]-cw*.55))}if(rl[0]<RS[i].w*.6)mt=0}
        /* and over broken ground it is graded: the gullies flatten out under it. */
        if(rp&&mt===11){var gr=sstep(RS[i].w*1.1,RS[i].w*.4,rl[0]);hh-=(hh-.02)*.8*gr}
        /* A desert track: packed earth that fades into the sand at its edges, with two wheel ruts and a paler crown between them. */
        if(RS[i].tr){var rt=rl[0]/(RS[i].w/2*(1+.25*(vnoise(Xs/3,Ys/3,53)-.5)));if(rt<1.35&&mt!==3){var rb=sstep(1.35,.9,rt),rut=sstep(.17,.06,Math.abs(rt-.55)),rc2=RS[i].c,rd=1-rut*.2-hsh(Math.floor(X*Q),Math.floor(Y*Q),4)*.12+sstep(.3,0,rt)*.06;
            c=lerpC(c||rc2,[rc2[0]*rd,rc2[1]*rd*.985,rc2[2]*rd*.96],rb);hh-=(.004+.004*rut)*rb;if(rb>.5)mt=0;if(rp&&c&&rt>1&&mt!==3){var vg=.2*sstep(1.75,1.15,rt);c=[c[0]*(1-vg),c[1]*(1-vg*.9),c[2]*(1-vg*.8)]}if(rt>.95&&pebbles(Xs,Ys,1.4,132,.3,PB)){hh+=PB[0];c=PB[1];mt=0}}continue}
        /* Over a lava field a drawn road is a causeway of packed cinder, so it paints over the cracks; a chasm still breaks it. */
        if(rp&&mt===6&&hh>-.1&&rl[0]<RS[i].w/2)mt=0;
        if(rl[0]<RS[i].w/2*(1+.3*(vnoise(Xs/2,Ys/2,53)-.5))&&mt!==3&&mt!==6){var rc=RS[i].c;c=lerpC(rc,[rc[0]*.82,rc[1]*.82,rc[2]*.82],hsh(Math.floor(X*Q),Math.floor(Y*Q),4));hh-=.004;if(mt>=10)mt=0}}
        if(!rp)for(i=0;i<G.fields.length;i++){var fd=G.fields[i],dx0=p-fd.x,dy0=q-fd.y,fu=dx0*fd.ca+dy0*fd.sa,fv=-dx0*fd.sa+dy0*fd.ca;if(Math.abs(fu)<fd.w/2&&Math.abs(fv)<fd.d/2&&mt!==3&&mt!==7){var sb=Math.floor((fv+5)*28)%2;c=lerpC(fd.cols[sb],[fd.cols[sb][0]*.85,fd.cols[sb][1]*.85,fd.cols[sb][2]*.8],hsh(Math.floor(X*Q),Math.floor(Y*Q),9));hh+=sb*.004;if(fd.wet){mt=3;hh=G.wl}if(mt===10||mt===11)mt=0}}}
      if(mt===10){c=lerpC(RT.hills.c(Math.min(1,hh/.42),Xs,Ys),[70,92,42],sstep(.45,.75,fbm(Xs/7,Ys/7,3,24))*.45);if(gb==='heather')c=lerpC(c,[124,86,112],sstep(.35,.6,fbm(Xs/5,Ys/5,3,25))*.7);mt=0}
      if(mt===11){var bb=Math.floor(hh*46+fbm(Xs/9,Ys/9,2,94)*2.2)%3,tb=.9+.1*hsh(Math.floor(X*Q),Math.floor(Y*Q),3);c=[[196,124,80],[218,166,114],[166,96,66]][bb];c=[c[0]*tb,c[1]*tb,c[2]*tb];mt=0}
      var gnd0=hh-.02,cell=OG[ogc(q)*OGN+ogc(p)];for(i=0;i<cell.length;i++){var ob=cell[i],dx=p-ob.x,dy=q-ob.y,d2=dx*dx+dy*dy;if(d2>=ob.r*ob.r*(ob.k==='w'?4:1))continue;var u=Math.sqrt(d2)/ob.r,th=-9,oc=ob.c,om=1,g0=gnd0+(ob.z||0),f0=0,f1=0,f2=0,f3=0;
        if(ob.k==='c'){var yy=1-u,tier=yy*3-Math.floor(yy*3);th=ob.b+(ob.t-ob.b)*(yy-(ob.ice||ob.sp?0:.08*tier))+(vnoise(X*Q*.9+ob.r*99,Y*Q*.9,8)-.5)*.012;if(ob.ice)om=9;else if(ob.sp)om=2;else{/* Firs differ from one another, and each bough is light at its tip and dark where it tucks under the one above. */var fvFb=hsh(Math.floor(ob.x*811+500),Math.floor(ob.y*811+500),73),fl3=(.8+.34*fvFb)*(.72+.5*tier);oc=[ob.c[0]*fl3*(1+(fvFb-.5)*.3),ob.c[1]*fl3,ob.c[2]*fl3*(1-(fvFb-.5)*.3)]}}
        else if(ob.k==='o'&&ob.t>.09){/* A crown that hangs on its trunk: lumpy on top, rounded underneath, with the trunk and the shaded ground showing below it, instead of a dome standing on a pillar. */
          var s1=Math.sqrt(1-u*u),lw2=worley(dx/ob.r*2.6+ob.x*9,dy/ob.r*2.6,9),lump=.8+.2*sstep(.7,.1,lw2[0])+.06*(vnoise(X*Q*.7+ob.x*9,Y*Q*.7,8)-.5),rz=(ob.t-ob.b*.55)*.55,cz=ob.t-rz;
          th=ob.b*.7+(ob.t-ob.b*.7)*s1*lump;
          /* Leaf masses: the crown is many small clumps with dark gaps between, and a ragged outline, so it reads as foliage rather than a smooth moulded lump. */
          var lcl=worley(dx/ob.r*7+ob.x*31,dy/ob.r*7+ob.y*17,77),clm=sstep(.78,.12,lcl[0]),edgeN=.8+.2*vnoise(Math.atan2(dy,dx)*2.2+ob.x*40,ob.y*40,78);
          if(u>edgeN&&clm<.55)th=-9;else th+=(ob.t-ob.b)*(.09*clm-.05);
          var cdk=.62+.38*clm+.12*(lcl[1]-.5);oc=[ob.c[0]*cdk,ob.c[1]*cdk,ob.c[2]*cdk];
          var lt=.9+.2*sstep(.2,.8,lw2[1])+.18*(1-lw2[0]);oc=[oc[0]*lt,oc[1]*lt,oc[2]*lt*.96];
          /* Each tree is its own tree: some yellower, some bluer, some darker, and each crown lighter and warmer on top than at its skirt. */
          var tv=hsh(Math.floor(ob.x*811+500),Math.floor(ob.y*811+500),71),tv2=hsh(Math.floor(ob.x*811+500),Math.floor(ob.y*811+500),72),tvl=.8+.36*tv2,tp2=.82+.26*s1;oc=[oc[0]*tvl*tp2*(1+(tv-.5)*.34),oc[1]*tvl*tp2*(1+(tv-.5)*.08),oc[2]*tvl*tp2*(1-(tv-.5)*.4)]}
        else if(ob.k==='o'){th=ob.b+(ob.t-ob.b)*Math.sqrt(1-u*u)*(.86+.14*worley(dx/ob.r*2.4+ob.x*9,dy/ob.r*2.4,9)[1]+.06*(vnoise(X*Q*.7+ob.x*9,Y*Q*.7,8)-.5))}
        else if(ob.k==='r'){th=ob.flat?ob.t:ob.t*Math.sqrt(Math.max(0,1-u*u))*(.8+.4*vnoise(dx/ob.r*2+ob.x*9,dy/ob.r*2,4));om=ob.flat?9:2}
        else if(ob.k==='s'){th=ob.t*(1-u*u*.3);if(ob.bn){f1=g0+ob.bn[0];f2=g0+ob.bn[1];f3=ob.bn[2]}}
        else if(ob.k==='bd'){var bm=0;for(var bi=0;bi<ob.f.length;bi++){var bf=ob.f[bi],bv=(dx*bf[0]+dy*bf[1])/(ob.r*bf[2]);if(bv>bm)bm=bv}if(bm<1){th=Math.min(ob.t*1.8*(1-bm),ob.t*(.8+(dx*ob.tx+dy*ob.ty)/ob.r));om=2}}
        else if(ob.k==='mb'){var mu=dx*ob.ca+dy*ob.sa,mv=-dx*ob.sa+dy*ob.ca,em=Math.min(ob.w/2-Math.abs(mu),ob.d/2-Math.abs(mv));if(em>0){om=ob.rk?2:13;
            if(!ob.rk&&em<(ob.cren?.022:.015)){th=ob.t+.013+(ob.cren&&Math.floor((mu+mv)*ob.cren+60)%2?.028:0);oc=ob.wc}else{th=ob.t;if(em<.034)oc=[oc[0]*.9,oc[1]*.89,oc[2]*.87]}
            if(ob.door&&Math.abs(mu-ob.door[0])<ob.door[1]/2){var du=(mu-ob.door[0])/(ob.door[1]/2);f0=g0+ob.door[2]*(ob.door[3]?.55+.45*Math.sqrt(1-du*du):1)}
            if(ob.win)for(var wi=0;wi<ob.win.length;wi++)if(Math.abs(mu-ob.win[wi])<.013){f1=g0+ob.t*.5;f2=f1+.028;f3=1}
            if(ob.ban&&Math.abs(mu-ob.ban[0])<ob.ban[1]){f1=g0+ob.ban[2]+(1-Math.abs(mu-ob.ban[0])/ob.ban[1])*-.03+.03;f2=g0+ob.ban[3];f3=ob.ban[4]}}}
        else if(ob.k==='dm'){th=ob.t*Math.sqrt(1-u*u);om=8}
        else if(ob.k==='aw'){var au=dx*ob.ca+dy*ob.sa,av=-dx*ob.sa+dy*ob.ca;if(Math.abs(au)<ob.w/2&&Math.abs(av)<ob.d/2){th=ob.t+(ob.z?0:.022*(.5-av/ob.d));oc=Math.floor((au+9)*34)%2?ob.c:ob.c2;om=8;
            if(!ob.z&&(ob.w/2-Math.abs(au)>.014||ob.d/2-Math.abs(av)>.014)){f1=g0+th-.012;f3=9}}}
        else if(ob.k==='pm'&&ob.fr){var pa=Math.atan2(dy,dx),full=ob.fr===2,pf=full?0:Math.abs(Math.sin(pa*4+ob.x*40));if(full?u<.88+.12*Math.sin(pa*5+ob.x*30):u<.2||pf>.52+u*.36){th=full?ob.t*(1-u*u*.22):ob.t*(1-u*u*.4);if(full){var aw=.8+.3*worley(dx/ob.r*3.2+ob.x*9,dy/ob.r*3.2,9)[1];oc=[oc[0]*aw,oc[1]*aw,oc[2]*aw]}else if(pf>.93||u<.12)oc=[oc[0]*1.25,oc[1]*1.15,oc[2]*1.1];if(Math.abs(dx)>.013||dy<-.008||dy>.02){f1=g0+th-(full?.02:.03);f3=9}}}
        else if(ob.k==='pm'){if(u<.22||Math.abs(Math.sin(Math.atan2(dy,dx)*3+ob.x*40))>.42+u*.42)th=ob.t*(1-u*u*.55)}
        /* A floating slab (a deck, a lintel, a sail, a mushroom cap, a wagon's cover): only its own thickness is solid, so the ground and what stands behind show beneath it. dh domes a round slab or arches a long one across its width; sr keeps a solid stem at the middle. */
        else if(ob.k==='fl'){var su=dx*ob.ca+dy*ob.sa,sv=-dx*ob.sa+dy*ob.ca;if(ob.rd||(Math.abs(su)<ob.w/2&&Math.abs(sv)<ob.d/2)){var tb=ob.t-(ob.ab?g0:0);th=tb+(ob.dh?ob.dh*Math.sqrt(Math.max(0,1-(ob.rd?d2/(ob.r*ob.r):4*sv*sv/(ob.d*ob.d)))):0);oc=ob.n&&Math.floor((su+9)*ob.n)%2?ob.c2:ob.c;if(ob.spot&&worley(dx/ob.r*3,dy/ob.r*3,54)[0]<.16)oc=ob.spot;om=8;f1=tb+g0-ob.th;f3=9;if(ob.sl)f0=3;if(ob.sr&&d2<ob.sr*ob.sr){f1=0;f3=0}}}
        else if(ob.k==='h'){var lu=dx*ob.ca+dy*ob.sa,lv=-dx*ob.sa+dy*ob.ca;if(Math.abs(lu)<ob.w/2&&Math.abs(lv)<ob.d/2){th=ob.t+ob.rf*(1-Math.abs(lv)/(ob.d/2));om=8;
            if(ob.rf>0){/* A roof is laid in courses of uneven tiles, sags a little, weathers and grows moss on the shaded pitch, and carries a chimney; no two houses share one colour. */
              var rvFb=Math.abs(lv)/(ob.d/2),hv=hsh(Math.floor(ob.x*977+500),Math.floor(ob.y*977+500),61),hv2=hsh(Math.floor(ob.x*977+500),Math.floor(ob.y*977+500),64),ncr=Math.max(3,Math.round(ob.d*45)),cf2=rvFb*ncr,crs=cf2-Math.floor(cf2),tlv=hsh(Math.floor(lu*130+400+Math.floor(cf2)*.5),Math.floor(cf2)+(lv<0?9:0),62),tl=(crs>.8?.72:1)*(.92+.18*tlv)*(.92+.2*hv);
              var mo=sstep(.5,.72,vnoise(lu*38+ob.x*50,lv*38+ob.y*50,63))*(lv*ob.ca-lu*ob.sa>0?.5:.2),wt2=sstep(.55,.8,vnoise(lu*14+ob.y*40,lv*60,65))*.25;
              oc=[ob.c[0]*tl*(1+(hv2-.5)*.16),ob.c[1]*tl,ob.c[2]*tl*(1-(hv2-.5)*.2)];oc=[oc[0]+(92-oc[0])*mo+(150-oc[0])*wt2,oc[1]+(104-oc[1])*mo+(140-oc[1])*wt2,oc[2]+(62-oc[2])*mo+(128-oc[2])*wt2];
              th-=ob.rf*.1*Math.sin(Math.min(1,Math.abs(lu)/(ob.w/2))*0+ (1-4*lu*lu/(ob.w*ob.w))*1.5708)*(1-rvFb)*(.4+hv);
              if(rvFb<.09){oc=[oc[0]*.7,oc[1]*.7,oc[2]*.72];th+=.004}
              if(rvFb>.93){oc=[oc[0]*.62,oc[1]*.6,oc[2]*.62]}
              var chx=ob.w*(hv>.5?.24:-.24),chy=ob.d*.16;if(Math.abs(lu-chx)<.0105&&Math.abs(lv-chy)<.0105){th=ob.t+ob.rf+.024;var cb3=.85+.2*hsh(Math.floor(X*Q),Math.floor(Y*Q),66);oc=[138*cb3,124*cb3,112*cb3]}}}}
        else if(ob.k==='tw'){th=ob.rf?ob.t+ob.rf*(1-u):ob.t+(u>.72&&Math.floor(Math.atan2(dy,dx)*4/Math.PI+8)%2?.018:0);om=8;oc=ob.rf?ob.c:ob.wc}
        else if(ob.k==='w'){var sg=segD(p,q,ob.ax,ob.ay,ob.bx,ob.by);if(sg[0]<ob.th/2){th=ob.t+(Math.floor(sg[1]*ob.r*2/(ob.th*.9))%2?.014:0);om=8}}
        else if(ob.k==='tn'){th=ob.t*(1-u);om=8}
        else if(ob.k==='py'){var mx=Math.max(Math.abs(dx),Math.abs(dy))/(ob.w/2);if(mx<1){th=ob.t*(1-mx);om=8}}
        else if(ob.k==='m'){th=ob.t*(.72+.28*Math.sqrt(1-u*u));om=8;if(worley(dx/ob.r*3,dy/ob.r*3,54)[0]<.18)oc=[240,236,226]}
        else if(ob.k==='g'){c=ob.c;mt=6;if(ob.lava)c=LAVA;if(G.magic){if(ob.mg){o[8]=ob.mg[0]+1;o[9]=ob.mg[1];o[10]=ob.mg[2];o[11]=ob.ix+1;o[12]=255}else o[8]=0}continue}
        if(ob.k==='py')th=Math.floor(th/.035)*.035;th+=g0;
        if(th>hh){o[4]=f0;o[5]=f1;o[6]=f3===9?hh:f2;o[7]=f3;hh=th;mt=om;var vv=vnoise(X*Q*.35+ob.x*30,Y*Q*.35,7)*.6+vnoise(X*Q*1.2,Y*Q*1.2,17)*.4;c=om===8||om===13?[oc[0]*(.94+vv*.12),oc[1]*(.94+vv*.12),oc[2]*(.94+vv*.12)]:[oc[0]*(.88+vv*.24),oc[1]*(.88+vv*.24),oc[2]*(.88+vv*.24)];wc=ob.wc||null;if(G.snowy&&(om===1||(om===8&&ob.rf)))mt=5;if(ob.em)mt=6;
          if(G.magic){if(ob.mg){o[8]=ob.mg[0]+1;o[9]=ob.mg[1];o[10]=ob.mg[2];o[11]=ob.ix+1;o[12]=255}else o[8]=0}}}
      /* Where nothing magic is on top, an aura still lets motes drift over the ground, fading to its edge. */
      if(G.aura&&!o[8])for(i=0;i<G.aura.length;i++){var au=G.aura[i],ad=(au.line?lineD(p,q,au.line)[0]:Math.hypot(p-au.x,q-au.y))/au.r;if(ad<1){var af=sstep(1,.3,ad);o[8]=au.k+1;o[9]=au.s*af;o[10]=0;o[11]=0;o[12]=255*af;break}}
      o[0]=hh;o[1]=c;o[2]=mt;o[3]=wc}
    var o=[0,null,0,null,0,0,0,0,0,0,0,0,0],maxH=0,j=0,i=0;
    /* Magic the overlay may animate, per cell: its kind plus one, glow, phase, the object it belongs to plus one, and how strongly it shows. */
    var MGK=G.magic?new Uint8Array(N):null,MGS=MGK&&new Uint8ClampedArray(N),MGP=MGK&&new Uint8ClampedArray(N),MGA=MGK&&new Uint8ClampedArray(N),MGO=MGK&&new Uint16Array(N),MANY=0;
    function sample(until){for(var n=0;j<gh;j++){if(n++&&performance.now()>until)return false;for(i=0;i<gw;i++){var X=gx0+i/Q,Y=gy0+j/Q,p=(X-cx)/r,q=(Y-cy)/r,ii=j*gw+i,ap=Math.abs(p);if(ap>.8661||Math.abs(q)+ap*.57735>1.001)continue;
      IN[ii]=1;surf(p,q,X,Y,o);HP[ii]=o[0]*k;BC[ii*3]=o[1][0];BC[ii*3+1]=o[1][1];BC[ii*3+2]=o[1][2];MT[ii]=o[2];if(o[4]||o[7]){FT[ii*4]=o[4];FT[ii*4+1]=o[5];FT[ii*4+2]=o[6];FT[ii*4+3]=o[7]}if(o[3]){WC[ii*3]=o[3][0];WC[ii*3+1]=o[3][1];WC[ii*3+2]=o[3][2]}else WC[ii*3]=-1;if(HP[ii]>maxH)maxH=HP[ii];
      if(MGK&&o[8]){MGK[ii]=o[8];MGS[ii]=o[9];MGP[ii]=o[10]*255;MGA[ii]=o[12];MGO[ii]=o[11];MANY=1}}}return true}
    function hAt(i,j){i=Math.max(0,Math.min(gw-1,i));j=Math.max(0,Math.min(gh-1,j));var ii=j*gw+i;return IN[ii]?HP[ii]:-1}
    /* Ambient occlusion from a summed-area table: a point lower than its surroundings gets less sky. */
    var SA=new Float64Array((gw+1)*(gh+1)),SC=new Float64Array((gw+1)*(gh+1));
    function buildSat(){for(j=0;j<gh;j++)for(i=0;i<gw;i++){var a=(j+1)*(gw+1)+i+1,ii2=j*gw+i;SA[a]=(IN[ii2]?HP[ii2]:0)+SA[a-1]+SA[a-gw-1]-SA[a-gw-2];SC[a]=IN[ii2]+SC[a-1]+SC[a-gw-1]-SC[a-gw-2]}j=0}
    function boxAvg(i,j,rr){var x0=Math.max(0,i-rr),x1=Math.min(gw,i+rr+1),y0=Math.max(0,j-rr),y1=Math.min(gh,j+rr+1),A=function(T,x,y){return T[y*(gw+1)+x]},s=A(SA,x1,y1)-A(SA,x0,y1)-A(SA,x1,y0)+A(SA,x0,y0),n=A(SC,x1,y1)-A(SC,x0,y1)-A(SC,x1,y0)+A(SC,x0,y0);return n?s/n:0}
    var COL=new Uint8ClampedArray(N*3),LA=new Float32Array(N),AA=new Float32Array(N),WX=new Float32Array(N),sl=Math.hypot(SUN[0],SUN[1]),sdx=SUN[0]/sl,sdy=SUN[1]/sl,sdz=SUN[2]/sl,ar1=Math.round(Q*1.5),ar2=Math.round(Q*5);
    /* Water the viewer may animate: which cells are water, how lit each is (WSHD) and how shallow (WSLB), and the one look the tile's water gets. Swamp water is murky and stays still. */
    var WOK=gb==='swamp'||gb==='swampwater'||gb==='peat'?null:new Uint8Array(N),WSHD=WOK&&new Uint8Array(N),WSHL=WOK&&new Float32Array(N),WSLB=null,WANY=0,wlook=waterLook(t,G);
    var wamp=G.calm?.3:G.rough?2.2:1,ROCK={grey:[[108,98,86],[164,152,136]],dark:[[56,50,48],[100,90,82]],red:[[160,86,52],[214,150,100]]}[G.rock];
    function light(until){for(var n=0;j<gh;j++){if(n++&&performance.now()>until)return false;for(i=0;i<gw;i++){var id=j*gw+i;if(!IN[id])continue;var hc=HP[id],hl=hAt(i-1,j),hr=hAt(i+1,j),hu=hAt(i,j-1),hd=hAt(i,j+1);if(hl<0)hl=hc;if(hr<0)hr=hc;if(hu<0)hu=hc;if(hd<0)hd=hc;
      var gx=(hr-hl)/2,gy=(hd-hu)/2,mt2=MT[id],X2=gx0+i/Q,Y2=gy0+j/Q,Xs2=X2*sc,Ys2=Y2*sc,c0=BC[id*3],c1=BC[id*3+1],c2=BC[id*3+2];
      if(mt2===3){var wv=Math.sin((Ys2+fbm(Xs2/9,Ys2/9,3,57)*14)/(G.rough?.9:1.3));
        if(G.whirl){var wpx=(X2-cx)/r,wpy=(Y2-cy)/r,wr=Math.hypot(wpx,wpy),wa=Math.atan2(wpy,wpx);wv=Math.sin(wa*3+wr*18);var dk2=sstep(.5,0,wr);c0*=1-.5*dk2;c1*=1-.45*dk2;c2*=1-.35*dk2}
        gx+=(fbm(Xs2/5,Ys2/7,3,57)-.5)*.35*wamp;gy+=((fbm(Xs2/5+5,Ys2/7,3,58)-.5)*.5+wv*.18)*wamp}
      if(mt2===3){/* Water up close: small crossing wavelets on top of the swell, so the surface is crisp rather than a soft blur, and the sun breaks on it as glints. */
        var wf=function(u,v){var wp2=warp(u*4,v*4,405,6);return ridged(wp2[0]/3.2,wp2[1]/1.3,3,406)*.7+fbm(u*1.3,v*3.1,2,407)*.3},we=.12,w0=wf(Xs2,Ys2),wdx=(wf(Xs2+we,Ys2)-w0)/we,wdy=(wf(Xs2,Ys2+we)-w0)/we,wam=.09*wamp*(G.calm?.45:1)*(gb==='swamp'||gb==='swampwater'||gb==='peat'?.3:1);
        gx=gx*.6+wdx*wam;gy=gy*.6+wdy*wam;c0*=.9+.18*w0;c1*=.92+.16*w0;c2*=.94+.12*w0;}
      /* Wind ripples are too fine for the height map, so sand gets them as a tilt of the surface: patchy, wandering, and gone on the steep slip faces. */
      if(mt2===12){var rn=vnoise(Xs2/7,Ys2/7,37),ra=sstep(.42,.12,Math.abs(gx)+Math.abs(gy))*(.12+.88*sstep(.3,.62,rn))*.17,rp=Math.cos((Xs2*.9+Ys2*.44)*3.9+rn*9);gx+=rp*ra*.9;gy+=rp*ra*.44}
      var nl=1/Math.sqrt(gx*gx+gy*gy+1),nx=-gx*nl,ny=-gy*nl,nz=nl,dif=Math.max(0,nx*SUN[0]+ny*SUN[1]+nz*SUN[2]);
      /* Soft cast shadow: march toward the sun and keep the closest miss. */
      var lit=1,z=hc+.3,sx=i,sy=j;for(var st=1;st<90&&lit>0;st++){sx+=sdx*1.5;sy+=sdy*1.5;z+=sdz*1.5;if(z>maxH)break;var si=Math.round(sx),sj=Math.round(sy);if(si<0||sj<0||si>=gw||sj>=gh)break;var hs=HP[sj*gw+si];if(!IN[sj*gw+si])continue;if(hs>z&&FT[(sj*gw+si)*4+3]===9&&z<FT[(sj*gw+si)*4+1]*k-1)continue;lit=Math.min(lit,Math.max(0,1-(hs-z)/(Q*.6+st*.12)))}
      var occ=Math.max(0,boxAvg(i,j,ar1)-hc)*.7+Math.max(0,boxAvg(i,j,ar2)-hc)*.35,ao=Math.max(.35,1-occ/(Q*3.2));
      LA[id]=lit;AA[id]=ao;WX[id]=-Math.sign(hr-hl)*Math.min(1,Math.abs(hr-hl)/(Math.abs(hd-hu)+1));
      if(mt2===7){var hn=hc/maxH,slope=1-nz,nn=fbm(Xs2/5,Ys2/5,3,3);
        if(G.mesa){var MC=G.mesac||[[180,100,62],[204,138,90],[150,82,52],[206,150,100]],bnd=Math.floor(hc/Q*.9+nn*1.5)%3,rc0=MC[bnd];if(nz>.8){rc0=MC[3]}c0=rc0[0];c1=rc0[1];c2=rc0[2]}
        else if(hn>G.snowline+nn*.16&&nz>.28){var sw=sstep(G.snowline+nn*.16,G.snowline+.08+nn*.16,hn)*sstep(.28,.42,nz+(ny<0?-ny*.3:0)),rk=ROCK[1];c0=rk[0]+(238-rk[0])*sw;c1=rk[1]+(242-rk[1])*sw;c2=rk[2]+(248-rk[2])*sw}
        else if(hn>.12||slope>.3){var band=Math.sin(hc/Q*1.3+nn*6)*.06,rc=lerpC(ROCK[0],ROCK[1],Math.min(1,hn*1.1+nn*.3));c0=rc[0]*(1+band);c1=rc[1]*(1+band);c2=rc[2]*(1+band);var gr2=G.rock==='grey'?sstep(.3,.08,hn)*sstep(.4,.15,slope):0;c0+=(96-c0)*gr2;c1+=(114-c1)*gr2;c2+=(64-c2)*gr2}}
      if(mt2===5){var snw=sstep(.15,.5,nz-ny*.6)*(.6+.4*vnoise(X2*Q*.6,Y2*Q*.6,12));c0+=(240-c0)*snw;c1+=(244-c1)*snw;c2+=(248-c2)*snw}
      if(mt2===3&&G.bank){var ap2=Math.abs((X2-cx)/r),q2=(Y2-cy)/r,dm=Math.min(.866-ap2,1-(-q2+ap2*.57735)),bk=.55+.45*sstep(0,.2,dm),dp=fbm(Xs2/14,Ys2/14,3,51);
        c0=(c0*.8+dp*30)*bk;c1=(c1*.85+dp*40)*bk;c2=(c2*.9+dp*44)*bk;
        if(G.shallow){var sa2=sstep(.4,.7,fbm(Xs2/6,Ys2/6,3,55));c0+=(200-c0)*sa2*.5;c1+=(190-c1)*sa2*.5;c2+=(150-c2)*sa2*.4}
        if(G.reef){var rw=worley(Xs2/6,Ys2/6,56);if(rw[0]<.3){var rcl=[[230,120,110],[240,170,90],[200,110,180],[120,200,170]][Math.floor(hsh(Math.floor(Xs2/6),Math.floor(Ys2/6),57)*4)];var rf2=sstep(.3,.12,rw[0])*.6;c0+=(rcl[0]-c0)*rf2;c1+=(rcl[1]-c1)*rf2;c2+=(rcl[2]-c2)*rf2}}
        if(G.kelp){var kf=sstep(.5,.65,fbm(Xs2/4,Ys2/8,3,58))*.7;c0+=(30-c0)*kf;c1+=(70-c1)*kf;c2+=(50-c2)*kf}
        if(G.sarg){var sf=sstep(.46,.58,fbm(Xs2/5,Ys2/5,3,116))*.85;c0+=(128-c0)*sf;c1+=(124-c1)*sf;c2+=(50-c2)*sf}
        if(G.abyss){var ab=sstep(.85,.1,Math.hypot(ap2,q2))*G.abyss;c0*=1-.8*ab;c1*=1-.75*ab;c2*=1-.6*ab}
        if(G.storm){c0*=.62;c1*=.64;c2*=.72}}
      BC[id*3]=c0;BC[id*3+1]=c1;BC[id*3+2]=c2;if(WC[id*3]<0){WC[id*3]=c0;WC[id*3+1]=c1;WC[id*3+2]=c2}
      if(mt2===6){var fl2=.85+.3*vnoise(X2*Q*.3,Y2*Q*.3,59);COL[id*3]=c0*fl2;COL[id*3+1]=c1*fl2;COL[id*3+2]=c2*fl2;continue}
      var spec=0;
      if(mt2===3){var hx=SUN[0],hy=SUN[1],hz=SUN[2]+1,hl2=Math.hypot(hx,hy,hz),hd2=Math.max(0,(nx*hx+ny*hy+nz*hz)/hl2);spec=Math.pow(hd2,90)*lit*170+(hsh(i,j,404)>.993&&gb!=='swamp'&&gb!=='swampwater'&&gb!=='peat'?Math.pow(hd2,14)*lit*260:0);if(G.rough&&wv>.97)spec+=50;if(G.storm&&wv>.86)spec+=110}
      if(mt2===4||mt2===5)spec=Math.pow(dif,24)*lit*30;
      if(mt2===9)spec=Math.pow(dif,40)*lit*120;
      var gn=(hsh(i,j,7)-.5)*5;
      {
        /* A warm sun against a cool, stronger sky; light bounced from the ground into shade; brighter crests and darker creases; higher ground a touch lighter; slow patches of colour so no surface is even; then a gentle film curve. */
        var cvt=(hl+hr+hu+hd-4*hc)/Q,crv=1-Math.max(-.22,Math.min(.3,cvt*.5)),hn2=maxH?hc/maxH:0,mv=fbm(Xs2/16,Ys2/16,3,301)-.5,mv2=fbm(Xs2/5,Ys2/5,2,302)-.5;
        var sky=.46*ao*(.5+.5*nz),key=1.18*dif*lit,bnc=.16*(1-lit)*(.4+.6*ao),hg=.9+.2*hn2,pr=1+mv*.22+mv2*.08,vege=(c1>c0*1.05&&c1>c2)?1:0;
        var cr=c0*pr*(1+mv*.12*vege),cg=c1*pr,cb=c2*pr*(1-mv*.16*vege);
        /* Grass is not one carpet. Dry, straw-coloured patches, darker lush ones, tussocks, and worn earth where the slope is steep. */
        if(vege&&mt2===0){var dryFb=sstep(.5,.72,fbm(Xs2/12+7,Ys2/12,3,304)),lush=sstep(.52,.74,fbm(Xs2/9,Ys2/9+5,3,305)),tus=worley(Xs2/1.7,Ys2/1.7,306),tk2=1-.16*sstep(.45,.1,tus[0]),wornE=sstep(.2,.42,1-nz)*(.5+.5*mv2+.5);
          cr+=(cg*.98-cr)*dryFb*.5;cb*=1-dryFb*.12;cr*=1-lush*.2;cg*=1-lush*.1;cb*=1-lush*.06;cr*=tk2;cg*=tk2;cb*=tk2;
          wornE=Math.max(0,Math.min(.7,wornE));cr+=(132-cr)*wornE;cg+=(108-cg)*wornE;cb+=(74-cb)*wornE}
        /* Rock is bedded. Tilted strata that step light and dark, dark cool clefts on the steep faces, pale scree on the ledges, and a warm stain running down from them. */
        if(mt2===7&&!G.mesa){var snf=sstep(170,215,c2)*sstep(0,12,c2-c0),rkw=1-snf,bedFb=hc/Q*3.4+(Xs2*.5-Ys2*.22)/4+nn*2.6,bf2=bedFb-Math.floor(bedFb),stp=(bf2<.16?.74:bf2<.5?1.08:.95)*(.94+.12*hsh(Math.floor(bedFb),3,307)),stw=sstep(.18,.5,slope)*rkw;
          var kk=1+(stp-1)*stw;cr*=kk;cg*=kk;cb*=kk;var cle=sstep(.05,.5,-cvt)*rkw;cr*=1-.42*cle;cg*=1-.38*cle;cb*=1-.28*cle;
          var led=sstep(.7,.9,nz)*sstep(.15,.3,hn)*rkw*.45;cr+=(176-cr)*led;cg+=(164-cg)*led;cb+=(140-cb)*led;
          var stn=sstep(.6,.8,fbm(Xs2/2.2,Ys2/9,2,308))*stw*.3;cr+=(120-cr)*stn;cg+=(92-cg)*stn;cb+=(66-cb)*stn;
          var lic=sstep(.62,.8,fbm(Xs2/6,Ys2/6,3,309))*sstep(.5,.2,hn)*rkw*.35;cr+=(108-cr)*lic;cg+=(118-cg)*lic;cb+=(70-cb)*lic}
        /* The sun is clearly warm and the shade clearly sky blue, with more distance between them; the edge of a cast shadow keeps a little warm glow. */
        sky=.5*ao*(.42+.58*nz);key=1.34*dif*lit;bnc=.2*(1-lit)*(.4+.6*ao);var penFb=lit*(1-lit)*4*.1;
        var L0=cr*(sky*.46+key*1.28+bnc*1.2+penFb*1.3)*crv*hg+spec,L1=cg*(sky*.76+key*1.06+bnc*.92+penFb*.7)*crv*hg+spec,L2=cb*(sky*1.12+key*.68+bnc*.6+penFb*.3)*crv*hg+spec;
        var lu=(L0*.3+L1*.59+L2*.11),sat=1.12;L0=lu+(L0-lu)*sat;L1=lu+(L1-lu)*sat;L2=lu+(L2-lu)*sat;
        function tone(v){v=Math.max(0,v)/255;return 255*(v*(1+v/2.2))/(1+v)*1.24}
        COL[id*3]=tone(L0)+gn;COL[id*3+1]=tone(L1)+gn;COL[id*3+2]=tone(L2)+gn;
        /* The overlay repaints the water itself, so it needs only how much light a flat surface gets here (tree and building shadows still darken it) and how close the bank is. */
        if(WOK&&mt2===3){WOK[id]=1;WANY=1;WSHL[id]=Math.min(1,Math.max(sstep(0,Q*1.4,boxAvg(i,j,ar2)-hc),.85*sstep(0,Q*.9,boxAvg(i,j,ar2*2)-hc))+(G.shallow?.45:0));
          WSHD[id]=Math.max(0,Math.min(255,tone(220*pr*(.5*ao*.46+1.34*SUN[2]*lit*1.28+bnc*1.2+penFb*1.3)*crv*hg)/236*255))}}
      }}return true}
    /* Shallowness is 1 at the bank and 0 in the deep: the engine's own sense of nearby higher ground, or how close the nearest land is, whichever says shallower. The distance is a two-pass chamfer over the grid. */
    function buildWater(){if(!WANY)return;var INF=1e6,Dd=new Float32Array(N),a,b,d,ii,jj,band=6*Q*3;
      for(a=0;a<N;a++)Dd[a]=IN[a]&&MT[a]!==3?0:INF;
      for(jj=0;jj<gh;jj++)for(ii=0;ii<gw;ii++){a=jj*gw+ii;d=Dd[a];if(!d)continue;if(ii>0)d=Math.min(d,Dd[a-1]+3);if(jj>0){d=Math.min(d,Dd[a-gw]+3);if(ii>0)d=Math.min(d,Dd[a-gw-1]+4);if(ii<gw-1)d=Math.min(d,Dd[a-gw+1]+4)}Dd[a]=d}
      for(jj=gh-1;jj>=0;jj--)for(ii=gw-1;ii>=0;ii--){a=jj*gw+ii;d=Dd[a];if(!d)continue;if(ii<gw-1)d=Math.min(d,Dd[a+1]+3);if(jj<gh-1){d=Math.min(d,Dd[a+gw]+3);if(ii<gw-1)d=Math.min(d,Dd[a+gw+1]+4);if(ii>0)d=Math.min(d,Dd[a+gw-1]+4)}Dd[a]=d}
      WSLB=new Uint8Array(N);for(a=0;a<N;a++)if(WOK[a])WSLB[a]=Math.round(255*Math.max(0,Math.min(1,Math.max(Math.min(1,WSHL[a]*1.1)*.9,1-Dd[a]/band))))}
    /* The model above is the costly part and does not depend on the neighbours; only the cut sides below do, so one model serves all four edge variants. */
    function make(nb){nb=nb||{};
    /* Draw front to back per column, each sample filling up to the last one drawn; the tile's cut sides are earth strata. */
    var cv=newCanvas(w,h),x=cv.getContext('2d'),img=x.createImageData(w,h),D=img.data,offx=Math.round((gx0-ox)*Q),offy=(gy0-oy)*Q,Tp=T*Q;
    var SOIL={mountain:[108,100,90],redrock:[170,100,64],desert:[178,140,90],rockdesert:[170,130,92],salt:[200,190,176],hardpan:[176,142,100],snow:[186,198,212],tundra:[150,150,150],swamp:[78,66,44],peat:[70,56,40],swampwater:[78,66,44],scrub:[150,118,78],redearth:[150,92,60],badland:[166,98,64],waste:[82,76,72],basalt:[46,40,40],ash:[66,62,60],ice:[150,188,212],cave:[58,54,70],coast:[172,150,112]}[gb]||[104,80,52];
    /* A canopy or cloth that hangs clear of the ground marks its pixels as taken, so what is drawn behind it afterwards fills in around it, not over it. */
    var hang=null;
    function put(px,py,r0,g0,b0){var a=(py*w+px)*4;if(hang&&hang[a>>2])return;D[a]=r0;D[a+1]=g0;D[a+2]=b0;D[a+3]=255;if(WI)WI[a+3]=0}
    /* The water info rides with the picture: red is the light, green the shallowness, blue the look (a cut side adds 3), alpha says water is here. Magic rides in the same info: red its glow, green its phase, blue its kind, alpha how strongly it shows. */
    var WI=WANY||MANY?new Uint8ClampedArray(w*h*4):null;
    function putW(px,py,r0,g0,k){var a=(py*w+px)*4;if(hang&&hang[a>>2])return;WI[a]=r0;WI[a+1]=g0;WI[a+2]=k*INFO_STEP;WI[a+3]=255}
    function putM(px,py,id,s0){var a=(py*w+px)*4;if(hang&&hang[a>>2])return;WI[a]=s0;WI[a+1]=MGP[id];WI[a+2]=(MAGIC_CODE+MGK[id]-1)*INFO_STEP;WI[a+3]=MGA[id]}
    /* A rune cut in a stone's face: a stave and two strokes from a small set, chosen by the stone. Returns how far a point is from the nearest stroke, in pixels, so the cut is about a pixel wide at any size. du is pixels from the face's middle, fu the face's half width, dz pixels up from the stone's foot, hz its height in pixels. */
    var RUNE=[[1,0,1,2],[1,2,2,1],[1,2,0,1],[1,1,2,0],[1,1,0,0],[1,0,2,1],[1,1,2,2],[0,2,2,0]];
    function rune(du,fu,dz,hz,sd){var gw2=fu*.5,gh2=hz*.26,z0=hz*.3,a=Math.floor(sd*7)%7+1,b=(a+1+Math.floor(sd*29)%6)%7+1,best=9;if(Math.abs(du)>gw2*2.2||dz<z0-gh2||dz>z0+gh2*3)return 9;
      [RUNE[0],RUNE[a],RUNE[b]].forEach(function(g){var e=segD(du,dz,(g[0]-1)*gw2,z0+g[1]*gh2,(g[2]-1)*gw2,z0+g[3]*gh2)[0];if(e<best)best=e});return best}
    for(i=0;i<gw;i++){var px=i+offx;if(px<0||px>=w)continue;var jf=-1;for(j=gh-1;j>=0;j--)if(IN[j*gw+i]){jf=j;break}if(jf<0)continue;
      var left=(gx0+i/Q)<cx,side=T&&!(left?nb.bl:nb.br),yb=Math.min(h,Math.floor(offy+jf+1+(side?Tp:0))),first=true,under=-1;
      for(j=jf;j>=0;j--){var id3=j*gw+i;if(!IN[id3])break;var top=Math.floor(offy+j-HP[id3]);if(top<0)top=0;if(top>=yb)continue;
        if(first&&side){var lip=Math.floor(offy+j+1),yy;
          yb=Math.min(yb,lip);
          /* The cut side of the tile is a slice of ground, not the top colour pulled down: a turf line, dark topsoil, paler subsoil with stones in it, wavy beds, the right face in cool shade. */
          if(T){var gnd3=MT[id3]!==1&&MT[id3]!==8&&MT[id3]!==13&&FT[id3*4+3]!==9,tq=gnd3?Math.min(top+1,yb):lip,wat=gnd3&&MT[id3]===3,tfc=Math.max(2,Math.round(Q*.3)),f_r=left?1.42:.8,f_g=left?1.34:.86,f_b=left?1.2:1.04;
            for(yy=tq;yy<Math.floor(offy+jf+1+Tp)&&yy<h;yy++){var dd2=(yy-tq)/Q,wvv=Math.sin(px/(Q*1.9)+hsh(7,3,5)*6)*.05+vnoise(px/(Q*.8),yy/(Q*2.5),83)*.08,dl=dd2+wvv,snFb=.88+.24*hsh(px,yy,84),sr,sg2Fb,sb3;
              if(wat&&dl<.32){sr=BC[id3*3]*.62;sg2Fb=BC[id3*3+1]*.7;sb3=BC[id3*3+2]*.8}
              else if(gnd3&&yy-tq<tfc&&!wat&&MT[id3]===0){sr=COL[id3*3]*.5;sg2Fb=COL[id3*3+1]*.56;sb3=COL[id3*3+2]*.46}
              else{var top0=dl<.2?.6:dl<.27?.76:1,bedd=Math.floor(dl*5.2+vnoise(px/(Q*3),0,85)*.9),bdv=.9+.2*hsh(bedd,11,86),deepFb=1-Math.min(.3,dd2*.1);sr=SOIL[0]*top0*bdv*deepFb*snFb;sg2Fb=SOIL[1]*top0*bdv*deepFb*snFb;sb3=SOIL[2]*top0*bdv*deepFb*snFb*(top0<1?.9:1);
                var stw2=worley(px/(Q*.5),yy/(Q*.36),87);if(dl>.3&&stw2[0]<.2&&hsh(Math.floor(px/(Q*.5)),Math.floor(yy/(Q*.36)),88)>.72){var sl2=1.25-stw2[0]*1.6;sr=(SOIL[0]*.5+70)*sl2;sg2Fb=(SOIL[1]*.5+68)*sl2;sb3=(SOIL[2]*.5+66)*sl2}}
              put(px,yy,sr*f_r,sg2Fb*f_g,sb3*f_b);if(WI&&wat&&dl<.32&&WOK&&WOK[id3])putW(px,yy,0,Math.max(0,Math.min(255,dl/.32*255)),wlook+3)}
            if(gnd3)yb=tq}}
        first=false;
        var mt3=MT[id3],f0=FT[id3*4],f1=FT[id3*4+1],f2=FT[id3*4+2],f3=FT[id3*4+3];
        /* A palm crown or a shade cloth: only its own thickness is painted, then the ground beneath it, in the colour of the ground last drawn in this column, sunlit or dimmed where the crown itself stands between it and the sun, so what stands behind shows underneath. */
        if(f3===9){var ub=Math.min(yb,Math.max(top+1,Math.floor(offy+j-f1*k))),gy2=Math.max(ub,Math.floor(offy+j-f2*k)),us=under<0?id3:under;if(!hang)hang=new Uint8Array(w*h);
          for(var y5=top;y5<ub;y5++){var sh=y5===top?1:f0===3?.92-.22*(y5-top)/Math.max(1,ub-top):.6;put(px,y5,COL[id3*3]*sh,COL[id3*3+1]*sh,COL[id3*3+2]*sh);if(MGK&&MGK[id3])putM(px,y5,id3,MGS[id3]);hang[y5*w+px]=1}
          if(f0===1){for(y5=ub;y5<yb;y5++){var tk=.55+.25*hsh(px,y5>>1,31);put(px,y5,86*tk,62*tk,42*tk)}yb=ub;continue}
          if(f0===2){var us2=under<0?id3:under;for(y5=gy2;y5<yb;y5++){var un2=.93+.1*hsh(px,y5,23);put(px,y5,BC[us2*3]*.34*un2,BC[us2*3+1]*.38*un2,BC[us2*3+2]*.5*un2)}yb=Math.min(yb,gy2);continue}
          if(gy2<yb){var hu=(f1-f2)*k/sdz,ui=Math.round(i+sdx*hu),uj=Math.round(j+sdy*hu),dim=ui>=0&&uj>=0&&ui<gw&&uj<gh&&FT[(uj*gw+ui)*4+3]===9;
            for(y5=gy2;y5<yb;y5++){var un=.93+.1*hsh(px,y5,23);if(dim)put(px,y5,BC[us*3]*.42*un,BC[us*3+1]*.45*un,BC[us*3+2]*.54*un);else put(px,y5,BC[us*3]*.98*un,BC[us*3+1]*.97*un,BC[us*3+2]*.94*un)}yb=gy2}continue}
        if(mt3!==8&&mt3!==13&&mt3!==1)under=id3;
        put(px,top,COL[id3*3],COL[id3*3+1],COL[id3*3+2]);
        if(WI&&mt3===3&&WOK&&WOK[id3])putW(px,top,WSHD[id3],WSLB[id3],wlook);
        /* A magic object's top glows, and its face too where it asks (mf 1); a stone with runes (mf 2) glows only in them. */
        var mo=MGK&&MGO[id3]?G.obs[MGO[id3]-1]:null,mf=mo?mo.mg[3]:0;
        if(MGK&&MGK[id3]&&mf!==2&&!(WI&&mt3===3&&WOK&&WOK[id3]))putM(px,top,id3,MGS[id3]);
        if(mt3===6){for(var y4=top+1;y4<yb;y4++){put(px,y4,COL[id3*3]*.8,COL[id3*3+1]*.8,COL[id3*3+2]*.8);if(mf===1)putM(px,y4,id3,MGS[id3])}}
        else if(yb-top>Q*.9){/* A wall facing the viewer: the sun is behind, so it gets sky light plus whatever side light its left or right lean catches. Buildings get lit windows' worth of variation from their plaster colour. */
          var b0=WC[id3*3],b1=WC[id3*3+1],b2=WC[id3*3+2],wd=Math.max(0,WX[id3]*SUN[0]*1.1+.08)*LA[id3],span=yb-top,base=offy+j,mudw=mt3===13,bld=mt3===8||mudw;
          if(mf===2){var mfu=(mo.w?Math.abs(mo.ca)*mo.w+Math.abs(mo.sa)*mo.d:mo.r*2)/2*k,mdu=px-(cx+mo.x*r-ox)*Q,mz0=HP[id3]/k-mo.t}
          for(var y2=top+1;y2<yb;y2++){var fr=(y2-top)/span,zz=(base-y2)/k,lw=bld?(.62*AA[id3]*(1-.3*fr)+wd*.8):(.44*AA[id3]*(1-.5*fr*fr)+wd*(1-.4*fr)),r1=b0,g1=b1,bl1=b2;
            if(mt3===5&&((zz*28)%1)<.35){r1=232;g1=238;bl1=246}
            if(bld&&y2===top+1){r1*=.6;g1*=.6;bl1*=.6}
            if(mt3===1){/* The side of a crown is its shaded underside: dark, cool, darkest at the ground, with a little trunk showing. */lw=((.42*(1-fr)+.1)*AA[id3]+wd*.25*(1-fr))*(.7+.6*vnoise(px/(Q*.3),y2/(Q*.3),90));r1=COL[id3*3]*.9;g1=COL[id3*3+1];bl1=COL[id3*3+2]*1.1}
            /* Mud brick: courses, a worn face, and the warm light the sand throws back; then the door, windows and hangings the scene asked for. */
            if(mudw){var cs=(((zz*84)%1)<.24?.9:1)*(.93+.1*hsh(px,y2,21))*(fr>.85?.9:1);lw=lw*1.1+.07;r1*=cs*1.05;g1*=cs;bl1*=cs*.88}
            if(f0&&zz<f0){var dsh=.5+.5*(1-zz/f0);r1=58*dsh;g1=40*dsh;bl1=28*dsh;lw=1}
            else if(f3&&zz>f1&&zz<f2){if(f3===1){r1*=.34;g1*=.32;bl1*=.3}else{var bc=BAN[f3];r1=bc[0];g1=bc[1];bl1=bc[2];lw=Math.max(lw,.78)*(.9+.1*hsh(px>>1,y2,22))}}
            /* A rune is lit in the picture, and the overlay may kindle it and the stone just round it. */
            if(mf===2){var rd=rune(mdu,mfu,(zz-mz0)*k,mo.t*k,mo.mg[2]*7.31%1),rg=sstep(1.05,.3,rd),rh=sstep(Q*1.6,0,rd)*.4;if(rg>0){var rc=mo.rc||[150,200,255];put(px,y2,r1*lw*(1-rg)+rc[0]*rg,g1*lw*(1-rg)+rc[1]*rg,bl1*lw*1.12*(1-rg)+rc[2]*rg);putM(px,y2,id3,255*Math.max(rg,rh));continue}}
            if(mt3===8&&lw<1&&!(f3&&zz>f1&&zz<f2)){/* A house wall sits in the shadow of its eave, stands on a darker stone foot, is stained by rain, and is warm where the sun rakes it and blue where only the sky reaches. */
              var wk=wd>.3?.5:wd>.1?.24:0,ws=.56*(1-.3*fr),pl=(.92+.12*hsh(px>>1,y2>>1,81))*(1-.14*sstep(.5,.8,vnoise(px/(Q*.5),y2/(Q*2.2),82))),ev=y2-top<Math.max(2,Q*.35)?.62:1,ft=fr>.8?.66:1;r1*=pl*ev*ft;g1*=pl*ev*ft;bl1*=pl*ev*(ft<1?.72:1);
              put(px,y2,r1*(ws*.78+wk*1.36),g1*(ws*.92+wk*1.06),bl1*(ws*1.2+wk*.7));if(mf===1)putM(px,y2,id3,MGS[id3]);else if(mf===2&&rh>0)putM(px,y2,id3,255*rh);continue}
            put(px,y2,r1*lw*.95,g1*lw,bl1*lw*1.12);if(mf===1)putM(px,y2,id3,MGS[id3]);else if(mf===2&&rh>0)putM(px,y2,id3,255*rh)}}
        else for(var y3=top+1;y3<yb;y3++){put(px,y3,COL[id3*3]*.92,COL[id3*3+1]*.92,COL[id3*3+2]*.92);if(mf===1)putM(px,y3,id3,MGS[id3])}
        yb=top}}
    x.putImageData(img,0,0);
    (G.steams||(G.steam?[[0,.05,.5]]:[])).forEach(function(sv){var sx2=(cx+sv[0]*r-ox)*Q,sy2=(cy+sv[1]*r-oy)*Q,sg=x.createRadialGradient(sx2,sy2,0,sx2,sy2,r*sv[2]*Q);sg.addColorStop(0,'rgba(255,255,255,.45)');sg.addColorStop(1,'rgba(255,255,255,0)');x.fillStyle=sg;x.fillRect(0,0,w,h)});
    var out=newCanvas(Math.ceil(W*RQ),Math.ceil(H*RQ)),ox2=out.getContext('2d');ox2.imageSmoothingQuality='high';ox2.drawImage(cv,0,0,out.width,out.height);
    /* The info canvas is scaled the way the picture is, so its edges are as soft; steam thins it the way it veils the picture. */
    var water=null;
    if(WI){var wc=newCanvas(w,h),wx=wc.getContext('2d');var wimg=wx.createImageData(w,h);wimg.data.set(WI);wx.putImageData(wimg,0,0);
      wx.globalCompositeOperation='destination-out';
      (G.steams||(G.steam?[[0,.05,.5]]:[])).forEach(function(sv){var sx2=(cx+sv[0]*r-ox)*Q,sy2=(cy+sv[1]*r-oy)*Q,sg=wx.createRadialGradient(sx2,sy2,0,sx2,sy2,r*sv[2]*Q);sg.addColorStop(0,'rgba(0,0,0,.45)');sg.addColorStop(1,'rgba(0,0,0,0)');wx.fillStyle=sg;wx.fillRect(0,0,w,h)});
      water=newCanvas(out.width,out.height);var wo=water.getContext('2d');wo.imageSmoothingQuality='high';wo.drawImage(wc,0,0,out.width,out.height)}
    return {canvas:out,water:water,x:ox/r,y:oy/r,w:W/r,h:H/r}}
    /* The model is built in row-sized steps so a caller can stop at a time limit and carry on in the next slice; step(until) always does at least one row and is true once the model is whole. */
    var stage=0;
    return {make:make,step:function(until){
      if(stage===0){if(!sample(until))return false;stage=1;buildSat()}
      if(stage===1){if(!light(until))return false;stage=2;buildWater()}
      return true}}}
  function iso3Model(t,v,RQ,ln){var job=iso3ModelJob(t,v,RQ,ln);job.step(Infinity);return job.make}
  function iso3(t,v,nb,RQ,ln){return iso3Model(t,v,RQ,ln)(nb)}
  /* Folders keep a long piece list scannable; each shows its first piece as the cover. */
  var PFOLD={forest:[['Woods',[0,1,2,3,4,11]],['Clearings & water',[5,8]],['Old & strange',[6,9,10,12,15,16]],['Camps & lodges',[7,13]],['Villages',[14]]],
    mountain:[['Peaks',[0,1,2,7,11,14]],['Snow & ice',[4,10]],['Fire & stone',[3,5]],['Passes & places',[6,8,9,12,13,15]]],
    hills:[['Grassy',[0,7,3,6]],['Rocky',[1,9,11]],['Farms & herds',[2,8,15]],['Old places',[4,5,10,12,13,16]],['Villages',[14]]],
    plains:[['Grass',[0,1,4,5,6]],['Farms',[2,3,10]],['Water & dry',[7,8,12]],['Roads & camps',[9,11,13,15,16]],['Settlements',[14]]],
    swamp:[['Wetlands',[0,2,4,5]],['Trees',[1,3,6]],['Strange',[9,10]],['Places',[7,8,11,12,13,14,15]]],
    desert:[['Sand',[0,1,6]],['Rock & dry ground',[2,4,5,7,12,13,22,27,28]],['Oasis',[3,23,30]],['Places',[8,11,21,26,29]],['Ruins & tombs',[9,10,19,20,24]],['Roads & towns',[14,15,16,17,18,25]]],
    snow:[['Snow',[0,1,5,6]],['Ice',[2,3,4,10,13]],['Rocks & springs',[7,11]],['Places',[8,9,12,14,15]]],
    water:[['Open water',[0,1,2,8]],['Shallows',[3,4,7]],['Rocks & islands',[5,6,11]],['Ice & wrecks',[9,10]],['Boats & places',[12,13,14,15]]],
    town:[['Villages',[0,1,2]],['Cities',[3,4,9,12,14]],['Strongholds',[5,6,10]],['Special',[7,8,11,13,15]]],
    jungle:[['Trees',[0,1,2,3,5,10]],['Water',[4,7,12,15]],['Open ground',[6,11]],['Places',[8,9,13,14]]],
    farmland:[['Fields',[0,1,6,11,13]],['Orchards & hedges',[2,3,10,14]],['Herds & water',[4,5]],['Farms',[7,8,9,12]]],
    scrub:[['Grass',[0,7,8]],['Bush & trees',[1,2,10]],['Rock & dust',[3,4,6,11,13]],['Water & camps',[5,9,12,14]]],
    badlands:[['Rock',[0,1,7]],['Mesas & canyons',[2,3,4,5,14]],['Dry & dead',[6,8,10]],['Places',[9,11,12,13]]],
    waste:[['Barren',[0,1,2]],['Ruin',[3,5,8,12,13,14]],['Pits & pools',[4,7,9]],['Strange',[6,10,11,15]]],
    volcanic:[['Lava',[0,2,3,7]],['Cones & stone',[1,4,8]],['Ash & steam',[5,6,9,10]],['Places',[11,12,14]],['Ruins & lairs',[13,15]]],
    coast:[['Beaches',[0,2,6]],['Rock & cliffs',[1,3]],['Bays & flats',[4,5,7,11,12]],['Places',[8,9,10,13,14,15]]],
    deep:[['Open sea',[0,1,2,10]],['Hazards',[3,5,7]],['Creatures',[4,6,13]],['Wrecks & ruins',[8,9,11,12,14]]],
    ice:[['Ice',[0,1,3]],['Broken ice',[2,4,5,7]],['Meltwater',[6]],['Places',[8,9,10,11,12,13,14]]],
    cavern:[['Stone',[0,1,5]],['Glow',[2,4,7,16]],['Water & fire',[3,6,9]],['Places',[8,10,11,12,14]],['Ruins & lairs',[13,15]]]};

  // ---- What the viewer needs around the drawing ----

  // TILE_R is the hex radius iso3 models in. The design rendered every tile at
  // this radius three pixels to the unit; iso3 keeps that model and changes only
  // the pixels per unit (RQ), so a tile reads the same at every zoom and only
  // gains or loses resolution.
  var TILE_R = 25;
  var DESIGN_RQ = 3;

  // terrainHasPieces says whether a terrain offers pieces (a road is a line).
  function terrainHasPieces(t){return !!PIECES[t]}

  // folderOf is the index of the folder in a terrain's picker that holds piece
  // v, or -1 (Mix, or no such piece).
  function folderOf(t,v){var F=PFOLD[t];if(!F||v==null)return -1;for(var i=0;i<F.length;i++)if(F[i][1].indexOf(v)>=0)return i;return -1}

  // detailedVariant is the seed index a hex's Detailed art is drawn from.
  function detailedVariant(key){var h=2166136261;for(var i=0;i<key.length;i++){h^=key.charCodeAt(i);h=Math.imul(h,16777619)}return ((h>>>0)%1009)%DETAILED_VARIANTS}

  // zoomBucket rounds a hex radius in device pixels up to the next half power
  // of two inside [min, max], so tiles are painted at a handful of sizes and a
  // zoom step reuses them; scaling a tile down a little keeps it sharp.
  function zoomBucket(px,min,max){if(!(px>0))return min;var b=Math.pow(2,Math.ceil(Math.log2(px)*2)/2);b=Math.round(b*100)/100;return Math.max(min,Math.min(max,b))}

  // TileCache keeps painted tiles, least recently used first out, within a cap
  // on how many it holds and on their total pixels, so a long session on a big
  // map cannot grow memory without bound.
  function TileCache(maxEntries,maxPixels){this.max=maxEntries;this.maxPx=maxPixels;this.map=new Map();this.px=0}
  TileCache.prototype.get=function(k){var e=this.map.get(k);if(!e)return undefined;this.map.delete(k);this.map.set(k,e);return e.v};
  TileCache.prototype.has=function(k){return this.map.has(k)};
  TileCache.prototype.set=function(k,v,px){px=px||0;var old=this.map.get(k);if(old){this.px-=old.px;this.map.delete(k)}this.map.set(k,{v:v,px:px});this.px+=px;
    while(this.map.size>1&&(this.map.size>this.max||this.px>this.maxPx)){var first=this.map.keys().next().value,e=this.map.get(first);this.map.delete(first);this.px-=e.px}};
  TileCache.prototype.clear=function(){this.map.clear();this.px=0};
  Object.defineProperty(TileCache.prototype,'size',{get:function(){return this.map.size}});

  // JobQueue runs queued work in time-limited slices. Jobs are deduplicated by
  // key. work(job, until) does as much of a job as fits before the deadline
  // `until` (a clock reading) and returns true when it is finished, false when
  // it stopped for time, or 'wait' when it cannot start yet; both of the latter
  // end the slice with the job still at the front. A slice always gives the
  // front job one go, so the queue cannot stall on a budget of zero.
  function JobQueue(work){this.work=work;this.list=[];this.keys={}}
  JobQueue.prototype.add=function(job,first){if(this.keys[job.key])return false;this.keys[job.key]=true;if(first)this.list.unshift(job);else this.list.push(job);return true};
  JobQueue.prototype.clear=function(){this.list=[];this.keys={}};
  Object.defineProperty(JobQueue.prototype,'length',{get:function(){return this.list.length}});
  JobQueue.prototype.run=function(budgetMs,now){
    var until=now()+budgetMs;
    while(this.list.length){
      var j=this.list[0];
      if(this.work(j,until)!==true)break;
      var at=this.list.indexOf(j);if(at>=0)this.list.splice(at,1);delete this.keys[j.key];
      if(now()>=until)break}
    return this.list.length};

  // ---- Moving water ----

  // WATER_DESIGN_R is the hex radius, in the pixels the water patterns were
  // designed at (a tile drawn at five pixels to the unit), so a pattern is the
  // same size on the map at every zoom.
  var WATER_DESIGN_R = TILE_R * 5, WATER_TEX = 128, waterTex = null;

  function wh(a,b,s){var x=Math.sin(a*127.1+b*311.7+s*74.7)*43758.5453;return x-Math.floor(x)}
  function wvn(x,y,p,s){var i=Math.floor(x),j=Math.floor(y),fx=x-i,fy=y-j;fx=fx*fx*(3-2*fx);fy=fy*fy*(3-2*fy);
    var a=wh(i%p,j%p,s),b=wh((i+1)%p,j%p,s),c=wh(i%p,(j+1)%p,s),d=wh((i+1)%p,(j+1)%p,s);return (a*(1-fx)+b*fx)*(1-fy)+(c*(1-fx)+d*fx)*fy}

  // waterTextures builds the two tileable noise images the water shader reads:
  // soft fractal noise, and a net of thin bright lines on cell borders for
  // caustics and foam. They are made once per page.
  function waterTextures(){
    if(waterTex)return waterTex;
    var N=WATER_TEX,NZ=new Uint8Array(N*N*4),TX=new Uint8Array(N*N*4),G=6,P=[],x,y,k,v,amp,p,o;
    for(var gy=0;gy<G;gy++)for(var gx=0;gx<G;gx++)P.push([(gx+wh(gx,gy,1))*N/G,(gy+wh(gx,gy,2))*N/G]);
    for(y=0;y<N;y++)for(x=0;x<N;x++){
      v=0;amp=.5;p=8;for(o=0;o<4;o++){v+=amp*wvn(x*p/N,y*p/N,p,o+3);amp*=.5;p*=2}
      v=Math.round(Math.max(0,Math.min(1,v/.9375))*255);k=(y*N+x)*4;NZ[k]=NZ[k+1]=NZ[k+2]=v;NZ[k+3]=255;
      var f1=1e9,f2=1e9;
      for(var q=0;q<P.length;q++)for(var oy=-1;oy<=1;oy++)for(var ox=-1;ox<=1;ox++){var dx=P[q][0]+ox*N-x,dy=P[q][1]+oy*N-y,d=dx*dx+dy*dy;if(d<f1){f2=f1;f1=d}else if(d<f2)f2=d}
      var e=(Math.sqrt(f2)-Math.sqrt(f1))/(N/G);v=Math.round(Math.max(0,1-e/.13)*255);TX[k]=TX[k+1]=TX[k+2]=v;TX[k+3]=255}
    waterTex={nz:NZ,tx:TX};return waterTex}

  // The water shader, which also draws magic. It reads the water info (red
  // the light, green how shallow, blue the look, alpha where water is),
  // writes only water and magic pixels, premultiplied, and lets the land
  // underneath show elsewhere. Magic is light laid over the art. Patterns run
  // in ground coordinates, anchored to the map by uO and uK, so they hold
  // still when the map is dragged. The three looks are deep (open sea),
  // rough (a choppy sea with foam) and clear (shallows over a sandy bed).
  var WATER_FS = [
    '#ifdef GL_FRAGMENT_PRECISION_HIGH','precision highp float;','#else','precision mediump float;','#endif',
    'uniform sampler2D uI,uN,uT;uniform vec2 uS,uO;uniform float uK,uTm;',
    'float N(vec2 q){return texture2D(uN,q/128.).r;}float X(vec2 q){return texture2D(uT,q/128.).r;}',
    'float HD(vec2 q,float t){return N(q*.07+vec2(-t*.05,t*.02))*.6+N(q*.16+vec2(t*.09,-t*.06)+9.)*.28+N(q*.4+vec2(-t*.2,t*.15)+4.)*.12+sin(q.x*.035+q.y*.06-t*.6+N(q*.04)*5.)*.3;}',
    'vec3 deep(float u,float v,float sl,float t){',
    ' vec2 q=vec2(u,v);float H=HD(q,t),hx=HD(q+vec2(2.,0.),t)-HD(q-vec2(2.,0.),t),hy=HD(q+vec2(0.,2.),t)-HD(q-vec2(0.,2.),t),dH=(-hx*.7+hy*.7)*6.;float fr=N(q*1.3+vec2(t*.6,-t*.4))-N(q*1.3+vec2(t*.6+.8,-t*.4-.8));dH+=fr*.35;',
    ' float gu=smoothstep(.5,.75,N(q*.13+vec2(t*.2,t*.08))),sk=smoothstep(.62,.72,N(vec2(u*.07-t*.03,v*.2)+31.)),pt=N(q*.06+vec2(-t*.03,0.)+60.);',
    ' dH=(dH-fr*.35)+fr*.35*(1.+gu*2.2)*(1.-sk*.8);',
    ' float dv=pow(1.-sl,1.4);vec3 c=mix(vec3(14.,44.,70.),vec3(18.,60.,70.),pt)+vec3(30.,72.,58.)*(1.-dv);c*=(.82+(pt-.5)*.3)*(1.-gu*.14)+dH*2.4+H*.3;c+=vec3(26.,34.,38.)*sk;',
    ' c=mix(c,vec3(220.,228.,226.),smoothstep(.95,1.05,H/1.2)*smoothstep(.6,.8,N(q*.3+vec2(t*.4,0.)))*.35);',
    ' float fac=clamp(dH*2.6+.15,0.,1.);c+=vec3(60.,78.,88.)*smoothstep(.55,1.,fac)*.5;',
    ' float g=N(vec2(u*1.6-t*4.,v*1.6+t*3.))*N(vec2(u*1.1+t*2.+50.,v*1.1-t*2.5));float path=smoothstep(.5,0.,abs((u-v*.35)/220.-.45));c+=vec3(230.,232.,220.)*smoothstep(.4,.5,g)*smoothstep(.3,.9,fac)*(.35+path);c+=vec3(18.,22.,20.)*path*smoothstep(.4,.9,fac);',
    ' float cs=(X(vec2(u*.55+t*2.2,v*.55+t*1.3))*.6+X(vec2(u*.8-t*1.8+30.,v*.8+t*2.))*.4)*smoothstep(.45,.95,sl)*.8;c+=vec3(55.,70.,60.)*cs;',
    ' float fl=sl+(N(vec2(u*.5,v*.5+t*.3))-.5)*.12,lap=.9+.045*sin(t*.9+u*.02),fm=smoothstep(.035,0.,abs(fl-lap))*smoothstep(.3,.55,N(vec2(u*.9-t*.4,v*.9)));',
    ' fm=max(fm,smoothstep(.96,1.,sl)*.8);return mix(c,vec3(236.,240.,236.),fm);}',
    'float RH(vec2 q,float t){q+=vec2(N(q*.13+3.)-.5,N(q*.13+40.)-.5)*55.;float a=q.x*.04+q.y*.075-t*.9,b=-q.x*.05+q.y*.035-t*.6;float s1=1.-abs(sin(a*.5)),s2=(sin(b)+1.)*.5;float seg=.4+.8*N(vec2(q.x*.12-q.y*.06,q.y*.08)+vec2(t*.15,0.));return pow(s1,1.7)*.62*seg+s2*.14+N(q*.2+vec2(-t*.3,t*.2))*.2;}',
    'vec3 rough(float u,float v,float sl,float t){',
    ' vec2 q=vec2(u,v);float H=RH(q,t),hx=RH(q+vec2(2.,0.),t)-RH(q-vec2(2.,0.),t),hy=RH(q+vec2(0.,2.),t)-RH(q-vec2(0.,2.),t);',
    ' float ch=N(q*.9+vec2(t*.8,-t*.5))-N(q*.9+vec2(t*.8+.7,-t*.5-.7)),dH=(-hx*.6+hy*.8)*4.+ch*.25;',
    ' float dv=pow(1.-sl,1.2);vec3 c=mix(vec3(20.,36.,44.),vec3(30.,58.,64.),1.-dv);c*=.7+dH*1.8+H*.7;c+=vec3(40.,52.,54.)*smoothstep(.2,.7,dH)*.6;',
    ' float set=smoothstep(.42,.62,N(q*.11+vec2(-t*.12,t*.06))),crest=smoothstep(.44,.6,H)*smoothstep(-.02,.06,-hy*.8+hx*.3);',
    ' float lace=X(q*.9+vec2(t*.6,-t*.4)),lace2=X(q*1.6+vec2(-t*.3,t*.5)+20.);',
    ' float cap=crest*(.3+.7*set)*smoothstep(.2,.7,lace+lace2*.6+N(q*.6)*.5);',
    ' float trail=smoothstep(.45,.75,H)*(1.-crest)*set*smoothstep(.35,.8,lace)*.35;',
    ' float surf=smoothstep(.7,.98,sin(sl*11.-t*1.2))*smoothstep(.45,.85,sl)*smoothstep(.2,.7,lace+lace2*.5)*.75;',
    ' float fm=clamp(max(max(cap*.9,trail),max(surf,smoothstep(.95,1.,sl)*.7)),0.,1.);return mix(c,vec3(214.,222.,220.),fm);}',
    'vec3 clr(float u,float v,float sl,float t){',
    ' float dp=1.-sl,ra=sin(u*.05+v*.09+t*1.3+N(vec2(u*.3,v*.3))*5.),rb=sin(-u*.08+v*.06+t*1.1),bu=u+(ra*.6+rb*.4)*(1.5+dp*3.),bv=v+(rb*.6-ra*.3)*(1.5+dp*3.);',
    ' float rip=sin(bv*.32+bu*.08+N(vec2(bu*.25,bv*.25))*6.),sand=.92+.08*rip+(N(vec2(bu*1.5,bv*1.5))-.5)*.14;vec3 bd=vec3(196.,176.,124.)*sand;',
    ' float wd=smoothstep(.5,.72,N(vec2(bu*.45+9.,bv*.45+4.)))*smoothstep(.2,.6,dp);bd=mix(bd,vec3(58.,84.,52.),wd*.8);',
    ' float pb=smoothstep(.62,.7,N(vec2(bu*5.,bv*5.))*N(vec2(bu*.7+3.,bv*.7)))*.6;bd*=vec3(1.-pb*.35,1.-pb*.35,1.-pb*.3);',
    ' float cs=X(vec2(bu*.6+t*1.7,bv*.6+t*.9))*.6+X(vec2(bu*.85-t*1.3+40.,bv*.85+t*1.6))*.5;',
    ' vec3 c=mix(bd*vec3(.86,.97,.98),vec3(26.,124.,138.),.2+.62*dp);c+=vec3(110.,125.,105.)*cs*cs*(1.-dp*.55);',
    ' float s2=ra*.6+rb*.4;c+=vec3(90.,110.,120.)*smoothstep(.75,1.,s2)*(.12+.25*dp);',
    ' c+=vec3(220.,225.,215.)*smoothstep(.55,.6,N(vec2(u*9.-t*3.,v*9.+t*2.))*N(vec2(u*6.4+t*2.4+70.,v*6.4)))*smoothstep(.6,1.,s2);',
    ' float lap=.93+.03*sin(t*1.1+v*.03),fm=smoothstep(.02,0.,abs(sl-lap))*smoothstep(.35,.6,N(vec2(u*1.2,v*1.2-t*.3)))*.8;return mix(c,vec3(238.,242.,236.),fm);}',
    // Magic. HM is a cheap per-cell random number from the noise texture.
    'float HM(vec2 c,float s){return fract(texture2D(uN,(mod(c*vec2(37.,17.)+vec2(s*11.,s*5.),128.)+.5)/128.).r*97.31);}',
    // Fireflies: one in some cells of a coarse grid, wandering slowly round its home and blinking on its own beat.
    'float fly(vec2 q,float t){float o=0.;vec2 c0=floor(q/30.);for(int j=-1;j<=1;j++)for(int i=-1;i<=1;i++){vec2 c=c0+vec2(float(i),float(j));float h=HM(c,1.);if(h>.55)continue;',
    ' float h2=HM(c,2.),h3=HM(c,3.),h4=HM(c,4.);vec2 p=(c+.5+vec2(sin(t*(.35+h2*.3)+h3*6.28),cos(t*(.28+h4*.3)+h2*6.28))*.42)*30.;',
    ' float bl=smoothstep(.35,1.,sin(t*(.8+h3*.9)+h4*6.28));float d=length(q-p);o+=bl*(exp(-d*d/9.)+.3*exp(-d*d/90.));}return o;}',
    // Motes: a field that rises steadily, each mote swaying a little and fading in and out over its life.
    'float rise(vec2 q,float t,float sp,float dn){float o=0.;vec2 r=q+vec2(0.,t*sp);vec2 c0=floor(r/22.);for(int j=-1;j<=1;j++)for(int i=-1;i<=1;i++){vec2 c=c0+vec2(float(i),float(j));float h=HM(c,5.);if(h>dn)continue;',
    ' float h2=HM(c,6.),h3=HM(c,7.);vec2 p=(c+vec2(.2+.6*h2,.2+.6*h3))*22.+vec2(sin(t*1.1+h2*6.28)*3.,0.);float lf=sin(fract(t*.18+h3)*3.1416);float d=length(r-p);o+=lf*(exp(-d*d/5.)+.22*exp(-d*d/45.));}return o;}',
    // The light each kind gives: a colour, the glow of the marked surface as it pulses, and motes round it. a fades the aura to its edge.
    'vec4 magic(float k,float s,float ph,float a,vec2 q,float t){vec3 col;float g=0.,m=0.,gk=.55;',
    ' if(k<.5){col=vec3(.82,1.,.52);g=s*(.3+.7*(.5+.5*sin(t*.9+ph*6.283)));m=fly(q,t)*1.3;}',
    ' else if(k<1.5){col=vec3(.62,.84,1.);float f=fract(t*.16-ph);g=s*(.1+.9*(exp(-f*6.)+exp(-(1.-f)*30.)));gk=1.1;}',
    ' else if(k<2.5){col=vec3(.62,.84,1.);g=s*(.25+.75*(.5+.5*sin(t*.75)))*.9;m=rise(q,t,6.,.22)*.5;}',
    ' else if(k<3.5){col=vec3(.78,.46,1.);float w=.5+.5*sin((ph*2.5-t*.45)*6.283);g=s*(.3+.7*w*w*w);m=rise(q,t,9.,.34);}',
    ' else{col=vec3(.5,.95,.92);g=s*(.15+.55*pow(.5+.5*sin(t*.55+ph*6.283),2.));m=rise(q,t,3.,.18)*.55;}',
    ' vec3 L=col*(g*gk+m)*a;float mx=clamp(max(L.r,max(L.g,L.b)),0.,1.);return vec4(clamp(L,0.,1.),mx);}',
    'void main(){vec2 fc=vec2(gl_FragCoord.x,uS.y-gl_FragCoord.y);vec4 inf=texture2D(uI,fc/uS);',
    ' if(inf.a<.004){gl_FragColor=vec4(0.);return;}',
    ' vec2 gp=(fc-uO)/uK;float code=floor(inf.b*255./'+INFO_STEP+'.+.5);',
    // Below a few percent the canvas cannot keep the blue exact, so a faint water edge could read as magic; magic that faint shows nothing anyway.
    ' if(code>5.5){gl_FragColor=inf.a<.06?vec4(0.):magic(code-6.,inf.r,inf.g,inf.a,gp,uTm);return;}',
    ' float u=gp.x,v=gp.y/.58,side=code>2.5?1.:0.,lk=code-3.*side,sh=inf.r;vec3 c;',
    ' if(side>.5){c=lk<.5?vec3(16.,44.,66.):lk<1.5?vec3(14.,28.,38.):vec3(24.,104.,116.);c*=.9-.12*inf.g;sh=.9;}',
    ' else if(lk<.5)c=deep(u,v,inf.g,uTm);else if(lk<1.5)c=rough(u,v,inf.g,uTm);else c=clr(u,v,inf.g,uTm);',
    ' vec3 o=clamp(c/255.,0.,1.)*(.35+.65*sh);gl_FragColor=vec4(o*inf.a,inf.a);}'].join('\n');

  // waterOverlay makes the WebGL canvas that lays moving water and magic over the art
  // canvas, or null where WebGL is missing or fails, in which case the tile's
  // own still water simply shows. setInfo takes the map-sized water info
  // canvas (upload it only when the art changes), setView anchors the
  // patterns to the map, draw paints one frame at time t (seconds): all of
  // it, or only the part inside clip (picture pixels), the rest keeping the
  // frame it last had.
  function waterOverlay(){
    var cv=document.createElement('canvas'),gl=null,ok=true,ready=false;
    try{gl=cv.getContext('webgl',{alpha:true,premultipliedAlpha:true,antialias:false,depth:false,stencil:false,preserveDrawingBuffer:true})}catch(e){gl=null}
    if(!gl)return null;
    function sh(type,src){var s=gl.createShader(type);gl.shaderSource(s,src);gl.compileShader(s);if(!gl.getShaderParameter(s,gl.COMPILE_STATUS))throw new Error(gl.getShaderInfoLog(s));return s}
    var pr=gl.createProgram(),U={},tI,tN,tT;
    try{
      gl.attachShader(pr,sh(gl.VERTEX_SHADER,'attribute vec2 p;void main(){gl_Position=vec4(p,0.,1.);}'));
      gl.attachShader(pr,sh(gl.FRAGMENT_SHADER,WATER_FS));
      gl.linkProgram(pr);if(!gl.getProgramParameter(pr,gl.LINK_STATUS))throw new Error('link');
      gl.useProgram(pr);
      var vb=gl.createBuffer();gl.bindBuffer(gl.ARRAY_BUFFER,vb);gl.bufferData(gl.ARRAY_BUFFER,new Float32Array([-1,-1,1,-1,-1,1,1,1]),gl.STATIC_DRAW);
      var pl=gl.getAttribLocation(pr,'p');gl.enableVertexAttribArray(pl);gl.vertexAttribPointer(pl,2,gl.FLOAT,false,0,0);
      var T=waterTextures();
      var mk=function(data,rep,lin){var t=gl.createTexture();gl.bindTexture(gl.TEXTURE_2D,t);
        if(data)gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA,WATER_TEX,WATER_TEX,0,gl.RGBA,gl.UNSIGNED_BYTE,data);
        var wr=rep?gl.REPEAT:gl.CLAMP_TO_EDGE,f=lin?gl.LINEAR:gl.NEAREST;
        gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_WRAP_S,wr);gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_WRAP_T,wr);
        gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MIN_FILTER,f);gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MAG_FILTER,f);return t};
      gl.activeTexture(gl.TEXTURE0);tI=mk(null,false,false);
      gl.activeTexture(gl.TEXTURE1);tN=mk(T.nz,true,true);
      gl.activeTexture(gl.TEXTURE2);tT=mk(T.tx,true,true);
      ['uI','uN','uT','uS','uO','uK','uTm'].forEach(function(k){U[k]=gl.getUniformLocation(pr,k)});
      gl.uniform1i(U.uI,0);gl.uniform1i(U.uN,1);gl.uniform1i(U.uT,2);
    }catch(e){return null}
    cv.addEventListener('webglcontextlost',function(e){e.preventDefault();ok=false;ready=false});
    var view={ox:0,oy:0,k:1},res=1;
    return {
      canvas:cv,
      alive:function(){return ok},
      // setInfo returns false when the picture is too large for this GPU or the context is gone.
      setInfo:function(src,W,H){
        if(!ok||!(W>0&&H>0)||W>gl.getParameter(gl.MAX_TEXTURE_SIZE)||H>gl.getParameter(gl.MAX_TEXTURE_SIZE)){ready=false;return false}
        var cw=Math.max(1,Math.round(W*res)),ch=Math.max(1,Math.round(H*res));
        if(cv.width!==cw||cv.height!==ch){cv.width=cw;cv.height=ch}
        gl.viewport(0,0,cw,ch);gl.activeTexture(gl.TEXTURE0);gl.bindTexture(gl.TEXTURE_2D,tI);
        gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL,false);gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL,false);
        gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA,gl.RGBA,gl.UNSIGNED_BYTE,src);
        ready=gl.getError()===gl.NO_ERROR;return ready},
      // setRes draws at a share of the picture's resolution (1 is full), for a GPU that cannot keep up; it takes hold at the next setInfo.
      setRes:function(r){res=r},
      // setView says where the map's origin falls on the canvas (ox, oy, in canvas pixels) and how many canvas pixels one design pixel is.
      setView:function(ox,oy,k){view.ox=ox;view.oy=oy;view.k=k},
      draw:function(t,clip){
        if(!ok||!ready)return false;
        gl.uniform2f(U.uS,cv.width,cv.height);gl.uniform2f(U.uO,view.ox*res,view.oy*res);gl.uniform1f(U.uK,view.k*res);gl.uniform1f(U.uTm,t);
        if(clip){var sx=Math.max(0,Math.floor(clip.x*res)),sy=Math.max(0,Math.floor(clip.y*res)),sr=Math.min(cv.width,Math.ceil((clip.x+clip.w)*res)),sb=Math.min(cv.height,Math.ceil((clip.y+clip.h)*res));
          if(sr<=sx||sb<=sy)return true;
          gl.enable(gl.SCISSOR_TEST);gl.scissor(sx,cv.height-sb,sr-sx,sb-sy)}else gl.disable(gl.SCISSOR_TEST);
        gl.clearColor(0,0,0,0);gl.clear(gl.COLOR_BUFFER_BIT);gl.drawArrays(gl.TRIANGLE_STRIP,0,4);return true},
      destroy:function(){ok=false;ready=false;try{gl.deleteTexture(tI);gl.deleteTexture(tN);gl.deleteTexture(tT);gl.deleteProgram(pr);var x=gl.getExtension('WEBGL_lose_context');if(x)x.loseContext()}catch(e){}cv.width=cv.height=1}
    }}

  // ---- Painting off the page's thread ----
  //
  // A Realistic tile costs tens of milliseconds, and a map shows a few hundred
  // different ones. TilePool paints them in workers so the page stays free;
  // each worker runs this same file. Painted tiles are also kept in the
  // browser's own storage (IndexedDB), so the next visit reads them back
  // instead of painting them. They are kept under the script's address, which
  // carries its content hash, so changed art never shows old tiles. A tile is
  // only terrain art: nothing about a campaign is stored.

  var SELF_URL = typeof document !== 'undefined' && document.currentScript ? document.currentScript.src : '';
  var POOL_MAX = 4;         // most workers; past this the page's own drawing is the limit
  var POOL_AHEAD = 2;       // models handed to a worker at a time, so it never waits on a busy page
  var STORE_DB = 'chronicle-hex-tiles', STORE_MAX = 2500;   // tiles kept in the browser; the oldest go first

  function poolSupported(){return !!SELF_URL&&typeof Worker!=='undefined'&&typeof OffscreenCanvas!=='undefined'&&typeof createImageBitmap!=='undefined'&&typeof ImageBitmap!=='undefined'}

  // PoolQueue holds the tiles waiting for a worker. Tiles cut from one model are
  // taken together, because the model is the costly part, and the tile nearest
  // the middle of the view (lowest d) goes first.
  function PoolQueue(){this.map=new Map()}
  PoolQueue.prototype.add=function(job,d){var o=this.map.get(job.key);if(o){if(d<o.d)o.d=d;return false}job.d=d;this.map.set(job.key,job);return true};
  PoolQueue.prototype.near=function(key,d){var o=this.map.get(key);if(o&&d<o.d)o.d=d};
  PoolQueue.prototype.clear=function(){this.map.clear()};
  PoolQueue.prototype.take=function(){
    var best=null,out=[],self=this;
    this.map.forEach(function(j){if(!best||j.d<best.d)best=j});
    if(!best)return null;
    this.map.forEach(function(j){if(j.mk===best.mk)out.push(j)});
    out.forEach(function(j){self.map.delete(j.key)});
    return out};
  Object.defineProperty(PoolQueue.prototype,'length',{get:function(){return this.map.size}});

  // TilePool starts the workers, or returns null where they cannot run. onTile
  // gets each painted tile by its key, onIdle is told when none are left. If a worker fails, the pool stops for
  // good and onFail gets the tiles it still owed.
  function TilePool(onTile,onIdle,onFail){
    if(!poolSupported())return null;
    var queue=new PoolQueue(),flying=new Map(),workers=[],seq=0,dead=false;
    function stop(){dead=true;workers.forEach(function(w){w.terminate()});workers=[]}
    function fail(){if(dead)return;var owed=[];flying.forEach(function(b){owed=owed.concat(b.jobs)});queue.map.forEach(function(j){owed.push(j)});flying.clear();queue.clear();stop();onFail(owed)}
    function hear(w){return function(e){var m=e.data;
      if(m.fail){fail();return}
      if(m.done){flying.delete(m.done);w.busy--;feed();if(!queue.length&&!flying.size)onIdle();return}
      onTile(m.key,m.tile)}}
    var n=Math.max(1,Math.min(POOL_MAX,(navigator.hardwareConcurrency||2)-1));
    try{for(var i=0;i<n;i++){var w=new Worker(SELF_URL,{name:'hex-tiles'});w.busy=0;w.onmessage=hear(w);w.onerror=fail;w.onmessageerror=fail;w.postMessage({first:i===0});workers.push(w)}}
    catch(e){stop();return null}
    function has(key){var hit=false;flying.forEach(function(b){if(b.keys[key])hit=true});return hit}
    function feed(){
      for(var k=0;k<POOL_AHEAD&&!dead;k++)for(var i=0;i<workers.length;i++){var w=workers[i];if(w.busy>k)continue;
        var jobs=queue.take();if(!jobs)return;
        var id=++seq,keys={};jobs.forEach(function(j){keys[j.key]=true});
        flying.set(id,{jobs:jobs,keys:keys});w.busy++;
        var a=jobs[0];w.postMessage({id:id,t:a.t,v:a.v,q:a.bucket/TILE_R,ln:a.ln||null,cuts:jobs.map(function(j){return {key:j.key,nb:j.nb}})})}}
    return {
      add:function(job,d){if(!has(job.key))queue.add(job,d)},
      near:function(key,d){queue.near(key,d)},
      clear:function(){queue.clear()},
      feed:feed,
      idle:function(){return !queue.length&&!flying.size},
      destroy:function(){queue.clear();flying.clear();stop()}
    }}

  // tileStore is the browser's store of painted tiles, or null where there is
  // none (a private window, storage turned off). ver keeps versions of the art
  // apart; the first worker clears out other versions and the overflow.
  function tileStore(ver,tidy){
    return new Promise(function(resolve){
      var rq;try{rq=indexedDB.open(STORE_DB,1)}catch(e){resolve(null);return}
      rq.onupgradeneeded=function(){rq.result.createObjectStore('tiles').createIndex('at','at')};
      rq.onerror=rq.onblocked=function(){resolve(null)};
      rq.onsuccess=function(){var db=rq.result;
        db.onversionchange=function(){db.close()};
        if(tidy)try{
          var os=db.transaction('tiles','readwrite').objectStore('tiles'),all=os.count();
          all.onsuccess=function(){var over=all.result-STORE_MAX,cur=os.index('at').openCursor();
            cur.onsuccess=function(){var c=cur.result;if(!c)return;if(over-->0||c.value.ver!==ver)c.delete();c.continue()}};
        }catch(e){/* the store still works untidied */}
        resolve({
          get:function(keys){return new Promise(function(done){
            var out={},tx;try{tx=db.transaction('tiles')}catch(e){done(out);return}
            tx.oncomplete=function(){done(out)};tx.onabort=tx.onerror=function(){done({})};
            keys.forEach(function(k){var g=tx.objectStore('tiles').get(ver+'|'+k);g.onsuccess=function(){if(g.result)out[k]=g.result}})})},
          put:function(k,v){try{v.ver=ver;v.at=Date.now();db.transaction('tiles','readwrite').objectStore('tiles').put(v,ver+'|'+k)}catch(e){/* full or closed: the tile is painted again next time */}}
        })}})}

  // runWorker is this file's other life: it answers a TilePool's messages.
  function runWorker(scope){
    var store=null,saves=[],saving=0,chain=Promise.resolve();
    // colorSpaceConversion off: the water info's channels are numbers, not colours.
    function bitmap(src){return createImageBitmap(src,{colorSpaceConversion:'none'})}
    function show(key,t,pic,water){
      return Promise.all([bitmap(pic),water?bitmap(water):null]).then(function(b){
        scope.postMessage({key:key,tile:{canvas:b[0],water:b[1],x:t.x,y:t.y,w:t.w,h:t.h}},b[1]?[b[0],b[1]]:[b[0]])})}
    // Tiles are saved once the painting pauses, so saving never holds up a tile someone is waiting for.
    function saveSoon(){clearTimeout(saving);saving=setTimeout(save,saves.length>40?0:400)}
    function save(){saves.splice(0).forEach(function(s){
      Promise.all([s.t.canvas.convertToBlob(),s.t.water?s.t.water.convertToBlob():null]).then(function(b){
        return store.then(function(st){if(st)st.put(s.key,{pic:b[0],water:b[1],x:s.t.x,y:s.t.y,w:s.t.w,h:s.t.h})})}).catch(function(){/* not saved: painted again next time */})})}
    function work(m){
      return store.then(function(st){return st?st.get(m.cuts.map(function(c){return c.key})):{}}).then(function(had){
        var model=null;
        return m.cuts.reduce(function(p,c){return p.then(function(){
          var h=had[c.key];
          function paint(){model=model||iso3Model(m.t,m.v,m.q,m.ln||undefined);var t=model(c.nb);saves.push({key:c.key,t:t});saveSoon();return show(c.key,t,t.canvas,t.water)}
          return h?show(c.key,h,h.pic,h.water).catch(paint):paint()})},Promise.resolve())
      }).then(function(){scope.postMessage({done:m.id})})}
    scope.onmessage=function(e){var m=e.data;
      if(!store){store=tileStore(scope.location.href,m.first);return}
      chain=chain.then(function(){return work(m)}).catch(function(){scope.postMessage({fail:true})})}}

  var api = {
    TER_COLOR: TER_COLOR, PIECES: PIECES, PFOLD: PFOLD, DETAILED_VARIANTS: DETAILED_VARIANTS, TILE_R: TILE_R, DESIGN_RQ: DESIGN_RQ,
    pieceOf: pieceOf, landPiece: landPiece, landOver: landOver, landGround: landGround, landEdge: landEdge, EDGE_BOX: EDGE_BOX, EDGE_TAKES: EDGE_TAKES, MIX: MIX, TAKE: TAKE, TAKES: TAKES, folderOf: folderOf, terrainHasPieces: terrainHasPieces, detailedVariant: detailedVariant, detailedSeed: detailedSeed,
    zoomBucket: zoomBucket, TileCache: TileCache, JobQueue: JobQueue, PoolQueue: PoolQueue, TilePool: TilePool, hexPath: hexPath,
    detailedDefs: detailedDefs, detailedArt: detailedArt, iso3: iso3, iso3Model: iso3Model, iso3ModelJob: iso3ModelJob,
    waterLookOf: waterLookOf, waterOverlay: waterOverlay, WATER_DESIGN_R: WATER_DESIGN_R
  };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (typeof window !== 'undefined') window.ChronicleHexArt = api;
  else if (typeof WorkerGlobalScope !== 'undefined' && self instanceof WorkerGlobalScope) runWorker(self);
})();
