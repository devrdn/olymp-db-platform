import { describe, expect, test } from "vitest";

import { ApiError, request, requestDownload } from "./client";

function respondWith(body: unknown, status: number): typeof fetch {
  return async () =>
    new Response(JSON.stringify(body), {
      status,
      headers: { "content-type": "application/json" },
    });
}

describe("request", () => {
  test("returns nothing for a 204, without trying to read a body", async () => {
    const fetchImpl: typeof fetch = async () => new Response(null, { status: 204 });

    await expect(
      request("/contests/1/languages", { method: "PUT", fetchImpl }),
    ).resolves.toBeUndefined();
  });

  // A save of the contest names the version it stored in a header.
  test("hands an answer's headers to onHeaders, and only an answer that succeeded", async () => {
    const seen: (string | null)[] = [];
    const onHeaders = (headers: Headers) => seen.push(headers.get("contest-version"));
    const stored: typeof fetch = async () => new Response(null, { status: 204, headers: { "contest-version": "4" } });

    await request("/contests/1/languages", { method: "PUT", fetchImpl: stored, onHeaders });
    await request("/contests/1/languages", {
      method: "PUT",
      fetchImpl: respondWith({ error: { code: "contest_changed", message: "" } }, 409),
      onHeaders,
    }).catch(() => undefined);

    expect(seen).toEqual(["4"]);
  });

  test("hands a download's headers to onHeaders too, so the option is never passed in vain", async () => {
    const seen: (string | null)[] = [];
    const fetchImpl: typeof fetch = async () =>
      new Response("a,b\n", { status: 200, headers: { "contest-version": "4" } });

    await requestDownload("/contests/1/results.csv", { fetchImpl, onHeaders: (h) => seen.push(h.get("contest-version")) });

    expect(seen).toEqual(["4"]);
  });

  test("raises the machine code the server sent, not its human message", async () => {
    const fetchImpl = respondWith(
      {
        error: {
          code: "enrollment_closed",
          message: "Enrollment is closed",
          request_id: "req-7c1",
        },
      },
      409,
    );

    const failure = await request("/contests/1/enroll", {
      method: "POST",
      fetchImpl,
    }).catch((e: unknown) => e);

    expect(failure).toBeInstanceOf(ApiError);
    expect(failure).toMatchObject({
      code: "enrollment_closed",
      status: 409,
      requestId: "req-7c1",
    });
  });

  test("still raises a typed failure when the gateway answers with HTML", async () => {
    const fetchImpl: typeof fetch = async () =>
      new Response("<html><body>502 Bad Gateway</body></html>", {
        status: 502,
        headers: { "content-type": "text/html" },
      });

    const failure = await request("/contests", { fetchImpl }).catch((e: unknown) => e);

    expect(failure).toBeInstanceOf(ApiError);
    expect(failure).toMatchObject({ code: "unreachable", status: 502 });
  });

  test("sends a JSON body to the versioned API path", async () => {
    let seen: { url: string; init?: RequestInit } | undefined;
    const fetchImpl: typeof fetch = async (url, init) => {
      seen = { url: String(url), init };
      return new Response(null, { status: 204 });
    };

    await request("/contests/1/status", {
      method: "POST",
      body: { status: "published" },
      fetchImpl,
    });

    expect(seen?.url).toBe("/api/v1/contests/1/status");
    expect(seen?.init?.headers).toMatchObject({ "content-type": "application/json" });
    expect(seen?.init?.body).toBe('{"status":"published"}');
  });

  test("sends a Blob body as-is, with no content type declared for it", async () => {
    let seen: RequestInit | undefined;
    const fetchImpl: typeof fetch = async (_url, init) => {
      seen = init;
      return new Response(null, { status: 204 });
    };
    const chunk = new Blob([new Uint8Array([1, 2, 3])]);

    await request("/contests/1/game/uploads/u1/chunk?offset=0", {
      method: "PUT",
      rawBody: chunk,
      fetchImpl,
    });

    expect(seen?.body).toBe(chunk);
    expect(seen?.headers).not.toMatchObject({ "content-type": expect.anything() });
  });

  test("carries an abort signal through to fetch", async () => {
    let seen: RequestInit | undefined;
    const fetchImpl: typeof fetch = async (_url, init) => {
      seen = init;
      return new Response(null, { status: 204 });
    };
    const controller = new AbortController();

    await request("/x", { fetchImpl, signal: controller.signal });

    expect(seen?.signal).toBe(controller.signal);
  });

  test("reports a signal that ran out as the API being unreachable", async () => {
    const fetchImpl: typeof fetch = async () => {
      throw new DOMException("The operation was aborted due to timeout", "TimeoutError");
    };

    const failure = await request("/contests", { fetchImpl }).catch((e: unknown) => e);

    expect(failure).toBeInstanceOf(ApiError);
    expect(failure).toMatchObject({ code: "unreachable", status: 504 });
  });

  test("passes a caller's own abort through, as it is a cancellation and not a failure", async () => {
    const abort = new DOMException("The operation was aborted", "AbortError");
    const fetchImpl: typeof fetch = async () => {
      throw abort;
    };

    const failure = await request("/contests", { fetchImpl }).catch((e: unknown) => e);

    expect(failure).toBe(abort);
  });
});

describe("what an error is about", () => {
  test("carries the subject the server named beside the code", async () => {
    const fetchImpl = respondWith(
      { error: { code: "query_function_not_supported", message: "not allowed" }, subject: "pg_sleep" },
      400,
    );

    await expect(request("/x", { fetchImpl })).rejects.toMatchObject({
      code: "query_function_not_supported",
      subject: "pg_sleep",
    });
  });

  test("leaves the subject undefined when the server named none", async () => {
    const fetchImpl = respondWith({ error: { code: "invalid_request", message: "no" } }, 400);

    await expect(request("/x", { fetchImpl })).rejects.toMatchObject({
      code: "invalid_request",
      subject: undefined,
    });
  });

  test("carries the position a syntax error named beside the code", async () => {
    const fetchImpl = respondWith(
      { error: { code: "query_parse_error", message: "bad" }, subject: 'syntax error at or near "FRO"', position: 15 },
      400,
    );

    await expect(request("/x", { fetchImpl })).rejects.toMatchObject({
      code: "query_parse_error",
      position: 15,
    });
  });

  test("carries what a refusal holds beside its error object, apart from the subject and the position", async () => {
    const fetchImpl = respondWith(
      { error: { code: "rejudge_plan_changed", message: "changed" }, subject: "s", preview: { plan_digest: "ab" } },
      409,
    );

    const failure = await request("/x", { fetchImpl }).catch((e: unknown) => e);
    expect(failure).toMatchObject({ code: "rejudge_plan_changed", data: { preview: { plan_digest: "ab" } } });
    expect((failure as ApiError).data).not.toHaveProperty("subject");
  });

  test("leaves the data undefined when the refusal holds nothing more", async () => {
    const fetchImpl = respondWith({ error: { code: "invalid_request", message: "no" }, subject: "s" }, 400);

    await expect(request("/x", { fetchImpl })).rejects.toMatchObject({ code: "invalid_request", data: undefined });
  });

  test("leaves the position undefined when the server named none", async () => {
    const fetchImpl = respondWith({ error: { code: "query_too_long", message: "no" } }, 400);

    await expect(request("/x", { fetchImpl })).rejects.toMatchObject({
      code: "query_too_long",
      position: undefined,
    });
  });
});

describe("a request the page may not outlive", () => {
  test("carries keepalive and credentials through to fetch", async () => {
    let seen: RequestInit | undefined;
    const fetchImpl: typeof fetch = async (_url, init) => {
      seen = init;
      return new Response(null, { status: 204 });
    };

    await request("/x", { method: "PUT", body: {}, fetchImpl, keepalive: true, credentials: "same-origin" });

    expect(seen?.keepalive).toBe(true);
    expect(seen?.credentials).toBe("same-origin");
  });

  test("leaves both unset when the caller named neither", async () => {
    let seen: RequestInit | undefined;
    const fetchImpl: typeof fetch = async (_url, init) => {
      seen = init;
      return new Response(null, { status: 204 });
    };

    await request("/x", { fetchImpl });

    expect(seen).not.toHaveProperty("keepalive");
    expect(seen).not.toHaveProperty("credentials");
  });
});

describe("when to ask again", () => {
  function refusedWith(retryAfter: string | null): typeof fetch {
    return async () => {
      const headers = new Headers({ "content-type": "application/json" });
      if (retryAfter !== null) headers.set("Retry-After", retryAfter);
      return new Response(JSON.stringify({ error: { code: "workspace_too_often", message: "slow down" } }), {
        status: 429,
        headers,
      });
    };
  }

  test("carries the seconds a 429 said to wait", async () => {
    await expect(request("/x", { fetchImpl: refusedWith("17") })).rejects.toMatchObject({
      code: "workspace_too_often",
      retryAfterSeconds: 17,
    });
  });

  test("leaves the wait undefined when the server named none", async () => {
    await expect(request("/x", { fetchImpl: refusedWith(null) })).rejects.toMatchObject({
      retryAfterSeconds: undefined,
    });
  });

  test("ignores a wait that is not a whole number of seconds", async () => {
    await expect(request("/x", { fetchImpl: refusedWith("soon") })).rejects.toMatchObject({
      retryAfterSeconds: undefined,
    });
  });
});

describe("requestDownload", () => {
  test("returns the body as a blob and the file name the server gave", async () => {
    const fetchImpl: typeof fetch = async () =>
      new Response("place,prize\r\n1,\r\n", {
        status: 200,
        headers: {
          "content-type": "text/csv; charset=utf-8",
          "content-disposition": 'attachment; filename="results-7d6b-20261102T120000Z.csv"',
        },
      });

    const { blob, fileName } = await requestDownload("/contests/7d6b/results/export", {
      method: "POST",
      body: { format: "csv" },
      fetchImpl,
    });

    expect(await blob.text()).toBe("place,prize\r\n1,\r\n");
    expect(blob.type).toContain("text/csv");
    expect(fileName).toBe("results-7d6b-20261102T120000Z.csv");
  });

  test("has no file name when the server gave none", async () => {
    const fetchImpl: typeof fetch = async () => new Response("{}", { status: 200 });

    const { fileName } = await requestDownload("/x", { fetchImpl });

    expect(fileName).toBeNull();
  });

  test("turns an API error envelope into ApiError with its code", async () => {
    const fetchImpl = respondWith(
      { error: { code: "results_too_many_rows", message: "too many", request_id: "req-9" } },
      409,
    );

    const failure = await requestDownload("/contests/7d6b/results/export", {
      method: "POST",
      body: {},
      fetchImpl,
    }).catch((e: unknown) => e);

    expect(failure).toBeInstanceOf(ApiError);
    expect(failure).toMatchObject({ code: "results_too_many_rows", status: 409, requestId: "req-9" });
  });

  test("sends the JSON body with its content type and the given credentials", async () => {
    let seen: { url: string; init?: RequestInit } | undefined;
    const fetchImpl: typeof fetch = async (url, init) => {
      seen = { url: String(url), init };
      return new Response("x", { status: 200 });
    };

    await requestDownload("/contests/7d6b/results/export", {
      method: "POST",
      body: { format: "json" },
      credentials: "same-origin",
      fetchImpl,
    });

    expect(seen?.url).toBe("/api/v1/contests/7d6b/results/export");
    expect(seen?.init?.method).toBe("POST");
    expect(seen?.init?.headers).toMatchObject({ "content-type": "application/json" });
    expect(seen?.init?.body).toBe('{"format":"json"}');
    expect(seen?.init?.credentials).toBe("same-origin");
  });
});
