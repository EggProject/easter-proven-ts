export function doubles(all: Map<string, number>): void {
  all.forEach((value: number, key: string): void => {
    all.set(key, value * 2);
  });
}
