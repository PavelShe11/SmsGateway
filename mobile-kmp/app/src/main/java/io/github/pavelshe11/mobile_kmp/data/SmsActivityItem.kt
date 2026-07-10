package io.github.pavelshe11.mobile_kmp.data

import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder

@Serializable
data class SmsActivityItem(
    val id: String,
    val phone: String,
    val text: String,
    val status: SmsStatus,
    val createdAt: Long = System.currentTimeMillis(),
    val error: String? = null,
)

@Serializable(with = SmsStatusSerializer::class)
enum class SmsStatus(val value: String) {
    PROCESSING("processing"),
    SENT("sent"),
    SEND_ERROR("send_error"),
    DELIVERED("delivered"),
    DELIVERY_ERROR("delivery_error");

    val isError get() = this == SEND_ERROR || this == DELIVERY_ERROR
    val isPending get() = this == PROCESSING
    val rank: Int get() = when (this) {
        PROCESSING                    -> 0
        SENT, SEND_ERROR              -> 1
        DELIVERED, DELIVERY_ERROR     -> 2
    }
}

internal object SmsStatusSerializer : KSerializer<SmsStatus> {
    override val descriptor = PrimitiveSerialDescriptor("SmsStatus", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: SmsStatus) = encoder.encodeString(value.value)
    override fun deserialize(decoder: Decoder): SmsStatus {
        val v = decoder.decodeString()
        return SmsStatus.entries.firstOrNull { it.value == v } ?: SmsStatus.PROCESSING
    }
}
