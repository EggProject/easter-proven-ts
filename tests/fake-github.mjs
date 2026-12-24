// The GitHub of the release tests: a server that answers what semantic-release asks the interface of GitHub, and a fake of the program gh.
import { REPOSITORY_ADDRESS } from "#scripts/settings.mjs";
import { createGunzip } from "node:zlib";
import { createServer } from "node:http";

/**
 * A release as semantic-release sends it.
 * @typedef {{ readonly body: string, readonly prerelease: boolean, readonly tag_name: string }} Release
 */

/**
 * A running server: its address, the releases sent to it, also those it refused, the requests that write, and how it is told to refuse a release and to end.
 * @typedef {{ readonly address: string, readonly [Symbol.dispose]: () => void, readonly refuseReleases: () => void, readonly releases: readonly Release[], readonly writes: readonly string[] }} GitHub
 */

/**
 * What the server answers: a text as it stands, everything else as JSON.
 * @typedef {{ readonly body: unknown, readonly status: number }} Answer
 */

const HOST = "127.0.0.1";
const OK = 200;
const CREATED = 201;
const REFUSED = 422;
const { pathname } = new URL(REPOSITORY_ADDRESS);
const REPOSITORY_NAME = pathname.replace("/", "");

// Keeps the releases it creates in FAKE_RELEASES and what it was called with in FAKE_CALLS. With FAKE_OUTAGE set, GitHub gives no answer.
const FAKE_GH = `#!/bin/sh
echo "$*" >>"$FAKE_CALLS"
touch "$FAKE_RELEASES"
if [ "$*" = "api repos/${REPOSITORY_NAME}/pulls/17 --jq .title" ]; then
  printf '%s\\n' "$FAKE_TITLE"
elif [ -n "$FAKE_OUTAGE" ]; then
  echo "HTTP 503" >&2
  exit 1
elif [ "$1 $2" = "release view" ]; then
  if ! grep -Fxq "$3" "$FAKE_RELEASES"; then
    echo "release not found" >&2
    exit 1
  fi
elif [ "$1 $2" = "release create" ]; then
  cat >"$FAKE_NOTES"
  echo "$3" >>"$FAKE_RELEASES"
else
  exit 1
fi
`;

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
      response
        .writeHead(status, { "content-type": "application/json" })
        .end(typeof body === "string" ? body : JSON.stringify(body));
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

/**
 * Starts a GitHub that knows the repository, takes releases, and refuses everything else.
 * @returns {Promise<GitHub>} The server.
 */
const startGitHub = async () => {
  let releaseStatus = CREATED;
  /**
   * The releases sent so far.
   * @type {Release[]}
   */
  const releases = [];
  /**
   * The requests that are no reading.
   * @type {string[]}
   */
  const writes = [];
  const { address, close } = await startServer((call, body) => {
    if (call === `GET /repos/${REPOSITORY_NAME}`) {
      const repository = { clone_url: `${REPOSITORY_ADDRESS}.git`, full_name: REPOSITORY_NAME };
      return { body: repository, status: OK };
    }
    writes.push(...(call.startsWith("GET ") ? [] : [call]));
    if (call !== `POST /repos/${REPOSITORY_NAME}/releases`) {
      return { body: { message: "Refused" }, status: REFUSED };
    }
    releases.push(/** @type {Release} */ (JSON.parse(body)));
    const created = { html_url: `${REPOSITORY_ADDRESS}/releases`, id: releases.length };
    return { body: created, status: releaseStatus };
  });
  return {
    [Symbol.dispose]: close,
    address,
    refuseReleases: () => {
      releaseStatus = REFUSED;
    },
    releases,
    writes,
  };
};

export { FAKE_GH, REPOSITORY_NAME, startGitHub, startServer };
