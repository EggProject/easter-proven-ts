const handlers: Record<string, () => void> = { go: (): void => { return; } };
export function run(event: Event): void { const handler: (() => void) | undefined = handlers[event.type]; if (handler !== undefined) { handler(); } }
