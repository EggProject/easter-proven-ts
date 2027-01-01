function own(): void { void 0; }
export async function start(): Promise<void> { const got: () => void = await Promise.resolve(own); got(); }
