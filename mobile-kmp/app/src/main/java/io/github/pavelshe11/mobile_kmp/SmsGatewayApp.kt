package io.github.pavelshe11.mobile_kmp

import android.app.Application
import android.content.Context
import android.content.Intent
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.ProcessLifecycleOwner
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import dev.zacsweers.metro.createGraphFactory
import io.github.pavelshe11.mobile_kmp.di.AppGraph
import io.github.pavelshe11.mobile_kmp.service.GatewayForegroundService
import kotlinx.coroutines.launch

class SmsGatewayApp : Application() {

    lateinit var graph: AppGraph

    override fun onCreate() {
        super.onCreate()
        graph = createGraphFactory<AppGraph.Factory>().create(this)
        observeDeviceToken()
    }

    private fun observeDeviceToken() {
        val lifecycleOwner = ProcessLifecycleOwner.get()
        lifecycleOwner.lifecycleScope.launch {
            lifecycleOwner.repeatOnLifecycle(Lifecycle.State.CREATED) {
                graph.storage.deviceToken.collect { token ->
                    val serviceIntent = Intent(this@SmsGatewayApp, GatewayForegroundService::class.java)
                    if (token.isNullOrEmpty()) {
                        stopService(serviceIntent)
                    } else {
                        startForegroundService(serviceIntent)
                    }
                }
            }
        }
    }
}

val Context.appGraph: AppGraph
    get() = when (this) {
        is SmsGatewayApp -> graph
        else -> applicationContext.appGraph
    }
