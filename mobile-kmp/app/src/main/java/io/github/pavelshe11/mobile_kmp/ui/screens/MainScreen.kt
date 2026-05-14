package io.github.pavelshe11.mobile_kmp.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pavelshe11.mobile_kmp.decompose.MainComponent
import io.github.pavelshe11.mobile_kmp.ui.theme.*

@Composable
fun MainScreen(component: MainComponent) {
    val deviceName by component.deviceName.collectAsState()
    MainScreenContent(deviceName = deviceName, onLogout = component::logout)
}

@Composable
private fun MainScreenContent(
    deviceName: String,
    onLogout: () -> Unit,
) {
    var showConfirm by remember { mutableStateOf(false) }

    if (showConfirm) {
        AlertDialog(
            onDismissRequest = { showConfirm = false },
            title = { Text("Выйти из аккаунта") },
            text = { Text("Устройство будет отвязано. Очередь SMS будет отменена.") },
            confirmButton = {
                TextButton(
                    onClick = { showConfirm = false; onLogout() },
                    colors = ButtonDefaults.textButtonColors(contentColor = Error),
                ) { Text("Выйти") }
            },
            dismissButton = {
                TextButton(onClick = { showConfirm = false }) { Text("Отмена") }
            },
            containerColor = Surface,
            titleContentColor = TextPrimary,
            textContentColor = TextSecondary,
        )
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(Background)
            .systemBarsPadding()
            .padding(24.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Text("Устройство подключено", fontSize = 22.sp, fontWeight = FontWeight.W700, color = TextPrimary)
        Spacer(Modifier.height(8.dp))
        Text(deviceName, fontSize = 14.sp, color = TextSecondary)
        Spacer(Modifier.height(4.dp))
        Text("HomeScreen и другие экраны — в следующих этапах", fontSize = 12.sp, color = TextMuted)
        Spacer(Modifier.height(48.dp))
        OutlinedButton(
            onClick = { showConfirm = true },
            shape = CircleShape,
            border = androidx.compose.foundation.BorderStroke(1.5.dp, Error),
            colors = ButtonDefaults.outlinedButtonColors(contentColor = Error),
            modifier = Modifier.fillMaxWidth().height(56.dp),
        ) {
            Text("↪ Выйти из аккаунта", fontSize = 16.sp, fontWeight = FontWeight.W700)
        }
    }
}

@Preview(showBackground = true, showSystemUi = true)
@Composable
private fun MainScreenPreview() {
    SmsGatewayTheme {
        MainScreenContent(
            deviceName = "Pixel 8 Pro",
            onLogout = {},
        )
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "MainScreen — Confirm Dialog")
@Composable
private fun MainScreenConfirmPreview() {
    SmsGatewayTheme {
        Box(Modifier.fillMaxSize().background(Background)) {
            AlertDialog(
                onDismissRequest = {},
                title = { Text("Выйти из аккаунта") },
                text = { Text("Устройство будет отвязано. Очередь SMS будет отменена.") },
                confirmButton = {
                    TextButton(
                        onClick = {},
                        colors = ButtonDefaults.textButtonColors(contentColor = Error),
                    ) { Text("Выйти") }
                },
                dismissButton = {
                    TextButton(onClick = {}) { Text("Отмена") }
                },
                containerColor = Surface,
                titleContentColor = TextPrimary,
                textContentColor = TextSecondary,
            )
        }
    }
}
