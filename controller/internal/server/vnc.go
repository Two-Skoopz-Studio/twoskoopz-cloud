package server

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/gorilla/websocket"

	kvcorev1 "kubevirt.io/client-go/kubevirt/typed/core/v1"

	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/kubevirt"
)

var upgrader = websocket.Upgrader{
	// Allow all origins — the VNC endpoint is protected by the Express API
	// gateway which handles authentication/origin checks.
	CheckOrigin: func(r *http.Request) bool { return true },
}

// VNCHandler returns an http.HandlerFunc that proxies VNC WebSocket connections
// to KubeVirt VirtualMachineInstances. It expects ?namespace=X&name=Y query
// parameters identifying the VM.
func VNCHandler(kv *kubevirt.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		namespace := r.URL.Query().Get("namespace")
		name := r.URL.Query().Get("name")

		if namespace == "" || name == "" {
			http.Error(w, "namespace and name query parameters are required", http.StatusBadRequest)
			return
		}

		slog.Info("VNC proxy connection requested", "namespace", namespace, "name", name)

		// Open the KubeVirt VNC stream before upgrading the browser, so we can
		// report meaningful errors as HTTP status codes.
		vncStream, err := kv.VirtClient.VirtualMachineInstance(namespace).VNC(name, false)
		if err != nil {
			slog.Error("VNC: failed to get VNC stream", "namespace", namespace, "name", name, "error", err)
			http.Error(w, "VNC connection failed: "+err.Error(), http.StatusBadGateway)
			return
		}

		// Upgrade the browser connection to WebSocket.
		browserWS, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			slog.Error("VNC: upgrade failed", "namespace", namespace, "name", name, "error", err)
			return
		}
		defer browserWS.Close()

		// Create pipes to bridge the gorilla WS (message-based) to the io.Reader/
		// io.Writer interface that KubeVirt's Stream() expects.
		//
		//   browserToKV  — data from browser (client input), sent to KubeVirt
		//   kvToBrowser  — data from KubeVirt (framebuffer), sent to browser
		browserToKVRead, browserToKVWrite := io.Pipe()
		kvToBrowserRead, kvToBrowserWrite := io.Pipe()

		// ---- goroutine 1: browser → KubeVirt (mouse/keyboard input) ----------
		go func() {
			defer browserToKVWrite.Close()
			for {
				_, reader, err := browserWS.NextReader()
				if err != nil {
					return
				}
				if _, err := io.Copy(browserToKVWrite, reader); err != nil {
					return
				}
			}
		}()

		// ---- goroutine 2: KubeVirt → browser (framebuffer output) ------------
		go func() {
			defer kvToBrowserRead.Close()
			buf := make([]byte, 32*1024)
			for {
				n, err := kvToBrowserRead.Read(buf)
				if n > 0 {
					if writeErr := browserWS.WriteMessage(websocket.BinaryMessage, buf[:n]); writeErr != nil {
						return
					}
				}
				if err != nil {
					return
				}
			}
		}()

		// ---- main goroutine: drive the KubeVirt stream (blocking) ------------
		err = vncStream.Stream(kvcorev1.StreamOptions{
			In:  browserToKVRead,
			Out: kvToBrowserWrite,
		})
		if err != nil {
			slog.Error("VNC: stream error", "namespace", namespace, "name", name, "error", err)
		}

		// Close both pipe write ends to unblock the bridge goroutines.
		// Close() on an already-closed pipe is a safe no-op.
		browserToKVWrite.Close()
		kvToBrowserWrite.Close()

		slog.Info("VNC: stream closed", "namespace", namespace, "name", name)
	}
}
