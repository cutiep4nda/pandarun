// Pure functions that turn API answers into text for the page.

export type Status = "ok" | "compile_error" | "runtime_error" | "time_limit" | "memory_limit" | "internal_error";

export interface RunResult {
  status: Status;
  stdout: string;
  stderr: string;
  compile_output: string;
  exit_code: number | null;
  signal: number | null;
  cpu_ms: number | null;
  wall_ms: number | null;
  memory_kb: number | null;
  truncated: boolean;
}

export interface Message {
  tone: "plain" | "ok" | "limit" | "error";
  title: string;
  details: string[];
}

export function formatMs(ms: number | null): string {
  if (ms === null) return "not available";
  if (ms === 0) return "< 1 ms";
  return ms < 1000 ? `${ms} ms` : `${(ms / 1000).toFixed(2)} s`;
}

export function formatKB(kb: number | null): string {
  if (kb === null) return "not available";
  return kb < 1024 ? `${kb} KB` : `${(kb / 1024).toFixed(1)} MB`;
}

const signals: Record<number, string> = {
  4: "SIGILL, illegal instruction",
  6: "SIGABRT, aborted",
  7: "SIGBUS, invalid memory access",
  8: "SIGFPE, arithmetic error such as division by zero",
  9: "SIGKILL",
  11: "SIGSEGV, invalid memory access",
};

export function describeResult(r: RunResult): Message {
  const details: string[] = [];
  const message = (tone: Message["tone"], title: string): Message => {
    if (r.truncated) details.push("The output was too long, so only the first part is shown.");
    return { tone, title, details };
  };
  const atLimit = "Time and memory show what was used up to that point, not what the program needs.";
  switch (r.status) {
    case "ok":
      if (!r.stdout && !r.stderr) details.push("The program finished without printing anything.");
      return message("ok", "Finished");
    case "compile_error":
      details.push("The program did not run.");
      return message("error", "Compilation failed");
    case "runtime_error":
      if (r.signal !== null) details.push(`Ended by signal ${r.signal}${signals[r.signal] ? ` (${signals[r.signal]})` : ""}.`);
      else if (r.exit_code !== null) details.push(`Exit code ${r.exit_code}.`);
      return message("error", "Program failed");
    case "time_limit":
      details.push(atLimit);
      return message("limit", "Stopped at the time limit");
    case "memory_limit":
      details.push(atLimit);
      return message("limit", "Stopped at the memory limit");
    default:
      details.push("The server could not run the program. This is not a problem in your code.");
      return message("error", "Server error");
  }
}

/** Whether the program ran, so that time and memory mean something. */
export function wasMeasured(r: RunResult): boolean {
  return r.status !== "compile_error" && r.status !== "internal_error";
}

/** Describes a rejected request. code is empty if the answer was not from Pandarun. */
export function describeRejection(status: number, code: string, message: string, retryAfter: string | null): Message {
  const seconds = Number(retryAfter);
  const retry = seconds > 0 ? `Try again in ${seconds} ${seconds === 1 ? "second" : "seconds"}.` : "Try again shortly.";
  switch (code) {
    case "queue_full":
      return { tone: "limit", title: "Server is busy", details: ["Too many programs are waiting.", retry] };
    case "rate_limited":
      return { tone: "limit", title: "Too many runs", details: ["You reached the limit of runs per minute.", retry] };
    case "sandbox_unavailable":
      return { tone: "error", title: "Server cannot run code", details: ["Its sandbox is not working. The person who runs the server can check it with “pandarun doctor”."] };
    case "shutting_down":
      return { tone: "error", title: "Server is restarting", details: [retry] };
    case "unauthorized":
      return { tone: "error", title: "Token required", details: ["Press Run to enter the token."] };
    case "":
      return { tone: "error", title: "Server unreachable", details: [`Something in between answered with HTTP ${status}.`, retry] };
    default:
      return { tone: "error", title: "Not accepted", details: [message] };
  }
}

export const unreachable: Message = {
  tone: "error",
  title: "Server unreachable",
  details: ["Check your connection and that the server is running. Your code is kept in this browser."],
};
