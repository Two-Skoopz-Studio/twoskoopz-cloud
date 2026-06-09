import { useState } from 'react';
import type { Image } from '../types';
import { createImage, deleteImage } from '../api/client';

const phaseConfig: Record<string, { classes: string }> = {
  Succeeded: { classes: 'bg-green-500/10 text-green-400 border border-green-500/20' },
  ImportScheduled: { classes: 'bg-blue-500/10 text-blue-400 border border-blue-500/20' },
  InProgress: { classes: 'bg-amber-500/10 text-amber-400 border border-amber-500/20' },
  PVCBound: { classes: 'bg-blue-500/10 text-blue-400 border border-blue-500/20' },
  ImportInProgress: { classes: 'bg-amber-500/10 text-amber-400 border border-amber-500/20' },
  Failed: { classes: 'bg-red-500/10 text-red-400 border border-red-500/20' },
};

function formatBytes(bytes: number): string {
  if (!bytes) return '—';
  if (bytes >= 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GiB`;
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MiB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${bytes} B`;
}

interface Props {
  images: Image[];
  namespace: string;
}

export default function ImagesTab({ images, namespace }: Props) {
  const [showAdd, setShowAdd] = useState(false);
  const [error, setError] = useState('');
  const [actionLoading, setActionLoading] = useState<string | null>(null);

  async function handleAdd(data: { image_url: string; name: string; storage_size: string }) {
    setActionLoading('add');
    try {
      await createImage({
        image_url: data.image_url,
        name: data.name || undefined,
        namespace: namespace || undefined,
        storage_size: data.storage_size || undefined,
      });
      setShowAdd(false);
    } catch (err: any) {
      setError(err.message || 'Failed to create image');
    } finally {
      setActionLoading(null);
    }
  }

  async function handleDelete(imgName: string, imgNamespace: string) {
    if (!confirm(`Delete image "${imgName}"?`)) return;
    setActionLoading(imgName);
    try {
      await deleteImage(imgName, imgNamespace);
    } catch (err: any) {
      setError(err.message || 'Failed to delete image');
    } finally {
      setActionLoading(null);
    }
  }

  return (
    <div>
      <div className="flex justify-end mb-4">
        <button
          onClick={() => setShowAdd(true)}
          className="inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium text-white bg-blue-600 rounded-lg hover:bg-blue-700 transition-colors shadow-lg shadow-blue-500/10"
        >
          <svg className="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 4v16m8-8H4" />
          </svg>
          Add Image
        </button>
      </div>

      {error && (
        <div className="mb-4 p-3 bg-red-500/10 border border-red-500/20 rounded-lg text-red-400 text-sm flex items-center justify-between">
          <span>{error}</span>
          <button
            onClick={() => setError('')}
            className="ml-2 text-red-400 hover:text-red-300 underline underline-offset-2"
          >
            Dismiss
          </button>
        </div>
      )}

      {images.length === 0 ? (
        <div className="flex flex-col items-center justify-center py-24 text-[#5c6370]">
          <svg className="w-12 h-12 mb-4 text-[#1e293b]" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <rect x="2" y="2" width="20" height="20" rx="2" />
            <circle cx="8.5" cy="8.5" r="1.5" />
            <path d="M21 15l-5-5L5 21" />
          </svg>
          <p className="text-sm font-medium">No images found</p>
          <p className="text-xs mt-1">Import a cloud image to get started.</p>
        </div>
      ) : (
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
                    URL
                  </th>
                  <th className="px-4 py-3 text-left text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                    Size
                  </th>
                  <th className="px-4 py-3 text-left text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                    Phase
                  </th>
                  <th className="px-4 py-3 text-left text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                    Progress
                  </th>
                  <th className="px-4 py-3 text-right text-[11px] font-semibold text-[#5c6370] uppercase tracking-wider">
                    Actions
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#1e293b]">
                {images.map((img) => (
                  <tr
                    key={`${img.namespace}/${img.name}`}
                    className="transition-colors hover:bg-[#131820]"
                  >
                    <td className="px-4 py-3 text-sm font-medium text-[#e6edf3]">{img.name}</td>
                    <td className="px-4 py-3 text-sm text-[#8b949e]">{img.namespace}</td>
                    <td className="px-4 py-3 text-sm text-[#8b949e] max-w-xs truncate" title={img.image_url}>
                      {img.image_url || <span className="text-[#5c6370]">—</span>}
                    </td>
                    <td className="px-4 py-3 text-sm text-[#8b949e] font-mono text-[13px]">
                      {formatBytes(img.size_bytes)}
                    </td>
                    <td className="px-4 py-3">
                      <span
                        className={`inline-flex px-2.5 py-0.5 text-[11px] font-medium rounded-full ${
                          phaseConfig[img.phase]?.classes || 'bg-[#1e293b] text-[#8b949e] border border-[#30363d]'
                        }`}
                      >
                        {img.phase || '—'}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-sm text-[#8b949e]">{img.progress || '—'}</td>
                    <td className="px-4 py-3 text-right">
                      <button
                        onClick={() => handleDelete(img.name, img.namespace)}
                        disabled={actionLoading === img.name}
                        className={`inline-flex items-center px-2.5 py-1 text-[11px] font-medium rounded-md transition-all duration-150 border ${
                          actionLoading === img.name
                            ? 'bg-red-500/10 text-red-400 border-red-500/20'
                            : 'bg-red-500/10 text-red-400 border-red-500/20 hover:bg-red-500/20 hover:border-red-500/30'
                        } disabled:opacity-30 disabled:cursor-not-allowed`}
                        title="Delete"
                      >
                        {actionLoading === img.name ? (
                          <span className="inline-block w-3 h-3 border border-red-400 border-t-transparent rounded-full animate-spin" />
                        ) : (
                          'Delete'
                        )}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {showAdd && (
        <AddImageModal
          onClose={() => setShowAdd(false)}
          onSubmit={handleAdd}
          loading={actionLoading === 'add'}
        />
      )}
    </div>
  );
}

function AddImageModal({
  onClose,
  onSubmit,
  loading,
}: {
  onClose: () => void;
  onSubmit: (data: { image_url: string; name: string; storage_size: string }) => Promise<void>;
  loading: boolean;
}) {
  const [imageUrl, setImageUrl] = useState('');
  const [name, setName] = useState('');
  const [storageSize, setStorageSize] = useState('10Gi');
  const [err, setErr] = useState('');

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setErr('');
    try {
      await onSubmit({ image_url: imageUrl, name, storage_size: storageSize });
    } catch (ex: any) {
      setErr(ex.message || 'Failed');
    }
  }

  return (
    <div className="fixed inset-0 bg-black/70 flex items-center justify-center z-50 backdrop-blur-sm">
      <div className="bg-[#131820] rounded-xl border border-[#1e293b] shadow-2xl w-full max-w-md mx-4 p-6">
        <h2 className="text-lg font-semibold text-white mb-4">Add Image</h2>
        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label className="block text-sm font-medium text-[#e6edf3] mb-1.5">Image URL *</label>
            <input
              type="url"
              required
              value={imageUrl}
              onChange={(e) => setImageUrl(e.target.value)}
              className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] placeholder-[#5c6370] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors"
              placeholder="https://cloud-images.ubuntu.com/.../ubuntu.img"
            />
          </div>
          <div>
            <label className="block text-sm font-medium text-[#e6edf3] mb-1.5">Name (optional)</label>
            <input
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] placeholder-[#5c6370] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors"
              placeholder="auto-derived from URL"
            />
          </div>
          <div>
            <label className="block text-sm font-medium text-[#e6edf3] mb-1.5">Storage Size</label>
            <input
              type="text"
              value={storageSize}
              onChange={(e) => setStorageSize(e.target.value)}
              className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] placeholder-[#5c6370] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors"
              placeholder="10Gi"
            />
          </div>
          {err && (
            <p className="text-red-400 text-sm bg-red-500/10 border border-red-500/20 rounded-lg px-3 py-2">
              {err}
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
              className="px-4 py-2 text-sm text-white bg-blue-600 rounded-lg hover:bg-blue-700 disabled:opacity-50 transition-colors"
            >
              {loading ? 'Adding...' : 'Add Image'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
