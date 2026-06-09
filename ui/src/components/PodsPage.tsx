import { useState } from 'react';
import { useVMContext } from '../context/VMContext';
import PodsTab from './PodsTab';
import NamespaceFilter from './NamespaceFilter';

export default function PodsPage() {
  const { namespaces } = useVMContext();
  const [namespaceFilter, setNamespaceFilter] = useState('');

  return (
    <div className="px-4 py-5 lg:px-6 lg:py-6 max-w-[1600px]">
      {/* Header bar */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 mb-6">
        <div>
          <h2 className="text-lg font-semibold text-white">Pods</h2>
          <p className="text-xs text-[#5c6370] mt-0.5">
            Kubernetes pod status for VM workloads
          </p>
        </div>
        <NamespaceFilter
          namespaces={namespaces}
          value={namespaceFilter}
          onChange={setNamespaceFilter}
        />
      </div>

      <PodsTab namespace={namespaceFilter} />
    </div>
  );
}
