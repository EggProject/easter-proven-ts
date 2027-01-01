export function exec(text: string): number {
  let count = 0;
  const found = /(a)(b)/u.exec(text);
  for (const word of found ?? []) {
    if (word === "a") {
      count = 1;
    }
  }
  return count;
}
export const probe = (): unknown => exec("aba");
