import React, { useState } from 'react';
import {
  Alert,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import DeviceInfo from 'react-native-device-info';
import { useApp } from '../context/AppContext';
import { colors, radius, spacing, typography } from '../theme';

export function SettingsScreen() {
  const { serverUrl, deviceId, deviceName, isBound, setServerUrl, logout } = useApp();
  const [urlInput, setUrlInput] = useState(serverUrl);
  const [saved, setSaved] = useState(false);

  const handleSave = async () => {
    const trimmed = urlInput.trim().replace(/\/$/, '');
    await setServerUrl(trimmed);
    setSaved(true);
    setTimeout(() => setSaved(false), 2000);
  };

  const handleLogout = () => {
    Alert.alert(
      'Выйти из аккаунта',
      'Устройство будет отвязано. Очередь SMS будет отменена.',
      [
        { text: 'Отмена', style: 'cancel' },
        { text: 'Выйти', style: 'destructive', onPress: logout },
      ],
    );
  };

  const appVersion = DeviceInfo.getVersion();
  const shortId = deviceId ? deviceId.slice(-8) : '—';

  return (
    <ScrollView
      style={styles.container}
      contentContainerStyle={styles.content}
    >
      <Text style={styles.title}>Настройки</Text>

      <Text style={styles.sectionLabel}>СЕРВЕР</Text>
      <View style={styles.card}>
        <Text style={styles.fieldLabel}>Адрес сервера</Text>
        <View style={styles.inputRow}>
          <Text style={styles.inputIcon}>⊟</Text>
          <TextInput
            style={styles.input}
            value={urlInput}
            onChangeText={v => { setUrlInput(v); setSaved(false); }}
            placeholder="https://sms.example.com"
            placeholderTextColor={colors.textMuted}
            autoCapitalize="none"
            autoCorrect={false}
            keyboardType="url"
          />
        </View>
        <View style={styles.savedRow}>
          {saved && <Text style={styles.savedText}>✓ Сохранено</Text>}
          <View style={{ flex: 1 }} />
          <TouchableOpacity onPress={handleSave}>
            <Text style={styles.saveButton}>Сохранить</Text>
          </TouchableOpacity>
        </View>
        <Text style={styles.hint}>URL веб-панели, к которой подключён агент.</Text>
      </View>

      {isBound && (
        <>
          <Text style={[styles.sectionLabel, { marginTop: spacing.lg }]}>УСТРОЙСТВО</Text>
          <View style={styles.card}>
            <View style={styles.infoRow}>
              <Text style={styles.infoLabel}>Привязано как</Text>
              <Text style={styles.infoValue}>{deviceName ?? '—'}</Text>
            </View>
            <View style={styles.divider} />
            <View style={styles.infoRow}>
              <Text style={styles.infoLabel}>ID агента</Text>
              <Text style={styles.infoValue}>agt_{shortId}</Text>
            </View>
            <View style={styles.divider} />
            <View style={styles.infoRow}>
              <Text style={styles.infoLabel}>Версия</Text>
              <Text style={styles.infoValue}>{appVersion}</Text>
            </View>
          </View>
        </>
      )}

      {isBound && (
        <TouchableOpacity style={styles.logoutButton} onPress={handleLogout} activeOpacity={0.8}>
          <Text style={styles.logoutText}>↪ Выйти из аккаунта</Text>
        </TouchableOpacity>
      )}
      {isBound && (
        <Text style={styles.logoutHint}>
          Устройство будет отвязано. Очередь SMS будет отменена.
        </Text>
      )}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: colors.background,
  },
  content: {
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.xl,
    paddingBottom: spacing.xl * 2,
  },
  title: {
    ...typography.h1,
    color: colors.textPrimary,
    marginBottom: spacing.lg,
  },
  sectionLabel: {
    ...typography.label,
    color: colors.textMuted,
    marginBottom: spacing.sm,
  },
  card: {
    backgroundColor: colors.surface,
    borderRadius: radius.lg,
    padding: spacing.md,
  },
  fieldLabel: {
    ...typography.caption,
    color: colors.textSecondary,
    marginBottom: spacing.sm,
  },
  inputRow: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.surfaceLight,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
  },
  inputIcon: {
    color: colors.textSecondary,
    marginRight: spacing.sm,
    fontSize: 16,
  },
  input: {
    flex: 1,
    ...typography.body,
    color: colors.textPrimary,
    padding: 0,
  },
  savedRow: {
    flexDirection: 'row',
    alignItems: 'center',
    marginTop: spacing.sm,
    minHeight: 24,
  },
  savedText: {
    ...typography.caption,
    color: colors.success,
  },
  saveButton: {
    ...typography.caption,
    color: colors.textSecondary,
  },
  hint: {
    ...typography.caption,
    color: colors.textMuted,
    marginTop: spacing.sm,
  },
  infoRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    paddingVertical: spacing.sm,
  },
  infoLabel: {
    ...typography.body,
    color: colors.textSecondary,
  },
  infoValue: {
    ...typography.body,
    color: colors.textPrimary,
    fontWeight: '500',
  },
  divider: {
    height: 1,
    backgroundColor: colors.border,
  },
  logoutButton: {
    borderWidth: 1.5,
    borderColor: colors.error,
    borderRadius: radius.xl,
    paddingVertical: spacing.md,
    alignItems: 'center',
    marginTop: spacing.xl,
  },
  logoutText: {
    ...typography.body,
    color: colors.error,
    fontWeight: '600',
  },
  logoutHint: {
    ...typography.caption,
    color: colors.textMuted,
    textAlign: 'center',
    marginTop: spacing.sm,
  },
});
