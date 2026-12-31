export function f(all: URLSearchParams): string {
  let text = "";
  all.forEach((value: string, name: string): void => {
    text += name + value;
  });
  return text;
}
