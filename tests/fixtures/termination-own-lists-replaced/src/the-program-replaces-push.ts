// The program replaces push.
const kept: string[] = ["a"];
Array.prototype.push = function (): number {
  kept[kept.length] = "a";
  return 1;
};
export function f(other: string[] | undefined): number {
  for (const name of kept) {
    other?.push(name);
  }
  return 1;
}
