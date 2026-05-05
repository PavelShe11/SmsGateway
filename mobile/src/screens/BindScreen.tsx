import React, { useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  Linking,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import DeviceInfo from 'react-native-device-info';
import { useApp } from '../context/AppContext';
import { wsService } from '../services/websocket';
import { colors, radius, spacing, typography } from '../theme';

export function BindScreen() {
  const { serverUrl, onBindSuccess } = useApp();
  const [code, setCode] = useState('');
  const [loading, setLoading] = useState(false);

  const handleConnect = async () => {
    if (!serverUrl) {
      Alert.alert('Ошибка', 'Сначала укажите адрес сервера в Настройках');
      return;
    }
    if (code.trim().length < 4) {
      Alert.alert('Ошибка', 'Введите код привязки');
      return;
    }

    setLoading(true);

    wsService.connectForBind(serverUrl);

    const deviceName = await DeviceInfo.getDeviceName();

    const cleanup = wsService.subscribe(async event => {
      if (event.event === 'device:bind_success') {
        cleanup();
        setLoading(false);
        wsService.disconnect();
        await onBindSuccess(
          event.data.device_token,
          event.data.device_id,
          deviceName,
        );
      } else if (event.event === 'device:bind_error') {
        cleanup();
        setLoading(false);
        wsService.disconnect();
        Alert.alert('Ошибка', 'Неверный или истёкший код привязки');
      } else if (event.event === 'status_change') {
        if (event.data.status === 'connected') {
          wsService.send('device:bind', { code: code.trim(), name: deviceName });
        } else if (event.data.status === 'disconnected' && loading) {
          cleanup();
          setLoading(false);
          Alert.alert('Ошибка', 'Не удалось подключиться к серверу');
        }
      }
    });

    setTimeout(() => {
      cleanup();
      if (loading) {
        setLoading(false);
        wsService.disconnect();
        Alert.alert('Ошибка', 'Время ожидания истекло');
      }
    }, 15000);
  };

  const openWebPanel = () => {
    if (serverUrl) Linking.openURL(serverUrl);
  };

  return (
    <View style={styles.container}>
      <View style={styles.header}>
        <Text style={styles.logo}>SMS Gateway</Text>
        <Text style={styles.subtitle}>Агент · Android</Text>
      </View>

      <View style={styles.card}>
        <Text style={styles.cardTitle}>Подключить устройство</Text>
        <Text style={styles.cardSubtitle}>
          Введите код из веб-панели, чтобы привязать этот телефон к аккаунту.
        </Text>

        <View style={styles.codeBoxes}>
          {Array.from({ length: 6 }).map((_, i) => (
            <View
              key={i}
              style={[
                styles.codeBox,
                code[i] ? styles.codeBoxFilled : null,
              ]}
            >
              <Text style={styles.codeBoxText}>{code[i] ?? ''}</Text>
            </View>
          ))}
        </View>

        <TextInput
          style={styles.hiddenInput}
          value={code}
          onChangeText={v => setCode(v.toUpperCase().slice(0, 6))}
          autoCapitalize="characters"
          autoCorrect={false}
          keyboardType="default"
          maxLength={6}
          editable={!loading}
        />

        <TouchableOpacity
          style={[styles.button, loading && styles.buttonDisabled]}
          onPress={handleConnect}
          disabled={loading || code.length < 4}
          activeOpacity={0.8}
        >
          {loading ? (
            <ActivityIndicator color={colors.background} />
          ) : (
            <Text style={styles.buttonText}>Подключить</Text>
          )}
        </TouchableOpacity>
      </View>

      <TouchableOpacity style={styles.webLink} onPress={openWebPanel}>
        <Text style={styles.webLinkText}>Перейти в панель управления ↗</Text>
      </TouchableOpacity>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: colors.background,
    paddingHorizontal: spacing.lg,
    justifyContent: 'center',
  },
  header: {
    alignItems: 'center',
    marginBottom: spacing.xl,
  },
  logo: {
    ...typography.h1,
    color: colors.textPrimary,
  },
  subtitle: {
    ...typography.caption,
    color: colors.textMuted,
    marginTop: spacing.xs,
  },
  card: {
    backgroundColor: colors.surface,
    borderRadius: radius.lg,
    padding: spacing.lg,
  },
  cardTitle: {
    ...typography.h3,
    color: colors.textPrimary,
    marginBottom: spacing.sm,
  },
  cardSubtitle: {
    ...typography.body,
    color: colors.textSecondary,
    marginBottom: spacing.lg,
    lineHeight: 20,
  },
  codeBoxes: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    marginBottom: spacing.md,
  },
  codeBox: {
    width: 44,
    height: 52,
    borderRadius: radius.sm,
    borderWidth: 1.5,
    borderColor: colors.border,
    backgroundColor: colors.surfaceLight,
    justifyContent: 'center',
    alignItems: 'center',
  },
  codeBoxFilled: {
    borderColor: colors.accent,
  },
  codeBoxText: {
    ...typography.h3,
    color: colors.accent,
  },
  hiddenInput: {
    height: 0,
    opacity: 0,
  },
  button: {
    backgroundColor: colors.accent,
    borderRadius: radius.md,
    paddingVertical: spacing.md,
    alignItems: 'center',
    marginTop: spacing.md,
  },
  buttonDisabled: {
    opacity: 0.5,
  },
  buttonText: {
    ...typography.h3,
    color: colors.background,
  },
  webLink: {
    alignItems: 'center',
    marginTop: spacing.xl,
  },
  webLinkText: {
    ...typography.body,
    color: colors.accent,
  },
});
