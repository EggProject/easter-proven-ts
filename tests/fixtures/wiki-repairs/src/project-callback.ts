function twice(run: () => void): void {
  run();
  run();
}

export function printTwice(names: string[]): void {
  twice((): void => {
    console.log(names.length);
  });
}
