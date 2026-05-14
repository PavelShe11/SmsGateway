package io.github.pavelshe11.mobile_kmp

import android.app.Application
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.logging.store.LoggingStoreFactory
import com.arkivanov.mvikotlin.main.store.DefaultStoreFactory
import io.github.pavelshe11.mobile_kmp.data.AppStorage

class SmsGatewayApp : Application() {
    val storage by lazy { AppStorage(this) }
    val storeFactory: StoreFactory = if (BuildConfig.DEBUG) {
        LoggingStoreFactory(DefaultStoreFactory())
    } else {
        DefaultStoreFactory()
    }
}
