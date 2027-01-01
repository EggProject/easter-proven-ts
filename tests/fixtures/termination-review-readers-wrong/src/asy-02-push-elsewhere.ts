const kept = [1, 2];
async function* one(): AsyncGenerator<number> {
  for (const value of kept) {
    yield value;
  }
}
async function* two(): AsyncGenerator<number> {
  for await (const value of one()) {
    kept.push(value);
    yield value;
  }
}
async function run(): Promise<number> {
  return (await Array.fromAsync(two())).length;
}
void run();

export {};
