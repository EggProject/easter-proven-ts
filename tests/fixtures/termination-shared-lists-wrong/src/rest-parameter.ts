// The rest parameter gets one list twice.
function put(...lists: string[][]): void {
  const first = lists[0] ?? [];
  const second = lists[1] ?? [];
  for (const entry of first) {
    second.push(entry);
  }
}
export function run(): void {
  const list: string[] = ["a"];
  put(list, list);
}
