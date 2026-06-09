import { useState, useMemo } from 'react';
import { useVMContext } from '../context/VMContext';
import VMsTab from './VMsTab';
import NamespaceFilter from './NamespaceFilter';
import CreateVMModal from './CreateVMModal';

export default function Dashboard() {
  const {
    vms,
    images,
    error,
    connected,
    actionLoading,
    namespaces,
    performAction,
    handleCreateVM,
    clearError,
  } = useVMContext();

  const [namespaceFilter, setNamespaceFilter] = useState('');
  const [showCreate, setShowCreate] = useState(false);

  // Client-side namespace filtering
  const filteredVMs = useMemo(() => {
    if (!namespaceFilter) return vms;
    return vms.filter((vm) => vm.namespace === namespaceFilter);
  }, [vms, namespaceFilter]);

  return (
    <div className="px-4 py-5 lg:px-6 lg:py-6 max-w-[1600px]">
      {/* Header bar */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 mb-6">
        <div>
          <h2 className="text-lg font-semibold text-white">Virtual Machines</h2>
          <p className="text-xs text-[#5c6370] mt-0.5">
            Manage and monitor your VMs
          </p>
        </div>
        <div className="flex items-center gap-3">
          <NamespaceFilter
            namespaces={namespaces}
            value={namespaceFilter}
            onChange={setNamespaceFilter}
          />
          <button
            onClick={() => setShowCreate(true)}
            className="inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium text-white bg-blue-600 rounded-lg hover:bg-blue-700 transition-colors shadow-lg shadow-blue-500/10"
          >
            <svg className="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 4v16m8-8H4" />
            </svg>
            Create VM
          </button>
        </div>
      </div>

      {/* Error banner */}
      {error && (
        <div className="mb-4 p-3 bg-red-500/10 border border-red-500/20 rounded-lg text-red-400 text-sm flex items-center justify-between">
          <span>{error}</span>
          <button
            onClick={clearError}
            className="ml-2 text-red-400 hover:text-red-300 underline underline-offset-2"
          >
            Dismiss
          </button>
        </div>
      )}

      {/* Connecting state */}
      {!connected && vms.length === 0 && (
        <div className="flex flex-col items-center justify-center py-24 text-[#5c6370]">
          <div className="w-8 h-8 mb-4 border-2 border-[#1e293b] border-t-blue-500 rounded-full animate-spin" />
          <p className="text-sm">Connecting to hypervisor...</p>
        </div>
      )}

      {/* VM Table */}
      <VMsTab
        vms={filteredVMs}
        loading={actionLoading}
        onAction={performAction}
      />

      {/* Create VM modal */}
      <CreateVMModal
        open={showCreate}
        images={images}
        onClose={() => setShowCreate(false)}
        onSubmit={handleCreateVM}
      />
    </div>
  );
}
