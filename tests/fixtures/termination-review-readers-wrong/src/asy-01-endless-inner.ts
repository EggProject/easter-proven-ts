async function* one(): AsyncGenerator<number> {
  while (true) {
    yield 1;
  }
}
async function* two(): AsyncGenerator<number> {
  for await (const value of one()) {
    yield value;
  }
}
async function run(): Promise<number> {
  return (await Array.fromAsync(two())).length;
}
void run();

export {};
