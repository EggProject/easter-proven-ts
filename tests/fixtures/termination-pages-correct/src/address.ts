export function names(address: string): string[] {
  const all: string[] = [];
  for (const name of new URL(address).searchParams.keys()) {
    all.push(name);
  }
  return all;
}
