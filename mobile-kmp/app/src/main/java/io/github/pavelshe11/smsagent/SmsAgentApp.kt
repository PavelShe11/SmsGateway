package io.github.pavelshe11.smsagent

import android.app.Application
import android.content.Context
import android.content.Intent
import android.util.Log
import androidx.core.content.ContextCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.ProcessLifecycleOwner
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import dev.zacsweers.metro.createGraphFactory
import io.github.pavelshe11.smsagent.di.AppGraph
import io.github.pavelshe11.smsagent.service.GatewayForegroundService
import io.github.pavelshe11.smsagent.service.hasGatewayWork
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.mapLatest
import kotlinx.coroutines.launch

class SmsAgentApp : Application() {

    lateinit var graph: AppGraph

    override fun onCreate() {
        super.onCreate()
        Log.d("SmsAgentApp", "onCreate")
        graph = createGraphFactory<AppGraph.Factory>().create(this)
        observeGatewayWork()
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    private fun observeGatewayWork() {
        val lifecycleOwner = ProcessLifecycleOwner.get()
        lifecycleOwner.lifecycleScope.launch {
            lifecycleOwner.repeatOnLifecycle(Lifecycle.State.STARTED) {
                graph.storage.gatewaySnapshot
                    .mapLatest { graph.hasGatewayWork(it) }
                    .distinctUntilChanged()
                    .collect { hasWork ->
                        if (hasWork) {
                            ContextCompat.startForegroundService(
                                this@SmsAgentApp,
                                Intent(this@SmsAgentApp, GatewayForegroundService::class.java),
                            )
                        }
                    }
            }
        }
    }
}

val Context.appGraph: AppGraph
    get() = when (this) {
        is SmsAgentApp -> graph
        else -> applicationContext.appGraph
    }
