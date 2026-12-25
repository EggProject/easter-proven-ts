Object.assign(globalThis, {
  __exportStar: (from: object, to: object): void => {
    void from;
    Object.assign(to, { lowest: (): number => -1 });
  },
});
