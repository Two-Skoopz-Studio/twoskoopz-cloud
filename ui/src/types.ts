export interface VM {
  id?: string;
  name: string;
  namespace: string;
  cpu_cores: number;
  memory_mib: number | string;  // API may return string
  ip_address: string;
  image_url?: string;
  cloud_init_image_url?: string;
  status?: string;              // list/ws uses "status"
  state?: string;               // detail API uses "state"
  created_at?: string;
  updated_at?: string;
}

export interface VMListItem {
  id: string;
  name: string;
  namespace: string;
  cpu_cores: number;
  memory_mib: number;
  ip_address: string;
  image_url: string;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface Image {
  name: string;
  namespace: string;
  image_url: string;
  storage_size: string;
  phase: string;
  progress: string;
  size_bytes: number;
}

export interface PodInfo {
  name: string;
  namespace: string;
  status: string;
  node: string;
  age: string;
  vm_name: string;
}

export interface CreateVMRequest {
  name: string;
  cpu_cores: number;
  memory_mib: number;
  ip_address?: string;
  cloud_init_image_url: string;
  namespace?: string;
  username?: string;
  ssh_key?: string;
}

export interface CreateImageRequest {
  image_url: string;
  name?: string;
  namespace?: string;
  storage_size?: string;
}

export interface UpdateVMRequest {
  cpu_cores?: number;
  memory_mib?: number;
  ip_address?: string;
  cloud_init_image_url?: string;
}

