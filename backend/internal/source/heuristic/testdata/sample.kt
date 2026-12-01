package app

/** Decodes frames. */
class Decoder(private val depth: Int) : Closeable {
    val name = "dec"
    private var count = 0

    /** Decodes bytes. */
    fun decode(bytes: ByteArray): Frame? {
        val s = """
            } { not code
        """
        return null
    }

    internal fun size(): Int = count

    companion object {
        const val MAX = 8
        fun create(): Decoder = Decoder(1)
    }
}

interface Source { fun next(): Frame }

enum class Mode { FAST, SLOW }

object Registry {
    fun register(d: Decoder) {}
}

fun String.shout(): String = this.uppercase()

typealias Handler = (Frame) -> Unit

@Test
fun decodesShort() {}
