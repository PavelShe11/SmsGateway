package io.github.pavelshe11.smsagent.data

import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder

@Serializable(with = SmsStatusSerializer::class)
enum class SmsStatus(val value: String) {
    ON_DEVICE("on_device"),
    SENT("sent"),
    SEND_ERROR("send_error"),
    DELIVERED("delivered"),
    DELIVERY_ERROR("delivery_error");

    val isError get() = this == SEND_ERROR || this == DELIVERY_ERROR
    val isPending get() = this == ON_DEVICE
    val rank: Int get() = when (this) {
        ON_DEVICE                    -> 0
        SENT, SEND_ERROR              -> 1
        DELIVERED, DELIVERY_ERROR     -> 2
    }
}

internal object SmsStatusSerializer : KSerializer<SmsStatus> {
    override val descriptor = PrimitiveSerialDescriptor("SmsStatus", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: SmsStatus) = encoder.encodeString(value.value)
    override fun deserialize(decoder: Decoder): SmsStatus {
        val v = decoder.decodeString()
        // Legacy persisted queues use processing; new reports always use on_device.
        if (v == "processing") return SmsStatus.ON_DEVICE
        return SmsStatus.entries.firstOrNull { it.value == v } ?: SmsStatus.ON_DEVICE
    }
}
