export const STATUS_CONFIG: Record<string, { label: string; classes: string }> = {
  VM_STATE_RUNNING: {
    label: 'Running',
    classes: 'bg-green-500/10 text-green-400 border border-green-500/20',
  },
  VM_STATE_STOPPED: {
    label: 'Stopped',
    classes: 'bg-[#1e293b] text-[#8b949e] border border-[#30363d]',
  },
  VM_STATE_STARTING: {
    label: 'Starting',
    classes: 'bg-blue-500/10 text-blue-400 border border-blue-500/20',
  },
  VM_STATE_STOPPING: {
    label: 'Stopping',
    classes: 'bg-amber-500/10 text-amber-400 border border-amber-500/20',
  },
  VM_STATE_RESTARTING: {
    label: 'Restarting',
    classes: 'bg-amber-500/10 text-amber-400 border border-amber-500/20',
  },
  VM_STATE_PENDING: {
    label: 'Provisioning',
    classes: 'bg-blue-500/10 text-blue-400 border border-blue-500/20 animate-pulse',
  },
  VM_STATE_DELETING: {
    label: 'Deleting',
    classes: 'bg-red-500/10 text-red-400 border border-red-500/20',
  },
  VM_STATE_ERROR: {
    label: 'Error',
    classes: 'bg-red-500/10 text-red-400 border border-red-500/20',
  },
};

export function getStatus(s: string | undefined) {
  if (!s) return { label: 'Unknown', classes: 'bg-[#1e293b] text-[#8b949e] border border-[#30363d]' };
  return STATUS_CONFIG[s] || {
    label: s.replace('VM_STATE_', '').replace(/_/g, ' '),
    classes: 'bg-[#1e293b] text-[#8b949e] border border-[#30363d]',
  };
}

export function formatMemory(mib: number | string): string {
  const n = typeof mib === 'string' ? Number(mib) : mib;
  if (!n) return '—';
  if (n >= 1024) return `${(n / 1024).toFixed(1)} GiB`;
  return `${n} MiB`;
}

export function formatDate(iso?: string): string {
  if (!iso) return '—';
  return new Date(iso).toLocaleString();
}
