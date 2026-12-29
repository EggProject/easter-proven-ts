export function run(): void {
  const list = [1];
  for (const value of list) {
    JSON.stringify(list, (_key: string, given: unknown): unknown => {
      if (Array.isArray(given)) {
        given.push(value);
        return 0;
      }
      return given;
    });
  }
}
