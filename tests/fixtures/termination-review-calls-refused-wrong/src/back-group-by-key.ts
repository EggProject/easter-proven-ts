export function show(): void { for (const one of Map.groupBy([1], (): () => void => show).keys()) { one(); }; }
