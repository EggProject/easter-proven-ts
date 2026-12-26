// A limit that an async function raises.
let limit = 3;
async function load(): Promise<number> {
  limit += 1;
  return 1;
}
export function f(): number {
  let count = 0;
  for (let index = 0; index < limit; index++) {
    void load();
    count = 1;
  }
  return count;
}
