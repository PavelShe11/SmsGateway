import React from 'react';
import {
  Linking,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { useApp } from '../context/AppContext';
import { colors, radius, spacing, typography } from '../theme';

export function HomeScreen() {
  const { serverUrl, wsStatus } = useApp();

  const isOnline = wsStatus === 'connected';
  const isConnecting = wsStatus === 'connecting';

  const statusColor = isOnline
    ? colors.success
    : isConnecting
    ? colors.warning
    : colors.textMuted;

  const statusLabel = isOnline ? 'Online' : isConnecting ? 'Подключение...' : 'Offline';

  const pingLabel = isOnline
    ? `wss://${serverUrl.replace(/^https?:\/\//, '')} · активно`
    : `wss://${serverUrl.replace(/^https?:\/\//, '')} · недоступен`;

  const openWebPanel = () => {
    if (serverUrl) Linking.openURL(serverUrl);
  };

  return (
    <View style={styles.container}>
      <Text style={styles.title}>Агент</Text>

      <View style={styles.card}>
        <View style={styles.cardHeader}>
          <Text style={styles.sectionLabel}>СОЕДИНЕНИЕ С СЕРВЕРОМ</Text>
        </View>
        <View style={styles.statusRow}>
          <View style={[styles.statusDot, { backgroundColor: statusColor }]} />
          <Text style={styles.statusText}>{statusLabel}</Text>
        </View>
        <Text style={styles.statusSub}>{pingLabel}</Text>
      </View>

      <View style={styles.card}>
        <View style={styles.cardHeader}>
          <View style={styles.smsSendingIcon}>
            <Text style={styles.smsSendingIconText}>⚡</Text>
          </View>
          <View style={styles.smsSendingInfo}>
            <Text style={styles.sectionLabel}>ОТПРАВКА SMS</Text>
            <Text style={styles.smsStatusText}>Управляется из веб-панели</Text>
          </View>
        </View>
      </View>

      <View style={styles.card}>
        <Text style={styles.sectionLabel}>В ОЧЕРЕДИ</Text>
        <View style={styles.queueRow}>
          <Text style={styles.queueCount}>0</Text>
          <Text style={styles.queueUnit}>SMS</Text>
        </View>
      </View>

      <TouchableOpacity
        style={styles.panelButton}
        onPress={openWebPanel}
        activeOpacity={0.8}
      >
        <Text style={styles.panelButtonText}>Открыть панель управления ↗</Text>
      </TouchableOpacity>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: colors.background,
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.xl,
  },
  title: {
    ...typography.h1,
    color: colors.textPrimary,
    marginBottom: spacing.lg,
  },
  card: {
    backgroundColor: colors.surface,
    borderRadius: radius.lg,
    padding: spacing.md,
    marginBottom: spacing.md,
  },
  cardHeader: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  sectionLabel: {
    ...typography.label,
    color: colors.textMuted,
    marginBottom: spacing.xs,
  },
  statusRow: {
    flexDirection: 'row',
    alignItems: 'center',
    marginTop: spacing.xs,
  },
  statusDot: {
    width: 12,
    height: 12,
    borderRadius: 6,
    marginRight: spacing.sm,
  },
  statusText: {
    ...typography.h2,
    color: colors.textPrimary,
  },
  statusSub: {
    ...typography.caption,
    color: colors.textSecondary,
    marginTop: spacing.xs,
  },
  smsSendingIcon: {
    width: 36,
    height: 36,
    borderRadius: radius.sm,
    backgroundColor: colors.surfaceLight,
    justifyContent: 'center',
    alignItems: 'center',
    marginRight: spacing.md,
  },
  smsSendingIconText: {
    fontSize: 18,
  },
  smsSendingInfo: {
    flex: 1,
  },
  smsStatusText: {
    ...typography.body,
    color: colors.textSecondary,
  },
  queueRow: {
    flexDirection: 'row',
    alignItems: 'baseline',
    marginTop: spacing.xs,
  },
  queueCount: {
    fontSize: 40,
    fontWeight: '700',
    color: colors.textPrimary,
    marginRight: spacing.sm,
  },
  queueUnit: {
    ...typography.h3,
    color: colors.textSecondary,
  },
  panelButton: {
    borderWidth: 1.5,
    borderColor: colors.accent,
    borderRadius: radius.xl,
    paddingVertical: spacing.md,
    alignItems: 'center',
    marginTop: spacing.sm,
  },
  panelButtonText: {
    ...typography.body,
    color: colors.accent,
    fontWeight: '600',
  },
});
