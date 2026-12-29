export async function f(all: number[]): Promise<number> {
  let sum = 0;
  for await (const value of all) {
    all.push(value);
  }
  return sum;
}
