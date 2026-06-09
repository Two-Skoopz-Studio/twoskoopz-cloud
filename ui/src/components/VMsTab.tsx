import { Link } from 'react-router-dom';
import type { VMListItem } from '../types';
import VMActionBar from './VMActionBar';

const statusConfig: Record<string, { label: string; classes: string }> = {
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

function getStatus(status: string | undefined) {
  if (!status) return { label: 'Unknown', classes: 'bg-[#1e293b] text-[#8b949e] border border-[#30363d]' };
  return statusConfig[status] || {
    label: status.replace('VM_STATE_', '').replace(/_/g, ' '),
    classes: 'bg-[#1e293b] text-[#8b949e] border border-[#30363d]',
  };
}

function formatMemory(mib: number | string): string {
  const n = typeof mib === 'string' ? Number(mib) : mib;
  if (!n) return '—';
  if (n >= 1024) return `${(n / 1024).toFixed(1)} GiB`;
  return `${n} MiB`;
}

interface Props {
  vms: VMListItem[];
  loading: string | null;
  onAction: (vmName: string, vmNamespace: string, action: string) => void;
}

export default function VMsTab({ vms, loading, onAction }: Props) {
  if (vms.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center py-24 text-[#5c6370]">
        <svg className="w-12 h-12 mb-4 text-[#1e293b]" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <rect x="2" y="3" width="20" height="14" rx="2" />
          <path d="M8 21h8M12 17v4" />
        </svg>
        <p className="text-sm font-medium">No VMs found</p>
        <p className="text-xs mt-1">Create a virtual machine to get started.</p>
      </div>
    );
  }

  return (
    <div className="rounded-xl border border-[#1e293b] overflow-hidden bg-[#0d1117]">
      {/* Table wrapper */}
      <div className="overflow-x-auto">
        <table className="min-w-full divide-y divide-[#1e293b]">
          <thead>
            <tr className="bg-[#0d1117]">
              <th className="px-4 py-3 text-left text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                Name
              </th>
              <th className="px-4 py-3 text-left text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                Namespace
              </th>
              <th className="px-4 py-3 text-left text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                Status
              </th>
              <th className="px-4 py-3 text-left text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                CPU
              </th>
              <th className="px-4 py-3 text-left text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                Memory
              </th>
              <th className="px-4 py-3 text-left text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                IP Address
              </th>
              <th className="px-4 py-3 text-right text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                Actions
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#1e293b]">
            {vms.map((vm) => {
              const vmKey = `${vm.id}:${vm.namespace}`;
              const activeAction = loading?.startsWith(vmKey)
                ? loading.split(':').slice(1).join(':')
                : null;
              const status = getStatus(vm.status);

              return (
                <tr
                  key={`${vm.namespace}/${vm.id}`}
                  className="transition-colors hover:bg-[#131820] group"
                >
                  {/* VM Name — clickable link using UUID */}
                  <td className="px-4 py-3 text-sm font-medium">
                    <Link
                      to={`/vms/${encodeURIComponent(vm.namespace)}/${encodeURIComponent(vm.id)}`}
                      className="text-blue-400 hover:text-blue-300 transition-colors hover:underline underline-offset-2 decoration-blue-500/30"
                    >
                      {vm.name}
                    </Link>
                  </td>
                  <td className="px-4 py-3 text-sm text-[#8b949e]">{vm.namespace}</td>
                  <td className="px-4 py-3">
                    <span className={`inline-flex px-2.5 py-0.5 text-[11px] font-medium rounded-full ${status.classes}`}>
                      {status.label}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-sm text-[#8b949e] font-mono">{vm.cpu_cores}</td>
                  <td className="px-4 py-3 text-sm text-[#8b949e] font-mono">{formatMemory(vm.memory_mib)}</td>
                  <td className="px-4 py-3 text-sm text-[#e6edf3] font-mono text-[13px]">
                    {vm.ip_address || (
                      <span className="text-[#5c6370]">—</span>
                    )}
                  </td>
                  <td className="px-4 py-3 text-right">
                    <VMActionBar
                      status={vm.status}
                      loading={activeAction}
                      onStart={() => onAction(vm.id, vm.namespace, 'start')}
                      onStop={() => onAction(vm.id, vm.namespace, 'stop')}
                      onRestart={() => onAction(vm.id, vm.namespace, 'restart')}
                      onDelete={() => onAction(vm.id, vm.namespace, 'delete')}
                    />
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
