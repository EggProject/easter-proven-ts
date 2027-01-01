class Own extends Promise<number> { override then<A, B>(a?: ((value: number) => A | PromiseLike<A>) | null, b?: ((reason: unknown) => B | PromiseLike<B>) | null): Promise<A | B> { return super.then(a, b); } }
export async function show(): Promise<number> { return await new Own((resolve: (value: number) => void): void => { resolve(1); }); }
