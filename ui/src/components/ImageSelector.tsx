import type { Image } from '../types';

interface Props {
  images: Image[];
  value: string;
  onChange: (value: string) => void;
}

export default function ImageSelector({ images, value, onChange }: Props) {
  const readyImages = images.filter((img) => img.phase === 'Succeeded');
  const isCustomUrl = value.includes('://');

  const handleSelect = (e: React.ChangeEvent<HTMLSelectElement>) => {
    const selected = e.target.value;
    if (selected === '__custom__') {
      onChange('');
    } else {
      onChange(selected);
    }
  };

  return (
    <div className="space-y-2">
      {readyImages.length > 0 && (
        <select
          value={isCustomUrl ? '__custom__' : value}
          onChange={handleSelect}
          className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors"
        >
          <option value="">— Select an image —</option>
          {readyImages.map((img) => (
            <option key={`${img.namespace}/${img.name}`} value={img.name}>
              {img.name} ({img.namespace})
            </option>
          ))}
          <option value="__custom__">Other (enter URL)</option>
        </select>
      )}

      {(readyImages.length === 0 || isCustomUrl) && (
        <div>
          <label className="block text-sm font-medium text-[#e6edf3] mb-1.5">
            {readyImages.length > 0 ? 'Image URL *' : 'Cloud Init Image URL *'}
          </label>
          <input
            type="url"
            required
            value={value}
            onChange={(e) => onChange(e.target.value)}
            className="w-full bg-[#0d1117] border border-[#1e293b] rounded-lg px-3 py-2 text-sm text-[#e6edf3] placeholder-[#5c6370] focus:outline-none focus:ring-2 focus:ring-blue-500/50 focus:border-blue-500/50 transition-colors"
            placeholder="https://example.com/ubuntu-cloudimg.qcow2"
          />
        </div>
      )}
    </div>
  );
}
