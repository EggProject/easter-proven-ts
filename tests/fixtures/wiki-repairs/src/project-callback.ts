function twice(run: () => void): void {
  run();
  run();
}

export function printTwice(names: string[]): void {
  const count = names.length;
  twice((): void => {
    console.log(count);
  });
}
