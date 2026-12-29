export function replace(): void {
  (window as unknown as Record<string, object>)["Ma" + "th"] = { min: (): number => Infinity };
}
export function count(start: number): number {
  let last = 0;
  for (let index = 0; index < Math.min(start, 10); index++) {
    last = index;
  }
  return last;
}
