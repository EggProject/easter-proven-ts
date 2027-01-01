export function triangle(): string[] {
  const count: string[] = [];
  for (let end = 0; end < 10; end++) {
    for (let index = 0; index < end; index++) {
      count.push("b");
    }
  }
  return count;
}
export const probe = (): unknown => triangle();
