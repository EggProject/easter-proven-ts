// Every setting of verify.mjs, the check of this example.

// The server listens on a random port of this computer from 3000, the default of "next start", to 4999: two checks side by side choose the same one in 1 of 2,000 cases. Nobody checks that the port is free.
const serverAddress = "http://127.0.0.1";
const lowestPort = 3000;
const portRange = 2000;

// How long the check waits for the server to start: 100 attempts with 200 milliseconds between them, so about 20 seconds. In the container of the repository the server answered the second attempt; the rest is a reserve.
const maximumAttempts = 100;
const retryDelay = 200;

export { lowestPort, maximumAttempts, portRange, retryDelay, serverAddress };
