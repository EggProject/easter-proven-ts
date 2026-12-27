const sharedNames: string[] = ["Ada"];

function printLater(names: readonly string[]): void {
  setTimeout((): void => {
    console.log(names.length);
  }, 1000);
}

export function printSharedNames(): void {
  printLater([...sharedNames]);
}
