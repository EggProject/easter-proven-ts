export function run(all: Map<string, number>): string {
  for (const [key, value] of all.entries()) {
    all.set(key, value * 2);
  }
  return JSON.stringify([...all]);
}
