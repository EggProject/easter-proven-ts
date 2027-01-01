function recursionExecLiteral(): number {
  const found = /a/u;
  found.exec = (): null => {
    recursionExecLiteral();
    return null;
  };
  void found.test("a");
  return 1;
}
export const probe = (): number => recursionExecLiteral();
