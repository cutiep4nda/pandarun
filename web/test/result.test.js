import assert from "node:assert/strict";
import { test } from "node:test";
import { describeRejection, describeResult, formatKB, formatMs, wasMeasured } from "../src/result.ts";

const ok = {
  status: "ok", stdout: "hi", stderr: "", compile_output: "", exit_code: 0, signal: null,
  cpu_ms: 1, wall_ms: 2, memory_kb: 3, truncated: false,
};

test("formatMs", () => {
  const cases = [[null, "not available"], [0, "< 1 ms"], [1, "1 ms"], [999, "999 ms"], [1000, "1.00 s"], [3012, "3.01 s"]];
  for (const [input, want] of cases) assert.equal(formatMs(input), want);
});

test("formatKB", () => {
  const cases = [[null, "not available"], [448, "448 KB"], [1023, "1023 KB"], [1024, "1.0 MB"], [131072, "128.0 MB"]];
  for (const [input, want] of cases) assert.equal(formatKB(input), want);
});

test("every status has its own title", () => {
  const statuses = ["ok", "compile_error", "runtime_error", "time_limit", "memory_limit", "internal_error"];
  const titles = statuses.map((status) => describeResult({ ...ok, status }).title);
  assert.equal(new Set(titles).size, statuses.length);
});

test("result details", () => {
  assert.deepEqual(describeResult(ok).details, []);
  assert.match(describeResult({ ...ok, stdout: "" }).details[0], /without printing/);
  assert.match(describeResult({ ...ok, truncated: true }).details[0], /too long/);
  assert.match(describeResult({ ...ok, status: "time_limit" }).details[0], /up to that point/);
  assert.equal(describeResult({ ...ok, status: "runtime_error", exit_code: 3 }).details[0], "Exit code 3.");
  assert.match(describeResult({ ...ok, status: "runtime_error", exit_code: null, signal: 11 }).details[0], /^Ended by signal 11 \(SIGSEGV/);
  assert.equal(describeResult({ ...ok, status: "runtime_error", exit_code: null, signal: 31 }).details[0], "Ended by signal 31.");
});

test("time and memory are only shown if the program ran", () => {
  assert.ok(wasMeasured({ ...ok, status: "memory_limit" }));
  assert.ok(!wasMeasured({ ...ok, status: "compile_error" }));
  assert.ok(!wasMeasured({ ...ok, status: "internal_error" }));
});

test("describeRejection", () => {
  assert.deepEqual(describeRejection(429, "rate_limited", "", "1").details[1], "Try again in 1 second.");
  assert.deepEqual(describeRejection(503, "queue_full", "", null).details[1], "Try again shortly.");
  assert.equal(describeRejection(502, "", "", null).title, "Server unreachable");
  assert.deepEqual(describeRejection(413, "too_large", "source is limited to 65536 bytes.", null).details, ["source is limited to 65536 bytes."]);
});
