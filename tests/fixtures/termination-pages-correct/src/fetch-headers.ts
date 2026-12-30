export async function load(address: string): Promise<string[]> {
  const answer = await fetch(address);
  const all: string[] = [];
  for (const [name, value] of answer.headers) {
    all.push(`${name}: ${value}`);
  }
  return all;
}
