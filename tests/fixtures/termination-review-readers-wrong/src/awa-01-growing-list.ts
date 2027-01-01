export async function f(): Promise<number> {
  const all = [1];
  let sum = 0;
  for await (const value of all) {
    sum = value;
    all.push(value);
  }
  return sum;
}
