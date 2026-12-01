package app

/** A decoder. */
class Decoder(depth: Int) extends Closeable {
  val name = "dec"
  private var count = 0

  /** Decodes bytes. */
  def decode(bytes: Array[Byte]): Option[Frame] = {
    val s = """ } { """
    None
  }

  def size: Int = count
}

trait Source { def next(): Frame }

object Registry { def register(d: Decoder): Unit = {} }

case class Pair(a: Int, b: Int)

enum Mode { case Fast, Slow }

type Handler = Frame => Unit
