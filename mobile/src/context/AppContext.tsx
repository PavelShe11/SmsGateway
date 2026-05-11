import React, { createContext, useContext, useEffect, useState } from 'react';
import { storage } from '../services/storage';
import { wsService, WsStatus } from '../services/websocket';

interface AppState {
  serverUrl: string;
  deviceToken: string | null;
  deviceId: string | null;
  deviceName: string | null;
  wsStatus: WsStatus;
  isBound: boolean;
  setServerUrl: (url: string) => Promise<void>;
  onBindSuccess: (token: string, apiUrl: string, deviceName: string) => Promise<void>;
  logout: () => Promise<void>;
}

const AppContext = createContext<AppState | null>(null);

export function AppProvider({ children }: { children: React.ReactNode }) {
  const [serverUrl, setServerUrlState] = useState('');
  const [deviceToken, setDeviceToken] = useState<string | null>(null);
  const [deviceId, setDeviceId] = useState<string | null>(null);
  const [deviceName, setDeviceName] = useState<string | null>(null);
  const [wsStatus, setWsStatus] = useState<WsStatus>('disconnected');

  useEffect(() => {
    (async () => {
      const [url, token, id, name] = await Promise.all([
        storage.getServerUrl(),
        storage.getDeviceToken(),
        storage.getDeviceId(),
        storage.getDeviceName(),
      ]);
      if (url) setServerUrlState(url);
      if (token) setDeviceToken(token);
      if (id) setDeviceId(id);
      if (name) setDeviceName(name);

      if (token && url) {
        wsService.connect(url, token);
      }
    })();
  }, []);

  useEffect(() => {
    return wsService.subscribe(event => {
      if (event.event === 'status_change') {
        setWsStatus(event.data.status);
      }
    });
  }, []);

  const handleSetServerUrl = async (url: string) => {
    await storage.setServerUrl(url);
    setServerUrlState(url);
  };

  const onBindSuccess = async (token: string, apiUrl: string, name: string) => {
    const cleanUrl = apiUrl.replace(/\/$/, '');
    await storage.setDeviceToken(token);
    await storage.setServerUrl(cleanUrl);
    await storage.setDeviceName(name);
    setDeviceToken(token);
    setServerUrlState(cleanUrl);
    setDeviceName(name);
    wsService.connect(cleanUrl, token);
  };

  const logout = async () => {
    wsService.disconnect();
    await storage.clearDevice();
    setDeviceToken(null);
    setDeviceId(null);
    setDeviceName(null);
    setWsStatus('disconnected');
  };

  return (
    <AppContext.Provider
      value={{
        serverUrl,
        deviceToken,
        deviceId,
        deviceName,
        wsStatus,
        isBound: !!deviceToken,
        setServerUrl: handleSetServerUrl,
        onBindSuccess,
        logout,
      }}
    >
      {children}
    </AppContext.Provider>
  );
}

export function useApp() {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error('useApp must be used within AppProvider');
  return ctx;
}
