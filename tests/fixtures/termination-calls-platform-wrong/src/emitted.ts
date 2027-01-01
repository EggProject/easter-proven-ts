// emit calls the listeners before it returns, and on can raise the event newListener.
import { EventEmitter } from "node:events";
export function send(): void {
  const emitter = new EventEmitter();
  emitter.on("go", (): void => {
    send();
  });
  emitter.emit("go");
}
