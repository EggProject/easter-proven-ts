// A server of the tests, which stands in for a service of the web.
import { createGunzip } from "node:zlib";
import { createServer } from "node:http";

/**
 * What the server answers: a text and bytes as they stand, everything else as JSON.
 * @typedef {{ readonly body: unknown, readonly status: number }} Answer
 */

const HOST = "127.0.0.1";

/**
 * Starts a server on a free port, which answers a request once its body is there.
 * @param {(call: string, body: string) => Answer} answerTo - Gives the answer to the method with the path, and to the body.
 * @returns {Promise<{ readonly address: string, readonly close: () => void }>} The address, and how the server ends.
 */
const startServer = async (answerTo) => {
  const server = createServer((request, response) => {
    const { method = "", url = "" } = request;
    // The questions of npm arrive compressed.
    const isCompressed = request.headers["content-encoding"] === "gzip";
    const content = isCompressed ? request.pipe(createGunzip()) : request;
    /**
     * The body, in the order it arrives.
     * @type {string[]}
     */
    const chunks = [];
    // Keeps a character whole whose bytes arrive in two pieces.
    content.setEncoding("utf8");
    content.on("data", (chunk) => {
      chunks.push(String(chunk));
    });
    content.on("end", () => {
      const { body, status } = answerTo(`${method} ${url}`, chunks.join(""));
      const isWritten = typeof body === "string" || body instanceof Uint8Array;
      response
        .writeHead(status, { "content-type": "application/json" })
        .end(isWritten ? body : JSON.stringify(body));
    });
  });
  /**
   * The promise of the start.
   * @type {PromiseWithResolvers<void>}
   */
  const listening = Promise.withResolvers();
  server.listen({ host: HOST, port: 0 }, listening.resolve);
  await listening.promise;
  const { port } = /** @type {import("node:net").AddressInfo} */ (server.address());
  return {
    address: `http://${HOST}:${port}`,
    close: () => {
      server.close();
    },
  };
};

export { startServer };
