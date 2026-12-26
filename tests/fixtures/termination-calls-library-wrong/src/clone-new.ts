function make(): object {
  return {
    get next(): object {
      return make();
    },
  };
}
export function f(): object {
  return structuredClone(make());
}
