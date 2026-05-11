import React, { useEffect, useRef, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  Animated,
  Linking,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import DeviceInfo from 'react-native-device-info';
import { useApp } from '../context/AppContext';
import { colors, radius, spacing, typography } from '../theme';

type Method = 'paste' | 'qr';

export function BindScreen() {
  const { serverUrl, onBindSuccess } = useApp();
  const [method, setMethod] = useState<Method>('paste');
  const [link, setLink] = useState('');
  const [focused, setFocused] = useState(false);
  const [loading, setLoading] = useState(false);
  const scanAnim = useRef(new Animated.Value(0)).current;

  useEffect(() => {
    if (method !== 'qr') {
      scanAnim.stopAnimation();
      return;
    }
    const anim = Animated.loop(
      Animated.sequence([
        Animated.timing(scanAnim, { toValue: 1, duration: 2000, useNativeDriver: true }),
        Animated.timing(scanAnim, { toValue: 0, duration: 2000, useNativeDriver: true }),
      ]),
    );
    anim.start();
    return () => anim.stop();
  }, [method, scanAnim]);

  const canConnect = link.trim().length > 10;

  const handleConnect = async () => {
    setLoading(true);
    try {
      const deviceName = await DeviceInfo.getDeviceName();
      const url = link.trim();
      const sep = url.includes('?') ? '&' : '?';
      const res = await fetch(`${url}${sep}name=${encodeURIComponent(deviceName)}`);
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error((body as { error?: string }).error ?? `HTTP ${res.status}`);
      }
      const data = (await res.json()) as { device_token: string; api_url: string };
      await onBindSuccess(data.device_token, data.api_url, deviceName);
    } catch (e: unknown) {
      const msg = e instanceof Error ? e.message : 'Не удалось подключить устройство';
      Alert.alert('Ошибка', msg);
    } finally {
      setLoading(false);
    }
  };

  const openWebPanel = () => {
    const base = serverUrl || link.trim();
    if (!base) return;
    try {
      Linking.openURL(new URL(base).origin);
    } catch {
      Linking.openURL(base);
    }
  };

  const scanLineY = scanAnim.interpolate({
    inputRange: [0, 1],
    outputRange: [0, 164],
  });

  return (
    <View style={styles.container}>
      <View style={styles.glow} pointerEvents="none" />

      {/* Header */}
      <View style={styles.header}>
        <View style={styles.iconBadge}>
          <Text style={styles.iconText}>⚡</Text>
        </View>
        <Text style={styles.label}>SMS Gateway</Text>
        <Text style={styles.title}>{'Подключить\nустройство'}</Text>
        <Text style={styles.subtitle}>
          {'Откройте веб-панель, нажмите\n'}
          <Text style={styles.subtitleStrong}>"Connect device"</Text>
          {' и используйте ссылку или QR-код.'}
        </Text>
      </View>

      {/* Method switcher */}
      <View style={styles.switcherPad}>
        <View style={styles.switcher}>
          {(['paste', 'qr'] as Method[]).map(m => {
            const active = method === m;
            return (
              <TouchableOpacity
                key={m}
                style={[styles.tab, active && styles.tabActive]}
                onPress={() => setMethod(m)}
                activeOpacity={0.8}
              >
                <Text style={[styles.tabText, active && styles.tabTextActive]}>
                  {m === 'paste' ? '🔗  Вставить ссылку' : '📷  Сканировать QR'}
                </Text>
              </TouchableOpacity>
            );
          })}
        </View>
      </View>

      {/* Content */}
      <View style={styles.content}>
        {method === 'paste' ? (
          <View>
            <View style={[styles.inputRow, focused && styles.inputRowFocused]}>
              <Text style={styles.inputIcon}>🔗</Text>
              <TextInput
                style={styles.input}
                placeholder="https://connect.example.com/…"
                placeholderTextColor={colors.textMuted}
                value={link}
                onChangeText={setLink}
                onFocus={() => setFocused(true)}
                onBlur={() => setFocused(false)}
                autoCapitalize="none"
                autoCorrect={false}
                keyboardType="url"
                editable={!loading}
              />
            </View>
            <View style={styles.hintRow}>
              <View style={styles.hintDot} />
              <Text style={styles.hintText}>
                Скопируйте ссылку из модального окна веб-панели
              </Text>
            </View>
          </View>
        ) : (
          <View style={styles.qrArea}>
            <View style={styles.qrBox}>
              <View style={[styles.corner, styles.cornerTL]} />
              <View style={[styles.corner, styles.cornerTR]} />
              <View style={[styles.corner, styles.cornerBR]} />
              <View style={[styles.corner, styles.cornerBL]} />
              <Animated.View
                style={[styles.scanLine, { transform: [{ translateY: scanLineY }] }]}
              />
              <Text style={styles.qrPlaceholder}>▦</Text>
            </View>
            <Text style={styles.qrHintText}>
              Наведите камеру на QR-код из веб-панели
            </Text>
          </View>
        )}
      </View>

      {/* Footer */}
      <View style={styles.footer}>
        {method === 'paste' ? (
          <TouchableOpacity
            style={[styles.btn, (!canConnect || loading) && styles.btnDisabled]}
            onPress={handleConnect}
            disabled={!canConnect || loading}
            activeOpacity={0.8}
          >
            {loading ? (
              <ActivityIndicator color={colors.background} />
            ) : (
              <Text style={styles.btnText}>Подключить  →</Text>
            )}
          </TouchableOpacity>
        ) : (
          <TouchableOpacity
            style={styles.btnOutline}
            activeOpacity={0.8}
            onPress={() =>
              Alert.alert('Камера', 'QR-сканирование будет доступно в следующей версии')
            }
          >
            <Text style={styles.btnOutlineText}>📷  Разрешить доступ к камере</Text>
          </TouchableOpacity>
        )}
        <TouchableOpacity style={styles.webLink} onPress={openWebPanel}>
          <Text style={styles.webLinkText}>Открыть веб-панель  ↗</Text>
        </TouchableOpacity>
      </View>
    </View>
  );
}

const C = colors;

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: C.background,
  },
  glow: {
    position: 'absolute',
    top: -80,
    alignSelf: 'center',
    width: 300,
    height: 300,
    borderRadius: 150,
    backgroundColor: C.accent,
    opacity: 0.07,
  },
  header: {
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.xl + 12,
    paddingBottom: spacing.md,
  },
  iconBadge: {
    width: 56,
    height: 56,
    borderRadius: radius.lg,
    backgroundColor: C.surface,
    borderWidth: 1,
    borderColor: C.border,
    alignItems: 'center',
    justifyContent: 'center',
    marginBottom: spacing.md,
    shadowColor: C.accent,
    shadowOffset: { width: 0, height: 0 },
    shadowOpacity: 0.3,
    shadowRadius: 12,
    elevation: 8,
  },
  iconText: {
    fontSize: 26,
  },
  label: {
    ...typography.label,
    color: C.textSecondary,
    marginBottom: spacing.xs,
    textTransform: 'uppercase',
    letterSpacing: 1.2,
  },
  title: {
    fontSize: 28,
    fontWeight: '900',
    letterSpacing: -0.8,
    lineHeight: 32,
    color: C.textPrimary,
    marginBottom: spacing.sm,
  },
  subtitle: {
    ...typography.caption,
    color: C.textSecondary,
    lineHeight: 20,
  },
  subtitleStrong: {
    ...typography.caption,
    color: C.textPrimary,
    fontWeight: '700',
  },
  switcherPad: {
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.md,
  },
  switcher: {
    flexDirection: 'row',
    gap: 4,
    padding: 4,
    backgroundColor: C.surface,
    borderRadius: 14,
    borderWidth: 1,
    borderColor: C.border,
  },
  tab: {
    flex: 1,
    height: 40,
    borderRadius: 10,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: 'transparent',
  },
  tabActive: {
    backgroundColor: C.accent,
    shadowColor: C.accent,
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.4,
    shadowRadius: 8,
    elevation: 4,
  },
  tabText: {
    fontSize: 13,
    fontWeight: '700',
    color: C.textSecondary,
  },
  tabTextActive: {
    color: C.background,
  },
  content: {
    flex: 1,
    paddingHorizontal: spacing.lg,
  },
  inputRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingHorizontal: 14,
    paddingVertical: 10,
    borderRadius: 14,
    backgroundColor: C.surface,
    borderWidth: 1.5,
    borderColor: C.border,
  },
  inputRowFocused: {
    borderColor: C.accent,
    shadowColor: C.accent,
    shadowOffset: { width: 0, height: 0 },
    shadowOpacity: 0.2,
    shadowRadius: 8,
    elevation: 4,
  },
  inputIcon: {
    fontSize: 16,
  },
  input: {
    flex: 1,
    fontSize: 13,
    fontWeight: '600',
    color: C.textPrimary,
    padding: 0,
  },
  hintRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    marginTop: spacing.sm,
    paddingLeft: 2,
  },
  hintDot: {
    width: 4,
    height: 4,
    borderRadius: 2,
    backgroundColor: C.textMuted,
    flexShrink: 0,
  },
  hintText: {
    ...typography.caption,
    color: C.textMuted,
    flex: 1,
  },
  qrArea: {
    alignItems: 'center',
    gap: 12,
  },
  qrBox: {
    width: '100%',
    height: 220,
    borderRadius: 20,
    backgroundColor: '#000814',
    borderWidth: 1.5,
    borderColor: C.border,
    overflow: 'hidden',
    alignItems: 'center',
    justifyContent: 'center',
  },
  corner: {
    position: 'absolute',
    width: 28,
    height: 28,
    borderColor: C.accent,
  },
  cornerTL: {
    top: 18,
    left: 18,
    borderTopWidth: 3,
    borderLeftWidth: 3,
    borderBottomWidth: 0,
    borderRightWidth: 0,
    borderTopLeftRadius: 5,
  },
  cornerTR: {
    top: 18,
    right: 18,
    borderTopWidth: 3,
    borderRightWidth: 3,
    borderBottomWidth: 0,
    borderLeftWidth: 0,
    borderTopRightRadius: 5,
  },
  cornerBR: {
    bottom: 18,
    right: 18,
    borderBottomWidth: 3,
    borderRightWidth: 3,
    borderTopWidth: 0,
    borderLeftWidth: 0,
    borderBottomRightRadius: 5,
  },
  cornerBL: {
    bottom: 18,
    left: 18,
    borderBottomWidth: 3,
    borderLeftWidth: 3,
    borderTopWidth: 0,
    borderRightWidth: 0,
    borderBottomLeftRadius: 5,
  },
  scanLine: {
    position: 'absolute',
    top: 28,
    left: 28,
    right: 28,
    height: 1.5,
    backgroundColor: C.accent,
    shadowColor: C.accent,
    shadowOffset: { width: 0, height: 0 },
    shadowOpacity: 0.8,
    shadowRadius: 6,
    elevation: 4,
  },
  qrPlaceholder: {
    fontSize: 64,
    color: C.accent,
    opacity: 0.12,
  },
  qrHintText: {
    ...typography.caption,
    color: C.textMuted,
    textAlign: 'center',
    lineHeight: 20,
  },
  footer: {
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.xl + 8,
    paddingTop: spacing.md,
  },
  btn: {
    height: 56,
    borderRadius: 100,
    backgroundColor: C.accent,
    alignItems: 'center',
    justifyContent: 'center',
    shadowColor: C.accent,
    shadowOffset: { width: 0, height: 8 },
    shadowOpacity: 0.3,
    shadowRadius: 16,
    elevation: 8,
  },
  btnDisabled: {
    opacity: 0.4,
  },
  btnText: {
    fontSize: 16,
    fontWeight: '700',
    color: C.background,
    letterSpacing: -0.2,
  },
  btnOutline: {
    height: 56,
    borderRadius: 100,
    borderWidth: 1.5,
    borderColor: C.accent,
    alignItems: 'center',
    justifyContent: 'center',
  },
  btnOutlineText: {
    fontSize: 16,
    fontWeight: '700',
    color: C.accent,
    letterSpacing: -0.2,
  },
  webLink: {
    alignItems: 'center',
    marginTop: 14,
    paddingVertical: 10,
  },
  webLinkText: {
    ...typography.caption,
    color: C.textSecondary,
    fontWeight: '700',
  },
});
