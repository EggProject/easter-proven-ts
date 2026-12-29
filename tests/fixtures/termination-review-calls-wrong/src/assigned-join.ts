const shared: { join: () => string } = [1];
shared.join = (): string => start();
export function start(): string { return `${shared}`; }
