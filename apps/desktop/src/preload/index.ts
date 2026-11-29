import { contextBridge, ipcRenderer } from "electron";
import { channels, type EngineStatus, type HangarApi, type RpcFrame } from "../shared/ipc";

const api: HangarApi = {
  rpc(call, sink) {
    const { port1, port2 } = new MessageChannel();
    port1.onmessage = ({ data }: MessageEvent<RpcFrame>) => {
      if ("header" in data) {
        sink.onHeader();
        return;
      }
      if ("message" in data) {
        sink.onMessage(data.message);
        return;
      }
      port1.close();
      sink.onEnd(data.error);
    };
    ipcRenderer.postMessage(channels.rpc, call, [port2]);

    return () => port1.close();
  },
  engine: {
    status: () => ipcRenderer.invoke(channels.engineStatus),
    onStatus(listener) {
      const handler = (_: Electron.IpcRendererEvent, status: EngineStatus) => listener(status);
      ipcRenderer.on(channels.engineStatus, handler);

      return () => ipcRenderer.off(channels.engineStatus, handler);
    },
    restart: () => ipcRenderer.invoke(channels.engineRestart),
  },
};

contextBridge.exposeInMainWorld("hangar", api);
