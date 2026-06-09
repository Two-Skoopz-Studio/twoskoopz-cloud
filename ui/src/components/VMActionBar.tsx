interface Props {
  status: string | undefined;
  loading: string | null;
  onStart: () => void;
  onStop: () => void;
  onRestart: () => void;
  onDelete: () => void;
}

function safe(s: string | undefined): string {
  return (s || '').toUpperCase();
}

function isRunning(s: string | undefined) {
  return safe(s).includes('RUNNING');
}
function isStopped(s: string | undefined) {
  return safe(s).includes('STOPPED');
}
/**
 * Returns true when the VM is in a transitional/provisioning state where
 * NO user action should be allowed (PENDING, STARTING, STOPPING, RESTARTING, DELETING).
 * Also returns true when status is undefined (unknown state → treat as unsafe).
 */
function isProvisioning(s: string | undefined): boolean {
  if (!s) return true; // unknown status → disable everything
  const upper = s.toUpperCase();
  return (
    upper.includes('PENDING') ||
    upper.includes('STARTING') ||
    upper.includes('STOPPING') ||
    upper.includes('RESTARTING') ||
    upper.includes('DELETING')
  );
}

export default function VMActionBar({ status, loading, onStart, onStop, onRestart, onDelete }: Props) {
  const provisioning = isProvisioning(status);
  const disabled = loading !== null || provisioning;

  // Per-button logic: specific + provisioning override
  const startDisabled = disabled || isRunning(status);
  const stopDisabled = disabled || isStopped(status);
  const restartDisabled = disabled || !isRunning(status);
  const delDisabled = loading !== null;

  const btnBase =
    'inline-flex items-center justify-center px-2.5 py-1 text-[11px] font-medium rounded-md transition-all duration-150 border';

  return (
    <div className="flex items-center gap-1.5 justify-end">
      {/* Start */}
      <button
        onClick={onStart}
        disabled={startDisabled}
        className={`${btnBase} ${
          loading === 'start'
            ? 'bg-green-500/10 text-green-400 border-green-500/20'
            : startDisabled
            ? 'bg-transparent text-[#3a3f4a] border-[#1a1d25] cursor-not-allowed'
            : 'bg-green-500/10 text-green-400 border-green-500/20 hover:bg-green-500/20 hover:border-green-500/30'
        }`}
        title={provisioning ? 'VM is provisioning — actions disabled' : 'Start'}
      >
        {loading === 'start' ? (
          <span className="inline-block w-3 h-3 border border-green-400 border-t-transparent rounded-full animate-spin" />
        ) : (
          'Start'
        )}
      </button>

      {/* Stop */}
      <button
        onClick={onStop}
        disabled={stopDisabled}
        className={`${btnBase} ${
          loading === 'stop'
            ? 'bg-amber-500/10 text-amber-400 border-amber-500/20'
            : stopDisabled
            ? 'bg-transparent text-[#3a3f4a] border-[#1a1d25] cursor-not-allowed'
            : 'bg-amber-500/10 text-amber-400 border-amber-500/20 hover:bg-amber-500/20 hover:border-amber-500/30'
        }`}
        title={provisioning ? 'VM is provisioning — actions disabled' : 'Stop'}
      >
        {loading === 'stop' ? (
          <span className="inline-block w-3 h-3 border border-amber-400 border-t-transparent rounded-full animate-spin" />
        ) : (
          'Stop'
        )}
      </button>

      {/* Restart */}
      <button
        onClick={onRestart}
        disabled={restartDisabled}
        className={`${btnBase} ${
          loading === 'restart'
            ? 'bg-blue-500/10 text-blue-400 border-blue-500/20'
            : restartDisabled
            ? 'bg-transparent text-[#3a3f4a] border-[#1a1d25] cursor-not-allowed'
            : 'bg-blue-500/10 text-blue-400 border-blue-500/20 hover:bg-blue-500/20 hover:border-blue-500/30'
        }`}
        title={provisioning ? 'VM is provisioning — actions disabled' : 'Restart'}
      >
        {loading === 'restart' ? (
          <span className="inline-block w-3 h-3 border border-blue-400 border-t-transparent rounded-full animate-spin" />
        ) : (
          'Restart'
        )}
      </button>

      {/* Delete */}
      <button
        onClick={onDelete}
        disabled={delDisabled}
        className={`${btnBase} ${
          loading === 'delete'
            ? 'bg-red-500/10 text-red-400 border-red-500/20'
            : delDisabled
            ? 'bg-transparent text-[#3a3f4a] border-[#1a1d25] cursor-not-allowed'
            : 'bg-red-500/10 text-red-400 border-red-500/20 hover:bg-red-500/20 hover:border-red-500/30'
        }`}
        title={provisioning ? 'VM is provisioning — actions disabled' : 'Delete'}
      >
        {loading === 'delete' ? (
          <span className="inline-block w-3 h-3 border border-red-400 border-t-transparent rounded-full animate-spin" />
        ) : (
          'Delete'
        )}
      </button>
    </div>
  );
}
