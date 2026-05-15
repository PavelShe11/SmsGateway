package io.github.pavelshe11.mobile_kmp

import android.app.Application
import dev.zacsweers.metro.createGraphFactory
import io.github.pavelshe11.mobile_kmp.di.AppGraph

class SmsGatewayApp : Application() {

    val graph: AppGraph by lazy {
        createGraphFactory<AppGraph.Factory>().create(this)
    }
}
