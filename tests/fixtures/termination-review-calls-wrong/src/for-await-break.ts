class Late { public then(resolve: (step: IteratorResult<number>) => void): void { void run(); resolve({ done: true, value: undefined }); } }
class Steps {
  public [Symbol.asyncIterator](): AsyncIterator<number> {
    return { next(): Promise<IteratorResult<number>> { return new Late() as unknown as Promise<IteratorResult<number>>; } };
  }
}
export async function run(): Promise<void> { for await (const step of new Steps()) { void step; break; } }
