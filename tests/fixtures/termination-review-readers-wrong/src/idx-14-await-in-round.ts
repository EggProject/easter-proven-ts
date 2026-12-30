function* read(list: number[]): Generator<number> {
  for (let index = 0; index < list.length; index++) {
    yield list[index] ?? 0;
  }
}
const kept: number[] = [1, 2];
async function all(): Promise<void> {
  for (const value of read(kept)) {
    kept.length > 100000000 ? console.log(value) : undefined;
    await grow();
  }
}
async function grow(): Promise<void> {
  kept.push(1);
}
void all();

export {};
