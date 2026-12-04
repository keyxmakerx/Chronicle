from pathlib import Path

folder = Path(__file__).resolve().parent
original = folder / 'stage-upstream.js'
text = original.read_text()
edits = (
    (
        "  this.lightRoom(lights);\n  shadowUnder(g, A.x, 392, 58, 8, lights);",
        """  var itemScene = this.opts.itemScene, itemState = itemScene ? itemScene.sample(this, pose, Tg, motionLevel()) : null;
  if (itemState) lights = lights.concat(itemState.lights);
  this.lightRoom(lights);
  if (itemState) itemScene.drawGround(g, itemState);
  shadowUnder(g, A.x, 392, 58, 8, lights);""",
    ),
    (
        "  this.litTarget(g, Tg.x + shake, Tg.y, lights);",
        """  if (itemState) itemScene.drawRear(g, itemState);
  this.litTarget(g, Tg.x + shake, Tg.y, lights);""",
    ),
    (
        "  drawThing(g, this.thing, L, this.t); g.restore(); g.globalAlpha = 1;",
        """  if (!itemState || !itemScene.drawItem(g, itemState)) drawThing(g, this.thing, L, this.t);
  g.restore(); g.globalAlpha = 1;
  if (itemState) itemScene.drawFront(g, itemState);""",
    ),
)
for before, after in edits:
    assert text.count(before) == 1, before
    text = text.replace(before, after)
(folder / 'stage-fixture.js').write_text(text)
