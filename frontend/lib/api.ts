export class ApiError extends Error {
  constructor(message: string, public readonly status: number) { super(message); }
}
export async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const response = await fetch(path, { ...options, headers: { ...(options.body !== undefined ? { 'Content-Type': 'application/json' } : {}), ...options.headers } });
  const value = await response.json();
  if (!response.ok) throw new ApiError(value.error || `Request failed (${response.status}).`, response.status);
  return value;
}
export const fetcher = <T,>(url: string) => request<T>(url);
