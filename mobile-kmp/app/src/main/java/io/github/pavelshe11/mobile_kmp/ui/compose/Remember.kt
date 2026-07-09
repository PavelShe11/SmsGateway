package io.github.pavelshe11.mobile_kmp.ui.compose

import android.content.Context
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.Lifecycle

@Composable
fun ComponentContext.rememberOnResumeState(check: (Context) -> Boolean): Boolean {
    val context = LocalContext.current
    var state by remember { mutableStateOf(check(context)) }
    DisposableEffect(Unit) {
        val callbacks = object : Lifecycle.Callbacks {
            override fun onResume() { state = check(context) }
        }
        lifecycle.subscribe(callbacks)
        onDispose { lifecycle.unsubscribe(callbacks) }
    }
    return state
}
