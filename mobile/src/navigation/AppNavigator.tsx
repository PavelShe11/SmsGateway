import { NavigationContainer } from '@react-navigation/native';
import { createBottomTabNavigator } from '@react-navigation/bottom-tabs';
import React from 'react';
import { Text } from 'react-native';
import { useApp } from '../context/AppContext';
import { BindScreen } from '../screens/BindScreen';
import { HomeScreen } from '../screens/HomeScreen';
import { SettingsScreen } from '../screens/SettingsScreen';
import { colors, spacing } from '../theme';

const Tab = createBottomTabNavigator();

function HomeIcon({ focused }: { focused: boolean }) {
  return <Text style={{ fontSize: 22, opacity: focused ? 1 : 0.5 }}>⌂</Text>;
}
function SettingsIcon({ focused }: { focused: boolean }) {
  return <Text style={{ fontSize: 22, opacity: focused ? 1 : 0.5 }}>⚙</Text>;
}

export function AppNavigator() {
  const { isBound } = useApp();

  return (
    <NavigationContainer>
      {!isBound ? (
        <BindScreen />
      ) : (
        <Tab.Navigator
          screenOptions={{
            headerShown: false,
            tabBarStyle: {
              backgroundColor: colors.surface,
              borderTopColor: colors.border,
              paddingBottom: spacing.sm,
            },
            tabBarActiveTintColor: colors.accent,
            tabBarInactiveTintColor: colors.textMuted,
          }}
        >
          <Tab.Screen
            name="Home"
            component={HomeScreen}
            options={{
              title: 'Главная',
              tabBarIcon: ({ focused }) => <HomeIcon focused={focused} />,
            }}
          />
          <Tab.Screen
            name="Settings"
            component={SettingsScreen}
            options={{
              title: 'Настройки',
              tabBarIcon: ({ focused }) => <SettingsIcon focused={focused} />,
            }}
          />
        </Tab.Navigator>
      )}
    </NavigationContainer>
  );
}
