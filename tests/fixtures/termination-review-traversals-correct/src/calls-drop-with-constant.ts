function* three(): Generator<number, void> {
  let n = 0;
  for (;;) {
    n += 1;
    yield n;
  }
}
const skipped = 2;
export const all = (): number[] => three().drop(skipped).take(3).toArray();
