package io.github.pavelshe11.mobile_kmp.di

import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.logging.store.LoggingStoreFactory
import com.arkivanov.mvikotlin.main.store.DefaultStoreFactory

internal fun createStoreFactory(): StoreFactory = LoggingStoreFactory(DefaultStoreFactory())
