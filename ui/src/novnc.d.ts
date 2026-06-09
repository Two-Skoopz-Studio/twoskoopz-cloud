declare module '@novnc/novnc' {
  interface RFBOptions {
    scaleViewport?: boolean;
    resizeSession?: boolean;
    viewOnly?: boolean;
    qualityLevel?: number;
    compressionLevel?: number;
    shared?: boolean;
    credentials?: { username: string; password: string };
    repeaterID?: string;
    wsProtocols?: string[];
  }

  export default class RFB {
    constructor(
      target: HTMLElement | string,
      url: string | WebSocket,
      options?: RFBOptions,
    );
    disconnect(): void;
    sendCredentials(credentials: { username: string; password: string }): void;
    sendCtrlAltDel(): void;
    sendKey(keysym: number, code: string, down?: boolean): void;
    clipboardPasteFrom(text: string): void;
    get display(): any;
    set scaleViewport(scale: boolean);
    set resizeSession(resize: boolean);
    set viewOnly(viewOnly: boolean);
    set qualityLevel(level: number);
    set compressionLevel(level: number);
  }
}
