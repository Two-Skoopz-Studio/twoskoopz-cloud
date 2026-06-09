import { useEffect, useState } from 'react';
import type { PodInfo } from '../types';
import { listPods } from '../api/client';

const statusConfig: Record<string, { classes: string }> = {
  Running: { classes: 'bg-green-500/10 text-green-400 border border-green-500/20' },
  Pending: { classes: 'bg-amber-500/10 text-amber-400 border border-amber-500/20' },
  Succeeded: { classes: 'bg-blue-500/10 text-blue-400 border border-blue-500/20' },
  Failed: { classes: 'bg-red-500/10 text-red-400 border border-red-500/20' },
  Unknown: { classes: 'bg-[#1e293b] text-[#8b949e] border border-[#30363d]' },
};

interface Props {
  namespace: string;
}

export default function PodsTab({ namespace }: Props) {
  const [pods, setPods] = useState<PodInfo[]>([]);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let mounted = true;

    async function fetchPods() {
      try {
        const ns = namespace || undefined;
        const result = await listPods(ns);
        if (mounted) {
          setPods(result.pods || []);
          setError('');
        }
      } catch (err: any) {
        if (mounted) setError(err.message || 'Failed to fetch pods');
      } finally {
        if (mounted) setLoading(false);
      }
    }

    fetchPods();
    const interval = setInterval(fetchPods, 10_000);
    return () => {
      mounted = false;
      clearInterval(interval);
    };
  }, [namespace]);

  if (error) {
    return (
      <div className="flex flex-col items-center justify-center py-24 text-red-400 text-sm">
        <p>{error}</p>
      </div>
    );
  }

  if (loading) {
    return (
      <div className="flex flex-col items-center justify-center py-24 text-[#5c6370]">
        <div className="w-8 h-8 mb-4 border-2 border-[#1e293b] border-t-blue-500 rounded-full animate-spin" />
        <p className="text-sm">Loading pods...</p>
      </div>
    );
  }

  if (pods.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center py-24 text-[#5c6370]">
        <svg className="w-12 h-12 mb-4 text-[#1e293b]" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <rect x="3" y="3" width="18" height="18" rx="2" />
          <path d="M12 8v8M8 12h8" />
        </svg>
        <p className="text-sm font-medium">No pods found</p>
      </div>
    );
  }

  return (
    <div className="rounded-xl border border-[#1e293b] overflow-hidden bg-[#0d1117]">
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
                Node
              </th>
              <th className="px-4 py-3 text-left text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                Age
              </th>
              <th className="px-4 py-3 text-left text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                VM
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#1e293b]">
            {pods.map((pod) => (
              <tr
                key={`${pod.namespace}/${pod.name}`}
                className="transition-colors hover:bg-[#131820]"
              >
                <td className="px-4 py-3 text-sm font-medium text-[#e6edf3]">{pod.name}</td>
                <td className="px-4 py-3 text-sm text-[#8b949e]">{pod.namespace}</td>
                <td className="px-4 py-3">
                  <span
                    className={`inline-flex px-2.5 py-0.5 text-[11px] font-medium rounded-full ${
                      statusConfig[pod.status]?.classes || 'bg-[#1e293b] text-[#8b949e] border border-[#30363d]'
                    }`}
                  >
                    {pod.status}
                  </span>
                </td>
                <td className="px-4 py-3 text-sm text-[#8b949e] font-mono text-[13px]">
                  {pod.node || <span className="text-[#5c6370]">—</span>}
                </td>
                <td className="px-4 py-3 text-sm text-[#8b949e]">{pod.age}</td>
                <td className="px-4 py-3 text-sm text-[#8b949e]">
                  {pod.vm_name || <span className="text-[#5c6370]">—</span>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
