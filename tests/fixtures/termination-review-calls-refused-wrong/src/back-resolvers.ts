export function show(): void { const made: PromiseWithResolvers<() => void> = Promise.withResolvers(); made.resolve(show); void made.promise.then((got: () => void): void => got()); }
