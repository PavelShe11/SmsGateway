package io.github.pavelshe11.smsagent.di

import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.main.store.DefaultStoreFactory

internal fun createStoreFactory(): StoreFactory = DefaultStoreFactory()
