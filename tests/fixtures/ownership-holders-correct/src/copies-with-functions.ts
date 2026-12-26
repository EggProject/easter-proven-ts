import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export type Listener = () => void;
export class Store {
  private listeners: Listener[] = [];
  subscribe(listener: Listener): Listener {
    this.listeners.push(listener);
    return (): void => {
      this.listeners = this.listeners.filter((other: Listener): boolean => other !== listener);
    };
  }
}
export interface Dialog {
  title: string;
  close: Listener;
}
export function later(dialog: Dialog): string {
  const { title, close } = dialog;
  setTimeout((): void => {
    close();
  }, 0);
  return title + dialog.title;
}
