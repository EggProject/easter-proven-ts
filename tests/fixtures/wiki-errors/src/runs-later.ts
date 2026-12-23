export function clearLater(names: string[]): void {
  setTimeout((): void => {
    names.splice(0);
  }, 1000);
}
