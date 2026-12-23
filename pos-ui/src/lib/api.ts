import type { CreateOrderRequest, MenuResponse, OrderResponse } from '@pos/shared';

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

async function parseError(res: Response): Promise<ApiError> {
  try {
    const data = (await res.json()) as { error?: string; message?: string };
    return new ApiError(
      res.status,
      data.error ?? 'request_failed',
      data.message ?? `Permintaan gagal (HTTP ${res.status})`,
    );
  } catch {
    return new ApiError(res.status, 'request_failed', `Permintaan gagal (HTTP ${res.status})`);
  }
}

export async function fetchMenu(): Promise<MenuResponse> {
  const res = await fetch('/api/menu');
  if (!res.ok) throw await parseError(res);
  return (await res.json()) as MenuResponse;
}

export async function createOrder(
  payload: CreateOrderRequest,
  idempotencyKey: string,
): Promise<OrderResponse> {
  const res = await fetch('/api/orders', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey,
    },
    body: JSON.stringify(payload),
  });
  if (!res.ok) throw await parseError(res);
  return (await res.json()) as OrderResponse;
}

export async function fetchOrders(day?: string): Promise<OrderResponse[]> {
  const query = day ? `?day=${encodeURIComponent(day)}` : '';
  const res = await fetch(`/api/orders${query}`);
  if (!res.ok) throw await parseError(res);
  return (await res.json()) as OrderResponse[];
}
