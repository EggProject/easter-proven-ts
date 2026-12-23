export function printLater(names: readonly string[]): void {
  setTimeout((): void => {
    console.log(names.length);
  }, 1000);
}
