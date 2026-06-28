package io.github.pavelshe11.mobile_kmp.screens.settings

import com.arkivanov.decompose.ComponentContext

class UnbindConfirmComponent(
    componentContext: ComponentContext,
    val onDismiss: () -> Unit,
    val onConfirm: () -> Unit,
) : ComponentContext by componentContext
