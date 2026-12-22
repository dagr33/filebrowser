import { fetchURL, fetchJSON } from "./utils";

export async function recipients() {
  return fetchJSON<TransferRecipient[]>("/api/transfers/recipients");
}

// This is called periodically in the background, so it opts out of renewing the
// token: otherwise an idle session would be kept alive forever.
export async function list(): Promise<Transfer[]> {
  const res = await fetchURL("/api/transfers", {}, false);
  return res.json();
}

export async function markRead(ids: number[]) {
  await fetchURL("/api/transfers/read", {
    method: "POST",
    body: JSON.stringify({ ids }),
  });
}

export async function send(
  to: number,
  paths: string[],
  files: File[],
  message: string
) {
  // The server consumes the form as a stream: the recipient must come first.
  const body = new FormData();
  body.append("to", to.toString());
  body.append("message", message);
  paths.forEach((path) => body.append("path", path));
  files.forEach((file) => body.append("file", file));

  await fetchURL("/api/transfers", { method: "POST", body });
}
