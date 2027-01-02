/*
 * sky_real.js: the realistic sky, worked out (window.SkyReal). For one moment
 * it says which layers stand in the sky, back to front, and how each is lit;
 * sky_gl.js draws them. Load it before sky_gl.js.
 *   - the air: single Rayleigh + Mie scattering with ozone, one small table per
 *     sun height, so twilight, the blue hour and the Earth's shadow come out of it;
 *   - the land: up to three ranges cut from photographs, each lost in the air by
 *     its distance. Its ridge lines are kept here, so what stands on a ridge (a
 *     lens cloud, an eruption, fire on tree crowns) needs no picture to be placed;
 *   - clouds, fog, dust, smoke, flame and aurora: laps of photographed plates,
 *     each longer than the widest pane, lit from where the sun and moons stand;
 *   - everything that flies, falls or glows: sprites in a few draws.
 * The land is the state's `land` (the calendar's `sky_land`: mountains, coast,
 * desert, forest, city or swamp). Pictures come from sky_tex/ beside this script,
 * only the ones this sky needs.
 */
(function () {
  'use strict';
  var SW = window.SkyWorld; if (!SW) return;
  var FX = window.SkyFX, PAL = SW.PAL, clamp = SW.clamp, smooth01 = SW.smooth01, mod = SW.mod, D2R = SW.D2R, TAU = Math.PI * 2;
  /* A gamma of .55 stretches the low sky, so a far range stands 3 to 8 degrees high (as real ranges do) and dusk's
     band of colour shows above it. The pane, sun, moons and events all read PROJ.GAM; the basic 2D sky keeps .8. */
  var GAM_REAL = .55, ON = false;
  function setProj(on) { ON = !!on; SW.PROJ.GAM = ON ? GAM_REAL : .8; }
  setProj(!!window.WebGL2RenderingContext);

  /* ── The air. Single scattering through a spherical atmosphere (Earth's numbers, km), Rayleigh and Mie with an ozone
     layer; a transmittance table once, then a sky-view table per sun height: x the azimuth from the sun (0..pi),
     y the square root of the elevation (so the horizon, where the colour changes fastest, gets most rows). A small
     isotropic share stands in for the light scattered more than once, which lifts twilight and the shade. ── */
  var ATM = (function () {
    /* TURB: a hazier air than the clean standard, so noon's horizon goes milky white as it does over real land. */
    var TURB = 2.4;
    var Rg = 6360, Rt = 6460, HR = 8, HM = 1.2, BR = [5.802e-3, 13.558e-3, 33.1e-3], BMs = 3.996e-3 * TURB, BMe = 4.44e-3 * TURB, BO = [.65e-3, 1.881e-3, .085e-3];
    var OBS = .25, E = 20, MS = .22, G = .78;
    function ozone(h) { return Math.max(0, 1 - Math.abs(h - 25) / 15); }
    function far(r, mu, R) { var b = r * mu, c = r * r - R * R, d = b * b - c; return d < 0 ? -1 : -b + Math.sqrt(d); }
    function ground(r, mu) { if (mu >= 0) return -1; var b = r * mu, d = b * b - (r * r - Rg * Rg); return d < 0 ? -1 : -b - Math.sqrt(d); }
    var TH = 48, TM = 96, TL = null;
    function hOf(i) { var u = i / (TH - 1); return u * u * (Rt - Rg); }
    function buildT() {
      TL = new Float32Array(TH * TM * 3);
      for (var i = 0; i < TH; i++) for (var j = 0; j < TM; j++) {
        var h = hOf(i), r = Rg + h, mu = -1 + 2 * j / (TM - 1), o = (i * TM + j) * 3;
        if (ground(r, mu) > 0) { TL[o] = TL[o + 1] = TL[o + 2] = 0; continue; }
        var L = far(r, mu, Rt), n = 40, dt = L / n, tr = 0, tm = 0, to = 0;
        for (var k = 0; k < n; k++) {
          var t = (k + .5) * dt, rr = Math.sqrt(r * r + t * t + 2 * r * t * mu), hh = rr - Rg;
          tr += Math.exp(-hh / HR) * dt; tm += Math.exp(-hh / HM) * dt; to += ozone(hh) * dt;
        }
        for (var c = 0; c < 3; c++) TL[o + c] = Math.exp(-(BR[c] * tr + BMe * tm + BO[c] * to));
      }
    }
    function trans(h, mu, out) {
      if (!TL) buildT();
      var fi = Math.sqrt(clamp(h / (Rt - Rg), 0, 1)) * (TH - 1), fj = (clamp(mu, -1, 1) + 1) / 2 * (TM - 1);
      var i0 = Math.min(TH - 2, Math.floor(fi)), j0 = Math.min(TM - 2, Math.floor(fj)), a = fi - i0, b = fj - j0;
      for (var c = 0; c < 3; c++) {
        var v00 = TL[(i0 * TM + j0) * 3 + c], v01 = TL[(i0 * TM + j0 + 1) * 3 + c], v10 = TL[((i0 + 1) * TM + j0) * 3 + c], v11 = TL[((i0 + 1) * TM + j0 + 1) * 3 + c];
        out[c] = (v00 * (1 - b) + v01 * b) * (1 - a) + (v10 * (1 - b) + v11 * b) * a;
      }
      return out;
    }
    var NA = 32, NE = 32;
    /* The sky-view table for a sun at altDeg: radiance per unit sun irradiance times E, rgb in a Float32Array. */
    function skyView(altDeg) {
      var out = new Float32Array(NA * NE * 4), as = altDeg * D2R, S = [0, Math.sin(as), Math.cos(as)], ts = [0, 0, 0], r0 = Rg + OBS;
      var avg = [0, 0, 0], wsum = 0;
      for (var y = 0; y < NE; y++) {
        var u = (y + .5) / NE, e = u * u * Math.PI / 2, ce = Math.cos(e), se = Math.sin(e);
        for (var x = 0; x < NA; x++) {
          var ph = (x + .5) / NA * Math.PI, V = [ce * Math.sin(ph), se, ce * Math.cos(ph)];
          var cosT = V[1] * S[1] + V[2] * S[2], pR = 3 / (16 * Math.PI) * (1 + cosT * cosT);
          var g2 = G * G, pM = 3 / (8 * Math.PI) * (1 - g2) * (1 + cosT * cosT) / ((2 + g2) * Math.pow(1 + g2 - 2 * G * cosT, 1.5));
          var L = far(r0, se, Rt), n = 24, tr = 0, tm = 0, to = 0, acc = [0, 0, 0], tPrev = 0;
          for (var k = 0; k < n; k++) {
            var t1 = L * Math.pow((k + 1) / n, 2), dt = t1 - tPrev, t = tPrev + dt / 2; tPrev = t1;
            var Px = V[0] * t, Py = r0 + V[1] * t, Pz = V[2] * t, rr = Math.sqrt(Px * Px + Py * Py + Pz * Pz), hh = rr - Rg;
            var dR = Math.exp(-hh / HR), dM = Math.exp(-hh / HM), dO = ozone(hh);
            var mus = (Px * S[0] + Py * S[1] + Pz * S[2]) / rr;
            trans(hh, mus, ts);
            for (var c = 0; c < 3; c++) {
              var tau = BR[c] * (tr + dR * dt / 2) + BMe * (tm + dM * dt / 2) + BO[c] * (to + dO * dt / 2);
              var sR = BR[c] * dR, sM = BMs * dM;
              acc[c] += Math.exp(-tau) * ts[c] * (sR * pR + sM * pM + (sR + sM) * MS / (4 * Math.PI)) * dt;
            }
            tr += dR * dt; tm += dM * dt; to += dO * dt;
          }
          var o = (y * NA + x) * 4;
          out[o] = acc[0] * E; out[o + 1] = acc[1] * E; out[o + 2] = acc[2] * E; out[o + 3] = 1;
          var w = ce * se + .02; avg[0] += out[o] * w; avg[1] += out[o + 1] * w; avg[2] += out[o + 2] * w; wsum += w;
        }
      }
      var sun = trans(OBS, Math.sin(as), [0, 0, 0]).map(function (v) { return v * E / Math.PI; });
      return { data: out, w: NA, h: NE, avg: avg.map(function (v) { return v / wsum; }), sun: sun };
    }
    /* What the air does to light over a horizontal distance (km) near the ground: extinction per km, rgb. */
    function ext(hazeK) { return [BR[0] + BMe * hazeK, BR[1] + BMe * hazeK, BR[2] + BMe * hazeK]; }
    return { skyView: skyView, ext: ext, trans: trans };
  })();

  /* ── The land's ranges, far to near. w: how wide one picture is and y: where it stands, in pane heights; v: its rows of
     the land's picture (land_*.webp, three ranges stacked); km: how far off it is; gain: how bright its ground is; water:
     the waterline of a range that has water in it; top: its ridge, 512 bytes across, 0 the strip's top and 255 its foot. ── */
  var LANDS = {
    mountains: [
      { w: 10.6, y: [0.52, 0.87], v: [0.01216, 0.30091], km: 18, gain: 0.42,
      top: 'kJCPi4aEhoqMkJSUlJSOi4uOkpKKg3x8foOHhIOEio+LhoJ/eHNycnN4fICDgH+Af3x8e3t/hIqLjpCPi4R/fnt4c29qY19bWVdTUEtHR0VHSEhJS09QUVNRU09PT09LRURAPDgxLSgmJSYpLTE3Oz1BRUlNU1hcYGRqb3BzdHh8fn5+fHt4dnJybm9vb3JwcGxramZgXFxbWFdUU09NS0hFQT07NzQwLCkmISAgISImLDQ4PUFDQTs5PDsxLigiIBoWFhgZHB0hJCYqLSoqLC4zNTc5ODc0MTEwLi0pJiEYFRENDAwNDQ0REBAQEBESFBUSERAQEBAODQwKCgoKCgoJCgoQGB4hJSktMDQ0OEhPVFlZW1tbXWBkZ2RjYF1ZVFNQS0dEQ0dIRT0zKSUeHhwaGRYUEAwNEBwlKiwmJBoNCAUFBggMDg4QEhIWIiEiJBwVDQgGCQ0QEhEREhQSEREREhISEhISFBUWGBYVFhUVFRQSEhIREA0KBgYFBAQFBgYGBggJCQkKCQoICAkJChEVEAoICQoMDAwMDAoKCgkKDA0OEBAREhUUEhISEhUYGRgSEhAODhIRDggICAkKCgoKCgwMDQ0NDg4QDg0OEBANCgoNEBQYHCAhJCgsMDM5PUNHSExQVVlUUElFREVAPT0/Q0RHS1FVW19jZmpucHY=' },
      { w: 10.6, y: [0.745, 1.03], v: [0.32523, 0.58359], km: 6, gain: 1.35,
      top: 'iIeHhIKCgX9+fn5+fnx8eXh2dXNycnJycnJycnJzc3N1dXZ1dXNzcnJycnJyc3N1dXV2dnh2dXNzcG1pZ2ZmZGNhYWFhYWFhY2BeW1paWlhYWFhYWFVUUlFOTEtJS0tMTk5OT09PTk5OTk5OTk5OTExIRkZFRUVFRUVGRkhISUtLTExOT1FRUVJUVFRVVVVXV1hXV1haXV5gY2RkZmZnZmRjYF5eW1paWFhYWFhYWFhXV1dXV1dXV1dXV1hYWFpaWlpaWldVVFFRT05OTExLS0xMTE5PT09RT09PT09OS0lGRUVDQD89PDo5NzY2NDQ0NDQ0NjY2Nzk6Ojw8Ojo6Ojo6Ojk2NDExMDAxMTMzMzQ0NDY3Nzc8PT0/PT09PT08Ojk3NjY0NjQ0MzMxMC4uLSooJSIeHhwbGRkZGRgYGBgYFhYVExISExUWGRkZGRkZGBgYGBgZGxseHyEcHCInKCorKysrKyoqKisrKysqKioqKysrKystLSsrKysqKCclJCIfHBkYExISEhIQEhISEhISDxAQEBITFRgYGRkZGRscGxkZGRgYGRkbHB4hIiQhHx4eHBsZGRgVEA0KCQkJBwcHCQkMDQ8PEBAPDAoKCgoKCQoMDRATFhYYFhUVFRYYGBwfJCQnKDAwMDAxMTExMTAxMzQ0MzMxMTM2Nzo6Ojw=' },
      { w: 12, y: [0.68, 1.12], v: [0.6079, 0.98784], km: 1, gain: 0.75,
      top: 'h3uAfYB5fXqIgHZ5hHyJiYl/i4mCbm+FY1ZkbFRMTVx4gnpjUFJMSkROWDspLUdbUENFMzZNaFpFTkMxGQ8hK0dDPSMZFiQcCwgeNUAvHBwuLh4ZJUU+Ih8mJiEjJSxDQEA/SUZHQCISDBEgLDw8PEwtJio+UmR3Z1VQS09kdJeJho+bZmJeUU1ISVpKPktFTGZvbGlnaF5FPDQsMDFIOB8RGzc5Oj5NbnRzVFM7Oy4oJSA/RGFhRywpGRAMDA0cGRQTOFVfUkxGOTY/QzEtHhUTExINDAgICikgICQVEBIEBQQOREVIS3JwWkY7Pk5rbo6MkIR0d4aHg3hqbXJnaXx8dWxrbGtgWVFSUVBjY2JhYWFfP0QqMUhpa3JyZGNtWVFTXXJyZktILSUmOkdZQjgtIxkUHyc8S1NaWjQdLSokFg8jPDs7aHh7b3Jyb29wendyZF1hcGxvb3J2VEtgdHF0eHt3fHhzeG5ZXF1aV1NZYVVSXWBoXWNfUj5JRk9cWFtRQ0M8O0pRSj48MCsqKikpKSwpIwcJAAgnDgo5FSQrLTUuKy4vODo2OTUvLzMwMy0rLRUTEBknNTUYFB0lO0M/VFNUUlQ7HRsgHxcTCgwUCgsXEw4THC0gCgkPFxIDAAcGBwsKFhUkGBIXHRMQCg0SBAkMFBUUIiUgDSQiJyk=' }],
    coast: [
      { w: 10.6, y: [0.7641, 1.1241], v: [0.0177, 0.5708], km: 5, gain: 1.5, water: 0.82,
      top: 'JycnJycnJycoKCgoKCgoKCgoKCkpKSgoKSkpKSkpKSkpKSoqKioqKioqKioqKysrKysrKysrKysrKysrKywsLCwsLCwsLCwtLS0tLS0tLS0tLS4uLi4uLi4uLi4uLi4uLi8vLy8vLy8vLy8vMDAwMDAwMDAwMDAwMC0qJyMZGBcXFxcVEhIREREQEBEREBAQEA8PDw8PDw4ODQwJBgUFBQUEAwMCAgICAgMEBAQFBAQEBAQEBAQDAwMDBAQEBAQEBQUFBQUFBQUFBQYGBQMCAQAAAAAAAAAAAAEAAAAAAAABAQEBAgICAgIDAwICAgICAgICAgICAgICAwMDAwQEBAMDAwMDAwMDAwMEBAUFBgYHBwcICAgHBwYGBgUEBAMDAgICAgICAgIDAwMEBAQEBAQEBAUGBwcICgsLDAwMDAwMDAwMDAwMDAwNDQ8QEBAQERESERERERAQEA8PDw4ODg8PEBEREhISEhISExMUFBQUFBQVFRUVFRQUFBQTExQUFRUWFhYWFhUVFRUWFRUVFRQUFBQTFBcYGBcXFxcWFhYWFRUWFhgaGhsbHB0cHBsbGxsaGhoaGxwdHR8hISEhIiIiIiIiIiIiIiIjIyMjIyMjIyMjJCQjIyMkJCQkJCQkJCQkJCUlJSUlJSUlJSUmJiYmJiYmJiYmJiYmJiYmJyc=' },
      null,
      { w: 9, y: [0.9, 1.22], v: [0.60619, 0.9823], km: 0.1, gain: 1.2,
      top: 'JCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQ=' }],
    desert: [
      { w: 10.6, y: [0.6, 0.9], v: [0.02041, 0.5051], km: 14, gain: 0.62,
      top: 'PT1DRERFRUQ/PT09OTg4ODg4Nzc4ODg4ODc3Nzg4ODk9QUVERERES01NUE9PUFNYWFtZVVRUWHJwb2tkYV9dX2RqbmxsamRdXVxRT0dEQ0dFR0U7OzxFRU1QXVtcS0REQ0NDQ0FBQzs1Q0E9Pzk1MDAwMzMzMzMzMzM0NTU1NzU1NTU1NTU1NTU1NTU1NDQ0NDQzMzQ1NzU1ODk3NDEtLCwqLCozOEdJQT9MY2doVFRUVGdmZmdmZ2tVVVdXamxvb3BwcnJyc3JycnJycnJyb2dkTUxhYWBhY2drb29ubm5vb29vbmxnZ19bWENAPDxAPT9BQ0FBQEBDRFdfYGBgWVdVVVtfX2BkZGBcSUhISUtdSEVgZmpsbGxqZ2BcVVVVUzg4KiQiIiQkJCQkJCUlIiAgHh4eHh4eHiQoKCgoKCgoKCgoKSkpKSosLCwsKioqKR4VEhQVFRQUFRgaNCQkTGRgWF1hZ2hkVFRUVGZmUVRkZ2hjZGpqbG9vb2xnUVBRZ2pucnZ2dnZ2eHp7e3x+fn5+fH5+fn5/f39+f39+foCAgH6CgH9/gIKAgICCfEdERUVHSWFoaFNISElMR0NBQDw3NzQ0NTU1Nzc3Nzc3Nzc4Oz9BQUFHR0tLS0lISUlMTVBRUT09Ozw8P0tMSUhIR0RBQUFDQUFEREREREE/PDw=' },
      { w: 10.6, y: [0.8, 1.12], v: [0.54592, 0.97959], km: 1.5, gain: 0.42,
      top: 'EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAPDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8QEBAQDw8PEBAQEBAPDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8QEBAQDw8PDw8PDxAQDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDQ0NDQ0NDQ0NDQ0NDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDQ0NDQ8PDw8PDw8PDw8PDw8QEA8PDw8PDw8PDw8QEBAPDxAQEBAQEBAQEA8PDw8QEBAQEBAQEBAQEBAQEBAQEA8QEBAQDw8QEBAPDw8PDw8PEBAQEBAQDw8PDw8PDw8NDw8PDw8PDw8NDQ8PDw8NDQ0NDQ0NDQ0NDQ8PDw0NDQ0NDw8PDw8NDQ0NDQ0NDQ0NDQ0NDQ0NDQ0NDQ8PDw8NDQ0NDQ0NDw8PDw8NDQ0NDQ0NDQ8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8PDw8QEBAQEBAQEBA=' },
      null],
    forest: [
      { w: 8.6, y: [0.62, 0.88], v: [0.01254, 0.2163], km: 16, gain: 0.62,
      top: 'DRUVFxcXFxcXFwsJCxcVExERFRUTExEPDQ0NDQ0FBQkLCwsNDQ0NCwsLCwsLDQ0LCwkJCQkLCw0NDw8PDw0NCw0RFRUVFRMRDw8PDxMVExMVFxkZGRcXFxkbHR0dGxsbGxsbGxkbHR0dHxsZGxsbHRsbHR0dGxsbGx0hISMlJSEhISMlJSUlJycnJSUlJystMTMzNjQ0NDQ0NjY0Njg8PD5AREhISEhOTkxKTFBQUFBQUFBQUFBQUFBQUFBSVFRUVFRUVlZYWlpaXF5eXmJiZGZmZmZmZmZmZGRmZmZkZGRkZGRiYGJgYmJiYmBgYGJgYGBgYGBeYF5eYGBgYGBgXl5eXmBgYF5eXmBgYGBgYGBeXmBeXl5eXlxcXFxcXl5eXl5eXl5gYGBgYmZmZmZmZmZnZ2dnZ2dnZ2dnZ2dnZ2lpaWlpaWtpa21tbW1tbXFxcXFxc3V3eXl7e3t7e3t7e3t7e3t7e3t7e3t9fX19f39/f39/f39/f39/f39/f39/gYGBgYGDg4OFhYWHh4eFhYWFhYWFhYWHh4eHh4mJiYmLi4mFg4N/fX17e3l5d3V1c3Vzc3Nzc3Nzc3Nzc3Nzc3Nzc3Nzc3Nzc3Nzc3FtZmZpbWtnZ2dmYlROSEhITk5cWlhaWFhUSkZEQkJMUExMTEhISDwpKx8fHR0hMScnJR0=' },
      { w: 10.6, y: [0.7, 1.06], v: [0.24138, 0.57053], km: 4, gain: 0.62,
      top: 'Fx4fHyYZGBgYGCIgMDk6OTw9PUA9NTU2OTxCRkZHR0dIPz06OTo/Qk1RUlJTV1dTUlJXW1xcXFxcXVxcXFxdXV1dXFxcXFxdXF1dXV1dXV1dXl9hYWJiZGRmaGlqbW5ubm5tbW1sbGxsampqampqampqbGxqamppaWloaGhnZ2dnZmZmZmZmZmZmZmZnZ2ZmZmZkZGRjY2NjYmJiY2NiYmNjY2NiYmJiYl9eXVxbW1lZWVdXV1dXV1VVVVVTVVVVU1JSU1NSUlNTU1NSUlJSUlJRUVFRUk1MTUxMS0tMTEtLS0tKSkpKSktLS0tLTExMTExMTExMTExMS0xMTExMS0tMTExMTExLS0xMTExMTExMTUxMTE1OTU1NTU1NUE5RUFBQUVFRUFBRUVFRUVFRUVFNTUtLS0hHR0hGRUVERERERERBQEBAQEBAQEBAQEBAP0BAPz07PD8/OTk6OTYzMTAwLCsqKysqKioqKispKSYkIh8eHh4fHx8eHh4dGxoaGh0eGxoaGBUVFRUXFxcXFRcXFRUUFRgYFxcVFBUVFxUVFxcXFxcXFBISExMTFBIRDw8RDw0MDA0ODxEREhENCgkKCgwNDQwMCgkJBwcICAgJCgoJCQkJCQkKCgoKCQkJBwMECgkKCgoNDg8PEREODQ8REwgICRMSExMTExIREQo=' },
      { w: 12, y: [0.7, 1.14], v: [0.59561, 0.98746], km: 0.8, gain: 0.75,
      top: 'h3uAfYB5fXqIgHZ5hHyJiYl/i4mCbm+FY1ZkbFRMTVx4gnpjUFJMSkROWDspLUdbUENFMzZNaFpFTkMxGQ8hK0dDPSMZFiQcCwgeNUAvHBwuLh4ZJUU+Ih8mJiEjJSxDQEA/SUZHQCISDBEgLDw8PEwtJio+UmR3Z1VQS09kdJeJho+bZmJeUU1ISVpKPktFTGZvbGlnaF5FPDQsMDFIOB8RGzc5Oj5NbnRzVFM7Oy4oJSA/RGFhRywpGRAMDA0cGRQTOFVfUkxGOTY/QzEtHhUTExINDAgICikgICQVEBIEBQQOREVIS3JwWkY7Pk5rbo6MkIR0d4aHg3hqbXJnaXx8dWxrbGtgWVFSUVBjY2JhYWFfP0QqMUhpa3JyZGNtWVFTXXJyZktILSUmOkdZQjgtIxkUHyc8S1NaWjQdLSokFg8jPDs7aHh7b3Jyb29wendyZF1hcGxvb3J2VEtgdHF0eHt3fHhzeG5ZXF1aV1NZYVVSXWBoXWNfUj5JRk9cWFtRQ0M8O0pRSj48MCsqKikpKSwpIwcJAAgnDgo5FSQrLTUuKy4vODo2OTUvLzMwMy0rLRUTEBknNTUYFB0lO0M/VFNUUlQ7HRsgHxcTCgwUCgsXEw4THC0gCgkPFxIDAAcGBwsKFhUkGBIXHRMQCg0SBAkMFBUUIiUgDSQiJyk=' }],
    city: [
      { w: 9.4, y: [0.68, 0.88], v: [0.01384, 0.20415], km: 14, gain: 0.8,
      top: 'DRQUFxcZFxkXFwsJCxcUFBASFBQUEhIQDQ0NDQ0GBAkLCwsNDQ0NCwsLCwsLDQ0LCwsJCQkLCw0NEBAQEA0NCw0QFBcUFBISEBAQEBIUEhQUFxkZGRcXFxkbHh4eGxsbGxsbGxkbHh4eHhsZGxsbGxsbGx4eGxsbGx4gIiIlJSIiIiIlJSUlJycnJSUlJykuMDMzNTU1NTU1NTc1Nzk8PD5AQ0dHR0dOTkxKTE5OTk5RTlFRUVFRUVFRUVFTVVVVVVVVVVVYWlpaXF9fX2FhZmZmZmZmZmZmY2NmZmZjY2NmY2NhYWFhYWFhYWFfX2FfX19fX19fX19fX19fX19fX19fX19fX19fX19fX19fX19fX19fX19fX1xcXFxcX19fX19fXFxfYWFhYWZmZmZmZmZoaGhoaGhoaGhoaGhmZmpqampqampqamxsbGxsbHFxcXFxc3Z2eHp6enp6fXp6enp6fXp6enp9fX19fX1/f39/f39/f39/f39/f39/f39/f4GBgYGBhISEhIaGhoaGhoaGhoaGhoaGhoaIiIiIiIiLi4iGhIF/f316enp4eHZ2c3Nzc3Nzc3Nzc3Nzc3Nzc3Nzc3Nzc3Nzc3Nzc3FsZmZobGxoaGhmYVNOSkdHTk5cWlhaWFhTTEVDQ0NMUUxMTEdKRzwpKR4eHh4gMCcnJRs=' },
      { w: 10.6, y: [0.52, 1.05], v: [0.23183, 0.76817], km: 1.6, gain: 0.45,
      top: 'amlpamtsbW5ubW1tbWlpa2ppampwb2BgaWJhYF9sbWFgY2NjYmJbXFpaWmBvW1paZFpaWlpaWVpaWlpaWlpaWlpaWlpaWlpaWlpaWlpaWlppWFtaWlpaWlVaVlZlZWVlWmBOTlJSUlNTUk5OVVVUVFRTU1dXV1ZXWlJSUVNQT09TU1JORUhISEhFTUlJSVZWUEVAQEFBT01ORkBCQkJCQkJCQj8/QUJAQERLS0pKUVBAO0E7Ozw/P0FBQkBAIA8KESAgICAgIzo5OTk5OTk5OTk5OTk5OTk5MzAyPDgrICIrO05CQkZFQ0VDQ0dFRUNDMzMxOzY2Pj46Li4uNzUyMjM1OzIsKzMxMSMXFhweHxYWFRUbHh4eHh4dHR0dHRsaGgAAAAAAAAAAAAAADg4PDw8QCwsQExgwMDAxMTEyMjMzMzMzNCslIiUpLzxCPEFCRUVFRUVGRjw+Pj5BLB0qQEhDQ0M9RENDQkFGSkpHRx4VGRcVGRUXFgAAAAAAAAAAACEhIiIiIiMjJCQDAAAAAAAAAwMjIyIiIBolJCcoKzI5PEpCS0VHWExLS0tLTUxMTEtLS0tLS0tVWFpYWFpYWFlaVFNTWFRTUU9RVFRTU1NOTlFOUFBQUU9OVVpWVVZWVlJQUFFTWFpaWlpaWlpaWlpaWlpaWlpaWlplWlpcamo=' },
      { w: 8, y: [0.94, 1.12], v: [0.79585, 0.98616], km: 0.3, gain: 0.7,
      top: 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAQCBAAAAAAAAAAAAAAAAAAAAAAAAAAGAAAAAAAAAAAAAAAAAAAAAAAAAAQAAAAAAAACBAYEBAAAAAAAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=' }],
    swamp: [
      { w: 8.6, y: [0.655, 1.08], v: [0.01852, 0.59722], km: 1, gain: 0.75, water: 0.83,
      top: 'OTk6OTk5OTk6Ojk4Nzg4OTk4Nzk7Ozs3Ozs6OTo6Ozs6Ojk6Ojo7Ozo6OTk4Nzk5ODg5OTo6PDs7PDw8PCQ5Ozo6OTk5OTk4NzU1NTY4OTY2NjU0NDU1NTU4ODg5OTk4Ojo4ODk5OTc2Njc4Nzc4OAUHExoiJhcUFzU1Nzg4OTk5Nzk3Nzc3NywxNzUxMTMxNDQ1NjY2ODY2NTU3Nzg5MDU0NTU2Njc2NjY1NzU2NjY5OTg2OTg5Ojo3Njg5OTo5ODc3Nzk4OTk5KCksPTo6OzovJjk5ODk5Fjg6Ojo6Ojo5NDs8Ojo6Ojk1OTk4ODg2ODk6DA0GBg4iOzo6Ojo7Ojk6Oz07Ozo5PD08Oy0QAgI7OxsbNi8DAwMDAyspOTk6OTg2Njg5OTUaEhMZMzo5PD08BgYGDBQnIDw8OjE7Ojo4Ozk5Oi47Ozo7PDY0NzY2Ni43OTo2NDQ1JAQENjU1NDQ1NTQ1ODU1NTQvLzU1NjYSBgUnNjY2NjU1NTY3KigoMTY1Nzc2Mx0BASEmNDQ1Ljc3NwEPLzMuNycjIzA6OjoqMykoKSkmJjk7PD06Bhs+PT08OzomHBYXOjE8ODs6OyUXBwg7HQkJCgoKOTo7Ozs2Ny8xNg4CAjo6Ojs7Ojo0Mzk5ODc6Ojo6Ojs7NzY3OTs7Ojk6Ojk5ODk5Ojs7Ojo=' },
      null,
      { w: 7, y: [0.88, 1.1], v: [0.63426, 0.98148], km: 0.12, gain: 0.42,
      top: 'CwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCw0LCwsNDQsLCwsLCwsLCwsLCw0NDQsNCwsLCwsLCwsLCwsLCwsNCwsLCwsLCwsLCwsLCwsLCwsLCwsLDQsNDQsLCwsLDQ0NCwsLCwsNDQsLCwsLCwsLDQsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsNCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCwsLCws=' }]
  };
  var KINDS = Object.keys(LANDS);
  function landOf(st) { var l = st && st.land; return KINDS.indexOf(l) >= 0 ? l : 'mountains'; }
  /* Every land has an autumn and a winter too: the same hills, trees and roofs in the same places, repainted. */
  function pictureOf(st) { var s = st && st.season; return 'land_' + landOf(st) + (s === 'autumn' || s === 'winter' ? '_' + s : ''); }
  function hashN(n) { var x = Math.sin(n * 127.1 + 311.7) * 43758.5453; return x - Math.floor(x); }
  KINDS.forEach(function (k) {
    LANDS[k].forEach(function (l) {
      if (!l) return;
      var s = window.atob ? window.atob(l.top) : '', n = s.length, t = new Float32Array(Math.max(n, 2));
      for (var i = 0; i < n; i++) t[i] = s.charCodeAt(i) / 255;
      l.top = t;
      /* The ground under the ridge's trees and towers: the ridge smoothed by its lowest neighbours, a little lower. */
      var g = new Float32Array(t.length), R = 9;
      for (i = 0; i < t.length; i++) { var m = 0; for (var d = -R; d <= R; d++) m = Math.max(m, t[mod(i + d, t.length)]); g[i] = m; }
      l.ground = g.map(function (v, j) { var a = 0; for (var d = -R; d <= R; d++) a += g[mod(j + d, g.length)]; return a / (2 * R + 1); });
    });
  });
  /* Where a range's picture lies along the pane. One picture is wider than the pane it is made for, so no part of it
     shows twice; the campaign's seed picks which stretch, and which way round. A wider pane stretches it. h: the height
     the pane rests at, so a folding pane doesn't slide its land. */
  function layOf(l, i, W, h, seed) {
    var st = clamp(W / h / (l.w * .99), 1, 1.7), span = W / (l.w * h * st), r = hashN(seed * 13.1 + i * 7.7 + 2), flip = hashN(seed * 5.3 + i * 3.1) > .5;
    var off = r * Math.max(0, 1 - span), k = 1 / (l.w * h * st);
    return flip ? { k: -k, off: 1 - off } : { k: k, off: off };
  }
  var CUR = { land: 'mountains', pic: 'land_mountains', seed: 1, rest: 0 };
  function rest(H) { return CUR.rest > H ? CUR.rest : H; }
  function lineAt(l, i, arr, x, W, H) {
    var q = layOf(l, i, W, rest(H), CUR.seed), u = mod(x * q.k + q.off, 2); if (u > 1) u = 2 - u;
    var f = u * (arr.length - 1), a = Math.min(arr.length - 2, Math.floor(f)), t = f - a;
    return (l.y[0] + (arr[a] * (1 - t) + arr[a + 1] * t) * (l.y[1] - l.y[0])) * H;
  }
  /* Ridge i's line at x: 0 the far range, 1 the middle one, 2 the near one, 3 the ground at our feet. A land with fewer
     ranges lends the next. bare: the ground under the trees. */
  function ridgeAt(i, x, W, H, bare) {
    if (i > 2) return H * 1.02;
    var L = LANDS[CUR.land], n = i === 0 ? 0 : i === 1 ? (L[1] ? 1 : 2) : (L[2] ? 2 : 1), l = L[n];
    var y = lineAt(l, n, l.top, x, W, H);
    return bare ? Math.max(y, lineAt(l, n, l.ground, x, W, H) + H * .012) : y;
  }
  /* The tips of the near range's trees that stand clear of the foreground, left to right. */
  var CROWNS = [];
  function crowns(W, H) {
    var key = [CUR.land, CUR.seed, W.toFixed(1), H.toFixed(1), rest(H)].join('|');
    for (var c = 0; c < CROWNS.length; c++) if (CROWNS[c].key === key) return CROWNS[c].pts;
    var pts = [], step = Math.max(.5, W / 2000);
    for (var x = step; x < W - step; x += step) {
      var y = ridgeAt(2, x, W, H);
      if (y < ridgeAt(2, x - step, W, H) && y <= ridgeAt(2, x + step, W, H) && y < H * .97 && ridgeAt(2, x, W, H, true) - y > 1) pts.push([x, y]);
    }
    /* A land with no trees near by still has high points: a few along its ridge. */
    if (!pts.length) for (var n = 0; n < 9; n++) { x = (n + .3 + .4 * hashN(n + 3.7)) * W / 9; pts.push([x, ridgeAt(LANDS[CUR.land][1] ? 1 : 0, x, W, H)]); }
    CROWNS.unshift({ key: key, pts: pts }); if (CROWNS.length > 4) CROWNS.pop();
    return pts;
  }
  if (FX) { FX.ridgeAt = ridgeAt; FX.crowns = crowns; }

  /* ── Pictures. Each is asked for the first time a sky needs it; the painter says how large it must be. grey: one channel
     is enough. wrap: r repeats across, m repeats mirrored, c is one picture. V names this set of pictures, so a browser may
     keep them for good (test/js/sky_land.test.mjs says when it is out of date). ── */
  var V = '980aa28939', BASE = (function () {
    var s = document.currentScript && document.currentScript.src;
    /* Beside this script wherever it is served from: Chronicle's widgets folder, or a copy kept by the Foundry module. */
    return s ? s.replace(/[?#].*$/, '').replace(/[^\/]*$/, '') + 'sky_tex/' : '/static/js/widgets/sky_tex/';
  })();
  function kindOf(name) { return /^land_/.test(name) ? { wrap: 'm' } : name === 'milky' ? { wrap: 'r' } : /^sky_/.test(name) ? { wrap: 'r', grey: 1 } : { wrap: 'c', grey: name === 'fx_corona' || name === 'fx_bleed' }; }
  function urlOf(name) { return BASE + name + '.webp?v=' + V; }

  /* ── The light of the moment, in linear light, already exposed: the eye adapts most, not all, of the way to the
     light, so a dusk sky stays darker than noon. ── */
  function lum(c) { return .2126 * c[0] + .7152 * c[1] + .0722 * c[2]; }
  function mul(c, k) { return [c[0] * k, c[1] * k, c[2] * k]; }
  function ratio(a, b) { return [0, 1, 2].map(function (i) { return clamp(a[i] / Math.max(b[i], 1e-4), 0, 2.5); }); }
  /* The weather's own colour (a fantasy sky's tint, the grey of cloud) carried onto the physical sky as a ratio per
     height: the palette for this weather over the palette for a clear sky at the same hour. Cloud's veil only dims; a
     weather's own sky colour carries its hue. */
  function tints(st) {
    var P0 = PAL.sample(PAL.PAINTED, st.altEff, st.eve != null ? st.eve : 1), P = st.P, lk = st.look, holy = share(st, 'divine');
    var hueK = lk && lk.sky ? clamp(lk.sky[1] * 1.6, 0, 1) * (1 - holy) : 0, lmax = holy > .3 ? 1.1 : 2.5;
    function one(a, b) { var r = ratio(a, b), l = clamp(lum(a) / Math.max(lum(b), 1e-4), 0, lmax); return r.map(function (v) { return l + (v - l) * hueK; }); }
    return { z: one(P.zen, P0.zen), m: one(P.mid, P0.mid), h: one(P.hor, P0.hor) };
  }
  /* How much of the look comes from one effect: 1 when it is there in full. */
  function share(st, id) { return clamp((st.look && st.look.mix && st.look.mix['fx:' + id]) || 0, 0, 1); }
  var SVC = { key: '', sv: null };
  function skyFor(alt) {
    var key = (Math.round(alt * 10) / 10).toFixed(1);
    if (SVC.key !== key) { SVC = { key: key, sv: ATM.skyView(Math.round(alt * 10) / 10) }; }
    return SVC;
  }
  function moonHex(M) { var c = M.spec && M.spec.color; return /^#[0-9a-fA-F]{6}$/.test(c || '') ? c : '#d9e1ec'; }

  /* What every layer reads (head.glsl), and what only the baked sky and the camera read. */
  function light(st) {
    var L = st.L, W = st.W, H = st.H, wx = st.wx, lk = st.look, U = {};
    var alt = st.altSun != null ? st.altSun : st.altEff;
    /* An eclipse or a black sun darkens the day as if the sun had set: the table follows the darkened sky's height. */
    var altSky = Math.min(alt, st.altEff), S = skyFor(clamp(altSky, -18, 90)), sv = S.sv;
    var La = lum(sv.avg), expo = .2 / Math.pow(La + 2e-4, .84), night = smooth01(-2.5, -11, altSky), hue = st.sunHue ? st.sunHue.mul : [1, 1, 1];
    var sunVis = (1 - wx.cloud * .9) * (1 - wx.fog * .6) * (1 - wx.dark * .5) * (1 - clamp(wx.rain, 0, 1) * .7) * (1 - (lk ? lk.sun.dim * .7 : 0));
    var tint = lk && lk.sun.tint ? PAL.hexLin(lk.sun.tint) : null, tk = tint ? .6 * (lk.sun.tk != null ? lk.sun.tk : 1) : 0, tl = tint ? Math.max.apply(null, tint) : 1;
    function sunC(v, i) { return v * expo * hue[i] * (tint ? 1 + (tint[i] / tl - 1) * tk : 1); }
    U.uP = [W, H, L.hor, L.top]; U.uT = st.t % 3600;
    U.uSunDir = [((st.sp.x / W) - .5) * 270 * D2R, alt * D2R, expo, night];
    U.uSunL = sv.sun.map(sunC).map(function (v) { return v * sunVis; });
    /* Light through cloud has lost the sky's blue. */
    var al = lum(sv.avg), ag = .85 * smooth01(.4, .95, wx.cloud);
    U.uSkyAmb = sv.avg.map(function (v) { return (v + (al - v) * ag) * expo * (1 - wx.cloud * .35 - wx.dark * .4) + .0016 * night; });
    /* At cloud height the sun lingers after the ground has lost it; an eclipse takes it from both. */
    U.uSunHi = ATM.trans(2.5, Math.sin((st.ecl || st.blackSun ? altSky : alt) * D2R), [0, 0, 0]).map(function (v, i) { return sunC(v * 20 / Math.PI, i) * (1 - wx.cloud * .45) * (1 - wx.dark * .5) * (1 - (lk ? lk.sun.dim * .6 : 0)); });
    /* Moonlight on land and cloud: the brightest moon up, its colour, how lit; night exposure makes it count. */
    var best = null, B = st.bloodMoon, bloodK = B ? clamp(B.k, 0, 1) * smooth01(-3, 8, B.M.m.alt / D2R) * smooth01(.2, .7, st.dark) : 0;
    st.moons.forEach(function (M) { if (M.up && M.m.alt > 0) { var s = M.m.lit * (M.mo.size || 1) * smooth01(0, 10, M.m.alt / D2R) * (1 - (M.shadowCover || 0) * .85); if (!best || s > best.s) best = { s: s, M: M }; } });
    var mc = best ? PAL.mixLin(PAL.hexLin(moonHex(best.M)), PAL.hexLin('#ff5a4a'), best.M.blood ? bloodK : 0) : [0, 0, 0], ml = lum(mc) || 1, mk = best ? best.s * night * (1 - wx.cloud * .6) : 0;
    U.uMoonL = mc.map(function (v) { return (.55 + .45 * v / ml) * mk * .1; });
    U.uMoonD = B && bloodK > 0 ? [B.M.x, B.M.y, mk, bloodK] : best ? [best.M.x, best.M.y, mk, 0] : [0, 0, 0, 0];
    U.uWx = [wx.cloud, wx.dark, wx.fog, wx.wind];
    U.uSun = [st.sp.x, st.sp.y, st.R * .95, alt];
    U.uFlash = [0, 0, 0, 0]; U.uFire = [0, 0, 0, 1]; U.uFireC = [1, .3, .06];
    var T = tints(st), P = st.P;
    U.sky = { key: S.key, view: sv };
    U.bake = { uTintZ: T.z, uTintM: T.m, uTintH: T.h, uZen: P.zen, uMid: P.mid, uHor: P.hor, uNight: [st.dark, smooth01(-8, -1, st.altEff) * (1 - smooth01(4, 10, st.altEff)), wx.storm, smooth01(.8, 1, st.eclSky || 0)],
      uBlood: B ? [B.M.x, B.M.y, bloodK, 0] : [0, 0, 0, 0], uVoid: [0, 0, 0, 0] };
    /* The camera. The grade lowers the exposure and pulls colour toward steel; a low sun keeps more of its colour, so
       golden hour and the afterglow read warm even in the grim grade. */
    var gold = smooth01(-10, -1, altSky) * (1 - smooth01(6, 16, altSky)) * (1 - wx.cloud * .7), keep = (.62 + .3 * Math.max(gold, .75 * U.uMoonD[3], best && best.M.warm && best.M.warm[2] ? night : 0)) * (1 - (lk ? lk.grey * .8 : 0));
    var wk = lk && lk.sky, wh = [1, 1, 1], wa = 0;
    if (wk) {
      /* A weather with a colour of its own lends it to the whole picture; a grey one lends nothing. How coloured it is,
         is judged as the eye sees it (sRGB), not in linear light, which exaggerates it. */
      var n = parseInt(wk[0].slice(1), 16), sr = [(n >> 16) & 255, (n >> 8) & 255, n & 255], mx = Math.max.apply(null, sr), mn = Math.min.apply(null, sr);
      var c = PAL.hexLin(wk[0]), cl = lum(c) || 1e-3;
      wh = c.map(function (v) { return 1 + (clamp(v / cl, 0, 3) - 1) * .75; });
      wa = clamp(wk[1] * 1.1, 0, .5) * smooth01(.12, .4, mx > 0 ? (mx - mn) / mx : 0) * (1 - share(st, 'divine'));
    }
    var ringed = st.eclMoon && st.eclMoon.type === 'annular' ? smooth01(.3, .72, st.ecl || 0) : 0;
    U.post = { uGr: [keep, .92 * (1 - .6 * ringed) * (lk ? .35 + .65 * lk.light : 1), .55 * (1 - .6 * gold), night], uHue: [wh[0], wh[1], wh[2], wa] };
    return U;
  }

  /* ── The layers. A layer is {p: program, t: picture, q: rectangle in CSS px, u: its uniforms}; sprites carry s, sixteen
     numbers each (sprite.vert). ── */
  /* Each sheet's cells, across and down, and its first and how many for each thing on it. */
  var SHEET = { fx_smoke: [4, 1], fx_lens: [5, 1], fx_funnel: [4, 1], fx_bolts: [8, 1], fx_comet: [1, 1], fx_rift: [1, 1], fx_ghosts: [8, 1], fx_bits: [8, 4], fx_levi: [1, 1], fx_volcano: [1, 1], fx_bleed: [5, 1], sigils: [4, 3], fx_blades: [6, 1], fx_shoal: [2, 1] };
  var BITS = { leaf: [0, 4], petal: [4, 4], feather: [8, 4], wing: [12, 4], shard: [16, 4], ash: [20, 4], debris: [20, 4], lantern: [24, 2], fluff: [28, 2], locust: [30, 2] };
  var h = function (i, k) { return FX.hash(i, k); };
  /* How much darker than the air's own range a colour is: the range keeps the built-in weathers soft, but black sand
     picked by an owner has to come out dark. */
  function below(c, night) { return Math.max(.1, Math.pow(Math.min(1, window.SkyLooks.okOf(c).L / (.62 - .22 * night)), 3)); }
  function lit(c, role, st) { return window.SkyLooks.lit(c, role, st.sl); }

  function layers(st) {
    use(st);
    var U = light(st), L = st.L, W = st.W, H = st.H, t = st.t, wx = st.wx, lk = st.look || window.SkyLooks.blank(), mix = lk.mix || {}, sc = clamp(H / 150, .65, 1.6), rh = rest(H);
    var night = U.uSunDir[3], dark = smooth01(.25, .75, st.dark), out = [], hor = L.hor, seed = CUR.seed, LAND = LANDS[CUR.land];
    var blood = U.uMoonD[3];
    var laps = 1 / (13.1 * rh * Math.max(1, W / rh / 12.6)), run = st.run || { s: t, g: wx.wind * t, c: (.25 + wx.wind) * t, f: t * (1 + 1.6 * wx.wind), d: t * .3, side: 1 }, side = run.side;
    function yOf(v) { return hor - v * (hor - L.top); }
    function m(k) { return mix[k] || 0; }
    function push(list, op) { list.push(op); return op; }

    /* A lap of plate. o: k strength, key, band [top, bottom] px, speed (laps a second), or for what the wind carries blow
       [laps a second in a breeze, laps a second more in this wind], tint and how much, own light, add
       (1 adds light, 0 covers), haze, sun, win [centre, half width] px, soft [top, bottom], mode, sd its place on the lap. */
    function plate(list, name, o) {
      if (o.k <= .004) return null;
      var top = o.band ? o.band[0] : 0, bot = o.band ? o.band[1] : hor, c = o.c || [1, 1, 1], c2 = o.c2 || c, w = o.win;
      var y0 = Math.max(0, top), y1 = Math.min(H, bot); if (y1 <= y0) return null;
      return push(list, { p: 'plate', t: name, ramp: 1, q: w ? [Math.max(0, w[0] - w[1] * 2.2), y0, Math.min(W, w[0] + w[1] * 2.2), y1] : [0, y0, W, y1], u: {
        uPl: [laps * (o.wide ? 1 / o.wide : 1), mod((o.sd || 0) + seed * .37 + (o.speed != null ? t * o.speed : -run.s * (o.blow ? o.blow[0] : .0002) - run.c * (o.blow ? o.blow[1] : .0005)), 1), bot - top, top],
        uPm: [o.key ? o.key[0] : .03, o.key ? o.key[1] : .4, clamp(o.k, 0, 1.5), o.mode || 0], uPt: [c[0], c[1], c[2], o.tint || 0], uPt2: c2,
        uPg: [o.own || 0, o.add || 0, o.haze != null ? o.haze : .55, o.sun != null ? o.sun : 1], uPw: [w ? w[0] : 0, w ? w[1] : 0, o.soft ? o.soft[0] : .001, o.soft ? o.soft[1] : .001], uBl: o.blur || 0,
        uNl: st.P.clit, uNs: st.P.cshade } });
    }
    /* Sprites, gathered by picture so each sheet is one draw. */
    function Sprites(prog, u) {
      var by = {}, order = [];
      return {
        add: function (tex, x, y, hw, hh, rot, kind, add, own, uv, c, a) {
          if (!(a > .002) || x + hw + hh < 0 || x - hw - hh > W || y + hw + hh < 0 || y - hw - hh > H) return;
          var key = tex || '', s = by[key]; if (!s) { s = by[key] = []; order.push(key); }
          s.push(x, y, hw, hh, rot, kind, add, own, uv[0], uv[1], uv[2], uv[3], c[0], c[1], c[2], a);
        },
        into: function (list) { order.forEach(function (key) { list.push({ p: prog || 'sprite', t: key || null, s: by[key], u: u }); }); }
      };
    }
    var NOUV = [0, 0, 1, 1];
    function cell(sheet, i, flip) {
      var g = SHEET[sheet], x = i % g[0], y = Math.floor(i / g[0]), e = .004;
      var u0 = (x + e) / g[0], u1 = (x + 1 - e) / g[0];
      return flip ? [u1, (y + e) / g[1], u0, (y + 1 - e) / g[1]] : [u0, (y + e) / g[1], u1, (y + 1 - e) / g[1]];
    }
    function glow(S, x, y, r, c, a, ry) { S.add('', x, y, r, ry || r, 0, 1, 1, 0, NOUV, c, a); }
    /* A line of light from a to b, its head at b. */
    function streak(S, ax, ay, bx, by, w, c, a) { S.add('', (ax + bx) / 2, (ay + by) / 2, Math.hypot(bx - ax, by - ay) / 2, w, Math.atan2(by - ay, bx - ax), 2, 1, 0, NOUV, c, a); }
    var sky = Sprites(), far = Sprites(), mid = Sprites(), near = Sprites();
    /* What a wonder puts among them: behind the land, on its far slopes, before the near range, before everything. */
    var WON = { sky: [], far: [], over: [], mid: [], near: [], front: [] };
    function wonder(depth, list) { list.into ? list.into(WON[depth]) : WON[depth].push(list); }

    /* ── Fires on the land: their light reaches the smoke, the cloud and the ground round them. ── */
    var FLAME = [];
    lk.parts.forEach(function (p) {
      if (p.p === 'ember' && (p.fx === 'witchfire' || p.fx === 'firestorm' || p.fx === 'horizon-fire')) FLAME.push({ fx: p.fx, k: clamp(p.a, 0, 1), c: lit(p.c, 'glow', st), c2: lit(p.c2, 'glow', st) });
    });
    function fire(x, y, k, spread, c) { if (k > U.uFire[2]) { U.uFire = [x, y, k, spread]; U.uFireC = mul(c, 1 / Math.max(.05, Math.max.apply(null, c))); } }
    FLAME.forEach(function (F) {
      if (F.fx === 'firestorm') { U.fireLand = .5; fire(W * .5, hor, .9 * F.k * (.45 + .55 * dark), Math.max(W * .5, H * 2), PAL.mixLin(F.c, F.c2, .3)); }
      else if (F.fx === 'witchfire') fire(W * .5, hor + H * .06, .22 * F.k * (.3 + .7 * dark), Math.max(W * .5, H * 2), F.c);
      else fire(W * .34, hor, 1.2 * F.k * (.35 + .65 * dark), H * 1.5, F.c);
    });

    /* ── Lightning: only the bolt and the cloud round it light up. ── */
    var storm = Math.max(wx.storm, lk.flash.lightning) * (st.motion != null ? st.motion * st.motion : 1), fl = storm > .3 && !st.rm ? flashAt(t) : { s: 0 };
    if (fl.s > .01) {
      U.uFlash = [fl.x * W, H * .3, clamp(fl.s, 0, 1.4) * storm, 0];
      if (fl.strike.bolt && fl.u < .45) {
        var bi = Math.floor(fl.strike.shape * 8), by = H * .88, bt = H * (.05 + .12 * hashN(fl.strike.shape * 91)), bh = (by - bt) / 2;
        far.add('fx_bolts', fl.x * W, bt + bh, bh * .56, bh, 0, 0, 1, 0, cell('fx_bolts', bi, fl.strike.shape * 57 % 1 > .5), [2.6, 2.9, 3.6], clamp(fl.s, 0, 1.2) * storm);
        glow(far, fl.x * W, by, H * .3, [.5, .6, 1], .5 * clamp(fl.s, 0, 1) * storm, H * .1);
      }
    }

    /* ── Behind everything: the sky, its stars, curtains of light, comets and falling stars. ── */
    var starVis = smooth01(-3, -13, st.altEff) * Math.pow(1 - clamp(wx.fog, 0, 1), 2) * lk.stars * (1 + .45 * st.darkNight) * (1 - .6 * wx.dark);
    var stars = [starVis, mod(st.sidereal + (st.cam || 0), 360), (.75 + .8 * st.darkNight) * .75 * (1 - .8 * blood), 1];
    out.push({ p: 'sky', t: starVis > .01 ? 'milky' : null, optional: 1, q: [0, 0, W, H], u: { uStars: stars } });
    if (starVis > .01) out.push({ p: 'star', stars: 1, u: { uStars: stars, uStill: st.rm ? 0 : 1 } });
    st.aur.slice().sort(function (a, b) { return b.k - a.k; }).slice(0, 3).forEach(function (A, i) {
      var az = mod((A.az || 0) - (st.cam || 0) + 180, 360) - 180, hw = (A.span || 90) / 270 * W * .62, day = 1 - dark;
      var c0 = auroraLin(A.c0, false), c1 = auroraLin(A.c1, true);
      plate(out, 'sky_aurora', { k: clamp(A.k, 0, 1.2) * (1 - wx.cloud * .55) * (1 - .55 * day), key: [.02, .5], band: [yOf(1.12), yOf(Math.max(-.02, (A.base || .1) - .1))], c: c0, c2: c1, tint: 1, own: 1.1 * (1 - .6 * day), add: 1, haze: 0, sun: 0,
        win: [(az / 270 + .5) * W, hw], soft: [.35, .12], mode: 2, speed: .0009, sd: hashN((A.seed || 0) + i * 3.3) });
    });
    (st.comets || []).forEach(function (C) {
      var o = window.SkyLooks.okOf(C.c), c = window.SkyLooks.okLin(.9, Math.min(.12, o.C), o.h), s = C.len / 540, a = C.ang - .33, ca = Math.cos(a), sa = Math.sin(a), dx = .4 * 640 * s, dy = .195 * 356 * s;
      var w = Math.sqrt(C.w || 1);
      var ck0 = clamp(C.k, 0, 1.2), br = st.rm ? 1 : 1 + .07 * Math.sin(t * TAU / 9.4) + .04 * Math.sin(t * TAU / 3.7 + 1);
      sky.add('fx_comet', C.x + ca * dx - sa * dy, C.y + sa * dx + ca * dy, 320 * s, 178 * s, a, 0, 1, 0, NOUV, mul(c, 1.9 * w * (2 - br)), ck0);
      glow(sky, C.x, C.y, H * .1 * w * br, mul(c, 1.2), .55 * ck0 * br);
      /* The tail streams: brighter knots and grains of dust leave the head and thin out along it. */
      if (!st.rm) {
        var ux = Math.cos(C.ang), uy = Math.sin(C.ang);
        for (var kn = 0; kn < 3; kn++) { var ku = mod(t / 21 + kn / 3, 1), kr = C.len * (.05 + .1 * ku); sky.add('', C.x + ux * C.len * ku * .8, C.y + uy * C.len * ku * .8, kr * 2.2, kr * .7, C.ang, 1, 1, 0, NOUV, c, .16 * ck0 * smooth01(0, .12, ku) * (1 - ku) * (1 - ku)); }
        for (var dg = 0; dg < 22; dg++) {
          var du = mod(t / (11 + 9 * h(dg, 71)) + h(dg, 72), 1), off = (h(dg, 73) - .5) * C.len * .22 * du, tw = .6 + .4 * Math.sin(t * (1.3 + h(dg, 74)) + dg);
          glow(sky, C.x + ux * C.len * du * .75 - uy * off, C.y + uy * C.len * du * .75 + ux * off, H * .011, mul(c, 1.5), .5 * ck0 * tw * smooth01(0, .06, du) * (1 - du));
        }
      }
    });
    st.met.forEach(function (q) {
      var k = q[7], c = [q[4], q[5], q[6]];
      if (k < 0) { S0(q, H * .02, c, -k * .5); return; }
      streak(sky, q[2], q[3], q[0], q[1], H * .011 * (.6 + .5 * k), mul(c, 1.6), clamp(k, 0, 1.6));
      if (k > 1) glow(sky, q[0], q[1], H * .13, c, .5 * clamp(k - .8, 0, 1.5));
    });
    /* The train a bright one leaves: a line of glowing air that widens and dims. */
    function S0(q, w, c, a) { sky.add('', (q[0] + q[2]) / 2, (q[1] + q[3]) / 2, Math.hypot(q[0] - q[2], q[1] - q[3]) * .62, w, Math.atan2(q[1] - q[3], q[0] - q[2]), 1, 1, 0, NOUV, c, a); }
    sky.into(out);

    /* ── The sun and the moons. ── */
    var sunAlt = U.uSun[3], ecl = st.ecl || 0, bk = st.blackSun || 0, E = st.eclMoon, voidK = Math.max(lk.sun['void'], bk);
    var sunVis = (1 - wx.fog * .5) * (1 - wx.dark * .5) * (1 - clamp(wx.rain, 0, 1) * .8) * (1 - lk.sun.dim * .8) * smooth01(-4, .5, sunAlt);
    /* A blood moon bleeds from three places on its lower face. Each keeps its place on the moon and never runs dry: as one
       painted thread of ink sinks and comes apart over the near ground, the next is already welling up behind it. */
    function bleed(M, k) {
      var y0 = M.y + M.r * .3, drop = H * .9 - y0, tb = st.rm ? 31 : t; if (drop < H * .1 || k < .02) return;
      for (var n = 0; n < 6; n++) {
        var w = n % 3, per = 20 + 5 * w, v = tb / per + w * .37 + (n > 2 ? .5 : 0), c = Math.floor(v), u = v - c, r = function (j) { return h(n * 13 + c, 80 + j); };
        var wide = M.r * [.4, .55, .36][w] * (.85 + .4 * u), sink = 1 - Math.pow(1 - u, 1.8), tip = y0 + drop * (.65 + .35 * r(2)) * [.8, 1, .7][w] * sink, tall = Math.min(drop * 1.2, wide * 9) * (.8 + .25 * sink) / 2;
        mid.add('fx_bleed', M.x + M.r * [-.52, .06, .56][w], tip - tall, wide, tall, 0, 10, 0, u, cell('fx_bleed', Math.floor(r(4) * 5) % 5, r(5) > .5), [M.r, 0, 0], k);
      }
    }
    var hole = null;
    if (sunVis > .01) {
      var tot = ecl > .985 ? smooth01(.985, 1, ecl) : 0;
      hole = { p: 'sun', t: tot > 0 || voidK > .01 ? 'fx_corona' : null, optional: 1, q: [st.sp.x - H * 1.6, 0, st.sp.x + H * 1.6, H], u: { uSunK: [sunVis, ecl, bk > 0 ? Math.max(tot, .85 * bk) : tot, voidK], uSunS: [st.sunStyle === 'rimmed' ? 1 : 0, 1, .97 * Math.max(smooth01(.4, .72, wx.cloud), smooth01(.15, .4, wx.dark), .8 * smooth01(.5, .9, wx.fog)), 0],
        uStar: st.sunHue ? st.sunHue.mul : [1, 1, 1], uEcl: E ? [E.x, E.y, E.r, 1] : [0, 0, 1, 0] } };
      /* A black sun is a hole in everything, cloud too. */
      if (voidK < .4) { out.push(hole); hole = null; }
    }
    /* Meeting moons share one halo behind them, strongest when they touch. */
    var cj = st.moons.filter(function (M) { return M.conj && M.up && M.m.alt > 0; }).sort(function (a, b) { return a.x - b.x; }), veil = clamp((1 - wx.cloud * .85) * (1 - wx.fog * .6), .15, 1), meet = [], halo = Sprites();
    for (var mi = 0; mi + 1 < cj.length; mi++) {
      var mA = cj[mi], mB = cj[mi + 1], md = Math.hypot(mB.x - mA.x, mB.y - mA.y), mk = clamp(mA.conj, 0, 1) * veil * (1 - smooth01(1, 2.4, md / (mA.r + mB.r)));
      if (mk <= .01) continue;
      var mc = PAL.mixLin(PAL.hexLin(moonHex(mA)), PAL.hexLin(moonHex(mB)), .5), mr = Math.max(mA.r, mB.r);
      var pair = { A: mA, B: mB, d: md, x: (mA.x + mB.x) / 2, y: (mA.y + mB.y) / 2, c: mc, k: mk, r: mr, br: st.rm ? 1 : .9 + .1 * Math.sin(t * TAU / 7.2) }; meet.push(pair);
      glow(halo, pair.x, pair.y, mr * 6.5, mc, .6 * mk * pair.br, mr * 5.5); glow(halo, pair.x, pair.y, mr * 3.4 + md * .5, mul(mc, 1.3), .7 * mk * pair.br);
    }
    halo.into(out);
    st.moons.forEach(function (M) {
      if (!M.up || (E && M.x === E.x && M.y === E.y)) return;
      var tl = PAL.hexLin(moonHex(M)), low = smooth01(-4, 1, M.m.alt / D2R), sh = M.i >= 0 && st.shadows ? st.shadows[M.i] : null;
      /* Beside a blood moon the other moons hang dimmed, as if in the same shadow. */
      /* Low down, a moon's light crosses more air and reddens, its lower limb most; a night's own colour comes over that. */
      var red = 1 - smooth01(0, 16, M.m.alt / D2R), air = PAL.mixLin([1, 1, 1], [1, .66, .36], .8 * red);
      if (M.warm) air = PAL.mixLin(air, PAL.hexLin(M.warm[0]), clamp(M.warm[1] * 1.25, 0, 1));
      var reach = M.r + H * (.5 + .75 * M.m.lit) * low;
      out.push({ p: 'moon', moon: M, q: [M.x - reach, Math.max(0, M.y - reach), M.x + reach, Math.min(H, M.y + reach)], u: { uM: [M.x, M.y, M.r, M.rot], uMc: tl, uMt: [air[0], air[1], air[2], .5 * red], uMe: sh || [0, 0, H, M.blood ? 0 : U.uMoonD[3]],
        uMk: [M.m.lit * (1 - (M.shadowCover || 0) * .85), M.blood ? (M.bloodK != null ? M.bloodK : 1) : 0, (1 + wx.fog * 2.2 + wx.cloud * .5 * (1 - wx.dark)) * (M.blood ? 1 : 1 - .8 * U.uMoonD[3]) * low * (.25 + .75 * night), 0] } });
      /* A painted eclipsed moon lies over the moon's own disc, which stands in until the picture is here. */
      if (M.blood) { var bm = Sprites(); bm.add('fx_bloodmoon', M.x, M.y, M.r, M.r, 0, 0, 0, 0, NOUV, [1.5, 1.22, 1.1], .985 * (M.bloodK != null ? M.bloodK : 1) * night); bm.into(out); bleed(M, (M.bloodK != null ? M.bloodK : 1) * night); }
    });
    /* Moons full together are joined in a chain, west to east, by drifting wisps of light, with motes going along them. */
    var lights = Sprites();
    /* Touching ones spill light where their edges cross, and motes circle the two together. */
    meet.forEach(function (Q) {
      var A = Q.A, B = Q.B, d = Math.max(Q.d, .01), ux = (B.x - A.x) / d, uy = (B.y - A.y) / d;
      if (d < A.r + B.r && d > Math.abs(A.r - B.r)) {
        var al = (d * d + A.r * A.r - B.r * B.r) / (2 * d), hl = Math.sqrt(Math.max(0, A.r * A.r - al * al));
        [1, -1].forEach(function (s) { var px = A.x + ux * al - uy * hl * s, py = A.y + uy * al + ux * hl * s; glow(lights, px, py, Q.r * .9, mul(Q.c, 1.6), .7 * Q.k * Q.br); glow(lights, px, py, Q.r * .3, [1.5, 1.5, 1.5], .8 * Q.k * Q.br); });
      }
      if (!st.rm) for (var q = 0; q < 14; q++) {
        var an = t * (.1 + .05 * h(q, 81)) + h(q, 82) * TAU, rx = Q.r * (1.5 + .9 * h(q, 83)) + d * .5, ry = Q.r * (1.3 + .8 * h(q, 84));
        glow(lights, Q.x + Math.cos(an) * rx, Q.y + Math.sin(an) * ry, H * .012, mul(Q.c, 1.6), .8 * Q.k * (.4 + .6 * Math.abs(Math.sin(t * .5 + q * 1.7))));
      }
    });
    for (var ci = 0; ci + 1 < cj.length; ci++) {
      var MA = cj[ci], MB = cj[ci + 1], cdx = MB.x - MA.x, cdy = MB.y - MA.y, cd = Math.hypot(cdx, cdy); if (cd <= MA.r + MB.r + 2) continue;
      var ux = cdx / cd, uy = cdy / cd, ax = MA.x + ux * MA.r, ay = MA.y + uy * MA.r, bx = MB.x - ux * MB.r, bty = MB.y - uy * MB.r, cc = PAL.mixLin(PAL.hexLin(moonHex(MA)), PAL.hexLin(moonHex(MB)), .5), ck = clamp(MA.conj, 0, 1) * veil;
      var mh = Math.abs(bty - ay) / 2 + H * .13, my = (ay + bty) / 2;
      plate(out, 'sky_aether', { k: ck * .65, key: [.1, .75], band: [my - mh, my + mh], win: [(ax + bx) / 2, Math.hypot(bx - ax, bty - ay) * .6], c: cc, tint: 1, own: .5, add: 1, haze: 0, sun: 0, soft: [.5, .5], mode: 1, speed: .0016, sd: .2, wide: .8 });
      if (!st.rm) for (var mo1 = 0; mo1 < 7; mo1++) { var cu = mod(t / 14 + mo1 / 7 + h(mo1, 61) * .1, 1); glow(lights, ax + (bx - ax) * cu, ay + (bty - ay) * cu + Math.sin(t * .4 + mo1 * 2) * H * .02, H * .016, mul(cc, 1.6), ck * Math.sin(Math.PI * cu) * (.4 + .6 * h(mo1, 62))); }
    }

    /* ── What the sky itself carries, from the look and the day's events. ── */
    var rings = [], rift = null;
    st.fxItems.forEach(function (it) {
      if (it.k <= .004) return;
      var s = it.sz || 1, br = .92 + .08 * Math.sin(t * TAU / 7.2 + (it.seed || 0));
      if (it.shape === 'rainbow') {
        var d = it.dir, az = mod(Math.atan2(d[0], d[2]) / D2R - (st.cam || 0) + 180, 360) - 180;
        rings.push({ p: 'ring', q: [0, 0, W, H], u: { uRg: [0, it.k * (1 - wx.dark * .5), 0, 0], uRc: [az * D2R, Math.asin(clamp(d[1], -1, 1)), 0, 0], uRa: PAL.mixLin([1, 1, 1], mul(U.uSunL, 1 / Math.max(lum(U.uSunL), 1e-3)), .4), uRb: [1, 1, 1] } });
      } else if (it.shape === 'sunring' || it.shape === 'halo') {
        var R = it.r || (hor - L.top) * .34, pt = it.shape === 'halo' ? it : SW.PROJ.at(L, it.alt, it.az), day = 1 - night;
        var ca = mul(it.col, .35 + .65 * day), cb = mul(it.warm || it.hi, .35 + .65 * day);
        rings.push({ p: 'ring', q: [pt.x - R * 1.8, Math.max(0, pt.y - R * 1.5), pt.x + R * 1.8, Math.min(H, pt.y + R * 1.5)], u: { uRg: [1, it.k * (it.shape === 'halo' ? .5 : .95), it.dogs || 0, it.still ? 1 : 0], uRc: [pt.x, pt.y, R, 0], uRa: ca, uRb: cb } });
      } else if (it.shape === 'ring') {
        var Rr = H * .19 * s;
        rings.push({ p: 'ring', t: 'sky_aether', q: [it.x - Rr * 1.6, Math.max(0, it.y - Rr * 1.6), it.x + Rr * 1.6, Math.min(H, it.y + Rr * 1.6)], u: { uRg: [2, it.k, 0, mod(t * TAU / 41.6 + it.seed, TAU)], uRc: [it.x, it.y, Rr, 0], uRa: it.col, uRb: it.hi } });
      } else if (it.shape === 'streak') {
        plate(rings, 'sky_nlc', { k: it.k, band: [it.y - H * .13 * s, it.y + H * .13 * s], win: [it.x, W * .15 * s], c: it.col, c2: it.hi, tint: 1, own: .9, add: .85, haze: 0, sun: 0, soft: [.4, .4], mode: 1, speed: .0006, sd: hashN(it.seed), wide: .55 });
      } else if (it.shape === 'glow') {
        glow(lights, it.x, it.y, H * .75 * s, it.col, .55 * it.k * br, H * .42 * s); glow(lights, it.x, it.y, H * .3 * s, it.hi, .4 * it.k * br, H * .16 * s);
      } else if (it.shape === 'aura') {
        plate(rings, 'sky_aether', { k: it.k * .7, key: [.12, .8], band: [it.y - H * .36, it.y + H * .36], win: [it.x, H * .42], c: mul(it.col, .75), tint: 1, own: .5, add: 1, haze: 0, sun: 0, soft: [.5, .5], mode: 1, speed: .0009, sd: .62, wide: 1.1 });
        glow(lights, it.x, it.y, it.r * 6, it.col, .3 * it.k * br);
      } else if (it.shape === 'warm') glow(lights, it.x, it.y, it.r * 5.5, it.col, .35 * it.k);
      else if (it.shape === 'landing') {
        /* A fire behind the crest: smoke lit from below, a glow that flickers, and a flash as the star strikes. */
        var top = it.y, fl = .8 + .2 * Math.sin(t * 7.3) * Math.sin(t * 4.1 + 1);
        fire(it.x, top, it.k * (.22 * fl + .6 * it.hit), H * (.24 + .3 * it.hit), it.col);
        for (var sj = 8; sj >= 0; sj--) {
          var sl = mod(sj / 9 + t * .022, 1), sr = H * (.035 + .15 * sl);
          far.add('fx_smoke', it.x + Math.pow(sl, 1.5) * H * .3 * (.4 + wx.wind) * side + Math.sin(sl * 6 + sj) * H * .012, top + H * .03 - sl * H * .5, sr, sr, sj * 1.3 + t * .03, 7, 0, 0, cell('fx_smoke', sj % 4, sj % 3 === 0), [.75, .7, .66], it.k * smooth01(0, .08, sl) * (1 - smooth01(.45, 1, sl)) * .8);
        }
        glow(far, it.x, top, H * .26, it.col, it.k * (.75 * fl + .8 * it.hit), H * .15); glow(far, it.x, top, H * .6, it.col, .7 * it.hit, H * .3); glow(far, it.x, top, H * .1, it.hi, it.hit + .5 * fl * it.k, H * .05);
      }
      else if (it.shape === 'embers') it.pts.forEach(function (q) { glow(lights, q[0], q[1], q[2] * 3.4, mul(it.col, 1.4), q[3]); });
      else if (it.shape === 'star') {
        /* Wandering stars: brighter than their neighbours, drifting over the event's hours as no star does. */
        var n = it.size === 'large' ? 5 : it.size === 'small' ? 1 : 3, hrs = Math.max(.001, it.elapsed);
        for (var k = 0; k < n; k++) {
          var ang = (h(it.seed, k + 3) - .5) * .8 - .35, sp = H * (.09 + .05 * h(it.seed, k + 7));
          var x = it.x + (k - (n - 1) / 2) * H * .16 + Math.cos(ang) * sp * hrs + Math.sin(t * TAU / 26 + k) * H * .012, y = it.y + (h(it.seed, k + 11) - .5) * H * .12 + Math.sin(ang) * sp * hrs * .5 + Math.cos(t * TAU / 33.8 + k) * H * .008;
          /* No two alike: one leads, the rest are fainter, and each twinkles in its own time. */
          var big = k === 0 ? 1 : .4 + .35 * h(it.seed, k + 15), r = Math.max(7, H * .085) * big, tw = .82 + .18 * Math.sin(t * (2.1 + k * .7) + k * 2.1) * Math.sin(t * (3.7 - k * .4) + k);
          lights.add('', x, y, r * 1.1, r * 1.1, .2 + h(it.seed, k + 19) * .6, 3, 1, 0, NOUV, it.hi, .35 * it.k * tw * big);
          glow(lights, x, y, r * .42, PAL.mixLin(it.hi, [1, 1, 1], .5), 2.2 * it.k * tw); glow(lights, x, y, r * 1.5, it.col, .3 * it.k * big);
        }
      } else if (it.shape === 'doorway') {
        /* A painted doorway of light standing in the sky, in the owner's colour: it widens as it opens, and its light
           breathes and pools below it. */
        var dh = H * .36 * s, op = clamp(it.open, .05, 1), dw = dh * .8 * .764, breathe = .9 + .1 * Math.sin(t * .7 + it.seed);
        glow(lights, it.x, it.y + dh * .15, dh * 1.1, it.col, .22 * it.k * br * op, dh * .9);
        lights.add('fx_door', it.x, it.y, dw * (.35 + .65 * op), dh * .8, 0, 0, 1, 0, NOUV, PAL.mixLin(it.col, it.hi, .5), 1.4 * it.k * br * breathe);
        /* A second, slightly larger copy swells in and out of time with it, so the light in the doorway shimmers. */
        lights.add('fx_door', it.x, it.y + dh * .02, dw * (.35 + .65 * op) * 1.06, dh * .85, 0, 0, 1, 0, NOUV, it.hi, .4 * it.k * br * (.5 + .5 * Math.sin(t * 1.3 + it.seed * 2)));
      } else if (it.shape === 'rift') {
        var hh = H * .46 * s; rift = { x: it.x, y: it.y, k: it.k, c: it.col };
        glow(lights, it.x, it.y, hh * 1.5, it.col, .3 * it.k * br, hh * 1.25);
        lights.add('fx_rift', it.x, it.y, hh * .571, hh, .06 * Math.sin(t * .11), 0, 1, 0, NOUV, PAL.mixLin([1, 1, 1], mul(it.col, 1.8), .5), 1.5 * it.k * br);
      } else if (it.shape === 'lens') {
        var i5 = Math.floor(it.seed) % 5, hz = .15 + .6 * (1 - (it.vis != null ? it.vis : 1)), w0 = H * .62 * it.sz * .72;
        far.add('fx_lens', it.x, it.y - H * .03, w0, w0 * .55, 0, 12, 0, hz, cell('fx_lens', i5, it.seed > 9), PAL.mixLin([1, 1, 1], [1.25, .8, .62], it.warm * .5), it.k);
      } else if (WONDERS[it.shape]) {
        WONDERS[it.shape](it, { st: st, U: U, W: W, H: H, t: t, sc: sc, L: L, hor: hor, night: night, dark: dark, Sprites: Sprites, cell: cell, glow: glow, streak: streak, plate: plate, fire: fire, wonder: wonder, NOUV: NOUV });
      } else if (it.shape === 'leviathan') {
        /* Far off and slow, the farther the paler; the pod swims on and comes round again. */
        [.38, .62, 1].forEach(function (z, n) {
          var len = H * .8 * z * s, sp = H * .05 * z, span = W + len * 2, x = span - mod((.3 + .33 * n + .1 * h(it.seed, n + 1)) * span + sp * t, span) - len, y = L.top + (hor - L.top) * (.28 + .32 * h(it.seed, n + 5)) + Math.sin(t * TAU / 33.8 + n * 2) * H * .02;
          var haze = clamp(.62 * (1 - z) + .16 + wx.fog * .5, 0, .92), lightc = [0, 1, 2].map(function (j) { return U.uSkyAmb[j] * 1.5 + U.uSunL[j] * .7 + U.uMoonL[j] * 2.2; });
          far.add('fx_levi', x, y, len * .62, len * .2, Math.sin(t * TAU / 33.8 + n * 2 + 1.2) * .05, 9, 0, haze, NOUV, lightc, it.k);
        });
      } else if (it.shape === 'eruption') {
        /* A mountain beyond the far range, its foot hidden by it: lava on its flank, the column lit from the crater. */
        var mh = H * .4 * s * .85, mw = mh * 2.36, cx = it.x, bot = it.y + H * .1, cy = bot - mh * .86, wl = (.3 + wx.wind) * side;
        U.fireLand = .12; fire(cx, cy, 1.5 * it.k * (.35 + .65 * dark), H * .55, [1, .34, .08]);
        for (var j = 13; j >= 0; j--) {
          var life = mod(j / 14 + t * .016, 1), uu = Math.pow(life, .8), px = cx + Math.pow(uu, 1.4) * H * .75 * wl + Math.sin(uu * 7 + j) * H * .025, py = cy - uu * H * .8, rr = H * (.055 + .3 * uu);
          far.add('fx_smoke', px, py, rr, rr, j * 1.3 + t * .03 * (j % 2 ? 1 : -1), 7, 0, 0, cell('fx_smoke', j % 4, j % 3 === 0), [.34, .31, .3], it.k * smooth01(0, .06, life) * (1 - smooth01(.6, 1, life)) * .95);
        }
        glow(far, cx, cy, H * .34, mul(it.col, .9), it.k * (.12 + .5 * dark));
        far.add('fx_volcano', cx - mw * .065, bot - mh / 2, mw / 2, mh / 2, 0, 13, 0, .16 + .3 * wx.fog, NOUV, [1, 1, 1], it.k);
        for (j = 0; j < 16; j++) {
          var per = 1.6 + 1.2 * h(j, 41), c0 = Math.floor(t / per + h(j, 42)), v = t / per + h(j, 42) - c0, an = (h(j * 7 + c0, 43) - .5) * 1.5, vv = H * (.18 + .2 * h(j * 5 + c0, 44));
          var ex = cx + Math.sin(an) * vv * v * 1.1, ey = cy - (Math.cos(an) * vv * 1.6 * v - H * .34 * v * v), qx = Math.sin(an) * vv * 1.1, qy = -(Math.cos(an) * vv * 1.6 - H * .68 * v), ql = Math.hypot(qx, qy) || 1, ll = H * .02;
          streak(far, ex - qx / ql * ll, ey - qy / ql * ll, ex, ey, H * .007, [2.6, .8, .14], it.k * (1 - v) * (.4 + .6 * dark));
        }
      }
    });
    /* Sigils: faint glyphs that come and go across the sky, a few at a time; most are barely there. */
    lk.sigils.forEach(function (set) {
      var slots = Math.round(clamp(W * H / 16000, 4, 10)), col = lit(set.c, 'glow', st);
      for (var s = 0; s < slots; s++) {
        var per = 5.5 + 3.5 * h(s, 1.1), c = Math.floor((t + h(s, 2.2) * per) / per), u = (t + h(s, 2.2) * per) / per - c, env = Math.sin(Math.PI * smooth01(0, 1, u)), pk = h(s * 5 + c, 3.3) < .25 ? .95 : .55;
        var x = h(s * 7 + c, 4.4) * W, y = H * (.08 + .5 * h(s * 11 + c, 5.5)) - u * H * .03, r = H * (.12 + .07 * h(s + c, 6.6)) * .62;
        lights.add('sigils', x, y, r, r, (h(s + c, 8.8) - .5) * .5, 0, 1, 0, cell('sigils', Math.floor(h(s * 3 + c, 7.7) * 12) % 12), mul(col, 2.2), env * pk * set.k);
      }
    });

    /* ── Clouds. Which plates show follows the cover, so one kind gives way to the next as it grows. ── */
    var cov = wx.cloud;
    var openSky = Math.max(lk.sun['void'], share(st, 'rainbow')), stormK = smooth01(.25, .65, Math.max(wx.storm * .9, wx.dark * .6 + Math.min(wx.rain, 1) * .45 * wx.dark, m('storm'))) * smooth01(.5, .85, cov);
    if (openSky > 0) cov = Math.min(cov, cov + (.3 - cov) * openSky);
    /* Thick fog and blown sand hide the cloud above them; under the sea there is none. */
    var hid = Math.min(1, Math.max(.8 * smooth01(.45, 1, wx.fog), lk.air.reduce(function (v, a) { return a.t === 'sand' ? Math.max(v, 1.25 * clamp(a.k, 0, 1) * smooth01(.5, .9, wx.wind)) : v; }, 0), .55 * lk.sun['void'], share(st, 'drowned-sky')));
    function cloud(name, k, o) { k *= 1 - hid; plate(out, name, Object.assign({ k: k * (name === 'sky_blood' ? 1 : 1 - blood) }, o)); }
    var tones = smooth01(0, 1, cov);
    cloud('sky_nlc', m('nlc') * .45 * dark * (1 - wx.cloud * .7) * (1 - wx.fog * .5), { key: [.12, 1], band: [yOf(.92), yOf(.02)], c: [.2, .5, .95], c2: [.5, .8, 1], tint: 1, own: .3, add: .9, haze: 0, sun: 0, mode: 1, soft: [.4, .1], speed: .0002 });
    cloud('sky_cirrus', Math.max(smooth01(.02, .12, cov) * (1 - smooth01(.5, .7, cov)) * .7, m('cirrus')), { key: [.02, .5], sd: .31, blow: [.00015, .0004] });
    cloud('sky_altocu', m('altocu'), { key: [.03, .4], sd: .1 });
    var deck = 1 - m('mammatus');
    cloud('sky_cumulus', smooth01(.1, .3, cov) * (1 - smooth01(.55, .72, cov)) * (.55 + .45 * tones) * (1 - m('altocu') * .7) * deck, { key: [.25, .56], sd: .57 });
    cloud('sky_strato', smooth01(.42, .62, cov) * (1 - smooth01(.86, .97, cov)) * (1 - m('altocu')) * deck, { key: [.25, .55], sd: .83 });
    if (cov > .7) cloud('sky_overcast', smooth01(.74, .92, cov) * (stormK > .98 ? 0 : 1) * deck, { key: [0, 0], sd: .19 });
    if (stormK > 0) cloud('sky_storm', stormK * deck, { key: [0, 0], sd: .44, blow: [.0003, .0009] });
    cloud('sky_mammatus', m('mammatus') * smooth01(.2, .5, Math.max(cov, m('mammatus') * .5)), { key: [0, 0], sd: .7, speed: .0002 });
    /* A blood moon has torn black clouds of its own. */
    cloud('sky_blood', blood, { key: [.03, .2], haze: .15, sd: .2, speed: .00025 });
    var rk = smooth01(.25, .7, wx.rain) * smooth01(.55, .85, cov) * (1 - stormK);
    if (rk > 0) cloud('sky_rain', rk * .75, { key: [0, 0], mode: 1, sd: .4, blow: [.0002, .0006] });

    /* An overcast thins before a sun being eclipsed, so its bitten disc shows through; a storm or heavy rain hides it. */
    var eclK = E && sunAlt > 0 ? st.eclVeil || 0 : 0;
    if (eclK > .01) out.push({ p: 'sun', q: [st.sp.x - H * 1.6, 0, st.sp.x + H * 1.6, H], u: { uSunK: [1, ecl, ecl > .985 ? smooth01(.985, 1, ecl) : 0, 0], uSunS: [0, 0, 0, eclK], uStar: st.sunHue ? st.sunHue.mul : [1, 1, 1], uEcl: [E.x, E.y, E.r, 1] } });

    /* ── Weather in the air: banks, veils and smoke that hang behind the land (d 0), between its ranges (1) or before
       it (2). ── */
    var hazes = [], ray = null, behind = [], between = [], front = [];
    lk.air.concat(st.airs).filter(function (a) { return a.k > .01; }).sort(function (a, b) { return b.k - a.k; }).slice(0, 5).forEach(function (a) {
      var list = a.d === 2 ? front : a.d === 1 ? between : behind, c = mul(lit(a.c, a.t === 'void' ? 'shade' : a.e > .4 ? 'glow' : 'air', st), a.own && !a.e ? below(a.c, st.sl.night) : 1), c2 = c, sd = SW.hash01(a.t + ':' + a.c + ':' + (a.d || 0)), v0 = a.v[0], v1 = a.v[1], sp = (a.sx || 0) * .05, e = a.e || 0;
      if (a.rb) { var hu = t * .02; c = window.SkyLooks.okLin(.74, .12, hu * TAU); c2 = window.SkyLooks.okLin(.74, .12, (hu + .35) * TAU); }
      if (a.t === 'haze') hazes.push({ c: c, k: a.k * .5, v: a.v, e: e });
      else if (a.t === 'rays') { if (!ray || a.k > ray.k) ray = { c: c, k: a.k, rift: a.fx === 'rift' }; }
      else if (a.t === 'veil' && a.cx != null) plate(list, 'sky_aether', { k: a.k * 1.15, key: [.08, .7], band: [yOf(v1), yOf(v0)], c: PAL.mixLin(c, [.5, .5, .55], .1), tint: 1, own: .35, add: .8, haze: .1, sun: 0, win: [a.cx * W, a.hw * W * 1.3], soft: [.45, .4], mode: 1, speed: .0011, sd: sd, wide: 1.4 });
      else if (a.t === 'veil') plate(list, 'sky_nlc', { k: a.k, key: [.02, .7], band: [yOf(v1), yOf(v0)], c: c, c2: c2, tint: 1, own: .25, add: .55, haze: .1, sun: .3, win: a.cx != null ? [a.cx * W, a.hw * W] : null, soft: [.3, .25], mode: 1, speed: .0011, sd: sd });
      else if (a.t === 'gust') plate(list, 'sky_cirrus', { k: a.k * .55, key: [.03, .6], band: [yOf(v1), yOf(v0)], c: c, tint: .4, blow: [sp * 1.6, 0], soft: [.2, .2], sd: sd });
      else if (a.t === 'sand') {
        /* A light wind only lifts a little of it, low down. */
        var gale = smooth01(.4, .9, wx.wind); v1 = v0 + (v1 - v0) * (.35 + .65 * gale); a = Object.assign({}, a, { k: a.k * (.3 + .7 * gale) * (lk.funnel ? .25 : 1) });
        if (a.fx === 'dust-wall') {
          /* One deep front beyond the near range: a blurred shoulder far back, dust hanging before it, then the front itself,
             solid under its crest so nothing shines through its hollows. */
          var wall = { k: Math.min(1, a.k * 1.2), key: [.27, .46], c: mul(c, .7), c2: mul(c, 1.5), tint: .92, haze: .1, sun: .12, blow: [.0009, 0], soft: [.02, .02], sd: sd };
          var shoulder = plate(between, 'sky_dust', Object.assign({}, wall, { k: wall.k * .75, key: [.05, .62], band: [yOf(v1 + .2), hor], c2: mul(c, 1.1), haze: .3, blow: [.0005, 0], sd: sd + .43, wide: .75, blur: 3.6 }));
          plate(between, 'sky_sand', { k: a.k * .6, key: [.0, .9], band: [yOf(v1), hor + H * .1], c: c, tint: .9, haze: .3, sun: .1, blow: [sp * .4, 0], soft: [.6, .02], mode: 1, sd: sd + .2, wide: .8, blur: 2.5 });
          var face = plate(between, 'sky_dust', Object.assign({}, wall, { key: [.12, .5], band: [yOf(v1 - .06), hor + H * .2], wide: .9, blur: 1.5 }));
          [shoulder, face].forEach(function (o) { if (o) o.solo = 1; });
          plate(front, 'sky_sand', { k: a.k * .5, key: [.05, .8], band: [hor - H * .1, H * 1.05], c: mul(c, 1.1), tint: .85, haze: .2, blow: [sp * .8, 0], soft: [.5, .02], mode: 1, sd: sd });
        } else {
          plate(behind, 'sky_sand', { k: a.k * .8, key: [.02, .6], band: [yOf(v1), H], c: c, tint: .85, haze: .3, blow: [sp * .35, 0], soft: [.45, .02], mode: 1, sd: sd + .3, wide: .7 });
          plate(between, 'sky_sand', { k: a.k * .85, key: [.02, .6], band: [yOf(v1 * .55), H], c: c, tint: .85, haze: .3, blow: [sp * .65, 0], soft: [.4, .02], mode: 1, sd: sd + .6, wide: .85 });
          plate(list, 'sky_sand', { k: a.k * .75, key: [.12, .8], band: [yOf(v1 * .35), H * 1.06], c: mul(c, 1.08), tint: .85, haze: .2, blow: [sp * 1.1, 0], soft: [.45, .02], mode: 1, sd: sd, wide: 1.3 });
        }
      } else if (a.t === 'void') { U.bake.uVoid = [c[0] * .7, c[1] * .7, c[2] * .7, clamp(a.k * 1.15, 0, .9)]; plate(list, 'sky_ink', { k: a.k * .9, key: [.03, .5], c: mul(c, .5), tint: .85, haze: .2, sun: .15, mode: 1, speed: .0007, sd: sd }); }
      else if (a.t === 'plume' && a.fx === 'firestorm') return;
      else if (a.t === 'plume') plate(list, 'sky_storm', { k: a.k * .8, key: [.75, .12], c: c, tint: .75, haze: .3, sun: .7, band: [0, hor], soft: [.001, .15], blow: [sp * .8, 0], sd: sd });
      else if (a.t === 'pouch') return;
      else if (a.fx === 'firestorm') {
        /* Smoke rolls up off the fire, lit from under and black at its crest. */
        plate(behind, 'sky_dust', { k: Math.min(1, a.k * 2) * .92, key: [.27, .46], band: [yOf(.78), hor + H * .08], c: [c[0] * .5, c[0] * .17, c[0] * .04], c2: [.012, .008, .007], tint: .96, haze: 0, sun: .05, soft: [.02, .02], mode: 1, speed: .0009, sd: sd, wide: .8 });
      }
      else if (e >= .4) plate(list, 'sky_aether', { k: a.k * 1.1, key: [.04, .6], band: [yOf(v1), Math.min(H, yOf(v0))], c: c, c2: c2, tint: 1, own: .8 * e, add: .7, haze: 0, sun: .2, soft: [.35, .2], mode: 1, blow: [sp, 0], sd: sd });
      else plate(list, 'sky_fog', { k: a.k, key: [.03, .6], band: [yOf(v1 + .06), a.d ? H * 1.03 : yOf(v0)], c: c, tint: .7, haze: .3, sun: .5, soft: [.45, .02], mode: 1, blow: [.0002 + sp, 0], sd: sd });
    });
    /* A bank between the ranges also spills, thinner, before the near one, so its foot is never a line; a dust front has its own. */
    between.slice().forEach(function (o) { if (o.solo) return; var u = Object.assign({}, o.u); u.uPm = u.uPm.slice(); u.uPm[2] *= .4; u.uPl = u.uPl.slice(); u.uPl[1] = mod(u.uPl[1] + .43, 1); front.push(Object.assign({}, o, { u: u })); });
    behind.forEach(function (o) { out.push(o); });
    WON.sky.forEach(function (o) { out.push(o); });
    if (hole) out.push(hole);
    lights.into(out); rings.forEach(function (o) { out.push(o); });

    /* Smoke standing up from a fire on the land, leaning with the wind and lit from under. */
    function column(S, x, y, height, k, r0, c, sd) {
      for (var j = 9; j >= 0; j--) {
        var life = mod(j / 10 + t * .02 + sd, 1), px = x + Math.pow(life, 1.3) * height * .8 * (.3 + wx.wind) * side + Math.sin(life * 6 + j + sd * 9) * r0 * .3, r = r0 * (.45 + 1.5 * life);
        S.add('fx_smoke', px, y - life * height, r, r, j * 1.7 + t * .03, 7, 0, 0, cell('fx_smoke', (j + Math.floor(sd * 7)) % 4, j % 2), c, k * smooth01(0, .1, life) * (1 - smooth01(.55, 1, life)));
      }
    }
    FLAME.forEach(function (F) {
      if (F.fx === 'firestorm') for (var i = 0; i < 4; i++) column(far, W * (.1 + .27 * i + .06 * h(i, 51)), hor, H * (.7 + .2 * h(i, 52)), F.k * .85, H * .13, [.2, .17, .16], h(i, 53));
      else if (F.fx === 'horizon-fire') for (i = 0; i < 2; i++) column(far, W * .34 + H * (i ? .55 : -.35), hor, H * .6, F.k * .6, H * .09, [.22, .19, .18], h(i, 54));
    });
    if (share(st, 'smoke') > 0) for (var sk = 0; sk < 3; sk++) column(far, W * (.14 + .34 * sk + .06 * h(sk, 55)), hor, H * .75, share(st, 'smoke') * .7, H * .11, [.3, .26, .23], h(sk, 56));

    /* ── The land, range by range, with what lies or falls between them. ── */
    var snow = clamp(Math.max(smooth01(.05, .8, wx.snow) * .9, m('lie')), 0, 1), wet = clamp(wx.rain, 0, 1), shimmer = Math.max(m('shimmer'), CUR.land === 'desert' ? smooth01(8, 30, sunAlt) * (1 - wx.cloud) * .7 : 0) * (st.rm ? 0 : 1);
    var fogK = clamp(wx.fog, 0, 1), last = LAND[2] ? 2 : LAND[1] ? 1 : 0, sheet = sheets();
    /* A funnel stands on the land between the ranges. */
    var fu = lk.funnel; st.funnelAt = null;
    if (fu && fu.k > .01) {
      /* A dust devil walks the open ground before the trees, clear of the sun that would wash it out. */
      var devil = fu.w < .4, fx = W * (.62 + .06 * Math.sin(t / 23)), sx = st.sp.x;
      if (devil) fx = sx > W / 2 ? Math.min(fx, sx - H * .75) : Math.max(fx, sx + H * .75);
      fx += W * (st.funnelOff || 0);
      var fy = H * (devil ? .95 : .88), ft = H * (devil ? .1 : -.02), fh = (fy - ft) / 2, spout = share(st, 'waterspout') > .5;
      var lc = lit(fu.c, 'shade', st), ll = [0, 1, 2].map(function (j) { return (lc[j] / Math.max(lum(lc), 1e-3) * .55 + .45) * (lum(U.uSkyAmb) * .75 + lum(U.uMoonL) + .003) * (devil ? 2.3 : 1); });
      (devil ? near : mid).add('fx_funnel', fx, ft + fh, fh * .4667 * (devil ? 1.25 : 1.5), fh, 0, 8, 0, 0, cell('fx_funnel', devil ? 3 : spout ? 2 : fu.w > .8 ? 1 : 0), ll, clamp(fu.k, 0, 1));
      if (!devil) for (var fj = 0; fj < 7; fj++) { var fa = t * (1.1 + .2 * fj) + fj * 2.1, fr = H * (.05 + .035 * h(fj, 61)) * (.5 + fu.w * .7); mid.add('fx_smoke', fx + Math.cos(fa) * fr * 1.3, fy - fr * .4 - H * .02 * h(fj, 62), fr, fr * .7, fa * .4, 7, 0, 0, cell('fx_smoke', fj % 4), mul(lc, 1 / Math.max(lum(lc), 1e-3) * .4), .6 * clamp(fu.k, 0, 1)); }
      st.funnelAt = { x: fx, gy: fy };
    }

    WON.far.forEach(function (o) { out.push(o); });
    far.into(out);
    if (sheet) out.push(sheet(0));
    /* Haze thickens with distance: most of it lies beyond the near range. */
    hazes.sort(function (a, b) { return b.k - a.k; }); hazes.length = Math.min(hazes.length, 2);
    function haze(k) {
      if (!hazes.length) return;
      var uh = [], uv = [];
      for (var n = 0; n < 2; n++) { var z = hazes[n]; if (z) { uh.push(z.c[0], z.c[1], z.c[2], clamp(z.k * k, 0, .95)); uv.push(z.v[0], z.v[1], z.e * .6, 0); } else { uh.push(0, 0, 0, 0); uv.push(0, 1, 0, 0); } }
      out.push({ p: 'air', q: [0, 0, W, H], u: { uFog: [0, 0, 0, 0], uHz: uh, uHv: uv, uRay: [0, 0, 0, 0], uRayP: [0, 0, 1, 1] } });
    }
    LAND.forEach(function (l, i) {
      if (!l) return;
      if (i === last) { WON.mid.forEach(function (o) { out.push(o); }); mid.into(out); between.forEach(function (o) { out.push(o); }); haze(1); }
      var q = layOf(l, i, W, rh, seed);
      out.push({ p: 'land', t: CUR.pic, must: 1, q: [0, l.y[0] * H, W, H], u: { uLx: [q.k, q.off, l.v[0], l.v[1]], uLy: [l.y[0] * H, l.y[1] * H, l.km, l.gain],
        uLk: [snow * (i === 2 && l.km < .2 ? .7 : 1), l.water ? 1 : 0, shimmer, i === last ? .55 : .15], uLw: [(l.water || .82) * H, clamp(fogK * .75 * (i === last ? .35 : .8), 0, .9), wet, CUR.land === 'city' && i === 1 ? night * 2.2 : 0], uFar: U.fireLand || 1, uStain: blood > 0 ? [1.5, .5, .45, .6 * blood] : [0, 0, 0, 0] } });
      if (i === 0) {
        WON.over.forEach(function (o) { out.push(o); });
        /* Flames run along the land's edge, the ground before them dark against their light. Witchfire is thinner and keeps
           its colour to the core. */
        FLAME.forEach(function (F, n) {
          var line = F.fx === 'horizon-fire', cold = F.fx === 'witchfire', top = line ? .2 : F.fx === 'firestorm' ? .5 : .32;
          if (F.fx === 'firestorm') {
            /* Two lines of it, the far one small and dense, both on the ground they burn. */
            var core = F.c2.map(function (v) { return v * v / Math.max(F.c2[0], F.c2[1], F.c2[2], .05); }), deep = PAL.mixLin(F.c, core, .35);
            plate(out, 'sky_flames', { k: F.k, key: [.03, .75], band: [hor - H * .13, hor + H * .05], c: deep, c2: mul(deep, .8), tint: 1, own: 1.6, add: .9, haze: 0, sun: 0, soft: [.2, .1], mode: 1, speed: .0009, sd: .37, wide: .38 });
            plate(out, 'sky_flames', { k: F.k * 1.1, key: [.03, .8], band: [hor - H * .17, hor + H * .16], c: PAL.mixLin(deep, core, .6), c2: deep, tint: 1, own: 1.7, add: .9, haze: 0, sun: 0, soft: [.2, .1], mode: 1, speed: .0014, sd: .1, wide: .62 });
          } else plate(out, 'sky_flames', { k: F.k * (line ? 1 : 1.1), key: cold ? [.04, .95] : [.05, .5], band: [yOf(top), H * (line ? .93 : .97)], c: mul(F.c, cold ? .7 : 1.1), c2: cold ? [0, 1, 2].map(function (j) { return F.c[j] * .75 + F.c2[j] * .1; }) : mul(F.c2, .9), tint: 1, own: cold ? 1 : 2.2, add: .85, haze: 0, sun: 0, win: line ? [W * .34, H * 1.7] : null, soft: [.3, .12], mode: 1, speed: .0012, sd: n * .3 });
        });
        if (fogK > .12) plate(out, 'sky_fog', { k: smooth01(.1, .7, fogK) * .8, key: [.02, .6], band: [H * .62, H], c: fogC(), tint: .75, haze: .5, sun: .4, soft: [.5, .02], mode: 1, blow: [.0002 * lk.drift, .0002], sd: .2 });
      }
    });
    if (fogK > .3) plate(front, 'sky_fog', { k: smooth01(.3, 1, fogK) * .7, key: [.05, .7], band: [H * .7, H * 1.05], c: fogC(), tint: .75, haze: .4, sun: .4, soft: [.6, .02], mode: 1, blow: [.0004 * lk.drift, .0003], sd: .66 });
    front.forEach(function (o) { out.push(o); });
    function fogC() {
      var c = st.P.fog, y = lum(U.uSkyAmb) * 1.25 + lum(U.uSunL) * .12 + lum(U.uMoonL) * 1.2, g = mul(c, 1 / Math.max(lum(c), 1e-3)); c = PAL.mixLin([y, y, y], mul(g, y), .6);
      /* Falling snow whitens the air. */
      c = PAL.mixLin(c, [y * 1.35, y * 1.37, y * 1.4], .7 * clamp(wx.snow, 0, 1));
      if (blood > 0) c = PAL.mixLin(c, [.052, .0095, .0085], blood);
      return lk.fogTint && !blood ? PAL.mixLin(c, mul(PAL.hexLin(lk.fogTint[0]), y * 1.6), lk.fogTint[1]) : c;
    }
    /* Rain, snow and hail in two depths, the far one behind the near range. */
    function sheets() {
      if (wx.rain < .02 && wx.snow < .02 && wx.hail < .02) return null;
      var c = lk.rainTint ? PAL.hexLin(lk.rainTint[0]) : [1, 1, 1], y = lum(c), a = lk.rainTint ? lk.rainTint[1] : 0, lift = lum(U.uSkyAmb) * 1.6 + lum(U.uMoonL) + .012;
      /* A pale colour falls as lit drops; a dark one (ink) stays dark. */
      c = c.map(function (v) { return v * (y > .05 ? lift / Math.max(y, .12) * 1.6 : lift); });
      return function (n) { return { p: 'sheet', q: [0, 0, W, H], u: { uSh: [wx.rain, wx.snow, wx.hail, (.06 + wx.wind * .22 + lk.slant * .5) * side], uBw: [run.s + run.g, run.f, run.d, side], uShT: [c[0], c[1], c[2], a * .85], uShK: [n, lk.heavy, 1 - night, 0] } }; };
    }

    /* ── Before the land: what flies and falls close by. ── */
    WON.near.forEach(function (o) { out.push(o); });
    particles(near, st, U, sc);
    near.into(out);
    if (sheet) out.push(sheet(1));

    /* ── The air over all of it. ── */
    haze(.22);
    WON.front.forEach(function (o) { out.push(o); });
    var fa2 = Math.pow(fogK, 1.4) * .62;
    var rk2 = ray ? ray.k * (ray.rift ? 1 : (1 - .7 * smooth01(.7, .95, cov)) * smooth01(-4, 4, sunAlt)) : .22 * smooth01(.3, .5, cov) * (1 - smooth01(.6, .8, cov)) * smooth01(-1, 5, sunAlt) * (1 - smooth01(25, 45, sunAlt)) * (1 - wx.dark);
    if (fa2 > .01 || rk2 > .01) {
      var fc = fogC(), rc = ray ? ray.c : mul(U.uSunL, .5 / Math.max(lum(U.uSunL), .05));
      out.push({ p: 'air', q: [0, 0, W, H], u: { uFog: [fc[0], fc[1], fc[2], fa2], uHz: [0, 0, 0, 0, 0, 0, 0, 0], uHv: [0, 1, 0, 0, 0, 1, 0, 0], uRay: [rc[0], rc[1], rc[2], clamp(rk2, 0, 1.2) * (ray ? .75 : .5)], uRayP: ray && ray.rift && rift ? [rift.x, rift.y, H * .8, 1] : [st.sp.x, st.sp.y, H * (ray ? 1.25 : .9), 1] } });
    }
    return { U: U, ops: out };
  }

  /* ── The wonders: a giant, held rain, falling swords, cloud that pours, a drowned sky and a storm of pages. Each is
     worked out from the time alone, like the rest, and laid among the ranges by X.wonder(depth, layers). ── */
  /* A cloaked figure with a staff, nobody there: height, half width and lean of its outline, feet to hood. */
  var WALKER = [[0, .43, -.24], [.10, .42, -.17], [.55, .33, -.08], [.98, .25, -.02], [1.34, .27, 0], [1.46, .21, .01], [1.55, .125, .02], [1.68, .15, .04], [1.8, .115, .03], [1.95, .015, -.05]];
  function walkerAt(y, step) {
    var i = 0; while (i < WALKER.length - 2 && y > WALKER[i + 1][0]) i++;
    var a = WALKER[i], b = WALKER[i + 1], k = smooth01(0, 1, (y - a[0]) / (b[0] - a[0]));
    return { c: a[2] + (b[2] - a[2]) * k + .035 * Math.sin(step * 2 - y * 2) * Math.max(0, 1 - y), w: a[1] + (b[1] - a[1]) * k };
  }
  function sway(t, s) { return (Math.sin(t * 1.7 + s) + Math.sin(t * 2.9 + s * 2.3) * .6) / 1.6; }
  function bodyLight(U, a, b, m) { return [0, 1, 2].map(function (j) { return U.uSkyAmb[j] * a + U.uSunL[j] * b + U.uMoonL[j] * m + .0025 * U.uSunDir[3]; }); }
  var WONDERS = {
    giant: function (it, X) {
      var H = X.H, W = X.W, t = X.t, s = H * 1.02, F = X.Sprites('figure'), P = X.Sprites(), span = W + s * 1.9, step = t / 2.6 * Math.PI, foot = Math.pow(Math.abs(Math.cos(step)), 3), go = mod(.5 + t * H * .05 / span, 1);
      /* He strides on faster while he is out of view. */
      var x = W + s * .95 - (go + .6 * Math.sin(go * TAU) / TAU) * span + .018 * H * Math.sin(step * 2);
      F.add('fx_giant', x, H * (.535 + .018 * foot), s * .896, s * .5, 0, 0, 0, 0, X.NOUV, [Math.sin(step), .025 * Math.sin(step + .5), 0], it.k);
      X.wonder('far', F);
      /* The cloud he wades in, parting round him and closing behind. */
      for (var i = 0; i < 34; i++) {
        var z = h(i, 82), d = mod(h(i, 81) * 3.2 + t * (.05 + .02 * z), 3.2) - 1.6, px = x + d * H, near = Math.exp(-d * d * 5), r = H * (.17 + .13 * h(i, 83)) * (1 + .25 * near * foot);
        P.add('fx_smoke', px + d * near * H * (.2 + .2 * foot), H * (.60 + .20 * z) - near * H * .035 * (1 - z), r, r * .8, i * 1.3 + t * .05 * (i % 2 ? 1 : -1), 7, 0, 0, X.cell('fx_smoke', i % 4, i % 3 === 0), [.62, .68, .78], it.k * (.3 + .3 * h(i, 84)) * (1 - smooth01(.9, 1.6, Math.abs(d))));
      }
      X.wonder('far', P);
    },
    heldrain: function (it, X) {
      /* Half a minute at a time the rain hangs where it stopped; then it falls, and stops again. Speeds in pane heights. */
      var H = X.H, W = X.W, C = 32, t = X.st.rm ? 12 : X.t, n = Math.floor(t / C), u = t - n * C, V = 3.4, A = 23, B = 23.7, D = 29.6, E = 30.6;
      function fell(v) { return v < A ? 0 : v < B ? V * (v - A) * (v - A) / (2 * (B - A)) : v < D ? V * ((B - A) / 2 + v - B) : v < E ? V * ((B - A) / 2 + D - B + (v - D) - (v - D) * (v - D) / (2 * (E - D))) : V * ((B - A) / 2 + D - B + (E - D) / 2); }
      var rate = u < A || u > E ? 0 : u < B ? (u - A) / (B - A) : u < D ? 1 : (E - u) / (E - D), down = (n % 64) * fell(C) + fell(u) + .004 * t;
      /* The lightning that was in the sky when it stopped hangs there too. */
      var bn = u > D ? n + 1 : n, bk = (u > D ? smooth01(E - .3, E + .9, u) : 1 - smooth01(A, B, u)) * it.k, bx = W * (.2 + .6 * h(bn, 85)), S = X.Sprites(), hang = .93 + .07 * Math.sin(t * .9);
      if (bk > .01) {
        if (.42 * bk > X.U.uFlash[2]) X.U.uFlash = [bx, H * .3, .42 * bk * hang, 0];
        S.add('fx_bolts', bx, H * .43, H * .24, H * .43, 0, 0, 1, 0, X.cell('fx_bolts', bn % 8, h(bn, 86) > .5), [2.3, 2.5, 3.4], bk * hang);
        X.glow(S, bx, H * .8, H * .5, [.5, .56, 1], .3 * bk, H * .2);
        X.wonder('far', S);
      }
      var F = X.Sprites('figure'), dir = h(n, 87) > .5 ? 1 : -1, wk = smooth01(4.5, 6, u) * (1 - smooth01(20.5, 22, u)) * it.k, size = H * .38, wx = W * .5 + dir * H * .3 * (u - 13), step = t * 2.6;
      var count = Math.round(clamp(W / H * 170, 260, 900)), st2 = Math.sqrt(rate), base = H * 1.02;
      for (var i = 0; i < count; i++) {
        var z = h(i, 88), big = h(i, 89), r = Math.max(.8, H * (.005 + .012 * Math.pow(big, 5)) * (.6 + .6 * z)), x = h(i, 90) * W, y = mod(h(i, 91) * 7 + down * (.75 + .5 * z), 1.1) * H - H * .05, gl = .7 * Math.pow(.5 + .5 * Math.sin(t * 1.1 + i * 2.4), 20) * (1 - rate);
        if (rate < .5) { x += H * .003 * sway(t * .7, i); y += H * .003 * sway(t * .6, i + 3); }
        var by = (base - y) / size;
        if (wk > .01 && by < 1.95 && Math.abs(x - wx) < size * .5) {
          /* Whoever walks there carries the drops they meet on the outline of a cloak. */
          var b = walkerAt(by, step), c = wx + dir * b.c * size, off = (x - c) / size;
          if (Math.abs(off) < b.w) { x += ((off < 0 ? -b.w : b.w) - off) * size * wk; gl = Math.max(gl, .8 * wk); }
        }
        F.add('', x, y, r * (1 - .55 * st2), r * (1 + rate * (13 + 16 * z)), rate * .03, 1, 0, 0, X.NOUV, [rate, gl, 0], it.k * (rate > 0 ? 1 - .3 * rate : 1));
      }
      if (wk > .01) for (i = 0; i < 190; i++) {
        var vy = i < 160 ? 1.93 * Math.pow((i + h(i, 92)) / 160, .9) : 1.95 * (i - 160) / 30, w = walkerAt(vy, step), side = i % 2 ? 1 : -1, sx = i < 160 ? w.c + side * w.w * (1 - .16 * Math.pow(h(i, 93), 3)) : .47 + .05 * Math.sin(step);
        r = Math.max(.75, H * (.004 + .006 * Math.pow(h(i, 94), 2)));
        F.add('', wx + dir * sx * size, base - vy * size + H * .003 * sway(t, i), r, r, 0, 1, 0, 0, X.NOUV, [0, .4 + .6 * h(i, 95), 0], wk);
      }
      X.wonder('near', F);
    },
    blades: function (it, X) {
      var H = X.H, W = X.W, t = X.t, k = it.k, blue = it.col, hot0 = mul(blue, 1.6), L = bodyLight(X.U, 1.9, .9, 2.8), breath = .88 + .12 * Math.sin(t * .8);
      /* The hole in the storm they fall from. */
      X.fire(W * .55, H * .02, .8 * k * breath, H * 1.3, blue);
      var S = X.Sprites(); X.glow(S, W * .55, -H * .05, H * 1.5, blue, .30 * k * breath, H * .55);
      for (var i = 0, n = Math.round(clamp(W / H * 9, 14, 60)); i < n; i++) {
        var per = 1.5 + 1.6 * h(i, 101), v = t / per + h(i, 102), c = Math.floor(v), u = (v - c) / .7; if (u > 1) continue;
        var z = .4 + .6 * h(i, 103), x = h(i * 7 + c, 104) * W * 1.1, y = X.hor * 1.02 * u, len = H * (.07 + .11 * z);
        X.streak(S, x + (X.hor - y) * .25 + len * .24, y - len, x + (X.hor - y) * .25, y, H * .007 * (.6 + z), mul(blue, 1.3), k * z * smooth01(0, .15, u) * (1 - smooth01(.92, 1, u)) * .8);
      }
      X.wonder('far', S);
      /* The fields of them: on the middle range, on the near one and at our feet. A sword stands where it struck a while,
         then goes out in blue light, and another falls somewhere else. */
      [['over', 5, .16, 1], ['mid', 5, .27, 2], ['near', 1.7, .56, 3]].forEach(function (D, row) {
        var T = X.Sprites(), B = X.Sprites(), cnt = Math.round(clamp(W / H * D[1], row > 1 ? 2 : 5, 40));
        for (var i = 0; i < cnt; i++) {
          var id = row * 100 + i, P = 17 + 12 * h(id, 105), w = t / P + h(id, 106), c = Math.floor(w), e = (w - c) * P - .5, r = function (j) { return h(id * 3 + c * 11, j); };
          var x = (i + .1 + .8 * r(107)) / cnt * W, hh = H * D[2] * (.8 + .4 * r(108)) / 2, lean = -.12 - .22 * r(109), ux = -Math.sin(lean), uy = -Math.cos(lean), gone = smooth01(P - 3, P - 1, e);
          if (gone >= 1) continue;
          var gy = row < 2 ? ridgeAt(D[3], x, W, H, true) + hh * .24 : H * (1.0 + .05 * r(110)), fly = e < 0 ? -e : 0, tx = x + ux * fly * H * 3.2, ty = gy + uy * fly * H * 3.2;
          var ring = e > 0 ? Math.exp(-e * 5) * Math.sin(e * 40) * .05 : 0, hot = Math.max(e < 0 ? 1 : Math.exp(-e * 1.6), Math.sin(Math.PI * gone)), fade = k * (1 - gone), lit1 = [0, 1, 2].map(function (j) { return L[j] + hot0[j] * hot; });
          var kind = Math.floor(r(111) * 6), uv = X.cell('fx_blades', kind);
          if (e < .6) { var tl = H * D[2] * (e < 0 ? 2.6 : 2.6 * (1 - e / .6) + .4); X.streak(T, tx + ux * tl, ty + uy * tl, tx + ux * hh * .3, ty + uy * hh * .3, H * D[2] * .055, mul(blue, 1.5), k * (e < 0 ? .9 : .9 * (1 - smooth01(0, .6, e)))); }
          B.add('fx_blades', tx + ux * hh, ty + uy * hh, hh * .25, hh, lean + ring, 0, 0, 0, uv, lit1, fade);
          if (hot > .05) X.glow(T, tx + ux * hh, ty + uy * hh, hh * 1.1, blue, .28 * hot * k, hh * .9);
          if (e > 0 && e < 1.4) for (var j = 0; j < 3; j++) { var dr = hh * (.25 + .3 * Math.sqrt(e)); B.add('fx_smoke', tx + (j - 1) * hh * .35 * Math.sqrt(e), gy - hh * (.3 + .1 * e), dr, dr * .7, j + e * .3, 7, 0, 0, X.cell('fx_smoke', j), [.5, .47, .42], k * .5 * smooth01(0, .08, e) * (1 - smooth01(.4, 1.4, e))); }
        }
        X.wonder(D[0], T); X.wonder(D[0], B);
      });
    },
    cloudfall: function (it, X) {
      var H = X.H, W = X.W, t = X.t, life = 8, over = 2.2;
      function much(x, s) { var u = x / H * .8 + s, a = Math.floor(u), f = u - a; f = f * f * (3 - 2 * f); return h(a, s + 1) * (1 - f) + h(a + 1, s + 1) * f; }
      [[0, 'far', 'over', .8, .17], [2, 'over', 'mid', 1.15, .15]].forEach(function (R) {
        var A = X.Sprites('figure'), B = X.Sprites('figure'), n = Math.round(clamp(W / H * 52, 90, 340)), s0 = 121 + R[0] * 9;
        for (var i = 0; i < n; i++) {
          var x = (h(i, s0) * 1.06 - .03) * W, m = smooth01(.34, .62, much(x, s0 + 5)); if (m < .05) continue;
          var z = h(i, s0 + 1), v = t / life * (.8 + .4 * h(i, s0 + 2)) + h(i, s0 + 3), age = (v - Math.floor(v)) * life, e = age - over, top = ridgeAt(R[0], x, W, H, true), r = H * R[3] * (.075 + .045 * z), a, y;
          if (e < 0) { y = top + H * .015 - H * .045 * R[3] * smooth01(0, 1, age / over); a = smooth01(0, 1, age); }
          else { var f = e / (life - over); y = top - H * .03 * R[3] + H * R[4] * (.55 + .45 * m) * Math.pow(f, 1.7); r *= 1 + .7 * f; a = 1 - smooth01(.45, 1, f); x += H * .012 * f * sway(t * .5, i); }
          (e < 0 ? A : B).add('fx_smoke', x, y, r, r * (e < 0 ? .9 : 1.25), 0, 4, 0, h(i, s0 + 4) * 6.3 + t * .05 * (i % 2 ? 1 : -1), X.cell('fx_smoke', i % 4), [1, 1, 1], it.k * a * (.35 + .6 * m));
        }
        X.wonder(R[1], A); X.wonder(R[2], B);
      });
    },
    drowned: function (it, X) {
      var H = X.H, W = X.W, t = X.t, U = X.U, k = it.k, moonlit = X.night > .5 && U.uMoonD[2] > 0, sx = (moonlit ? U.uMoonD[0] : X.st.sp.x) / H, tint = mul(it.col, 1 / Math.max(it.col[1], .05));
      sx = clamp(sx, .3, W / H - .3);
      var day = [0, 1, 2].map(function (j) { return (U.uSkyAmb[j] * 2 + U.uSunL[j] * .35 + U.uMoonL[j] * 5 + .006 * X.night) * (.6 + .4 * tint[j]); }), y = lum(day), deep = [day[0] * .03, day[1] * .22, day[2] * .24], still = X.st.rm ? 40 : t;
      function water(depth, which, wk) { X.wonder(depth, { p: 'water', q: which ? [0, 0, W, H] : [0, 0, W, X.hor + H * .1], u: { uWt: [which, k, sx, .17], uDay: day, uWk: wk } }); }
      water('sky', 0, [0, 0, 0, 0]);
      water('over', 1, [.55, .25, 0, 0]);
      water('near', 1, [.30, .8, 1, 0]);
      function shoal(depth, n, size, dir, yy, speed, wide, tall, haze, sd, cell) {
        var F = X.Sprites('figure', { uDeep: deep.concat(haze) }), span = W + wide * 4 * H, x0 = mod(h(sd, 131) * span + still * speed * H, span) - wide * 2 * H, light = cell ? [y * .10, y * .22, y * .25] : [y * .8, y * 1.1, y * 1.1];
        for (var i = 0; i < n; i++) {
          var a = h(i, sd) * TAU, q = Math.sqrt(h(i, sd + 1)), lag = h(i, sd + 2), sq = 1 + .3 * Math.sin(still * .6 + lag * 2), x = x0 + Math.cos(a) * q * wide * H * sq + H * .012 * sway(still * .7, i), s = size * H * (.75 + .5 * h(i, sd + 3));
          var yf = H * yy + Math.sin(still * .5 + sd - x / H * .8) * H * .05 + Math.sin(a) * q * tall * H * (1.4 - .4 * sq) + H * .01 * sway(still * .6, i + 5), tilt = -Math.cos(still * .5 + sd - x / H * .8) * .05 * dir, ray = cell === 1;
          var px = dir > 0 ? x : W - x, rot = dir > 0 ? Math.PI + tilt : tilt;
          F.add('fx_shoal', px, yf, s, s * (ray ? .75 + .16 * Math.sin(still * 1.5 + 1) : .75) * (dir > 0 ? -1 : 1), rot, 3, ray ? 0 : .7 + .5 * lag, h(i, sd + 4), X.cell('fx_shoal', cell || 0, 1), light, k);
        }
        X.wonder(depth, F);
      }
      shoal('far', 1, .36, 1, .30, .055, .4, 0, .25, 141, 1);
      shoal('far', Math.round(clamp(W / H * 14, 30, 90)), .026, -1, .36, .07, .5, .10, .5, 151);
      shoal('mid', Math.round(clamp(W / H * 9, 20, 60)), .036, 1, .60, .11, .42, .08, .28, 161);
      shoal('near', 7, .085, -1, .52, .09, .42, .10, .12, 171);
    },
    pages: function (it, X) {
      var H = X.H, W = X.W, t = X.t, k = it.k;
      /* Edge on, a sheet has no width to draw: it is turned past that a little faster. */
      function turned(a) { var c = Math.cos(a); return Math.atan2(Math.sin(a), Math.max(.32, Math.abs(c)) * (c < 0 ? -1 : 1)); }
      /* The nearer edge on, the less it can bend without folding over itself. */
      function bent(a, b, v) { return [a, b, v * Math.abs(Math.cos(a) * Math.cos(b))]; }
      function gust(v) { return v + .32 * Math.sin(v * .8) + .1 * Math.sin(v * 1.7 + 1); }
      [['far', 26, .022, .036, .5, 181], ['mid', 20, .034, .055, .28, 187], ['near', 11, .06, .115, .06, 193]].forEach(function (R, row) {
        var F = X.Sprites('figure'), n = Math.round(clamp(W / H * R[1], 12, 180)), s = R[5];
        for (var i = 0; i < n; i++) {
          var z = h(i, s), r = H * (R[2] + (R[3] - R[2]) * z), w = h(i, s + 1) * 9, sp = .7 + 1.1 * h(i, s + 2), v = (.13 + .10 * row) * (.7 + .6 * z), span = W + r * 4;
          var x = mod(h(i, s + 3) * span + gust(t + w) * v * H, span) - r * 2, y = H * (row === 0 ? .8 : row === 1 ? .92 : 1.05) * h(i, s + 4) + H * .05 * Math.sin(t * .9 + w * 2) + H * .03 * Math.sin(x / H * 2 + w);
          F.add('fx_pages', x, y, r, r, w + .5 * Math.sin(t * .8 + w), 2, 0, 0, [Math.floor(h(i, s + 5) * 8), R[4], Math.floor(h(i, s + 5) * 8), R[4]], bent(turned(w + t * sp), turned(w * 2.3 + t * sp * .6), Math.sin(t * 1.5 + w)), k);
        }
        X.wonder(R[0], F);
      });
      /* Now and then a leaf is blown flat against the glass, holds long enough to read, and is torn away. */
      var C = 27, c = Math.floor(t / C), e = t - c * C - 4; if (X.st.rm || e < 0 || e > 9) return;
      var a = smooth01(0, 1.3, e), b = smooth01(7, 8.6, e), R1 = X.Sprites('figure'), hx = W * (.2 + .6 * h(c, 199)), rr = H * (.10 + .43 * a);
      R1.add('fx_pages', hx - (1 - a) * H * 1.6 + b * b * H * 3, H * (.5 - .25 * Math.sin(a * Math.PI) - b * .3), rr, rr, .06 + .03 * sway(t * 1.1, 3) + (1 - a) * 2 - b * .9, 2, 0, 0, [c % 8, 0, c % 8, 0],
        bent(turned((1 - a) * -6.3 + .10 * sway(t, 6) + b * 2.2), .08 * sway(t * 1.2, 2) * a + (1 - a) * 1.1 - b * .9, 1 - a + .16 + .10 * sway(t * 1.8, 1) + b), k * smooth01(0, .3, e) * (1 - smooth01(8.2, 9, e)));
      X.wonder('front', R1);
    }
  };

  /* An aurora's colours: the owner's hue, at the lightness and chroma curtains of light have. */
  function auroraLin(hex, top) { var K = window.SkyLooks, o = K.okOf(hex); return K.okLin(top ? .56 : .8, top ? .16 : .19, o.h); }

  /* ── Every particle of the weather, close to the viewer (SkyFX.particle says where each is). ── */
  function particles(S, st, U, sc) {
    var W = st.W, H = st.H, t = st.t, sl = st.sl, wind = st.wx.wind, run = st.run, side = run ? run.side : 1, sets = st.look ? st.look.parts : [];
    var area = clamp(W * H / (1000 * 150), .5, 1.35), left = FX.CAP, fogA = 1 - .45 * sl.fog, dim = .25 + .75 * Math.max(st.dark, clamp(st.wx.dark / .6, 0, 1) * .2), NO = [0, 0, 1, 1];
    /* The light on a leaf or a feather in the air: the sky all round, the sun, the moon. */
    var body = [0, 1, 2].map(function (j) { return U.uSkyAmb[j] * 1.5 + U.uSunL[j] * .8 + U.uMoonL[j] * 2.4 + .004 * U.uSunDir[3]; });
    sets.forEach(function (p, si) {
      var cnt = Math.min(left, Math.round(p.n * area)); left -= cnt;
      if (cnt <= 0 || p.a <= .01) return;
      var e = p.e || 0, role = e >= .5 ? 'glow' : 'body', A = lit(p.c, role, st), B = lit(p.c2 || p.c, role, st), seed = FX.seedOf(p, si), q = p;
      if (p.mode === 'vortex' && st.funnelAt) q = Object.assign({}, p, { cx: st.funnelAt.x, gy: st.funnelAt.gy });
      /* Leaves and petals keep the photograph's own colours unless the owner chose one. */
      var own = window.SkyLooks.EFFECTS[p.fx], was = own && own.parts && own.parts[p.pi], paint = [1, 1, 1];
      if (was && was.c !== p.c) { var pc = PAL.hexLin(p.c), pl = Math.max(lum(pc), .02); paint = pc.map(function (v) { return .25 + .75 * clamp(v / pl, 0, 2.6); }); }
      var bits = p.fx === 'swarm' ? BITS.locust : BITS[p.p];
      for (var i = 0; i < cnt; i++) {
        var o = FX.particle(q, i, t, W, H, sc, wind, seed, run);
        o.a *= p.a * fogA * (.55 + .45 * o.z) * (p.night ? dim : 1);
        if (o.a <= .01) continue;
        var r = Math.max(H < 180 ? p.rmin || 0 : 0, (p.s[0] + (p.s[1] - p.s[0]) * h(i, seed + 8.8)) * sc * (.55 + .45 * o.z)) * (1 + .3 * sl.fog);
        if (p.low) o.y = Math.min(o.y, H - 2 * r);
        var a = A, b = B;
        if (p.rb) { a = window.SkyLooks.tame(window.SkyLooks.linHex(window.SkyLooks.okLin(.8, .14, ((h(i, 6.6) + t * .05) % 1) * TAU)), 'glow', sl.night); b = a.map(function (v) { return Math.min(1, v * 1.25 + .05); }); }
        if (bits) {
          var g = bits[0] + Math.floor(h(i, 9.1) * bits[1]), fw = p.p === 'wing' ? Math.max(.12, Math.abs(o.flip)) : p.spin ? Math.max(.2, Math.abs(o.flip)) : 1, big = r * (p.fx === 'swarm' ? 1.9 : 2.3);
          var lc = body.map(function (v, j) { return v * paint[j] + e * a[j] * (p.p === 'lantern' ? 2.6 : .5); });
          if (p.p === 'lantern') { SHEETGLOW(S, o, r, a); }
          S.add('fx_bits', o.x, o.y, big * fw, big, p.fx === 'swarm' ? (o.rot % 1) * .8 - .4 : o.rot || 0, 0, 0, 0, bitCell(g), lc, Math.min(1, o.a * 1.1));
          continue;
        }
        if (p.p === 'ember') {
          var vx = (p.v[0] + (p.mode === 'fall' || p.mode === 'blow' ? wind * 22 : 0)) * side, vy = p.v[1], vl = Math.hypot(vx, vy) || 1, l = r * (1.3 + Math.min(2.4, vl * .02));
          S.add('', o.x - vx / vl * l * .5, o.y - vy / vl * l * .5, l, r * .7, Math.atan2(vy, vx), 2, 1, 0, NO, a.map(function (v, j) { return v * 1.5 + b[j] * .25; }), o.a);
          S.add('', o.x, o.y, r * 3.6, r * 3.6, 0, 1, 1, 0, NO, a, o.a * .28);
        } else if (p.p === 'spark' || p.p === 'glint') S.add('', o.x, o.y, r * (p.p === 'spark' ? 4.2 : 2.6), r * (p.p === 'spark' ? 4.2 : 2.6), p.p === 'spark' ? o.dir || 0 : h(i, 5.5) * .6, 3, 1, 0, NO, b, o.a * (p.p === 'spark' ? 1.5 : 1.2));
        else if (p.p === 'bubble') S.add('', o.x, o.y, r * 1.5, r * 1.5, 0, 4, .85, h(i, 7.7), NO, body.map(function (v, j) { return v * 1.3 + a[j] * .25; }), o.a);
        else if (p.p === 'strand') S.add('', o.x, o.y, r * 1.5, r * .42, (h(i, 4.4) - .5) * .5 + Math.sin(t * .2 + i) * .05, 5, 1, h(i, 3.3), NO, body.map(function (v, j) { return v * 1.6 + a[j] * .4; }), o.a);
        else if (p.p === 'grain') {
          var gx = (p.v[0] + wind * 22) * side, gy = p.v[1], gl = Math.hypot(gx, gy) || 1, len = r * (1 + Math.min(2.6, gl * .02)), pc2 = PAL.hexLin(h(i, 3.3) < .5 ? p.c : p.c2);
          S.add('', o.x, o.y, len, r * .36, Math.atan2(gy, gx), 6, e * .5, 0, NO, body.map(function (v, j) { return v * pc2[j] * 1.5 + e * a[j]; }), o.a * .7);
        } else if (p.p === 'pixel') S.add('', Math.round(o.x), Math.round(o.y), r * .9, r * .9, 0, 6, .5, 0, NO, h(i, 2.2) < .6 ? a : [.01, .01, .012], o.a);
        else if (p.p === 'wraith') S.add('fx_ghosts', o.x, o.y + Math.sin(t * .4 + i * 2.1) * H * .03, r * 2.6 * .89, r * 2.6, Math.sin(t * .3 + i) * .14, 0, .6, 0, [(i % 8 + .004) / 8, 0, (i % 8 + .996) / 8, 1], a.map(function (v, j) { return v * 1.5 + body[j] * .25; }), Math.min(1, o.a * 1.4));
        else if (p.p === 'wisp') {
          S.add('', o.x, o.y, r * 5, r * 5, 0, 1, 1, 0, NO, a, o.a * .5); S.add('', o.x + Math.sin(t * 2 + i) * r * .15, o.y - r * .4, r * 1.3, r * 2.1, Math.sin(t * 1.3 + i) * .25, 1, 1, 0, NO, b, o.a * 1.5);
        } else if (p.p === 'elmo') {
          S.add('', o.x, o.y - r * .6, r * 2.4, r * 3, 0, 1, 1, 0, NO, a, o.a * .7);
          for (var k = 0; k < 2; k++) S.add('fx_bolts', o.x + (h(i * 3 + k, o.rot) - .5) * r * 1.4, o.y - r * 1.5, r * .9, r * 1.7, (h(i * 5 + k, o.rot) - .5) * 1.1, 0, 1, 0, boltCell(i + k + o.rot), mul(b, 1.8), o.a);
        } else if (p.p === 'ball') {
          var core = Math.max(1, .7 / dim), fq = Math.floor(t * 9 + i * 3);
          S.add('', o.x, o.y, r * 5.5, r * 5.5, 0, 1, 1, 0, NO, a, o.a * .7); S.add('', o.x, o.y, r * 1.7, r * 1.7, 0, 1, 1, 0, NO, [1.6, 1.7, 2], Math.min(1.5, o.a * core * 1.5));
          for (k = 0; k < 4; k++) { var an = h(i * 7 + k, fq) * TAU; if (h(i * 9 + k, fq + .5) < .6) S.add('fx_bolts', o.x + Math.cos(an) * r * 2, o.y + Math.sin(an) * r * 2, r * .8, r * 1.8, an - Math.PI / 2, 0, 1, 0, boltCell(fq + k), mul(a, 2.4), o.a); }
          S.add('', o.x, Math.min(H, o.y + r * 3), r * 9, r * 2.6, 0, 1, 1, 0, NO, a, o.a * .35);
        } else S.add('', o.x, o.y, r * (p.p === 'spore' ? 2.4 : 3.1), r * (p.p === 'spore' ? 2.4 : 3.1), 0, 1, e >= .5 ? 1 : .35, 0, NO, a.map(function (v, j) { return v * 1.1 + b[j] * .5; }), o.a * (p.p === 'spore' ? .85 : 1.15));
      }
    });
    function bitCell(i) { var x = i % 8, y = Math.floor(i / 8); return [(x + .02) / 8, (y + .02) / 4, (x + .98) / 8, (y + .98) / 4]; }
    function boltCell(i) { i = mod(Math.floor(i), 8); return [(i + .01) / 8, 0, (i + .99) / 8, 1]; }
    /* A lantern carries its own light into the air round it. */
    function SHEETGLOW(S, o, r, a) { S.add('', o.x, o.y, r * 5.5, r * 5.5, 0, 1, 1, 0, NO, a, o.a * .4); }
  }

  /* ── Lightning is a plan made from a seed, so any moment of it can be drawn again exactly. A strike flickers twice at
     most and strikes are seconds apart, so a storm never flashes more than three times a second. ── */
  var STRIKES = [];
  function strike(k) {
    while (STRIKES.length <= k) {
      var j = STRIKES.length, prev = STRIKES[j - 1];
      STRIKES.push({ t0: prev ? prev.t0 + 1.2 + hashN(j * 3.1 + .4) * 3 : 1.2, x: .12 + hashN(j * 5.7 + 1) * .76, bolt: hashN(j * 2.3 + 9) < .82, shape: hashN(j * 7.9 + 3), pulses: [[0, 1], [.2 + hashN(j) * .1, .55 + hashN(j + .5) * .25]] });
    }
    return STRIKES[k];
  }
  function flashAt(t) {
    var out = { k: 0, s: 0, x: .5, strike: null };
    for (var k = 0; ; k++) {
      var b = strike(k); if (b.t0 > t) break;
      var u = t - b.t0; if (u > 1.4) continue;
      var s = 0;
      b.pulses.forEach(function (pl) { var d = u - pl[0]; if (d >= 0) s += pl[1] * Math.exp(-d / .075); });
      if (s > out.s) { out.s = s; out.x = b.x; out.strike = b; out.u = u; }
    }
    return out;
  }

  /* The land the next questions about ridges are for: this sky's. A new land is taken up only once its picture is in, so
     travelling never shows half of each. */
  var READY = null, DRAWN = {};
  function use(st) {
    var want = { land: landOf(st), pic: pictureOf(st) }, seed = ((st.landSeed || 1) % 1000 + 1000) % 1000, was = DRAWN[seed];
    if (READY && was && was.pic !== want.pic && !READY(want.pic)) want = was;
    DRAWN[seed] = want;
    CUR.land = want.land; CUR.pic = want.pic; CUR.seed = seed; CUR.rest = st.restH || 0;
    return want.land;
  }

  window.SkyReal = {
    layers: layers, use: use, landOf: landOf, ridgeAt: ridgeAt, crowns: crowns, kindOf: kindOf, urlOf: urlOf, SHEET: SHEET,
    /* The basic 2D sky keeps its own projection; the painted one, when it runs, uses the realistic one. */
    painted: setProj, active: function () { return ON; },
    /* The painter's word on whether a picture is ready to draw. */
    onReady: function (fn) { READY = fn; },
    _atm: ATM, _lands: LANDS, _flashAt: flashAt, V: V
  };
})();
