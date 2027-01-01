interface Kept {
  toJSON(): unknown;
}
function make(): Kept {
  return { toJSON: (): unknown => ({ next: make() }) };
}
export function f(): string {
  return JSON.stringify(make());
}
