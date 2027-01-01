export function callField(from: ReadonlySet<number>, box: { readonly width: number }): number {
  let last = 0;
  for (const item of from) { last = box.width + item; }
  return last;
}
