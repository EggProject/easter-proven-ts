export function fieldAlias(queue: { readonly waiting: string[] }, all: string[]): number {
  while (queue.waiting.length > 0) {
    queue.waiting.shift();
    all.push("a");
  }
  return 1;
}
export const probe = (): unknown =>
  (() => {
    const all = ["a"];
    return fieldAlias({ waiting: all }, all);
  })();
