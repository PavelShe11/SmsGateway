package io.github.pavelshe11.mobile_kmp.data

data class SmsActivityItem(
    val id: String,
    val phone: String,
    val text: String,
    val status: SmsActivityStatus,
    val createdAt: Long = System.currentTimeMillis(),
    val error: String? = null,
)

enum class SmsActivityStatus {
    PROCESSING, SENT, DELIVERED, SEND_ERROR, DELIVERY_ERROR;

    fun label(): String = when (this) {
        PROCESSING     -> "В ожидании"
        SENT           -> "Отправлено"
        DELIVERED      -> "Доставлено"
        SEND_ERROR     -> "Ошибка отправки"
        DELIVERY_ERROR -> "Ошибка доставки"
    }

    val isError get() = this == SEND_ERROR || this == DELIVERY_ERROR
    val isPending get() = this == PROCESSING
}
