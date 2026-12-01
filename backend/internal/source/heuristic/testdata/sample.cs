using System;

namespace App.Frames
{
    /// <summary>A frame decoder.</summary>
    public class Decoder : IDisposable
    {
        public const int Max = 8;
        private readonly int depth;
        public string Name { get; set; }

        public Decoder(int depth)
        {
            this.depth = depth;
        }

        /// <summary>Decodes bytes.</summary>
        public Frame Decode(byte[] bytes, int off = 0)
        {
            var s = @"}{ ""x""";
            return null;
        }

        public int Size => depth;

        [Fact]
        public void DecodesShort() { }

        static async Task<int> RunAsync<T>(T item) => 1;
    }

    public interface ISource
    {
        Frame Next();
    }

    public enum Mode { Fast, Slow }

    public record Pair(int A, int B);

    public struct Point { public int X; }
}
