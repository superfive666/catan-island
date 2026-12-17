package io.github.superfive666.catanisland.data.net

import kotlinx.serialization.KSerializer
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder

/** An enum whose JSON form is [wire]. */
interface WireEnum {
    val wire: String
}

/**
 * Serializes a [WireEnum] by its wire name and decodes values this client does not know yet to [unknown].
 *
 * After 1.0.0 the contract may append enum values (contracts/CHANGELOG.md), so an older client must keep working when
 * the server starts sending a new error code, phase or event type. The unknown constant can never be sent.
 */
open class TolerantEnumSerializer<T>(serialName: String, values: List<T>, private val unknown: T) :
    KSerializer<T> where T : Enum<T>, T : WireEnum {
    private val byWire: Map<String, T> = values.filter { it != unknown }.associateBy { it.wire }

    override val descriptor: SerialDescriptor = PrimitiveSerialDescriptor(serialName, PrimitiveKind.STRING)

    override fun serialize(encoder: Encoder, value: T) {
        require(value != unknown) { "cannot send an unknown $value" }
        encoder.encodeString(value.wire)
    }

    override fun deserialize(decoder: Decoder): T = fromWire(decoder.decodeString())

    /** Maps a wire name to its constant, or [unknown]. */
    fun fromWire(wire: String): T = byWire[wire] ?: unknown
}
