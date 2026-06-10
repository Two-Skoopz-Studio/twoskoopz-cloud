import { useEffect, useRef, useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import type { VM } from '../types';
import { getVM } from '../api/client';
import { useVMContext } from '../context/VMContext';
import { getStatus, formatMemory, formatDate } from '../utils';
import VMActionBar from './VMActionBar';
import RFB from '@novnc/novnc';

/** Derive a human-friendly DataVolume name from a cloud-init image URL. */
function deriveImageDisplayName(url: string): string {
  if (!url) return '';
  // Bare name (no scheme) — already a DV name.
  if (!url.includes('://')) return url;
  // Extract filename and strip common image extensions.
  const parts = url.split('/');
  const fileName = parts[parts.length - 1] || '';
  return fileName.replace(/\.(img|qcow2|raw)$/i, '');
}

export default function VMDetail() {
  const { namespace, id } = useParams<{ namespace: string; id: string }>();
  const { actionLoading, performAction } = useVMContext();

  const [vm, setVm] = useState<VM | null>(null);
  const [fetching, setFetching] = useState(true);
  const [error, setError] = useState('');
  const [showConsole, setShowConsole] = useState(true);
  const [vncFullscreen, setVncFullscreen] = useState(false);
  const [vncStatus, setVncStatus] = useState<'idle' | 'connecting' | 'connected' | 'disconnected' | 'error'>('idle');
  const [vncError, setVncError] = useState('');
  const vncContainerRef = useRef<HTMLDivElement>(null);
  const rfbRef = useRef<RFB | null>(null);

  // Fetch VM details directly using the name from the URL
  useEffect(() => {
    if (!namespace || !id) return;

    let mounted = true;

    async function fetchVM() {
      try {
        const result = await getVM(id!, namespace!);
        if (mounted) {
          // API returns { vm: VM }.
          const raw = result.vm;
          const normalized: VM = {
            ...raw,
            // The gRPC response uses "state" (proto field); the list/ws path
            // uses "status". Normalize so both sources produce a "status" field.
            status: raw.state || raw.status,
            memory_mib: Number(raw.memory_mib) || 0,   // API may return string
            cpu_cores: Number(raw.cpu_cores) || 0,
          };
          setVm(normalized);
          setError('');
        }
      } catch (err: any) {
        if (mounted) setError(err.message || 'Failed to load VM');
      } finally {
        if (mounted) setFetching(false);
      }
    }

    fetchVM();
    const interval = setInterval(fetchVM, 5000);
    return () => {
      mounted = false;
      clearInterval(interval);
    };
  }, [namespace, id]);

  // ---- VNC console lifecycle ----------------------------------------------
  // Auto-show the console when the VM starts running, auto-hide when it stops.
  useEffect(() => {
    if (!vm?.status) return;
    if (vm.status === 'VM_STATE_RUNNING') {
      setShowConsole(true);
    } else {
      setShowConsole(false);
    }
  }, [vm?.status]);

  // ESC key exits VNC fullscreen
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setVncFullscreen(false); };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  // Initialize / destroy the noVNC RFB instance when the console is toggled.
  useEffect(() => {
    if (!showConsole || !vncContainerRef.current || !vm?.id) return;

    setVncStatus('connecting');
    setVncError('');

    const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
    // In development (Vite dev server on :5173), connect directly to the API
    // server on :3000 to avoid WebSocket proxy issues with Vite.
    const host = import.meta.env.DEV ? 'localhost:3000' : location.host;
    const url = `${protocol}//${host}/api/v1/vms/${encodeURIComponent(vm.id)}/vnc?namespace=${encodeURIComponent(vm.namespace)}`;

    const rfb = new RFB(vncContainerRef.current, url, {
      scaleViewport: true,
      resizeSession: false,
    });

    const onConnect = () => {
      setVncStatus('connected');
      setVncError('');
      // Force rescale after connection is established
      rfb.scaleViewport = true;
    };

    const onDisconnect = (e: any) => {
      const detail = e?.detail || {};
      const clean = detail.clean === true;
      const reason = detail.reason || '';

      if (!clean) {
        setVncStatus('error');
        setVncError(reason || 'VNC connection failed');
      } else {
        setVncStatus('disconnected');
      }
    };

    rfb.addEventListener('connect', onConnect);
    rfb.addEventListener('disconnect', onDisconnect);

    rfbRef.current = rfb;

    return () => {
      rfb.removeEventListener('connect', onConnect);
      rfb.removeEventListener('disconnect', onDisconnect);
      rfb.disconnect();
      rfbRef.current = null;
    };
  }, [showConsole, vm?.id, vm?.namespace]);

  // Match the in-flight action to this VM (using name from URL)
  const activeAction = (() => {
    if (!actionLoading || !id || !namespace) return null;
    const prefix = `${id}:${namespace}`;
    if (actionLoading.startsWith(prefix)) {
      return actionLoading.split(':').slice(1).join(':');
    }
    return null;
  })();

  // ---- Loading -----------------------------------------------------------
  if (fetching) {
    return (
      <div className="flex flex-col items-center justify-center h-full py-24 text-[#5c6370]">
        <div className="w-8 h-8 mb-4 border-2 border-[#1e293b] border-t-blue-500 rounded-full animate-spin" />
        <p className="text-sm">Loading VM details...</p>
      </div>
    );
  }

  // ---- Error -------------------------------------------------------------
  if (error || !vm) {
    return (
      <div className="flex flex-col items-center justify-center h-full py-24 text-[#5c6370]">
        <p className="text-red-400 text-sm mb-4">{error || 'VM not found'}</p>
        <Link
          to="/"
          className="text-blue-400 hover:text-blue-300 text-sm underline underline-offset-2"
        >
          Back to dashboard
        </Link>
      </div>
    );
  }

  const status = getStatus(vm.status);
  const provisioning = (() => {
    const upper = (vm.status || '').toUpperCase();
    return (
      upper.includes('PENDING') ||
      upper.includes('STARTING') ||
      upper.includes('STOPPING') ||
      upper.includes('RESTARTING') ||
      upper.includes('DELETING')
    );
  })();

  return (
    <div className="px-4 py-5 lg:px-6 lg:py-6 max-w-[1200px]">
      {/* Breadcrumb & header */}
      <div className="mb-6">
        <Link
          to="/"
          className="inline-flex items-center gap-1.5 text-xs text-[#8b949e] hover:text-[#e6edf3] transition-colors mb-3"
        >
          <svg className="w-3.5 h-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M15 19l-7-7 7-7" />
          </svg>
          Back to VMs
        </Link>

        <div className="flex flex-col sm:flex-row sm:items-center gap-3">
          <h2 className="text-xl font-bold text-white">{vm.name}</h2>
          <span className={`inline-flex px-2.5 py-0.5 text-[11px] font-medium rounded-full self-start ${status.classes}`}>
            {status.label}
            {provisioning && (
              <span className="inline-block w-2 h-2 ml-1.5 border border-current border-t-transparent rounded-full animate-spin" />
            )}
          </span>
        </div>
        <p className="text-xs text-[#5c6370] mt-1">
          Namespace: <span className="text-[#8b949e]">{vm.namespace}</span>
        </p>
      </div>

      {/* Info cards grid */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 mb-6">
        <InfoCard label="CPU Cores" value={`${vm.cpu_cores}`} icon={<CpuIcon />} />
        <InfoCard label="Memory" value={formatMemory(vm.memory_mib)} icon={<MemoryIcon />} />
        <InfoCard label="IP Address" value={vm.ip_address || '—'} icon={<NetworkIcon />} />
        <InfoCard label="Image" value={vm.image_url || vm.cloud_init_image_url || '—'} icon={<ImageIcon />} truncate />
      </div>

      {/* Controls & Console */}
      <div className="rounded-xl border border-[#1e293b] bg-[#0d1117] mb-6 max-w-3xl max-h-3xl">
        {/* Header row */}
        <div className="flex items-center gap-3 px-5 py-2.5 border-b border-[#1e293b]">
          <h3 className="text-xs font-semibold text-[#5c6370] uppercase tracking-wider">
            Controls
          </h3>
          {provisioning && (
            <p className="text-[11px] text-amber-400/80">
              VM is provisioning — actions disabled until stable
            </p>
          )}
          <div className="flex items-center gap-2 ml-auto">
            <VMActionBar
              status={vm.status}
              loading={activeAction}
              onStart={() => performAction(id!, vm.namespace, 'start')}
              onStop={() => performAction(id!, vm.namespace, 'stop')}
              onRestart={() => performAction(id!, vm.namespace, 'restart')}
              onDelete={() => performAction(id!, vm.namespace, 'delete')}
            />
            {vm.status === 'VM_STATE_RUNNING' && (
              <button
                type="button"
                onClick={() => setShowConsole((v) => !v)}
                className={`inline-flex items-center gap-1 px-2 py-1 text-[11px] font-medium rounded-md border transition-colors ${
                  showConsole
                    ? 'bg-blue-500/10 text-blue-400 border-blue-500/30 hover:bg-blue-500/20'
                    : 'bg-[#1e293b] text-[#8b949e] border-[#30363d] hover:border-[#58a6ff] hover:text-[#e6edf3]'
                }`}
                title={showConsole ? 'Hide console' : 'Show console'}
              >
                <svg className="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9.75 17L9 20l-1 1h8l-1-1-.75-3M3 13h18M5 17h14a2 2 0 002-2V5a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z" />
                </svg>
                {showConsole ? 'Hide' : 'Console'}
              </button>
            )}
            {showConsole && vm.status === 'VM_STATE_RUNNING' && (
              <button
                type="button"
                onClick={() => {
                  setVncFullscreen((v) => !v);
                  // Force rescale after DOM update
                  setTimeout(() => { if (rfbRef.current) rfbRef.current.scaleViewport = true; }, 100);
                }}
                className="inline-flex items-center gap-1 px-2 py-1 text-[11px] font-medium rounded-md border border-[#30363d] bg-[#1e293b] text-[#8b949e] hover:border-[#58a6ff] hover:text-[#e6edf3] transition-colors"
                title={vncFullscreen ? 'Exit fullscreen' : 'Fullscreen'}
              >
                {vncFullscreen ? (
                  <svg className="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M6 18L18 6M6 6l12 12" />
                  </svg>
                ) : (
                  <svg className="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M4 8V4m0 0h4M4 4l5 5m11-1V4m0 0h-4m4 0l-5 5M4 16v4m0 0h4m-4 0l5-5m11 5l-5-5m5 5v-4m0 4h-4" />
                  </svg>
                )}
              </button>
            )}
          </div>
        </div>

        {/* VNC Console */}
        {showConsole && vm.status === 'VM_STATE_RUNNING' && (
          <>
            {/* Connecting overlay */}
            {vncStatus === 'connecting' && (
              <div className="flex items-center justify-center bg-[#000000]" style={{ height: '480px' }}>
                <div className="flex flex-col items-center gap-3">
                  <div className="w-6 h-6 border-2 border-[#1e293b] border-t-blue-500 rounded-full animate-spin" />
                  <p className="text-xs text-[#8b949e]">Connecting to remote console...</p>
                </div>
              </div>
            )}
            {/* Error state */}
            {vncStatus === 'error' && (
              <div className="flex items-center justify-center bg-[#0d1117] border border-red-500/20 rounded-lg" style={{ height: '480px' }}>
                <div className="flex flex-col items-center gap-3 p-6">
                  <svg className="w-8 h-8 text-red-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 9v2m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
                  </svg>
                  <p className="text-sm text-red-400 text-center">{vncError || 'Console connection failed'}</p>
                  <button
                    type="button"
                    onClick={() => setShowConsole(false)}
                    className="text-xs text-[#8b949e] hover:text-[#e6edf3] underline underline-offset-2"
                  >
                    Dismiss
                  </button>
                </div>
              </div>
            )}
            {/* Disconnected overlay (clean disconnect while tab still shown) */}
            {vncStatus === 'disconnected' && (
              <div className="flex items-center justify-center bg-[#000000]" style={{ height: '480px' }}>
                <p className="text-xs text-[#5c6370]">Console disconnected</p>
              </div>
            )}
            {/* The actual noVNC canvas — always rendered so RFB can attach */}
            <div
              ref={vncContainerRef}
              className={`vnc-viewport bg-[#000000]${vncFullscreen ? ' fixed inset-0 z-50' : ''}`}
              style={{
                width: vncFullscreen ? '100vw' : '100%',
                height: vncFullscreen ? '100vh' : '500px',
                overflow: 'hidden',
              }}
            />
            {vncFullscreen && (
              <button
                type="button"
                onClick={() => setVncFullscreen(false)}
                className="fixed top-4 right-4 z-[60] px-3 py-1.5 text-xs font-medium text-white bg-[#1e293b]/90 border border-[#30363d] rounded-md hover:bg-[#30363d] backdrop-blur-sm transition-colors"
                title="Exit fullscreen (Esc)"
              >
                Exit fullscreen
              </button>
            )}
          </>
        )}
      </div>

      {/* Details table */}
      <div className="rounded-xl border border-[#1e293b] bg-[#0d1117] overflow-hidden">
        <div className="px-5 py-3 border-b border-[#1e293b]">
          <h3 className="text-xs font-semibold text-[#5c6370] uppercase tracking-wider">
            Details
          </h3>
        </div>
        <div className="divide-y divide-[#1e293b]">
          {vm.id && <DetailRow label="ID" value={vm.id} mono />}
          <DetailRow label="Name" value={vm.name} />
          <DetailRow label="Namespace" value={vm.namespace} />
          <DetailRow label="Status" value={status.label} />
          <DetailRow label="CPU Cores" value={`${vm.cpu_cores}`} />
          <DetailRow label="Memory" value={formatMemory(vm.memory_mib)} />
          <DetailRow label="IP Address" value={vm.ip_address || '—'} mono />
          <DetailRow label="Image URL" value={vm.image_url || '—'} truncate />
          <DetailRow label="Data Volume" value={deriveImageDisplayName(vm.cloud_init_image_url || '') || '—'} />
          <DetailRow label="Created" value={formatDate(vm.created_at)} />
          <DetailRow label="Updated" value={formatDate(vm.updated_at)} />
        </div>
      </div>
    </div>
  );
}

/* ---- Sub-components --------------------------------------------------- */

function InfoCard({
  label,
  value,
  icon,
  truncate,
}: {
  label: string;
  value: string;
  icon: React.ReactNode;
  truncate?: boolean;
}) {
  return (
    <div className="rounded-xl border border-[#1e293b] bg-[#0d1117] p-4 hover:border-[#1e3a5f] transition-colors">
      <div className="flex items-center gap-2 mb-2">
        <span className="text-[#5c6370] w-4 h-4">{icon}</span>
        <span className="text-[11px] font-medium text-[#5c6370] uppercase tracking-wider">
          {label}
        </span>
      </div>
      <p
        className={`text-sm font-semibold text-[#e6edf3] ${truncate ? 'truncate' : ''}`}
        title={truncate ? value : undefined}
      >
        {value}
      </p>
    </div>
  );
}

function DetailRow({
  label,
  value,
  mono,
  truncate,
}: {
  label: string;
  value: string;
  mono?: boolean;
  truncate?: boolean;
}) {
  return (
    <div className="flex flex-col sm:flex-row sm:items-center px-5 py-3 gap-1 sm:gap-4">
      <dt className="text-xs text-[#5c6370] sm:w-36 flex-shrink-0">{label}</dt>
      <dd
        className={`text-sm text-[#e6edf3] ${mono ? 'font-mono text-[13px]' : ''} ${truncate ? 'truncate' : ''}`}
        title={truncate ? value : undefined}
      >
        {value}
      </dd>
    </div>
  );
}

/* ---- Icons ------------------------------------------------------------- */
function CpuIcon() {
  return (
    <svg viewBox="0 0 16 16" fill="currentColor" className="w-full h-full">
      <path d="M5 2V1h1v1h1V1h1v1h1V1h1v1h1V1h1v1h1V1h1v1h1v1h-1v1h1v1h-1v1h1v1h-1v1h1v1h-1v1h1v1h-1v1h-1v1h-1v-1h-1v1h-1v-1h-1v1H8v-1H7v1H6v-1H5v1H4v-1H3v1H2v-1H1v-1h1v-1H1v-1h1V9H1V8h1V7H1V6h1V5H1V4h1V3H1V2h1V1h1v1h1V1zm0 2v8h9V4H5z" />
    </svg>
  );
}

function MemoryIcon() {
  return (
    <svg viewBox="0 0 16 16" fill="currentColor" className="w-full h-full">
      <path d="M1 3h2v10H1V3zm3 0h2v10H4V3zm3 0h2v10H7V3zm3 0h2v10h-2V3zm3 0h2v10h-2V3z" />
    </svg>
  );
}

function NetworkIcon() {
  return (
    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" className="w-full h-full">
      <circle cx="8" cy="8" r="2" strokeWidth="1.5" />
      <path d="M8 2v4M8 10v4M2 8h4M10 8h4" strokeWidth="1.5" strokeLinecap="round" />
    </svg>
  );
}

function ImageIcon() {
  return (
    <svg viewBox="0 0 16 16" fill="currentColor" className="w-full h-full">
      <path d="M12 2a2 2 0 012 2v8a2 2 0 01-2 2H4a2 2 0 01-2-2V4a2 2 0 012-2h8zm-1 2H5L2 11.5V12a1 1 0 001 1h1l3-4 2 2.5L11.5 7 14 10.5V4a1 1 0 00-1-1h-2z" />
    </svg>
  );
}
