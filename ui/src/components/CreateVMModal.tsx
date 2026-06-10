import { useState } from 'react';
import type { CreateVMRequest, Image } from '../types';
import ImageSelector from './ImageSelector';

interface Props {
  open: boolean;
  images: Image[];
  onClose: () => void;
  onSubmit: (data: CreateVMRequest) => Promise<void>;
}

export default function CreateVMModal({ open, images, onClose, onSubmit }: Props) {
  const [name, setName] = useState('');
  const [username, setUsername] = useState('');
  const [sshKey, setSshKey] = useState('');
  const [cpuCores, setCpuCores] = useState(2);
  const [memoryMib, setMemoryMib] = useState(2048);
  const [imageUrl, setImageUrl] = useState('');
  const [namespace, setNamespace] = useState('default');
  const [ipAddress, setIpAddress] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  if (!open) return null;

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      await onSubmit({
        name,
        cpu_cores: cpuCores,
        memory_mib: memoryMib,
        cloud_init_image_url: imageUrl,
        namespace: namespace || 'default',
        ip_address: ipAddress || undefined,
        username: username || undefined,
        ssh_key: sshKey || undefined,
      });
      setName('');
      setUsername('');
      setSshKey('');
      setImageUrl('');
      setIpAddress('');
      onClose();
    } catch (err: any) {
      setError(err.message || 'Failed to create VM');
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="fixed inset-0 bg-black/70 flex items-center justify-center z-50 backdrop-blur-sm">
      <div className="bg-[#131820] rounded-xl border border-[#1e293b] shadow-2xl w-full max-w-md mx-4 p-6">
        <div className="flex items-center gap-3 mb-5">
          <div className="w-8 h-8 rounded-lg bg-gradient-to-br from-blue-500 to-blue-700 flex items-center justify-center shadow-lg shadow-blue-500/20">
            <svg className="w-4 h-4 text-white" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 4v16m8-8H4" />
            </svg>
          </div>
          <h2 className="text-lg font-semibold text-white">Create Virtual Machine</h2>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label className="block text-sm font-medium text-[#e6edf3] mb-1.5">
              Name <span className="text-red-400">*</span>
            </label>
            <input
              type="text"
              required
              pattern="[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] placeholder-[#5c6370] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors"
              placeholder="my-vm"
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-[#e6edf3] mb-1.5">
              Username
            </label>
            <input
              type="text"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] placeholder-[#5c6370] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors"
              placeholder="ubuntu"
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-[#e6edf3] mb-1.5">
              SSH Public Key
            </label>
            <textarea
              rows={3}
              value={sshKey}
              onChange={(e) => setSshKey(e.target.value)}
              className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] placeholder-[#5c6370] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors resize-none font-mono text-xs"
              placeholder="ssh-rsa AAAA... (optional)"
            />
          </div>

          <div className="grid grid-cols-2 gap-4">
            <div>
              <label className="block text-sm font-medium text-[#e6edf3] mb-1.5">CPU Cores</label>
              <input
                type="number"
                min={1}
                max={64}
                value={cpuCores}
                onChange={(e) => setCpuCores(Number(e.target.value))}
                className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors"
              />
            </div>
            <div>
              <label className="block text-sm font-medium text-[#e6edf3] mb-1.5">Memory (MiB)</label>
              <input
                type="number"
                min={512}
                max={262144}
                step={512}
                value={memoryMib}
                onChange={(e) => setMemoryMib(Number(e.target.value))}
                className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors"
              />
            </div>
          </div>

          <div>
            <ImageSelector images={images} value={imageUrl} onChange={setImageUrl} />
          </div>

          <div className="grid grid-cols-2 gap-4">
            <div>
              <label className="block text-sm font-medium text-[#e6edf3] mb-1.5">Namespace</label>
              <input
                type="text"
                value={namespace}
                onChange={(e) => setNamespace(e.target.value)}
                className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] placeholder-[#5c6370] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors"
                placeholder="default"
              />
            </div>
            <div>
              <label className="block text-sm font-medium text-[#e6edf3] mb-1.5">Static IP</label>
              <input
                type="text"
                value={ipAddress}
                onChange={(e) => setIpAddress(e.target.value)}
                className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] placeholder-[#5c6370] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors"
                placeholder="DHCP if empty"
              />
            </div>
          </div>

          {error && (
            <p className="text-red-400 text-sm bg-red-500/10 border border-red-500/20 rounded-lg px-3 py-2">
              {error}
            </p>
          )}

          <div className="flex justify-end gap-3 pt-2">
            <button
              type="button"
              onClick={onClose}
              className="px-4 py-2 text-sm text-[#8b949e] bg-[#1e293b] rounded-lg hover:bg-[#30363d] transition-colors"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={loading}
              className="px-4 py-2 text-sm text-white bg-blue-600 rounded-lg hover:bg-blue-700 disabled:opacity-50 transition-colors shadow-lg shadow-blue-500/10"
            >
              {loading ? 'Creating...' : 'Create VM'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
