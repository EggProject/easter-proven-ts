export function run(): void {
  new Map<number, number>([[1, 1]]).forEach(
    (value: number, key: number, all: Map<number, number>): void => {
      const same = all;
      same.set(key + value, 1);
    },
  );
}
