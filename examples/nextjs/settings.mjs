// Every setting of verify.mjs, the check of this example.

// The server listens on a free port of this computer: a random one from 3000 to 4999, so that two checks side by side rarely meet.
const serverAddress = "http://127.0.0.1";
const lowestPort = 3000;
const portRange = 2000;

// How long the check waits for the server to start: 100 attempts with 200 milliseconds between them.
const maximumAttempts = 100;
const retryDelay = 200;

export { lowestPort, maximumAttempts, portRange, retryDelay, serverAddress };
