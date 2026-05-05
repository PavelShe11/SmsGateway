import AsyncStorage from '@react-native-async-storage/async-storage';

const KEYS = {
  SERVER_URL: 'server_url',
  DEVICE_TOKEN: 'device_token',
  DEVICE_ID: 'device_id',
  DEVICE_NAME: 'device_name',
} as const;

export const storage = {
  async getServerUrl(): Promise<string | null> {
    return AsyncStorage.getItem(KEYS.SERVER_URL);
  },
  async setServerUrl(url: string): Promise<void> {
    await AsyncStorage.setItem(KEYS.SERVER_URL, url);
  },

  async getDeviceToken(): Promise<string | null> {
    return AsyncStorage.getItem(KEYS.DEVICE_TOKEN);
  },
  async setDeviceToken(token: string): Promise<void> {
    await AsyncStorage.setItem(KEYS.DEVICE_TOKEN, token);
  },
  async removeDeviceToken(): Promise<void> {
    await AsyncStorage.removeItem(KEYS.DEVICE_TOKEN);
  },

  async getDeviceId(): Promise<string | null> {
    return AsyncStorage.getItem(KEYS.DEVICE_ID);
  },
  async setDeviceId(id: string): Promise<void> {
    await AsyncStorage.setItem(KEYS.DEVICE_ID, id);
  },
  async removeDeviceId(): Promise<void> {
    await AsyncStorage.removeItem(KEYS.DEVICE_ID);
  },

  async getDeviceName(): Promise<string | null> {
    return AsyncStorage.getItem(KEYS.DEVICE_NAME);
  },
  async setDeviceName(name: string): Promise<void> {
    await AsyncStorage.setItem(KEYS.DEVICE_NAME, name);
  },

  async clearDevice(): Promise<void> {
    await AsyncStorage.multiRemove([
      KEYS.DEVICE_TOKEN,
      KEYS.DEVICE_ID,
      KEYS.DEVICE_NAME,
    ]);
  },
};
