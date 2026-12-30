export function f(input: HTMLInputElement): void {
  for (const file of input.files ?? []) {
    console.log(file.name);
  }
}
