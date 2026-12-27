// sort gives the list itself and no copy.
export function run(): void {
  const list: string[] = ["a"];
  const sorted = list.sort();
  for (const entry of list) {
    sorted.push(entry);
  }
}
