function clearLater(names: string[]): void {
  setTimeout((): void => {
    names.splice(0);
  }, 1000);
}

export function countAfterClearing(names: string[]): number {
  clearLater(names);
  return names.length;
}
