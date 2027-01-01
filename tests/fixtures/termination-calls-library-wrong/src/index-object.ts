class Index {
  valueOf(): number {
    return [1].at(this as unknown as number) ?? 0;
  }
}
export function f(): number | undefined {
  return [1].at(new Index() as unknown as number);
}
