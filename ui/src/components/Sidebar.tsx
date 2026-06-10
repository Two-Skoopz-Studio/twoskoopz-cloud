import { NavLink } from 'react-router-dom';
import { useVMContext } from '../context/VMContext';

interface SidebarProps {
  mobileOpen?: boolean;
  onNav?: () => void;
}

export default function Sidebar({ mobileOpen, onNav }: SidebarProps) {
  const { connected, vms } = useVMContext();

  const runningCount = vms.filter((v) =>
    v.status.toUpperCase().includes('RUNNING')
  ).length;

  return (
    <>
      {/* Mobile overlay */}
      {mobileOpen && (
        <div
          className="fixed inset-0 bg-black/60 z-40 lg:hidden"
          onClick={onNav}
        />
      )}

      <aside
        className={`
          fixed top-0 left-0 z-50 h-full w-[240px]
          bg-[#0d1117] border-r border-[#1e293b]
          flex flex-col
          transition-transform duration-200 ease-in-out
          lg:translate-x-0 lg:static lg:z-auto
          ${mobileOpen ? 'translate-x-0' : '-translate-x-full'}
        `}
      >
        {/* Logo area */}
        <div className="flex items-center gap-3 px-5 py-5 border-b border-[#1e293b]">
          <div className="w-8 h-8 rounded-lg bg-gradient-to-br from-blue-500 to-blue-700 flex items-center justify-center shadow-lg shadow-blue-500/20">
            <svg className="w-5 h-5 text-white" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
              <rect x="2" y="3" width="20" height="14" rx="2" />
              <path d="M8 21h8M12 17v4" />
            </svg>
          </div>
          <div>
            <h1 className="text-sm font-bold text-white tracking-tight leading-tight">
              TwoSkoopz
            </h1>
            <p className="text-[10px] text-[#5c6370] font-medium tracking-wider uppercase">
              Cloud
            </p>
          </div>
        </div>

        {/* Navigation */}
        <nav className="flex-1 px-3 py-4 space-y-1 overflow-y-auto">
          <NavItem
            to="/"
            icon={<VMsIcon />}
            label="Virtual Machines"
            badge={vms.length > 0 ? vms.length : undefined}
            onNav={onNav}
          />
          <NavItem
            to="/pods"
            icon={<PodsIcon />}
            label="Pods"
            onNav={onNav}
          />
          <NavItem
            to="/images"
            icon={<ImagesIcon />}
            label="Images"
            onNav={onNav}
          />
        </nav>

        {/* Footer status */}
        <div className="px-4 py-4 border-t border-[#1e293b] space-y-2">
          <div className="flex items-center gap-2 text-xs">
            <span
              className={`w-2 h-2 rounded-full ${
                connected ? 'bg-green-500 shadow-[0_0_6px_rgba(34,197,94,0.5)]' : 'bg-red-500'
              }`}
            />
            <span className={connected ? 'text-green-400' : 'text-red-400'}>
              {connected ? 'Connected' : 'Disconnected'}
            </span>
          </div>
          {connected && (
            <div className="text-[11px] text-[#5c6370]">
              {runningCount} of {vms.length} VMs running
            </div>
          )}
        </div>
      </aside>
    </>
  );
}

function NavItem({
  to,
  icon,
  label,
  badge,
  onNav,
}: {
  to: string;
  icon: React.ReactNode;
  label: string;
  badge?: number;
  onNav?: () => void;
}) {
  return (
    <NavLink
      to={to}
      end={to === '/'}
      onClick={onNav}
      className={({ isActive }) =>
        `flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm font-medium transition-all duration-150 group ${
          isActive
            ? 'bg-blue-500/10 text-blue-400 border border-blue-500/20'
            : 'text-[#8b949e] hover:text-[#e6edf3] hover:bg-[#161b22] border border-transparent'
        }`
      }
    >
      <span className="w-5 h-5 flex-shrink-0">{icon}</span>
      <span className="flex-1">{label}</span>
      {badge != null && (
        <span className="px-1.5 py-0.5 text-[10px] font-semibold rounded-md bg-[#1e293b] text-[#8b949e] group-[.active]:bg-blue-500/20 group-[.active]:text-blue-400">
          {badge}
        </span>
      )}
    </NavLink>
  );
}

/* ---- Icons ------------------------------------------------------------- */
function VMsIcon() {
  return (
    <svg viewBox="0 0 20 20" fill="currentColor" className="w-full h-full">
      <path d="M4 3a2 2 0 00-2 2v4a2 2 0 002 2h1v2H3a1 1 0 000 2h2v2H4a2 2 0 00-2 2v1a1 1 0 001 1h4a1 1 0 001-1v-1a2 2 0 00-2-2H5v-2h3a1 1 0 000-2H5V9h1a2 2 0 001-1V5a2 2 0 00-2-2H4z" />
      <path d="M14 3a2 2 0 012 2v4a2 2 0 01-2 2h-1v2h2a1 1 0 010 2h-2v2h1a2 2 0 012 2v1a1 1 0 01-1 1h-4a1 1 0 01-1-1v-1a2 2 0 012-2h1v-2h-3a1 1 0 010-2h3V9h-1a2 2 0 01-2-2V5a2 2 0 012-2h4z" />
    </svg>
  );
}

function PodsIcon() {
  return (
    <svg viewBox="0 0 20 20" fill="currentColor" className="w-full h-full">
      <path fillRule="evenodd" d="M3 4a1 1 0 011-1h12a1 1 0 011 1v3a1 1 0 01-1 1H4a1 1 0 01-1-1V4zm2 1v1h10V5H5zM3 11a1 1 0 011-1h4a1 1 0 011 1v5a1 1 0 01-1 1H4a1 1 0 01-1-1v-5zm2 1v3h2v-3H5zM12 11a1 1 0 011-1h3a1 1 0 011 1v5a1 1 0 01-1 1h-3a1 1 0 01-1-1v-5zm2 1v3h1v-3h-1z" clipRule="evenodd" />
    </svg>
  );
}

function ImagesIcon() {
  return (
    <svg viewBox="0 0 20 20" fill="currentColor" className="w-full h-full">
      <circle cx="16" cy="6" r="1.5" />
      <path fillRule="evenodd" d="M2 4a2 2 0 012-2h12a2 2 0 012 2v12a2 2 0 01-2 2H4a2 2 0 01-2-2V4zm14 0H4v8.586l2.293-2.293a1 1 0 011.414 0l4 4L14 12l2 2V4zM4 15.414V16h12v-1.586l-2-2-2 2-3.293-3.293L4 15.414z" clipRule="evenodd" />
    </svg>
  );
}

