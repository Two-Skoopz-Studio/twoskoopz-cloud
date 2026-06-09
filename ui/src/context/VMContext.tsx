import { createContext, useContext, useEffect, useState, useRef, useMemo, useCallback } from 'react';
import type { VMListItem, Image, CreateVMRequest } from '../types';
import { startVM, stopVM, restartVM, deleteVM, createVM } from '../api/client';

interface VMContextValue {
  vms: VMListItem[];
  images: Image[];
  connected: boolean;
  error: string;
  actionLoading: string | null;
  namespaces: string[];
  performAction: (vmId: string, vmNamespace: string, action: string) => Promise<void>;
  handleCreateVM: (data: CreateVMRequest) => Promise<void>;
  clearError: () => void;
}

const VMContext = createContext<VMContextValue | null>(null);

export function VMProvider({ children }: { children: React.ReactNode }) {
  const [vms, setVms] = useState<VMListItem[]>([]);
  const [images, setImages] = useState<Image[]>([]);
  const [error, setError] = useState('');
  const [connected, setConnected] = useState(false);
  const [actionLoading, setActionLoading] = useState<string | null>(null);
  const wsRef = useRef<WebSocket | null>(null);

  // ---- WebSocket ---------------------------------------------------------
  useEffect(() => {
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const ws = new WebSocket(`${protocol}//${window.location.host}/api/v1/ws`);
    wsRef.current = ws;

    ws.onopen = () => setConnected(true);

    ws.onmessage = (event) => {
      try {
        const data = JSON.parse(event.data);
        setVms(data.vms || []);
        setImages(data.images || []);
        if (data.error) {
          setError(data.error);
        } else {
          setError('');
        }
      } catch {
        // skip malformed messages
      }
    };

    ws.onerror = () => setError('WebSocket connection failed — retrying...');

    ws.onclose = () => {
      setConnected(false);
      setTimeout(() => {
        if (wsRef.current === ws) {
          setError('Disconnected — refresh to reconnect');
        }
      }, 2000);
    };

    return () => {
      wsRef.current = null;
      ws.close();
    };
  }, []);

  // ---- Derived namespaces -------------------------------------------------
  const namespaces = useMemo(() => {
    const nsSet = new Set<string>();
    for (const vm of vms) nsSet.add(vm.namespace);
    for (const img of images) nsSet.add(img.namespace);
    return Array.from(nsSet).sort();
  }, [vms, images]);

  // ---- VM actions ---------------------------------------------------------
  const performAction = useCallback(async (vmId: string, vmNamespace: string, action: string) => {
    setActionLoading(`${vmId}:${action}`);
    try {
      const ns = vmNamespace || undefined;
      switch (action) {
        case 'start': await startVM(vmId, ns); break;
        case 'stop': await stopVM(vmId, ns); break;
        case 'restart': await restartVM(vmId, ns); break;
        case 'delete': await deleteVM(vmId, ns); break;
      }
    } catch (err: any) {
      setError(`${action} ${vmId}: ${err.message}`);
    } finally {
      setActionLoading(null);
    }
  }, []);

  const handleCreateVM = useCallback(async (data: CreateVMRequest) => {
    await createVM(data);
  }, []);

  const clearError = useCallback(() => setError(''), []);

  return (
    <VMContext.Provider
      value={{
        vms,
        images,
        connected,
        error,
        actionLoading,
        namespaces,
        performAction,
        handleCreateVM,
        clearError,
      }}
    >
      {children}
    </VMContext.Provider>
  );
}

export function useVMContext() {
  const ctx = useContext(VMContext);
  if (!ctx) throw new Error('useVMContext must be used within VMProvider');
  return ctx;
}
