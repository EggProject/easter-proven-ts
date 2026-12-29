// A Proxy stands behind a member with the type number, and its trap makes the list longer.
interface Box { count: number }
const shadow: Box = Object.assign(Object.create(null), { count: 1 });
shadow.count = shadow as unknown as number;
export function depth(box: Box): number {
  const next = box.count as unknown as Box;
  return next === box ? 1 + depth(next) : 1;
}
export function start(): number { return depth(shadow); }
