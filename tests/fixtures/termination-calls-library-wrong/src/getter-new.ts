function make(): object {
  return {
    get next(): object {
      return make();
    },
  };
}
export function f(): string {
  return JSON.stringify(make());
}
