import { useState, useMemo } from 'react';
import { useVMContext } from '../context/VMContext';
import ImagesTab from './ImagesTab';
import NamespaceFilter from './NamespaceFilter';

export default function ImagesPage() {
  const { images, namespaces } = useVMContext();
  const [namespaceFilter, setNamespaceFilter] = useState('');

  const filteredImages = useMemo(() => {
    if (!namespaceFilter) return images;
    return images.filter((img) => img.namespace === namespaceFilter);
  }, [images, namespaceFilter]);

  return (
    <div className="px-4 py-5 lg:px-6 lg:py-6 max-w-[1600px]">
      {/* Header bar */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 mb-6">
        <div>
          <h2 className="text-lg font-semibold text-white">Images</h2>
          <p className="text-xs text-[#5c6370] mt-0.5">
            Cloud init images for VM provisioning
          </p>
        </div>
        <NamespaceFilter
          namespaces={namespaces}
          value={namespaceFilter}
          onChange={setNamespaceFilter}
        />
      </div>

      <ImagesTab images={filteredImages} namespace={namespaceFilter} />
    </div>
  );
}
