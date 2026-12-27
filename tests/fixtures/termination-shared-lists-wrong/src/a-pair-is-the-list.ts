// The list of pairs is its own pair, and a write behind its end makes it longer.
type Pair = [unknown, unknown];
export function swap(pairs: Pair[]): void {
  for (const pair of pairs) {
    pair[pairs.length] = pair;
  }
}
export function run(): void {
  const pairs: any = [];
  pairs.push(pairs);
  swap(pairs);
}
