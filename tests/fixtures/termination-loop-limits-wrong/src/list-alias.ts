export function listAlias(waiting: string[], all: string[]): number {
  while (waiting.length > 0) {
    waiting.shift();
    all.push("a");
  }
  return 1;
}
export const probe = (): unknown =>
  (() => {
    const all = ["a"];
    return listAlias(all, all);
  })();
