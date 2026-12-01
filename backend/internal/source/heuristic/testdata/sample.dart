import 'dart:io';

typedef Handler = void Function(Frame);

const maxFrames = 8;

/// A decoder.
class Decoder extends Base {
  final int depth;
  Decoder(this.depth);
  Decoder.named() : depth = 0;

  /// Decodes bytes.
  Frame? decode(List<int> bytes, {bool strict = false}) {
    var s = '''} {''';
    return null;
  }

  int get size => depth;
  void _hidden() {}
}

mixin Loggable { void log(String m) {} }

enum Mode { fast, slow }

Future<void> main(List<String> args) async {
  print('hi');
}
