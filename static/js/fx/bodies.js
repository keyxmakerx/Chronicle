// bodies.js: things with weight (window.FXBodies). A small world of round bodies that fall,
// bounce, roll and come to rest on a floor between two walls. It knows nothing
// about drawing: step it, read where the bodies are, and take the knocks it
// reports to hang sparks, sound or a shake on. No DOM, so it runs in tests.
(function (root) {
  'use strict';
  function Bodies(o) {
    o = o || {};
    this.floor = o.floor === undefined ? -0.32 : o.floor; this.left = o.left === undefined ? -0.86 : o.left; this.right = o.right === undefined ? 0.86 : o.right;
    this.gravity = o.gravity === undefined ? 3.2 : o.gravity; this.bounce = o.bounce === undefined ? 0.38 : o.bounce;
    this.grip = o.grip === undefined ? 0.3 : o.grip; this.cap = o.cap || 48;
    this.list = []; this.knocks = [];
  }
  // A body: where it is, how it moves, how far it has turned, how big, what kind.
  Bodies.prototype.add = function (b) {
    var n = { x: b.x || 0, y: b.y || 0, vx: b.vx || 0, vy: b.vy || 0, turn: b.turn || 0, spin: b.spin || 0, r: b.r || 0.03, kind: b.kind || 0, still: 0 };
    this.list.push(n);
    if (this.list.length > this.cap) this.list.shift();
    return n;
  };
  Bodies.prototype._knock = function (x, y, speed, kind) { if (speed > 0.45 && this.knocks.length < 24) this.knocks.push({ x: x, y: y, speed: speed, kind: kind }); };
  // One small step. A body touching a surface loses the part of its sideways
  // speed that slips against it and turns that into spin, which is rolling.
  Bodies.prototype._tick = function (dt) {
    var L = this.list, n = L.length, i, j, a, b, e = this.bounce, g = this.grip;
    for (i = 0; i < n; i++) {
      a = L[i];
      a.vy -= this.gravity * dt; a.x += a.vx * dt; a.y += a.vy * dt; a.turn += a.spin * dt;
      if (a.y - a.r < this.floor) {
        a.y = this.floor + a.r;
        if (a.vy < 0) { var hit = -a.vy; this._knock(a.x, this.floor, hit, a.kind); a.vy = hit > 0.12 ? hit * e : 0; }
        var slip = a.vx + a.spin * a.r; a.vx -= slip * g; a.spin -= slip * g / a.r; a.vx *= 0.999;
      }
      if (a.x - a.r < this.left) { a.x = this.left + a.r; if (a.vx < 0) { this._knock(this.left, a.y, -a.vx, a.kind); a.vx = -a.vx * e; } }
      if (a.x + a.r > this.right) { a.x = this.right - a.r; if (a.vx > 0) { this._knock(this.right, a.y, a.vx, a.kind); a.vx = -a.vx * e; } }
    }
    for (i = 0; i < n; i++) for (j = i + 1; j < n; j++) {
      a = L[i]; b = L[j];
      var dx = b.x - a.x, dy = b.y - a.y, rr = a.r + b.r, d2 = dx * dx + dy * dy;
      if (d2 >= rr * rr || d2 < 1e-10) continue;
      var d = Math.sqrt(d2), nx = dx / d, ny = dy / d, over = (rr - d) * 0.5;
      a.x -= nx * over; a.y -= ny * over; b.x += nx * over; b.y += ny * over;
      var vn = (b.vx - a.vx) * nx + (b.vy - a.vy) * ny;
      if (vn < 0) {
        var k = -(1 + e) * vn * 0.5; a.vx -= nx * k; a.vy -= ny * k; b.vx += nx * k; b.vy += ny * k;
        this._knock(a.x + nx * a.r, a.y + ny * a.r, -vn, a.kind);
        // The surfaces drag on each other as they touch.
        var tx = -ny, ty = nx, vt = (b.vx - a.vx) * tx + (b.vy - a.vy) * ty + a.spin * a.r + b.spin * b.r, f = vt * g * 0.25;
        a.vx += tx * f; a.vy += ty * f; b.vx -= tx * f; b.vy -= ty * f; a.spin -= f / a.r; b.spin -= f / b.r;
      }
    }
    // Bodies pushing each other apart must not push one out of the world.
    for (i = 0; i < n; i++) {
      a = L[i];
      if (a.y - a.r < this.floor) a.y = this.floor + a.r;
      if (a.x - a.r < this.left) a.x = this.left + a.r; else if (a.x + a.r > this.right) a.x = this.right - a.r;
    }
  };
  // Steps the world by dt in small equal ticks, so a slow frame cannot push a
  // body through the floor or a wall. A frame longer than a tenth of a second
  // is cut to that: after a stall the world carries on, it does not leap.
  // Returns the knocks since the last step.
  Bodies.prototype.step = function (dt) {
    dt = Math.min(dt, 0.1);
    var ticks = Math.max(1, Math.min(12, Math.ceil(dt / (1 / 240)))), h = dt / ticks;
    this.knocks = [];
    for (var i = 0; i < ticks; i++) this._tick(h);
    for (i = 0; i < this.list.length; i++) {
      var a = this.list[i], slow = Math.abs(a.vx) + Math.abs(a.vy) < 0.02 && a.y - a.r - this.floor < 0.25;
      a.still = slow ? a.still + dt : 0;
      if (a.still > 0.4) { a.vx *= 0.8; a.spin *= 0.8; }
    }
    return this.knocks;
  };
  // The total of movement left in the world; near nothing once all is at rest.
  Bodies.prototype.energy = function () { var s = 0; this.list.forEach(function (a) { s += a.vx * a.vx + a.vy * a.vy; }); return s; };
  root.FXBodies = Bodies;
})(typeof window !== 'undefined' ? window : globalThis);
