const listeners: (() => void)[] = [];
export function subscribe(): void {
  const listener = (): void => { const at: number = listeners.indexOf(listener); if (at >= 0) { listeners.splice(at, 1); } };
  listeners.push(listener);
}
