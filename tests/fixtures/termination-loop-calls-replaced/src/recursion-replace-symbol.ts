function recursionReplaceSymbol(): number {
  const found = /a/u;
  found[Symbol.replace] = (): string => String(recursionReplaceSymbol());
  void "a".replace(found, "b");
  return 1;
}
export const probe = (): number => recursionReplaceSymbol();
