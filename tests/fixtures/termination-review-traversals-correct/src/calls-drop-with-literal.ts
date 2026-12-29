function* three(): Generator<number, void> {
  let n = 0;
  for (;;) {
    n += 1;
    yield n;
  }
}
export const all = (): number[] => three().drop(2).take(3).toArray();
