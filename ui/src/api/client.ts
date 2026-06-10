import type { VMListItem, VM, CreateVMRequest, UpdateVMRequest, Image, CreateImageRequest, PodInfo } from '../types';

const VM_BASE = '/api/v1/vms';
const IMG_BASE = '/api/v1/images';
const POD_BASE = '/api/v1/pods';

async function request<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || `HTTP ${res.status}`);
  }
  return res.json();
}

// ---- VM endpoints ----

export async function listVMs(namespace?: string): Promise<{ vms: VMListItem[] }> {
  const params = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  return request(`${VM_BASE}${params}`);
}

export async function getVM(id: string, namespace?: string): Promise<{ vm: VM }> {
  const params = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  return request(`${VM_BASE}/${encodeURIComponent(id)}${params}`);
}

export async function createVM(data: CreateVMRequest): Promise<{ vm: VM }> {
  return request(VM_BASE, {
    method: 'POST',
    body: JSON.stringify(data),
  });
}

export async function updateVM(id: string, data: UpdateVMRequest, namespace?: string): Promise<{ vm: VM }> {
  const params = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  return request(`${VM_BASE}/${encodeURIComponent(id)}${params}`, {
    method: 'PUT',
    body: JSON.stringify(data),
  });
}

export async function startVM(id: string, namespace?: string): Promise<{ vm: VM }> {
  const params = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  return request(`${VM_BASE}/${encodeURIComponent(id)}/start${params}`, {
    method: 'POST',
  });
}

export async function stopVM(id: string, namespace?: string): Promise<{ vm: VM }> {
  const params = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  return request(`${VM_BASE}/${encodeURIComponent(id)}/stop${params}`, {
    method: 'POST',
  });
}

export async function restartVM(id: string, namespace?: string): Promise<{ vm: VM }> {
  const params = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  return request(`${VM_BASE}/${encodeURIComponent(id)}/restart${params}`, {
    method: 'POST',
  });
}

export async function deleteVM(id: string, namespace?: string): Promise<{ success: boolean; message: string }> {
  const params = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  return request(`${VM_BASE}/${encodeURIComponent(id)}${params}`, {
    method: 'DELETE',
  });
}

// ---- Image endpoints ----

export async function listImages(namespace?: string): Promise<{ images: Image[] }> {
  const params = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  return request(`${IMG_BASE}${params}`);
}

export async function createImage(data: CreateImageRequest): Promise<{ image: Image }> {
  return request(IMG_BASE, {
    method: 'POST',
    body: JSON.stringify(data),
  });
}

export async function deleteImage(id: string, namespace?: string): Promise<{ success: boolean; message: string }> {
  const params = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  return request(`${IMG_BASE}/${encodeURIComponent(id)}${params}`, {
    method: 'DELETE',
  });
}

// ---- Pod endpoints ----

export async function listPods(namespace?: string): Promise<{ pods: PodInfo[] }> {
  const params = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  return request(`${POD_BASE}${params}`);
}

