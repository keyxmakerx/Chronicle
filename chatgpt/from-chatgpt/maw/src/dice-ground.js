/**
 * Measure the support point after rotation and scaling. The physical body and
 * the enlarged inspection pose share the same hull, but only the body knows
 * about contact with the tray.
 */
export function trayLift(vertices, orientation, scale=1) {
  const {x,y,z,w}=orientation;
  const xx=x+x, zz=z+z;
  const a=xx*y+zz*w;
  const b=1-(xx*x+zz*z);
  const c=zz*y-xx*w;
  let lowest=Infinity;
  for (const vertex of vertices) {
    lowest=Math.min(lowest,a*vertex.x+b*vertex.y+c*vertex.z);
  }
  return -lowest*scale;
}

export function heightAboveTray(y,vertices,rotation,scale,clearance=0) {
  return Math.max(y,trayLift(vertices,rotation,scale)+clearance);
}
