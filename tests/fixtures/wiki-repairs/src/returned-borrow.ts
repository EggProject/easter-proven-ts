const sharedNames: string[] = ["Ada"];

export function allNames(): string[] {
  return [...sharedNames];
}

export function sortNames(names: string[]): string[] {
  names.sort();
  return names;
}
