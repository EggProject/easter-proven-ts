export function run(): void { const socket: WebSocket = new WebSocket("ws://a/"); socket.addEventListener("message", (event: MessageEvent<string>): void => { socket.send(event.data); }); }
